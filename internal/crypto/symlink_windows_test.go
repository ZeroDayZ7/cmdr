//go:build windows

package crypto

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWindowsJunctionIsRejectedAsReparsePoint(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	junction := filepath.Join(root, "junction")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command("cmd.exe", "/c", "mklink", "/J", junction, target).CombinedOutput()
	if err != nil {
		t.Skipf("junction creation unavailable: %v (%s)", err, output)
	}
	info, err := os.Lstat(junction)
	if err != nil {
		t.Fatal(err)
	}
	if !isSymlinkOrReparsePoint(info) {
		t.Fatalf("junction was not recognized as a reparse point: mode=%v sys=%#v", info.Mode(), info.Sys())
	}
}
