package crypto

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestZipFolderDoesNotTruncateExistingArchive(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.Mkdir(source, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "file.txt"), []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "archive.zip")
	if err := os.WriteFile(output, []byte("old archive"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ZipFolder(source, output); err == nil {
		t.Fatal("ZipFolder unexpectedly replaced an existing archive")
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old archive" {
		t.Fatalf("existing archive changed: %q", got)
	}
	if err := ZipFolderWithOverwrite(source, output, true); err != nil {
		t.Fatalf("explicit overwrite failed: %v", err)
	}
	reader, err := zip.OpenReader(output)
	if err != nil {
		t.Fatalf("new archive is invalid: %v", err)
	}
	defer func() {
		if err := reader.Close(); err != nil {
			t.Errorf("close ZIP reader: %v", err)
		}
	}()
	if len(reader.File) != 1 || reader.File[0].Name != "file.txt" {
		t.Fatalf("archive entries = %#v", reader.File)
	}
}
