//go:build windows

package gemini

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func replaceConfigFile(src, dst string) error {
	srcPath, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return fmt.Errorf("convert temporary config path: %w", err)
	}
	dstPath, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return fmt.Errorf("convert destination config path: %w", err)
	}
	if err := windows.MoveFileEx(srcPath, dstPath, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH); err != nil {
		return fmt.Errorf("replace config file: %w", err)
	}
	return nil
}
