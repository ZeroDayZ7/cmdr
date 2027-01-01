//go:build !windows

package profiles

import "os"

func secureConfigDirectory(path string) error {
	return os.Chmod(path, 0o700)
}

func secureConfigFile(path string) error {
	return os.Chmod(path, 0o600)
}
