package profiles

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	ConfigDirName     = ".cmdr"
	AskConfigFileName = ".config.json"
)

func GetConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home directory: %w", err)
	}
	if home == "" {
		return "", fmt.Errorf("resolve user home directory: home directory is empty")
	}

	return filepath.Join(home, ConfigDirName), nil
}

func EnsureConfigDir() (string, error) {
	dir, err := GetConfigDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("create config directory %s: %w", dir, err)
	}
	if err := secureConfigDirectory(dir); err != nil {
		return "", fmt.Errorf("secure config directory %s: %w", dir, err)
	}
	return dir, nil
}

// SecureConfigFile restricts an existing configuration file to the current user using
// platform-appropriate permissions or ACLs. A missing file is allowed for atomic creation.
func SecureConfigFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("configuration path is not a regular file")
	}
	return secureConfigFile(path)
}

func GetConfigPath() (string, error) {
	dir, err := GetConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "profiles.json"), nil
}

func GetAskConfigPath() (string, error) {
	dir, err := EnsureConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, AskConfigFileName), nil
}
