package pdf

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWithTempHTMLWritesAndRemovesDocument(t *testing.T) {
	dir := t.TempDir()
	const content = "<!doctype html><title>test</title>"
	var tempPath string
	err := WithTempHTML(dir, ".cmdr-test-*.html", []byte(content), func(path string) error {
		tempPath = path
		if !strings.HasPrefix(filepath.Base(path), ".cmdr-test-") {
			t.Fatalf("temp HTML path=%q", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(data) != content {
			t.Fatalf("temp HTML content=%q, want %q", data, content)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tempPath); !os.IsNotExist(err) {
		t.Fatalf("temp HTML still exists after callback: %v", err)
	}
}

func TestWithTempHTMLCleansUpAfterConsumerError(t *testing.T) {
	wantErr := errors.New("consumer failed")
	var tempPath string
	err := WithTempHTML(t.TempDir(), ".cmdr-test-*.html", []byte("html"), func(path string) error {
		tempPath = path
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("consumer error=%v, want wrapped %v", err, wantErr)
	}
	if _, err := os.Stat(tempPath); !os.IsNotExist(err) {
		t.Fatalf("temp HTML still exists after consumer error: %v", err)
	}
}

func TestWithTempHTMLReportsInvalidDirectory(t *testing.T) {
	missingDir := filepath.Join(t.TempDir(), "missing")
	err := WithTempHTML(missingDir, ".cmdr-test-*.html", []byte("html"), func(string) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "create temporary HTML file") {
		t.Fatalf("invalid directory error=%v", err)
	}
}
