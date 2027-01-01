package crypto

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func checkFileDestination(path string, overwrite bool) error {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("inspect destination %s: %w", path, err)
	}
	if !overwrite {
		return fmt.Errorf("destination already exists: %s", path)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing to replace non-regular destination: %s", path)
	}
	return nil
}

func writeEncryptedFileAtomic(path string, data []byte, overwrite bool) (retErr error) {
	return writeEncryptedFileAtomicWith(path, data, overwrite,
		func(file *os.File, content []byte) (int, error) { return file.Write(content) },
		func(src, dst string, replace bool) error {
			if replace {
				return replaceEncryptedFile(src, dst)
			}
			return publishNewEncryptedFile(src, dst)
		},
	)
}

func writeEncryptedFileAtomicWith(path string, data []byte, overwrite bool, write func(*os.File, []byte) (int, error), publish func(string, string, bool) error) (retErr error) {
	if err := checkFileDestination(path, overwrite); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".cmdr-output-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary output: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		if err := os.Remove(tmpPath); err != nil && !os.IsNotExist(err) {
			retErr = joinCleanupError(retErr, fmt.Errorf("remove temporary output: %w", err))
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("set temporary output permissions: %w", err)
	}
	written, err := write(tmp, data)
	if err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temporary output: %w", err)
	}
	if written != len(data) {
		_ = tmp.Close()
		return fmt.Errorf("write temporary output: %w", io.ErrShortWrite)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temporary output: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary output: %w", err)
	}
	if err := publish(tmpPath, path, overwrite); err != nil {
		return fmt.Errorf("publish output %s: %w", path, err)
	}
	return nil
}

func joinCleanupError(primary, cleanup error) error {
	if primary == nil {
		return cleanup
	}
	return fmt.Errorf("%w; cleanup also failed: %v", primary, cleanup)
}
