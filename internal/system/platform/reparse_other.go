//go:build !windows

package platform

import (
	"io/fs"
)

func DetectReparsePoint(_ string, info fs.FileInfo) (bool, string) {
	_ = info
	return false, ""
}
