//go:build windows

package crypto

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func publishNewEncryptedFile(src, dst string) error {
	srcPtr, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return fmt.Errorf("convert temporary output path to UTF-16: %w", err)
	}
	dstPtr, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return fmt.Errorf("convert destination path to UTF-16: %w", err)
	}
	if err := windows.MoveFileEx(srcPtr, dstPtr, windows.MOVEFILE_WRITE_THROUGH); err != nil {
		return err
	}
	return nil
}
