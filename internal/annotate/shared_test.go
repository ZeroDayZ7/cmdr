package annotate

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAtomicWriteReplacesAndPreservesMode(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "file.go")
	if err := os.WriteFile(path, []byte("old"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := AtomicWrite(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Fatalf("content = %q", got)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o640 {
			t.Fatalf("mode = %o", info.Mode().Perm())
		}
	}
}

func TestAtomicWriteConcurrentWritesLeaveValidFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "file.go")
	done := make(chan error, 20)
	for i := range 20 {
		go func(i int) {
			data := []byte("value")
			if i%2 == 0 {
				data = []byte("even")
			}
			done <- AtomicWrite(path, data)
		}(i)
	}
	for range 20 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "even" && string(got) != "value" {
		t.Fatalf("unexpected content: %q", got)
	}
}
