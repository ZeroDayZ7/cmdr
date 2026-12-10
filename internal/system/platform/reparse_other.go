//go:build !windows

package platform

import (
	"io/fs"
	"os"
)

func DetectReparsePoint(_ string, info fs.FileInfo) (bool, string) {
	if info.Mode()&os.ModeSymlink != 0 {
		return true, "symlink"
	}
	return false, ""
}
