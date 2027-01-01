package crypto

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func createTestZip(t *testing.T, entries map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(file)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSafeExtractZipRejectsUnsafeEntries(t *testing.T) {
	unsafe := []string{"../outside.txt", "../../outside.txt", "/abs.txt", "C:/drive.txt", `C:\drive.txt`, `\\server\\share\\file.txt`, `nested\..\outside.txt`}
	for _, name := range unsafe {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			path := createTestZip(t, map[string]string{name: "bad"})
			if err := extractTestZip(path, root); err == nil {
				t.Fatalf("unsafe entry %q was accepted", name)
			}
			outside := filepath.Join(filepath.Dir(root), "outside.txt")
			if _, err := os.Lstat(outside); !os.IsNotExist(err) {
				t.Fatalf("unsafe file was created outside target: %v", err)
			}
		})
	}
}

func extractTestZip(path, root string) error {
	return ExtractFolderZip(path, root)
}

func TestSafeExtractZipAllowsNestedAndNormalPaths(t *testing.T) {
	root := t.TempDir()
	path := createTestZip(t, map[string]string{"nested/ok.txt": "ok"})
	if err := extractTestZip(path, root); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "nested", "ok.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "ok" {
		t.Fatalf("content = %q", got)
	}
}

func TestSafeExtractZipRejectsSymlinkDestination(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "link")
	if err := os.Symlink(outside, link); err != nil {
		return
	}
	path := createTestZip(t, map[string]string{"link/out.txt": "bad"})
	if err := extractTestZip(path, root); err == nil {
		t.Fatal("symlink destination should be rejected")
	}
	if _, err := os.Lstat(filepath.Join(outside, "out.txt")); !os.IsNotExist(err) {
		t.Fatalf("outside file was created: %v", err)
	}
}

func TestSafeExtractZipRejectsFileDirectoryConflict(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "conflict"), 0o700); err != nil {
		t.Fatal(err)
	}
	path := createTestZip(t, map[string]string{"conflict": "bad"})
	if err := extractTestZip(path, root); err == nil {
		t.Fatal("file/directory conflict should be rejected")
	}
}

func TestExtractFolderZipPreflightsCollisionsAndSupportsExplicitOverwrite(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "existing.txt"), []byte("preserve"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := createTestZip(t, map[string]string{"new.txt": "new", "existing.txt": "replacement"})
	if err := ExtractFolderZip(path, root); err == nil {
		t.Fatal("extraction unexpectedly overwrote an existing file")
	}
	if _, err := os.Lstat(filepath.Join(root, "new.txt")); !os.IsNotExist(err) {
		t.Fatalf("preflight collision partially extracted new file: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(root, "existing.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "preserve" {
		t.Fatalf("existing content changed: %q", got)
	}
	if err := ExtractFolderZipWithOverwrite(path, root, true); err != nil {
		t.Fatalf("explicit overwrite failed: %v", err)
	}
	got, err = os.ReadFile(filepath.Join(root, "existing.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "replacement" {
		t.Fatalf("overwritten content = %q", got)
	}
	got, err = os.ReadFile(filepath.Join(root, "new.txt"))
	if err != nil || string(got) != "new" {
		t.Fatalf("new extracted content = %q, %v", got, err)
	}
}

func TestExtractFolderZipRejectsDuplicateNamesBeforePublishing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "duplicate.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for _, content := range []string{"first", "second"} {
		entry, err := writer.Create("same.txt")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := ExtractFolderZip(path, root); err == nil {
		t.Fatal("duplicate ZIP names were accepted")
	}
	if _, err := os.Lstat(filepath.Join(root, "same.txt")); !os.IsNotExist(err) {
		t.Fatalf("duplicate entry was partially published: %v", err)
	}
}

func TestSafeExtractZipRejectsEntryCountLimit(t *testing.T) {
	entries := make(map[string]string)
	for i := range maxZipEntries + 1 {
		entries[fmt.Sprintf("file-%d.txt", i)] = "x"
	}
	root := t.TempDir()
	path := createTestZip(t, entries)
	if err := extractTestZip(path, root); err == nil {
		t.Fatal("entry count limit should be enforced")
	}
}

func TestSafeExtractZipRejectsIndividualSizeLimit(t *testing.T) {
	f := &zip.File{Name: "large.bin", UncompressedSize64: uint64(maxZipFileBytes + 1), Method: zip.Store}
	f.SetMode(0o600)
	if err := validateZipEntry(t.TempDir(), f); err == nil {
		t.Fatal("oversized entry metadata should not pass ZIP validation")
	}
}
