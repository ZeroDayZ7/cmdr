//go:build !windows

package crypto

import (
	"errors"
	"os"
)

func publishNewEncryptedFile(src, dst string) error {
	if err := os.Link(src, dst); err != nil {
		return err
	}
	if err := os.Remove(src); err != nil {
		if rollbackErr := os.Remove(dst); rollbackErr != nil {
			return errors.Join(err, rollbackErr)
		}
		return err
	}
	return nil
}
