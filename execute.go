package insitu

import (
	"context"
	"errors"
	"fmt"
)

type entryOutcome struct {
	result ExecutionResult
	err    error
	die    bool
}

// RunTask executes one task independently in its inventory's working directory.
func RunTask(ctx context.Context, project *Project, taskID string) ExecutionResult {
	if project == nil {
		return ExecutionResult{Failures: []error{errors.New("project is nil")}}
	}
	task, exists := project.Tasks[taskID]
	if !exists {
		return ExecutionResult{Failures: []error{fmt.Errorf("unknown task %q", taskID)}}
	}
	settings := withDefaults(mergeSettings(project.Defaults, taskSettings(task)))
	return runOneTask(ctx, project.Dir, task, settings)
}

// RunWaves executes named waves in argument order. A failed wave with effective
// die-on-error=true prevents later selected waves from starting.
func RunWaves(ctx context.Context, project *Project, names ...string) ExecutionResult {
	if project == nil {
		return ExecutionResult{Failures: []error{errors.New("project is nil")}}
	}
	result := ExecutionResult{}
	for _, name := range names {
		wave, exists := project.Waves[name]
		if !exists {
			result.Failures = append(result.Failures, fmt.Errorf("unknown wave %q", name))
			break
		}
		settings := withDefaults(mergeSettings(project.Defaults, wave.Settings))
		waveResult := runWave(ctx, project, wave, settings)
		result.Tasks = append(result.Tasks, waveResult.Tasks...)
		result.Failures = append(result.Failures, waveResult.Failures...)
		if waveResult.Failed() && *settings.DieOnError {
			break
		}
	}
	return result
}

func runOneTask(ctx context.Context, dir string, task Task, settings Settings) ExecutionResult {
	outcome := runCommand(ctx, dir, task, settings)
	result := ExecutionResult{Tasks: []TaskResult{outcome}}
	if outcome.Err != nil {
		result.Failures = append(result.Failures, outcome.Err)
	}
	return result
}

func runWave(ctx context.Context, project *Project, wave Wave, settings Settings) ExecutionResult {
	count := len(wave.Entries)
	outcomes := make([]entryOutcome, count)
	done := make([]bool, count)
	running := 0
	stopped := false
	completed := 0
	type completedEntry struct {
		index   int
		outcome entryOutcome
	}
	ready := func(index int) bool {
		for _, need := range wave.Entries[index].Needs {
			found := false
			for siblingIndex, sibling := range wave.Entries {
				if sibling.ID == need {
					found = done[siblingIndex]
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}
	run := func(index int) entryOutcome {
		entry := wave.Entries[index]
		parent := settings
		if task, ok := project.Tasks[entry.ID]; ok {
			effective := mergeSettings(parent, taskSettings(task))
			effective = withDefaults(mergeSettings(effective, entrySettings(entry)))
			result := runOneTask(ctx, project.Dir, task, effective)
			return entryOutcome{result: result, err: result.Error(), die: *effective.DieOnError}
		}
		nested, ok := project.Waves[entry.ID]
		if !ok {
			err := fmt.Errorf("wave %q entry %q is not defined", wave.ID, entry.ID)
			return entryOutcome{err: err, die: true, result: ExecutionResult{Failures: []error{err}}}
		}
		effective := mergeSettings(parent, nested.Settings)
		effective = withDefaults(mergeSettings(effective, entrySettings(entry)))
		result := runWave(ctx, project, nested, effective)
		return entryOutcome{result: result, err: result.Error(), die: *effective.DieOnError}
	}

	completedEntries := make(chan completedEntry, count)
	for completed < count {
		scheduled := false
		if !stopped {
			parallel := settings.Parallel == nil || *settings.Parallel
			for i := 0; i < count; i++ {
				if done[i] || !ready(i) {
					continue
				}
				if !parallel && running > 0 {
					break
				}
				running++
				scheduled = true
				go func(index int) { completedEntries <- completedEntry{index: index, outcome: run(index)} }(i)
				if !parallel {
					break
				}
			}
		}
		if running == 0 {
			if stopped || completed == count {
				break
			}
			if !scheduled {
				// Graph validation prevents this; keep a guard for manually built Projects.
				result := ExecutionResult{Failures: []error{fmt.Errorf("wave %q has no schedulable entries", wave.ID)}}
				return result
			}
			continue
		}
		item := <-completedEntries
		running--
		done[item.index] = true
		completed++
		outcomes[item.index] = item.outcome
		if item.outcome.err != nil && item.outcome.die {
			stopped = true
		}
	}

	result := ExecutionResult{}
	for _, outcome := range outcomes {
		result.Tasks = append(result.Tasks, outcome.result.Tasks...)
		result.Failures = append(result.Failures, outcome.result.Failures...)
	}
	return result
}

// RunWaves executes waves on a loaded project.
func (p *Project) RunWaves(ctx context.Context, names ...string) ExecutionResult {
	return RunWaves(ctx, p, names...)
}

// RunTask executes one task on a loaded project.
func (p *Project) RunTask(ctx context.Context, taskID string) ExecutionResult {
	return RunTask(ctx, p, taskID)
}
