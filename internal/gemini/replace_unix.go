//go:build !windows

package gemini

import "os"

func replaceConfigFile(src, dst string) error {
	return os.Rename(src, dst)
}
