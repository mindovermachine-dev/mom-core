package mom

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeProvider struct {
	locations map[string]RemoteLocation
	content   map[string][]byte
	resolves  int
	fetches   int
}

func (p *fakeProvider) ResolveRemote(_ context.Context, reference string) (RemoteLocation, error) {
	p.resolves++
	location, ok := p.locations[reference]
	if !ok {
		return RemoteLocation{}, errors.New("unknown reference")
	}
	return location, nil
}

func (p *fakeProvider) FetchRemote(_ context.Context, location RemoteLocation) ([]byte, error) {
	p.fetches++
	content, ok := p.content[location.Revision]
	if !ok {
		return nil, errors.New("unknown revision")
	}
	return content, nil
}

func writeProject(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func projectFiles(inventory string) map[string]string {
	return map[string]string{
		configFile:    "defaults: {}\nwaves: []\n",
		inventoryFile: inventory,
	}
}

func TestLocalImportsPrecedeProjectTasksAndReplaceWholeTask(t *testing.T) {
	files := projectFiles(`inventory:
  - "@first.yml"
  - "@second.yml"
  - id: replaced
    name: project
    command: echo project
`)
	files["first.yml"] = `inventory:
  - id: replaced
    name: first
    command: echo first
  - id: earlier
    command: echo earlier
`
	files["second.yml"] = `inventory:
  - id: replaced
    command: echo second
`
	dir := writeProject(t, files)
	project, err := LoadProject(context.Background(), Options{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	got := project.Tasks["replaced"]
	if got.Command != "echo project" || got.Name != "project" {
		t.Fatalf("later project task did not replace whole task: %#v", got)
	}
	if project.Tasks["earlier"].Command != "echo earlier" {
		t.Fatal("unreplaced imported task was lost")
	}
	if _, err := os.Stat(filepath.Join(dir, lockFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("local-only project should not need a lock: %v", err)
	}
}

func TestRejectsUnsupportedAndMissingLocalImportExpansion(t *testing.T) {
	for _, reference := range []string{`"@${MOM_TEST_MISSING}/tasks.yml"`, `"@$(touch /tmp/not-run)"`} {
		t.Run(reference, func(t *testing.T) {
			dir := writeProject(t, projectFiles("inventory:\n  - "+reference+"\n"))
			_, err := LoadProject(context.Background(), Options{ProjectDir: dir})
			if err == nil {
				t.Fatal("expected invalid import path error")
			}
		})
	}
}

func TestValidatesDefinitionsThatWouldBeReplaced(t *testing.T) {
	dir := writeProject(t, projectFiles(`inventory:
  - id: same
    command: ""
  - id: same
    command: echo valid
`))
	if _, err := LoadProject(context.Background(), Options{ProjectDir: dir}); err == nil {
		t.Fatal("invalid earlier definition should fail even when replaced")
	}
}

func TestRemoteRefreshSyncAndOfflineCache(t *testing.T) {
	provider := &fakeProvider{
		locations: map[string]RemoteLocation{
			"@@forge/group/inventory": {
				ProviderIdentity: "test-forge", InventoryIdentity: "group/inventory",
				Folder: "tasks", Revision: "immutable-1",
			},
		},
		content: map[string][]byte{
			"immutable-1": []byte("inventory:\n  - id: imported\n    command: echo remote\n"),
		},
	}
	dir := writeProject(t, projectFiles("inventory:\n  - \"@@forge/group/inventory\"\n"))
	options := Options{ProjectDir: dir, Provider: provider}
	if err := RefreshLock(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	if provider.resolves != 1 || provider.fetches != 1 {
		t.Fatalf("refresh provider calls = resolve %d, fetch %d", provider.resolves, provider.fetches)
	}
	lockBefore, err := os.ReadFile(filepath.Join(dir, lockFile))
	if err != nil {
		t.Fatal(err)
	}
	project, err := LoadProject(context.Background(), Options{ProjectDir: dir})
	if err != nil {
		t.Fatalf("cached load should work offline: %v", err)
	}
	if project.Tasks["imported"].Command != "echo remote" {
		t.Fatal("remote task was not loaded from cache")
	}
	cache, err := cachePath(dir, provider.locations["@@forge/group/inventory"])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(cache); err != nil {
		t.Fatal(err)
	}
	if err := Sync(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	lockAfter, err := os.ReadFile(filepath.Join(dir, lockFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(lockBefore) != string(lockAfter) {
		t.Fatal("sync changed the lock")
	}
	if provider.resolves != 1 || provider.fetches != 2 {
		t.Fatalf("sync resolved a new revision or did not fetch missing cache: resolve %d, fetch %d", provider.resolves, provider.fetches)
	}
	gitignore, err := os.ReadFile(filepath.Join(dir, cacheDir, ".gitignore"))
	if err != nil || string(gitignore) != "*\n" {
		t.Fatalf("cache .gitignore = %q, err=%v", gitignore, err)
	}
}

func TestRefreshFailurePreservesExistingLockAndDoesNotCacheInvalidContent(t *testing.T) {
	provider := &fakeProvider{
		locations: map[string]RemoteLocation{
			"@@forge/group/inventory": {
				ProviderIdentity: "forge", InventoryIdentity: "inventory",
				Revision: "new-revision",
			},
		},
		content: map[string][]byte{"new-revision": []byte("inventory: [not-a-task]")},
	}
	dir := writeProject(t, projectFiles("inventory:\n  - \"@@forge/group/inventory\"\n"))
	oldLock := []byte("previous lock contents\n")
	if err := os.WriteFile(filepath.Join(dir, lockFile), oldLock, 0o644); err != nil {
		t.Fatal(err)
	}
	err := RefreshLock(context.Background(), Options{ProjectDir: dir, Provider: provider})
	if err == nil {
		t.Fatal("expected remote content validation to fail")
	}
	got, readErr := os.ReadFile(filepath.Join(dir, lockFile))
	if readErr != nil || string(got) != string(oldLock) {
		t.Fatalf("prior lock changed: %q, err=%v", got, readErr)
	}
	if _, err := os.Stat(filepath.Join(dir, cacheDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid content left cache directory: %v", err)
	}
}

func TestUnsafeRemoteFolderIsRejected(t *testing.T) {
	provider := &fakeProvider{
		locations: map[string]RemoteLocation{
			"@@forge/group/inventory": {
				ProviderIdentity: "forge", InventoryIdentity: "inventory",
				Folder: "../outside", Revision: "revision",
			},
		},
	}
	dir := writeProject(t, projectFiles("inventory:\n  - \"@@forge/group/inventory\"\n"))
	if err := RefreshLock(context.Background(), Options{ProjectDir: dir, Provider: provider}); err == nil {
		t.Fatal("expected unsafe folder rejection")
	}
	if provider.fetches != 0 {
		t.Fatal("provider fetched an unsafe location")
	}
}

func TestExistingCacheDirectoryIsNotModified(t *testing.T) {
	provider := &fakeProvider{
		locations: map[string]RemoteLocation{
			"@@forge/group/inventory": {
				ProviderIdentity: "forge", InventoryIdentity: "inventory",
				Revision: "revision",
			},
		},
		content: map[string][]byte{"revision": []byte("inventory: []\n")},
	}
	dir := writeProject(t, projectFiles("inventory:\n  - \"@@forge/group/inventory\"\n"))
	cacheDirPath := filepath.Join(dir, cacheDir)
	if err := os.Mkdir(cacheDirPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cacheDirPath, ".gitignore"), []byte("preserve\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RefreshLock(context.Background(), Options{ProjectDir: dir, Provider: provider}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(cacheDirPath, ".gitignore"))
	if err != nil || string(got) != "preserve\n" {
		t.Fatalf("pre-existing cache .gitignore was modified: %q, err=%v", got, err)
	}
}

func TestGraphRejectsSharedIDsUnknownReferencesAndCycles(t *testing.T) {
	cases := map[string]string{
		"shared task and wave id": `waves:
  - id: same
    entries: []
`,
		"unknown entry": `waves:
  - id: main
    entries:
      - id: missing
`,
		"unknown dependency": `waves:
  - id: main
    entries:
      - id: task
        needs: [missing]
`,
		"dependency cycle": `waves:
  - id: main
    entries:
      - id: first
        needs: [second]
      - id: second
        needs: [first]
`,
		"self dependency": `waves:
  - id: main
    entries:
      - id: task
        needs: [task]
`,
		"duplicate sibling": `waves:
  - id: main
    entries:
      - id: task
      - id: task
`,
		"recursive wave": `waves:
  - id: first
    entries:
      - id: second
  - id: second
    entries:
      - id: first
`,
	}
	for name, waves := range cases {
		t.Run(name, func(t *testing.T) {
			files := projectFiles("inventory:\n  - id: same\n    command: true\n")
			if name != "shared task and wave id" {
				files[inventoryFile] = "inventory:\n  - id: task\n    command: true\n"
			}
			files[configFile] = waves
			dir := writeProject(t, files)
			if _, err := LoadProject(context.Background(), Options{ProjectDir: dir}); err == nil {
				t.Fatal("expected graph validation error")
			}
		})
	}
}

func TestFailFastDoesNotScheduleReadyEntriesAndWaitsForRunningTasks(t *testing.T) {
	dir := writeProject(t, map[string]string{
		configFile: `waves:
  - id: main
    parallel: true
    entries:
      - id: fail
      - id: running
      - id: later
        needs: [fail]
`,
		inventoryFile: `inventory:
  - id: fail
    command: exit 1
  - id: running
    command: sleep 0.05; echo finished > running
  - id: later
    command: echo should-not-run > later
`,
	})
	project, err := LoadProject(context.Background(), Options{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	result := RunWaves(context.Background(), project, "main")
	if !result.Failed() || len(result.Tasks) != 2 {
		t.Fatalf("fail-fast wave did not stop pending scheduling: %#v", result)
	}
	if _, err := os.Stat(filepath.Join(dir, "running")); err != nil {
		t.Fatalf("already-running task did not finish: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "later")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dependent task ran after fail-fast failure: %v", err)
	}
}

func TestSchedulerContinuesAfterAllowedFailureAndHonorsNeeds(t *testing.T) {
	dir := writeProject(t, map[string]string{
		configFile: `defaults:
  parallel: false
waves:
  - id: main
    entries:
      - id: fail
      - id: create
        die-on-error: false
      - id: verify
        needs: [create]
`,
		inventoryFile: `inventory:
  - id: fail
    command: exit 7
    die-on-error: false
  - id: create
    command: echo ready > result
  - id: verify
    command: test -f result
`,
	})
	project, err := LoadProject(context.Background(), Options{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	result := RunWaves(context.Background(), project, "main")
	if !result.Failed() || len(result.Tasks) != 3 {
		t.Fatalf("result should record failure and run all entries: %#v", result)
	}
	if result.Tasks[0].ExitCode != 7 || result.Tasks[1].Err != nil || result.Tasks[2].Err != nil {
		t.Fatalf("unexpected task results: %#v", result.Tasks)
	}
}

func TestRepeatedNestedWaveRunsAgain(t *testing.T) {
	dir := writeProject(t, map[string]string{
		configFile: `waves:
  - id: child
    entries:
      - id: append
  - id: first
    entries:
      - id: child
  - id: second
    entries:
      - id: child
`,
		inventoryFile: `inventory:
  - id: append
    command: echo x >> count
`,
	})
	project, err := LoadProject(context.Background(), Options{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	result := RunWaves(context.Background(), project, "first", "second")
	if result.Failed() || len(result.Tasks) != 2 {
		t.Fatalf("repeated child wave did not run twice: %#v", result)
	}
	content, err := os.ReadFile(filepath.Join(dir, "count"))
	if err != nil || strings.Count(string(content), "x") != 2 {
		t.Fatalf("child task ran unexpected number of times: %q, err=%v", content, err)
	}
}

func TestEntryTimeoutOverridesTaskTimeoutAndReportsCommand(t *testing.T) {
	dir := writeProject(t, map[string]string{
		configFile: `waves:
  - id: main
    entries:
      - id: slow
        timeout: 20ms
`,
		inventoryFile: `inventory:
  - id: slow
    command: sleep 2
    timeout: 2s
`,
	})
	project, err := LoadProject(context.Background(), Options{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	result := RunWaves(context.Background(), project, "main")
	if !result.Failed() || len(result.Tasks) != 1 {
		t.Fatalf("expected timed-out task result: %#v", result)
	}
	if !strings.Contains(result.Tasks[0].Err.Error(), "timed out") ||
		!strings.Contains(result.Tasks[0].Err.Error(), "sleep 2") {
		t.Fatalf("timeout error is not actionable: %v", result.Tasks[0].Err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("entry timeout did not override task timeout: %s", time.Since(start))
	}
}

func TestRunTaskIndependently(t *testing.T) {
	dir := writeProject(t, projectFiles("inventory:\n  - id: standalone\n    command: printf done\n"))
	project, err := LoadProject(context.Background(), Options{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	result := RunTask(context.Background(), project, "standalone")
	if result.Failed() || len(result.Tasks) != 1 || result.Tasks[0].Stdout != "done" {
		t.Fatalf("unexpected standalone result: %#v", result)
	}
}
