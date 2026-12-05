//go:build windows

package crypto

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReplaceEncryptedFileReplacesExistingOnWindows(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "output.enc")
	src := filepath.Join(dir, "replacement.tmp")
	if err := os.WriteFile(dst, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := replaceEncryptedFile(src, dst); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Fatalf("replacement = %q, want new", got)
	}
}

// Windows replacement behavior is covered by this build-tagged test.
