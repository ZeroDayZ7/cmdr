//go:build windows

package book

import "golang.org/x/sys/windows"

func replaceFile(candidate, output string) error {
	from, err := windows.UTF16PtrFromString(candidate)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(output)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
