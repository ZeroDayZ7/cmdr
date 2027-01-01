package crypto

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteDecryptedAtomicPreservesExistingFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "plaintext.txt")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeDecryptedAtomicWithOverwrite(path, []byte("new"), true); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Fatalf("content = %q", got)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().IsDir() {
		t.Fatal("output became directory")
	}
}
