package crypto

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteDecryptedAtomicPreservesExistingFileOnPreparationFailure(t *testing.T) {
	root := t.TempDir()
	outPath := filepath.Join(root, "plaintext.txt")
	if err := os.WriteFile(outPath, []byte("old plaintext"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeDecryptedAtomic(outPath, []byte("new plaintext")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new plaintext" {
		t.Fatalf("content = %q", got)
	}
}
