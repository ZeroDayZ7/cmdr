package globalconfig

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/zerodayz7/cmdr/internal/profiles"
	"gopkg.in/yaml.v3"
)

const (
	BookFileName  = "book-config.yaml"
	PDFFileName   = "pdf-config.yaml"
	QuickFileName = "quick-config.yaml"
)

var ErrKeyNotFound = errors.New("configuration key not found")

// Path returns CMDR's established per-user configuration directory.
func Path() (string, error) {
	return profiles.GetConfigDir()
}

// BookPath returns the separate configuration file owned by the Book module.
func BookPath() (string, error) {
	dir, err := Path()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, BookFileName), nil
}

// PDFPath returns the separate configuration file owned by the standalone PDF exporter.
func PDFPath() (string, error) {
	dir, err := Path()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, PDFFileName), nil
}

// QuickPath returns the separate configuration file owned by the Quick PDF exporter.
func QuickPath() (string, error) {
	dir, err := Path()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, QuickFileName), nil
}

func Get(key string) (string, error) {
	moduleKey, path, err := moduleConfig(key)
	if err != nil {
		return "", err
	}
	config, err := read(path)
	if err != nil {
		return "", err
	}
	value, ok := lookup(config, moduleKey)
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrKeyNotFound, key)
	}
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("configuration key %q is not a string", key)
	}
	return text, nil
}

func Set(key, value string) (string, error) {
	moduleKey, path, err := moduleConfig(key)
	if err != nil {
		return "", err
	}
	config, err := read(path)
	if err != nil {
		return "", err
	}
	parts, err := keyParts(moduleKey)
	if err != nil {
		return "", err
	}
	current := config
	for _, part := range parts[:len(parts)-1] {
		child, ok := current[part]
		if !ok {
			next := make(map[string]any)
			current[part] = next
			current = next
			continue
		}
		next, ok := child.(map[string]any)
		if !ok {
			return "", fmt.Errorf("cannot set %q: %q is not a mapping", key, part)
		}
		current = next
	}
	current[parts[len(parts)-1]] = value

	data, err := yaml.Marshal(config)
	if err != nil {
		return "", fmt.Errorf("encode module configuration: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("create CMDR configuration directory: %w", err)
	}
	if err := writeAtomic(path, data); err != nil {
		return "", err
	}
	return path, nil
}

func moduleConfig(key string) (string, string, error) {
	parts, err := keyParts(key)
	if err != nil {
		return "", "", err
	}
	if len(parts) < 2 {
		return "", "", fmt.Errorf("configuration key %q is not routed to a module config; supported key patterns are book.*, pdf.*, and quick.*", key)
	}
	var path string
	switch parts[0] {
	case "book":
		path, err = BookPath()
	case "pdf":
		path, err = PDFPath()
	case "quick":
		path, err = QuickPath()
	default:
		return "", "", fmt.Errorf("configuration key %q is not routed to a module config; supported key patterns are book.*, pdf.*, and quick.*", key)
	}
	if err != nil {
		return "", "", err
	}
	return strings.Join(parts[1:], "."), path, nil
}

func read(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return map[string]any{}, nil
		}
		return nil, fmt.Errorf("read module configuration %s: %w", path, err)
	}
	config := make(map[string]any)
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("parse module configuration %s: %w", path, err)
	}
	if config == nil {
		config = make(map[string]any)
	}
	return config, nil
}

func lookup(config map[string]any, key string) (any, bool) {
	parts, err := keyParts(key)
	if err != nil {
		return nil, false
	}
	var current any = config
	for _, part := range parts {
		mapping, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = mapping[part]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func keyParts(key string) ([]string, error) {
	parts := strings.Split(strings.TrimSpace(key), ".")
	if len(parts) == 0 {
		return nil, errors.New("configuration key is required")
	}
	for _, part := range parts {
		if strings.TrimSpace(part) == "" || strings.TrimSpace(part) != part {
			return nil, fmt.Errorf("invalid configuration key %q", key)
		}
	}
	return parts, nil
}

func writeAtomic(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".config-*.yaml")
	if err != nil {
		return fmt.Errorf("create temporary module configuration: %w", err)
	}
	tempPath := temp.Name()
	defer func() { _ = os.Remove(tempPath) }()
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return fmt.Errorf("secure temporary module configuration: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return fmt.Errorf("write temporary module configuration: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close temporary module configuration: %w", err)
	}
	if err := os.Rename(tempPath, path); err == nil {
		return nil
	}
	// Windows rename does not replace an existing file; retain the old config on failure.
	backup, err := os.CreateTemp(filepath.Dir(path), ".module-config-backup-*.yaml")
	if err != nil {
		return fmt.Errorf("create module configuration backup: %w", err)
	}
	backupPath := backup.Name()
	if err := backup.Close(); err != nil {
		_ = os.Remove(backupPath)
		return fmt.Errorf("close module configuration backup: %w", err)
	}
	if err := os.Remove(backupPath); err != nil {
		return fmt.Errorf("prepare module configuration backup: %w", err)
	}
	if err := os.Rename(path, backupPath); err != nil {
		return fmt.Errorf("replace module configuration %s: %w", path, err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		rollbackErr := os.Rename(backupPath, path)
		if rollbackErr != nil {
			return fmt.Errorf("replace module configuration: %w (could not restore backup %s: %v)", err, backupPath, rollbackErr)
		}
		return fmt.Errorf("replace module configuration: %w (previous configuration restored)", err)
	}
	_ = os.Remove(backupPath)
	return nil
}
