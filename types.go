// Package insitu provides forge-independent project inventory, lock, cache, and
// task execution APIs.
package insitu

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	configFile    = "insitu.yml"
	inventoryFile = "insitu.inventory.yml"
	lockFile      = "insitu.inventory.lock"
	cacheDir      = ".insitu.cache"
)

// Duration accepts Go duration strings such as "5m" and "30s" in YAML.
type Duration time.Duration

// UnmarshalYAML implements yaml.v3 duration decoding.
func (d *Duration) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return errors.New("duration must be a string such as 5m")
	}
	value, err := time.ParseDuration(node.Value)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", node.Value, err)
	}
	if value <= 0 {
		return errors.New("duration must be greater than zero")
	}
	*d = Duration(value)
	return nil
}

// Settings are inherited by tasks and nested waves. Nil booleans mean
// unspecified; the package defaults are parallel=true and die-on-error=true.
type Settings struct {
	Parallel   *bool    `yaml:"parallel,omitempty" json:"parallel,omitempty"`
	Timeout    Duration `yaml:"timeout,omitempty" json:"timeout,omitempty"`
	DieOnError *bool    `yaml:"die-on-error,omitempty" json:"die-on-error,omitempty"`
}

// Task is a shell command declared by an inventory.
type Task struct {
	ID         string   `yaml:"id" json:"id"`
	Name       string   `yaml:"name,omitempty" json:"name,omitempty"`
	Command    string   `yaml:"command" json:"command"`
	Timeout    Duration `yaml:"timeout,omitempty" json:"timeout,omitempty"`
	DieOnError *bool    `yaml:"die-on-error,omitempty" json:"die-on-error,omitempty"`
	dir        string
}

// Entry references one task or wave. Needs are IDs of sibling entries.
type Entry struct {
	ID         string   `yaml:"id" json:"id"`
	Needs      []string `yaml:"needs,omitempty" json:"needs,omitempty"`
	Timeout    Duration `yaml:"timeout,omitempty" json:"timeout,omitempty"`
	DieOnError *bool    `yaml:"die-on-error,omitempty" json:"die-on-error,omitempty"`
	Parallel   *bool    `yaml:"parallel,omitempty" json:"parallel,omitempty"`
}

// Wave is an ordered, dependency-aware collection of tasks and nested waves.
type Wave struct {
	ID       string  `yaml:"id" json:"id"`
	Name     string  `yaml:"name,omitempty" json:"name,omitempty"`
	Entries  []Entry `yaml:"entries" json:"entries"`
	Settings `yaml:",inline" json:",inline"`
}

// Config contains project defaults and named waves from insitu.yml.
type Config struct {
	Defaults Settings `yaml:"defaults,omitempty" json:"defaults,omitempty"`
	Waves    []Wave   `yaml:"waves,omitempty" json:"waves,omitempty"`
}

// RemoteLocation identifies immutable remote inventory content without tying
// the core to any particular forge or provider implementation.
type RemoteLocation struct {
	ProviderIdentity  string `yaml:"provider" json:"provider"`
	InventoryIdentity string `yaml:"inventory" json:"inventory"`
	Folder            string `yaml:"folder" json:"folder"`
	Revision          string `yaml:"revision" json:"revision"`
}

// RemoteResolver resolves a user reference to a selected immutable location.
type RemoteResolver interface {
	ResolveRemote(context.Context, string) (RemoteLocation, error)
}

// RemoteFile contains one regular file from a remote inventory folder.
type RemoteFile struct {
	Content    []byte
	Executable bool
}

// RemoteFolder maps slash-separated relative paths to regular files. It must
// include insitu.inventory.yml or inventory.yml at its root. If both are present,
// insitu.inventory.yml takes precedence.
type RemoteFolder map[string]RemoteFile

// RemoteFetcher retrieves an entire inventory folder from an immutable location.
type RemoteFetcher interface {
	FetchRemote(context.Context, RemoteLocation) (RemoteFolder, error)
}

// RemoteProvider combines the two small forge-neutral provider boundaries.
type RemoteProvider interface {
	RemoteResolver
	RemoteFetcher
}

// Options configures a project operation. ProjectDir is the existing working
// directory of the project; the core never changes process working directory.
type Options struct {
	ProjectDir string
	Provider   RemoteProvider
}

// Project is a validated project ready for task or wave execution.
type Project struct {
	Dir      string
	Config   Config
	Tasks    map[string]Task
	Waves    map[string]Wave
	Defaults Settings
}

// TaskResult describes one attempted shell command.
type TaskResult struct {
	Task      string
	Command   string
	StartedAt time.Time
	Duration  time.Duration
	ExitCode  int
	Stdout    string
	Stderr    string
	Err       error
}

// ExecutionResult contains task outcomes and all failures observed while
// running the selected task or waves.
type ExecutionResult struct {
	Tasks    []TaskResult
	Failures []error
}

// Failed reports whether any selected task or nested wave failed.
func (r ExecutionResult) Failed() bool { return len(r.Failures) != 0 }

// Error returns a combined, actionable execution error, if any.
func (r ExecutionResult) Error() error {
	if !r.Failed() {
		return nil
	}
	return errors.Join(r.Failures...)
}

func runCommand(ctx context.Context, dir string, task Task, settings Settings) TaskResult {
	timeout := duration(settings.Timeout)
	if timeout == 0 {
		timeout = duration(task.Timeout)
	}
	if timeout == 0 {
		timeout = 5 * time.Minute
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	result := TaskResult{Task: task.ID, Command: task.Command, StartedAt: time.Now()}
	command := exec.CommandContext(runCtx, "sh", "-c", task.Command)
	if task.dir != "" {
		dir = task.dir
	}
	command.Dir = dir
	configureProcess(command)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	result.Duration = time.Since(result.StartedAt)
	result.Stdout = stdout.String()
	result.Stderr = stderr.String()
	result.ExitCode = 0
	if err != nil {
		result.Err = fmt.Errorf("task %q command %q failed: %w", task.ID, task.Command, err)
		result.ExitCode = 1
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			result.ExitCode = exitError.ExitCode()
		}
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			result.Err = fmt.Errorf("task %q command %q timed out after %s: %w", task.ID, task.Command, timeout, runCtx.Err())
		}
	}
	return result
}

func duration(value Duration) time.Duration { return time.Duration(value) }
