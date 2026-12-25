package mom

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const lockVersion = 1

// Lock records each requested remote reference and the immutable location
// selected when the lock was refreshed.
type Lock struct {
	Version int         `yaml:"version" json:"version"`
	Imports []LockEntry `yaml:"imports" json:"imports"`
}

// LockEntry is one ordered remote import in mom.inventory.lock.
type LockEntry struct {
	Requested string         `yaml:"requested" json:"requested"`
	Location  RemoteLocation `yaml:"location" json:"location"`
}

// RefreshLock resolves every remote reference, validates and caches its
// inventory, and atomically writes mom.inventory.lock after all imports pass.
func RefreshLock(ctx context.Context, options Options) error {
	projectDir, err := projectDirectory(options)
	if err != nil {
		return err
	}
	config, err := readConfig(projectDir)
	if err != nil {
		return err
	}
	items, err := readInventory(filepath.Join(projectDir, inventoryFile))
	if err != nil {
		return err
	}
	lock := Lock{Version: lockVersion}
	tasks := make(map[string]Task)
	for _, item := range items {
		if item.task != nil {
			replaceTask(tasks, *item.task)
			continue
		}
		if strings.HasPrefix(item.reference, "@@") {
			if options.Provider == nil {
				return fmt.Errorf("remote import %q requires a remote provider", item.reference)
			}
			location, err := options.Provider.ResolveRemote(ctx, item.reference)
			if err != nil {
				return fmt.Errorf("resolve remote import %q: %w", item.reference, err)
			}
			if err := validateLocation(location); err != nil {
				return fmt.Errorf("resolve remote import %q: %w", item.reference, err)
			}
			content, err := options.Provider.FetchRemote(ctx, location)
			if err != nil {
				return fmt.Errorf("fetch remote import %q at %s: %w", item.reference, location.Revision, err)
			}
			remoteTasks, err := parseImportedContent(content, item.reference)
			if err != nil {
				return err
			}
			if err := writeCache(projectDir, location, content); err != nil {
				return fmt.Errorf("cache remote import %q: %w", item.reference, err)
			}
			for _, task := range remoteTasks {
				replaceTask(tasks, task)
			}
			lock.Imports = append(lock.Imports, LockEntry{Requested: item.reference, Location: location})
			continue
		}
		localTasks, err := loadLocalImport(item.reference, filepath.Join(projectDir, inventoryFile))
		if err != nil {
			return err
		}
		for _, task := range localTasks {
			replaceTask(tasks, task)
		}
	}
	if err := appendProjectTasks(tasks, items); err != nil {
		return err
	}
	if err := validateProject(config, tasks); err != nil {
		return err
	}
	if len(lock.Imports) == 0 {
		return nil
	}
	if err := writeLock(projectDir, lock); err != nil {
		return fmt.Errorf("write %s: %w", lockFile, err)
	}
	return nil
}

// Sync checks the current remote references against the existing lock and
// retrieves only cache entries that are missing. It never writes the lock.
func Sync(ctx context.Context, options Options) error {
	_, _, _, err := loadProject(ctx, options, true)
	return err
}

// LoadProject loads the required configuration and inventory, validates all
// definitions and graphs, and honors the lock and cache without re-resolution.
func LoadProject(ctx context.Context, options Options) (*Project, error) {
	project, _, _, err := loadProject(ctx, options, true)
	if err != nil {
		return nil, err
	}
	return project, nil
}

