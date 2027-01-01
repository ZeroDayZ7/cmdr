//go:build !windows

package pdf

import (
	"errors"
	"os"
	"path/filepath"
)

func ReplaceFile(candidate, output string) error {
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return err
	}
	backup, err := os.CreateTemp(filepath.Dir(output), ".cmdr-backup-*")
	if err != nil {
		return err
	}
	backupPath := backup.Name()
	if err := backup.Close(); err != nil {
		_ = os.Remove(backupPath)
		return err
	}
	if err := os.Remove(backupPath); err != nil {
		return err
	}

	hadDestination := false
	if _, err := os.Lstat(output); err == nil {
		if err := os.Rename(output, backupPath); err != nil {
			return err
		}
		hadDestination = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(candidate, output); err != nil {
		if hadDestination {
			_ = os.Rename(backupPath, output)
		}
		return err
	}
	if hadDestination {
		_ = os.Remove(backupPath)
	}
	return nil
}
