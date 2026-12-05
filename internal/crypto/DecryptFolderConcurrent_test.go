package crypto

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDecryptFolderParallelTempIsolation(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "folder")
	outDir := filepath.Join(root, "out")
	if err := os.MkdirAll(source, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "file.txt"), []byte("parallel"), 0o600); err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	encPath, _, err := EncryptFolderAES(source, key, filepath.Join(root, "encrypted"))
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 2)
	for i := range 2 {
		go func(i int) {
			target := filepath.Join(outDir, string(rune('a'+i)))
			done <- DecryptFolderAES(encPath, key, target)
		}(i)
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}