func loadProject(ctx context.Context, options Options, fetchMissing bool) (*Project, Lock, []Task, error) {
	projectDir, err := projectDirectory(options)
	if err != nil {
		return nil, Lock{}, nil, err
	}
	config, err := readConfig(projectDir)
	if err != nil {
		return nil, Lock{}, nil, err
	}
	items, err := readInventory(filepath.Join(projectDir, inventoryFile))
	if err != nil {
		return nil, Lock{}, nil, err
	}
	remoteRefs := make([]string, 0)
	for _, item := range items {
		if item.task == nil && strings.HasPrefix(item.reference, "@@") {
			remoteRefs = append(remoteRefs, item.reference)
		}
	}
	lock := Lock{}
	if len(remoteRefs) > 0 {
		lock, err = readLock(projectDir)
		if err != nil {
			return nil, Lock{}, nil, err
		}
		if err := validateLockRefs(lock, remoteRefs); err != nil {
			return nil, Lock{}, nil, err
		}
	}
	tasks := make(map[string]Task)
	remoteIndex := 0
	for _, item := range items {
		if item.task != nil {
			replaceTask(tasks, *item.task)
			continue
		}
		if strings.HasPrefix(item.reference, "@@") {
			entry := lock.Imports[remoteIndex]
			remoteIndex++
			content, err := readCache(projectDir, entry.Location)
			if errors.Is(err, os.ErrNotExist) {
				if !fetchMissing {
					return nil, Lock{}, nil, fmt.Errorf("cache entry for %q is missing", item.reference)
				}
				if options.Provider == nil {
					return nil, Lock{}, nil, fmt.Errorf("cache entry for %q is missing and no remote provider is configured", item.reference)
				}
				content, err = options.Provider.FetchRemote(ctx, entry.Location)
				if err != nil {
					return nil, Lock{}, nil, fmt.Errorf("fetch locked import %q at %s: %w", item.reference, entry.Location.Revision, err)
				}
				if _, err := parseImportedContent(content, item.reference); err != nil {
					return nil, Lock{}, nil, err
				}
				if err := writeCache(projectDir, entry.Location, content); err != nil {
					return nil, Lock{}, nil, fmt.Errorf("cache locked import %q: %w", item.reference, err)
				}
			} else if err != nil {
				return nil, Lock{}, nil, fmt.Errorf("read cached import %q: %w", item.reference, err)
			}
			remoteTasks, err := parseImportedContent(content, item.reference)
			if err != nil {
				return nil, Lock{}, nil, err
			}
			for _, task := range remoteTasks {
				replaceTask(tasks, task)
			}
			continue
		}
		localTasks, err := loadLocalImport(item.reference, filepath.Join(projectDir, inventoryFile))
		if err != nil {
			return nil, Lock{}, nil, err
		}
		for _, task := range localTasks {
			replaceTask(tasks, task)
		}
	}
	for _, item := range items {
		if item.task != nil {
			replaceTask(tasks, *item.task)
		}
	}
	if err := validateProject(config, tasks); err != nil {
		return nil, Lock{}, nil, err
	}
	project := &Project{
		Dir: projectDir, Config: config, Tasks: tasks, Defaults: config.Defaults,
		Waves: make(map[string]Wave, len(config.Waves)),
	}
	for _, wave := range config.Waves {
		project.Waves[wave.ID] = wave
	}
	return project, lock, nil, nil
}

func appendProjectTasks(tasks map[string]Task, items []inventoryItem) error {
	for _, item := range items {
		if item.task != nil {
			replaceTask(tasks, *item.task)
		}
	}
	return nil
}

func replaceTask(tasks map[string]Task, task Task) { tasks[task.ID] = task }

