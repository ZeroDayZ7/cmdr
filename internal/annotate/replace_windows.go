//go:build windows

package annotate

import (
	"fmt"
	"time"

	"golang.org/x/sys/windows"
)

func replaceAtomicFile(src, dst string) error {
	srcPtr, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return fmt.Errorf("convert source path: %w", err)
	}
	dstPtr, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return fmt.Errorf("convert destination path: %w", err)
	}
	var replaceErr error
	for i := 0; i < 20; i++ {
		replaceErr = windows.MoveFileEx(srcPtr, dstPtr, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
		if replaceErr == nil {
			return nil
		}
		time.Sleep(time.Millisecond * 10)
	}
	return replaceErr
}
