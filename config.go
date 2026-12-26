package insitu

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

func readConfig(dir string) (Config, error) {
	var config Config
	if err := decodeStrictFile(dir+"/"+configFile, &config); err != nil {
		return Config{}, err
	}
	if err := validateConfig(config); err != nil {
		return Config{}, err
	}
	return config, nil
}

func decodeStrictFile(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if err := requireMapping(data, path); err != nil {
		return err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("parse %s: multiple YAML documents are not supported", path)
		}
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

func validateConfig(config Config) error {
	if err := validateSettings(config.Defaults, "defaults"); err != nil {
		return err
	}
	seen := map[string]bool{}
	for i := range config.Waves {
		wave := config.Waves[i]
		if strings.TrimSpace(wave.ID) == "" {
			return fmt.Errorf("wave %d has an empty id", i+1)
		}
		if seen[wave.ID] {
			return fmt.Errorf("duplicate wave id %q", wave.ID)
		}
		seen[wave.ID] = true
		if err := validateSettings(wave.Settings, "wave "+wave.ID); err != nil {
			return err
		}
		for j := range wave.Entries {
			entry := wave.Entries[j]
			if strings.TrimSpace(entry.ID) == "" {
				return fmt.Errorf("wave %q entry %d has an empty id", wave.ID, j+1)
			}
			if err := validateSettings(Settings{
				Parallel: entry.Parallel, Timeout: entry.Timeout,
				DieOnError: entry.DieOnError,
			}, "entry "+wave.ID+"/"+entry.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateSettings(settings Settings, where string) error {
	if settings.Timeout != 0 && duration(settings.Timeout) <= 0 {
		return fmt.Errorf("%s timeout must be greater than zero", where)
	}
	return nil
}

type inventoryDocument struct {
	Inventory []yaml.Node `yaml:"inventory"`
}

type inventoryItem struct {
	task      *Task
	reference string
}

func readInventory(path string) ([]inventoryItem, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if err := requireInventorySequence(data, path); err != nil {
		return nil, err
	}
	var document inventoryDocument
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, fmt.Errorf("parse %s: multiple YAML documents are not supported", path)
		}
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	items := make([]inventoryItem, 0, len(document.Inventory))
	for i := range document.Inventory {
		node := &document.Inventory[i]
		if node.Kind == yaml.ScalarNode && node.Tag == "!!str" && strings.HasPrefix(node.Value, "@") {
			if node.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) == 0 {
				return nil, fmt.Errorf("%s inventory item %d: import references must be quoted", path, i+1)
			}
			if node.Value == "@" || node.Value == "@@" {
				return nil, fmt.Errorf("%s inventory item %d: import reference is empty", path, i+1)
			}
			items = append(items, inventoryItem{reference: node.Value})
			continue
		}
		task, err := decodeTaskNode(node)
		if err != nil {
			return nil, fmt.Errorf("%s inventory item %d: %w", path, i+1, err)
		}
		if err := validateTask(task); err != nil {
			return nil, fmt.Errorf("%s inventory item %d: %w", path, i+1, err)
		}
		items = append(items, inventoryItem{task: &task})
	}
	return items, nil
}

func decodeTaskNode(node *yaml.Node) (Task, error) {
	if node.Kind != yaml.MappingNode {
		return Task{}, errors.New("task definition must be a mapping")
	}
	allowed := map[string]bool{
		"id": true, "name": true, "command": true, "timeout": true, "die-on-error": true,
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if !allowed[node.Content[i].Value] {
			return Task{}, fmt.Errorf("unknown task field %q", node.Content[i].Value)
		}
	}
	var task Task
	if err := node.Decode(&task); err != nil {
		return Task{}, err
	}
	return task, nil
}

func validateTask(task Task) error {
	if strings.TrimSpace(task.ID) == "" {
		return errors.New("task id must not be empty")
	}
	if strings.TrimSpace(task.Command) == "" {
		return fmt.Errorf("task %q command must not be empty", task.ID)
	}
	if task.Timeout != 0 && duration(task.Timeout) <= 0 {
		return fmt.Errorf("task %q timeout must be greater than zero", task.ID)
	}
	return nil
}

func loadLocalImport(reference, inventoryPath string) ([]Task, error) {
	raw := strings.TrimPrefix(reference, "@")
	if strings.HasPrefix(raw, "@") {
		return nil, errors.New("remote reference passed as local import")
	}
	path, err := expandLocalPath(raw)
	if err != nil {
		return nil, fmt.Errorf("local import %q: %w", reference, err)
	}
	if !isAbsolutePath(path) {
		path = filepath.Join(directory(inventoryPath), path)
	}
	var document struct {
		Inventory []Task `yaml:"inventory"`
	}
	data, err := os.ReadFile(cleanPath(path))
	if err != nil {
		return nil, fmt.Errorf("local import %q: read %s: %w", reference, path, err)
	}
	if err := requireInventorySequence(data, path); err != nil {
		return nil, fmt.Errorf("local import %q: %w", reference, err)
	}
	if err := decodeStrictFile(cleanPath(path), &document); err != nil {
		return nil, fmt.Errorf("local import %q: %w", reference, err)
	}
	// Imported documents intentionally contain task definitions only.
	for i, task := range document.Inventory {
		if err := validateTask(task); err != nil {
			return nil, fmt.Errorf("local import %q inventory item %d: %w", reference, i+1, err)
		}
	}
	return document.Inventory, nil
}

func requireMapping(data []byte, source string) error {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("parse %s: %w", source, err)
	}
	if len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("parse %s: expected one YAML mapping", source)
	}
	return nil
}

func requireInventorySequence(data []byte, source string) error {
	if err := requireMapping(data, source); err != nil {
		return err
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("parse %s: %w", source, err)
	}
	content := root.Content[0].Content
	for i := 0; i+1 < len(content); i += 2 {
		if content[i].Value == "inventory" {
			if content[i+1].Kind != yaml.SequenceNode {
				return fmt.Errorf("parse %s: inventory must be a sequence", source)
			}
			return nil
		}
	}
	return fmt.Errorf("parse %s: required inventory sequence is missing", source)
}

func expandLocalPath(value string) (string, error) {
	if strings.ContainsAny(value, "`") || strings.Contains(value, "$(") {
		return "", errors.New("shell command substitution is not supported in import paths")
	}
	var out strings.Builder
	for i := 0; i < len(value); {
		if value[i] != '$' {
			out.WriteByte(value[i])
			i++
			continue
		}
		if i+1 >= len(value) || value[i+1] != '{' {
			return "", errors.New("only ${NAME} environment variables are supported in import paths")
		}
		end := strings.IndexByte(value[i+2:], '}')
		if end < 0 {
			return "", errors.New("unterminated environment variable in import path")
		}
		name := value[i+2 : i+2+end]
		if name == "" || !validEnvName(name) {
			return "", fmt.Errorf("invalid environment variable name %q in import path", name)
		}
		env, ok := os.LookupEnv(name)
		if !ok {
			return "", fmt.Errorf("environment variable %s is not set", name)
		}
		out.WriteString(env)
		i += end + 3
	}
	expanded := out.String()
	if strings.HasPrefix(expanded, "~") {
		if expanded != "~" && !strings.HasPrefix(expanded, "~/") {
			return "", errors.New("~user home expansion is not supported")
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		if home == "" {
			return "", errors.New("home directory is unavailable")
		}
		if expanded == "~" {
			expanded = home
		} else {
			expanded = home + expanded[1:]
		}
	}
	return expanded, nil
}

func directory(path string) string { return filepath.Dir(path) }

func cleanPath(path string) string { return filepath.Clean(path) }

func isAbsolutePath(path string) bool { return filepath.IsAbs(path) }

func validEnvName(value string) bool {
	if value == "" || !(value[0] == '_' || value[0] >= 'A' && value[0] <= 'Z' || value[0] >= 'a' && value[0] <= 'z') {
		return false
	}
	for i := 1; i < len(value); i++ {
		c := value[i]
		if !(c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}