func projectDirectory(options Options) (string, error) {
	if strings.TrimSpace(options.ProjectDir) == "" {
		return "", errors.New("project directory must be specified")
	}
	dir, err := filepath.Abs(options.ProjectDir)
	if err != nil {
		return "", fmt.Errorf("resolve project directory: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("project directory %q: %w", dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("project path %q is not a directory", dir)
	}
	return dir, nil
}

func parseImportedContent(content []byte, reference string) ([]Task, error) {
	if err := requireInventorySequence(content, "remote import "+reference); err != nil {
		return nil, err
	}
	var doc inventoryDocument
	decoder := yaml.NewDecoder(strings.NewReader(string(content)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("remote import %q has invalid content: %w", reference, err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, fmt.Errorf("remote import %q has multiple YAML documents", reference)
		}
		return nil, fmt.Errorf("remote import %q has invalid content: %w", reference, err)
	}
	tasks := make([]Task, 0, len(doc.Inventory))
	for i := range doc.Inventory {
		node := &doc.Inventory[i]
		if node.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("remote import %q inventory item %d must be a task mapping", reference, i+1)
		}
		task, err := decodeTaskNode(node)
		if err != nil {
			return nil, fmt.Errorf("remote import %q inventory item %d: %w", reference, i+1, err)
		}
		if err := validateTask(task); err != nil {
			return nil, fmt.Errorf("remote import %q inventory item %d: %w", reference, i+1, err)
		}
		tasks = append(tasks, task)
	}
	return tasks, nil
}

func validateLocation(location RemoteLocation) error {
	if strings.TrimSpace(location.ProviderIdentity) == "" ||
		strings.TrimSpace(location.InventoryIdentity) == "" ||
		strings.TrimSpace(location.Revision) == "" {
		return errors.New("provider, inventory, and immutable revision identities must be nonempty")
	}
	if filepath.IsAbs(location.Folder) || strings.Contains(location.Folder, `\`) {
		return fmt.Errorf("unsafe remote folder %q", location.Folder)
	}
	for _, part := range strings.Split(location.Folder, "/") {
		if part == ".." || part == "." {
			return fmt.Errorf("unsafe remote folder %q", location.Folder)
		}
	}
	return nil
}

func validateLockRefs(lock Lock, references []string) error {
	if lock.Version != lockVersion {
		return fmt.Errorf("%s has unsupported version %d", lockFile, lock.Version)
	}
	if len(lock.Imports) != len(references) {
		return fmt.Errorf("%s does not match the current remote references; run RefreshLock", lockFile)
	}
	for i, reference := range references {
		entry := lock.Imports[i]
		if entry.Requested != reference {
			return fmt.Errorf("%s import %d does not match %q; run RefreshLock", lockFile, i+1, reference)
		}
		if err := validateLocation(entry.Location); err != nil {
			return fmt.Errorf("%s import %q: %w", lockFile, reference, err)
		}
	}
	return nil
}

func readLock(dir string) (Lock, error) {
	var lock Lock
	if err := decodeStrictFile(filepath.Join(dir, lockFile), &lock); err != nil {
		return Lock{}, fmt.Errorf("remote imports require a valid %s: %w", lockFile, err)
	}
	return lock, nil
}

func writeLock(dir string, lock Lock) error {
	data, err := yaml.Marshal(lock)
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(dir, lockFile), data, 0o644)
}

func cachePath(dir string, location RemoteLocation) (string, error) {
	if err := validateLocation(location); err != nil {
		return "", err
	}
	key := sha256.Sum256([]byte(location.ProviderIdentity + "\x00" + location.InventoryIdentity + "\x00" + location.Revision))
	path := filepath.Join(dir, cacheDir, "imports", hex.EncodeToString(key[:])+".yml")
	relative, err := filepath.Rel(filepath.Join(dir, cacheDir), path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("unsafe cache path")
	}
	return path, nil
}

func readCache(dir string, location RemoteLocation) ([]byte, error) {
	path, err := cachePath(dir, location)
	if err != nil {
		return nil, err
	}
	cacheRoot := filepath.Join(dir, cacheDir)
	importsDir := filepath.Join(cacheRoot, "imports")
	for _, directory := range []string{cacheRoot, importsDir} {
		info, err := os.Lstat(directory)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("cache path %q must be a real directory", directory)
		}
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("cache entry %q is not a regular file", path)
	}
	return os.ReadFile(path)
}

func writeCache(dir string, location RemoteLocation, content []byte) error {
	path, err := cachePath(dir, location)
	if err != nil {
		return err
	}
	if _, err := parseImportedContent(content, location.InventoryIdentity); err != nil {
		return err
	}
	_, err = ensureCacheDir(filepath.Join(dir, cacheDir))
	if err != nil {
		return err
	}
	importsDir := filepath.Join(dir, cacheDir, "imports")
	info, err := os.Lstat(importsDir)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.Mkdir(importsDir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		info, err = os.Lstat(importsDir)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("cache imports path %q must be a real directory", importsDir)
	}
	if previousInfo, err := os.Lstat(path); err == nil {
		if !previousInfo.Mode().IsRegular() {
			return fmt.Errorf("cache entry %q is not a regular file", path)
		}
		previous, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(previous) != string(content) {
			return fmt.Errorf("cache identity collision at %s", path)
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return atomicWrite(path, content, 0o644)
}

func ensureCacheDir(path string) (bool, error) {
	info, err := os.Lstat(path)
	if err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return false, fmt.Errorf("cache path %q must be a real directory", path)
		}
		return false, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		if errors.Is(err, os.ErrExist) {
			return ensureCacheDir(path)
		}
		return false, err
	}
	if err := os.WriteFile(filepath.Join(path, ".gitignore"), []byte("*\n"), 0o644); err != nil {
		_ = os.Remove(filepath.Join(path, ".gitignore"))
		_ = os.Remove(path)
		return true, err
	}
	return true, nil
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".mom-tmp-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(mode); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}
