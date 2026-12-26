package insitu

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type cachedFile struct {
	Digest     string `json:"digest"`
	Executable bool   `json:"executable"`
}

func validateRemoteFolder(folder RemoteFolder) error {
	if remoteInventoryName(folder) == "" {
		return fmt.Errorf("remote folder is missing %s or inventory.yml", inventoryFile)
	}
	for name := range folder {
		if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\\x00") || !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("unsafe remote file path %q", name)
		}
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if _, exists := folder[parent]; exists {
				return fmt.Errorf("remote file path %q conflicts with %q", name, parent)
			}
		}
	}
	return nil
}

func remoteInventoryName(folder RemoteFolder) string {
	if _, ok := folder[inventoryFile]; ok {
		return inventoryFile
	}
	if _, ok := folder["inventory.yml"]; ok {
		return "inventory.yml"
	}
	return ""
}

func parseRemoteFolder(folder RemoteFolder, reference string) ([]Task, error) {
	if err := validateRemoteFolder(folder); err != nil {
		return nil, fmt.Errorf("remote import %q: %w", reference, err)
	}
	return parseImportedContent(folder[remoteInventoryName(folder)].Content, reference)
}

func cachePath(dir string, location RemoteLocation) (string, error) {
	if err := validateLocation(location); err != nil {
		return "", err
	}
	key := sha256.Sum256([]byte(location.ProviderIdentity + "\x00" + location.InventoryIdentity + "\x00" + location.Revision))
	return filepath.Join(dir, cacheDir, "imports", hex.EncodeToString(key[:])+".folder"), nil
}

func checkCacheDirectory(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("cache path %q must be a real directory", dir)
	}
	return nil
}

func readRegularFile(name string) ([]byte, os.FileMode, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, fmt.Errorf("cache file %q must be a regular file", name)
	}
	data, err := os.ReadFile(name)
	return data, info.Mode(), err
}

func cacheManifest(folder RemoteFolder) ([]byte, error) {
	if err := validateRemoteFolder(folder); err != nil {
		return nil, err
	}
	manifest := make(map[string]cachedFile, len(folder))
	for name, file := range folder {
		digest := sha256.Sum256(file.Content)
		manifest[name] = cachedFile{Digest: hex.EncodeToString(digest[:]), Executable: file.Executable}
	}
	return json.Marshal(manifest)
}

func readCache(dir string, location RemoteLocation) ([]byte, string, error) {
	entry, err := cachePath(dir, location)
	if err != nil {
		return nil, "", err
	}
	for _, directory := range []string{filepath.Join(dir, cacheDir), filepath.Join(dir, cacheDir, "imports"), entry, filepath.Join(entry, "content")} {
		if err := checkCacheDirectory(directory); err != nil {
			return nil, "", err
		}
	}
	data, _, err := readRegularFile(filepath.Join(entry, "manifest.json"))
	if err != nil {
		return nil, "", err
	}
	var manifest map[string]cachedFile
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, "", fmt.Errorf("invalid cache manifest: %w", err)
	}
	names := make(RemoteFolder, len(manifest))
	for name := range manifest {
		names[name] = RemoteFile{}
	}
	if err := validateRemoteFolder(names); err != nil {
		return nil, "", fmt.Errorf("invalid cache manifest: %w", err)
	}
	inventoryName := remoteInventoryName(names)
	contentDir := filepath.Join(entry, "content")
	var inventory []byte
	for name, expected := range manifest {
		parent := contentDir
		parts := strings.Split(name, "/")
		for _, part := range parts[:len(parts)-1] {
			parent = filepath.Join(parent, part)
			if err := checkCacheDirectory(parent); err != nil {
				return nil, "", err
			}
		}
		content, mode, err := readRegularFile(filepath.Join(parent, parts[len(parts)-1]))
		if err != nil {
			return nil, "", err
		}
		digest := sha256.Sum256(content)
		if hex.EncodeToString(digest[:]) != expected.Digest || (mode&0o111 != 0) != expected.Executable {
			return nil, "", fmt.Errorf("cache file %q differs from its manifest", name)
		}
		if name == inventoryName {
			inventory = content
		}
	}
	return inventory, contentDir, nil
}

func mkdirCachePath(root, name string) (string, error) {
	parent := root
	parts := strings.Split(name, "/")
	for _, part := range parts[:len(parts)-1] {
		parent = filepath.Join(parent, part)
		if err := os.Mkdir(parent, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
		if err := checkCacheDirectory(parent); err != nil {
			return "", err
		}
	}
	return filepath.Join(parent, parts[len(parts)-1]), nil
}

func writeCacheFiles(contentDir string, folder RemoteFolder) error {
	for name, file := range folder {
		filename, err := mkdirCachePath(contentDir, name)
		if err != nil {
			return err
		}
		if existing, mode, err := readRegularFile(filename); err == nil {
			if !bytes.Equal(existing, file.Content) || (mode&0o111 != 0) != file.Executable {
				return fmt.Errorf("cache identity collision at %s", filename)
			}
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		mode := os.FileMode(0o644)
		if file.Executable {
			mode = 0o755
		}
		if err := atomicWrite(filename, file.Content, mode); err != nil {
			return err
		}
	}
	return nil
}

func writeCache(dir string, location RemoteLocation, folder RemoteFolder) (string, error) {
	entry, err := cachePath(dir, location)
	if err != nil {
		return "", err
	}
	if _, err := parseRemoteFolder(folder, location.InventoryIdentity); err != nil {
		return "", err
	}
	manifest, err := cacheManifest(folder)
	if err != nil {
		return "", err
	}
	root := filepath.Join(dir, cacheDir)
	if _, err := ensureCacheDir(root); err != nil {
		return "", err
	}
	imports := filepath.Join(root, "imports")
	if err := os.Mkdir(imports, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	if err := checkCacheDirectory(imports); err != nil {
		return "", err
	}
	if err := checkCacheDirectory(entry); err == nil {
		previous, _, err := readRegularFile(filepath.Join(entry, "manifest.json"))
		if err != nil {
			return "", err
		}
		if !bytes.Equal(previous, manifest) {
			return "", fmt.Errorf("cache identity collision at %s", entry)
		}
		contentDir := filepath.Join(entry, "content")
		if err := os.Mkdir(contentDir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
		if err := checkCacheDirectory(contentDir); err != nil {
			return "", err
		}
		if err := writeCacheFiles(contentDir, folder); err != nil {
			return "", err
		}
		_, contentDir, err = readCache(dir, location)
		return contentDir, err
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	staging, err := os.MkdirTemp(imports, ".insitu-folder-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(staging)
	contentDir := filepath.Join(staging, "content")
	if err := os.Mkdir(contentDir, 0o755); err != nil {
		return "", err
	}
	if err := writeCacheFiles(contentDir, folder); err != nil {
		return "", err
	}
	if err := atomicWrite(filepath.Join(staging, "manifest.json"), manifest, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(staging, entry); err != nil {
		return "", err
	}
	return filepath.Join(entry, "content"), nil
}
