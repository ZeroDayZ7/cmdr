//go:build !windows

package annotate

import "os"

func replaceAtomicFile(src, dst string) error {
	return os.Rename(src, dst)
}
