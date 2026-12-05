//go:build !windows

package crypto

import "os"

func replaceEncryptedFile(src, dst string) error {
	return os.Rename(src, dst)
}
