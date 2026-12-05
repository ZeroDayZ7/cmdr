//go:build !windows

package bootstrap

import "os"

func replacePreparedPasswordJSON(src, dst string) error {
	return os.Rename(src, dst)
}
