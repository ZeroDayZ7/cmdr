package utils

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSameFilePath(t *testing.T) {
	dir := t.TempDir()
	fileA := filepath.Join(dir, "sample.png")
	fileB := filepath.Join(dir, "other.png")

	if err := os.WriteFile(fileA, []byte("data"), 0o600); err != nil {
		t.Fatalf("write fileA: %v", err)
	}
	if err := os.WriteFile(fileB, []byte("other"), 0o600); err != nil {
		t.Fatalf("write fileB: %v", err)
	}

	same, err := SameFilePath(fileA, filepath.Join(dir, ".", "SAMPLE.PNG"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !same {
		t.Fatalf("expected paths to match")
	}

	diff, err := SameFilePath(fileA, fileB)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if diff {
		t.Fatalf("expected different paths not to match")
	}
}
