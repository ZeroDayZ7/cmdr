//go:build !windows

package crypto

import "os"

func isSymlinkOrReparsePoint(info os.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0
}
