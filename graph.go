package insitu

import (
	"fmt"
	"time"
)

func validateProject(config Config, tasks map[string]Task) error {
	waves := make(map[string]Wave, len(config.Waves))
	for _, wave := range config.Waves {
		if _, exists := tasks[wave.ID]; exists {
			return fmt.Errorf("id %q is used by both a task and a wave", wave.ID)
		}
		waves[wave.ID] = wave
	}
	for _, wave := range config.Waves {
		if err := validateWaveEntries(wave, tasks, waves); err != nil {
			return err
		}
	}
	state := make(map[string]uint8, len(waves))
	var visit func(string) error
	visit = func(id string) error {
		switch state[id] {
		case 1:
			return fmt.Errorf("recursive wave inclusion involving %q", id)
		case 2:
			return nil
		}
		state[id] = 1
		wave := waves[id]
		for _, entry := range wave.Entries {
			if _, nested := waves[entry.ID]; nested {
				if err := visit(entry.ID); err != nil {
					return err
				}
			}
		}
		state[id] = 2
		return nil
	}
	for id := range waves {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}

func validateWaveEntries(wave Wave, tasks map[string]Task, waves map[string]Wave) error {
	entries := make(map[string]Entry, len(wave.Entries))
	for _, entry := range wave.Entries {
		if _, exists := entries[entry.ID]; exists {
			return fmt.Errorf("wave %q has duplicate sibling id %q", wave.ID, entry.ID)
		}
		if _, task := tasks[entry.ID]; !task {
			if _, nested := waves[entry.ID]; !nested {
				return fmt.Errorf("wave %q entry %q references an unknown task or wave", wave.ID, entry.ID)
			}
		}
		entries[entry.ID] = entry
	}
	for _, entry := range wave.Entries {
		seenNeeds := make(map[string]bool, len(entry.Needs))
		for _, need := range entry.Needs {
			if need == entry.ID {
				return fmt.Errorf("wave %q entry %q depends on itself", wave.ID, entry.ID)
			}
			if _, exists := entries[need]; !exists {
				return fmt.Errorf("wave %q entry %q needs unknown sibling %q", wave.ID, entry.ID, need)
			}
			if seenNeeds[need] {
				return fmt.Errorf("wave %q entry %q has duplicate dependency %q", wave.ID, entry.ID, need)
			}
			seenNeeds[need] = true
		}
	}
	state := make(map[string]uint8, len(entries))
	var visit func(string) error
	visit = func(id string) error {
		switch state[id] {
		case 1:
			return fmt.Errorf("dependency cycle in wave %q involving %q", wave.ID, id)
		case 2:
			return nil
		}
		state[id] = 1
		for _, need := range entries[id].Needs {
			if err := visit(need); err != nil {
				return err
			}
		}
		state[id] = 2
		return nil
	}
	for id := range entries {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}

func mergeSettings(base, override Settings) Settings {
	if override.Parallel != nil {
		base.Parallel = override.Parallel
	}
	if override.Timeout != 0 {
		base.Timeout = override.Timeout
	}
	if override.DieOnError != nil {
		base.DieOnError = override.DieOnError
	}
	return base
}

func taskSettings(task Task) Settings {
	return Settings{Timeout: task.Timeout, DieOnError: task.DieOnError}
}

func entrySettings(entry Entry) Settings {
	return Settings{
		Parallel: entry.Parallel, Timeout: entry.Timeout,
		DieOnError: entry.DieOnError,
	}
}

func withDefaults(settings Settings) Settings {
	if settings.Parallel == nil {
		value := true
		settings.Parallel = &value
	}
	if settings.DieOnError == nil {
		value := true
		settings.DieOnError = &value
	}
	if settings.Timeout == 0 {
		settings.Timeout = Duration(5 * time.Minute)
	}
	return settings
}
