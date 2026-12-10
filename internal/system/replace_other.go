//go:build !windows

package system

import "os"

func replaceReportFile(source, target string) error {
	return os.Rename(source, target)
}
