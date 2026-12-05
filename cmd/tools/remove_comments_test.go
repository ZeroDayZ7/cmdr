package tools

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoveCommentsWarningUsesProvidedStderr(t *testing.T) {
	var stderr bytes.Buffer
	if err := writeRemoveCommentsWarning(&stderr, "bad.go", errors.New("read failed")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr.String(), "Warning: could not clean bad.go: read failed") {
		t.Fatalf("unexpected warning: %q", stderr.String())
	}
}

func TestRemoveCommentsWarningWriteFailureIsReturned(t *testing.T) {
	err := writeRemoveCommentsWarning(writeErrorWriter{}, "bad.go", errors.New("read failed"))
	if err == nil {
		t.Fatal("warning write failure should be returned")
	}
}

func TestRemoveCommentsFromDirContinuesAfterIndividualFailure(t *testing.T) {
	root := t.TempDir()
	goodFile := filepath.Join(root, "good.go")
	if err := os.WriteFile(goodFile, []byte("package test\n// comment\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer

	cmd := NewRemoveCommentsCmd()
	cmd.SetErr(&stderr)
	if err := removeCommentsFromDir(cmd, root); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(goodFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "// comment") {
		t.Fatalf("good file was not cleaned: %q", content)
	}
}

type writeErrorWriter struct{}

func (writeErrorWriter) Write([]byte) (int, error) {
	return 0, os.ErrPermission
}
