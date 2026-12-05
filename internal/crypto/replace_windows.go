//go:build windows

package crypto

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func replaceEncryptedFile(src, dst string) error {
	srcPtr, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return fmt.Errorf("convert temporary encrypted path to UTF-16: %w", err)
	}
	dstPtr, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return fmt.Errorf("convert destination encrypted path to UTF-16: %w", err)
	}
	if err := windows.MoveFileEx(srcPtr, dstPtr, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH); err != nil {
		return fmt.Errorf("replace existing encrypted file: %w", err)
	}
	return nil
}
