//go:build !windows

package book

import "os"

func replaceFile(candidate, output string) error {
	return os.Rename(candidate, output)
}
