package system

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zerodayz7/cmdr/internal/system/platform"
)

func TestScanEmptyDirectory(t *testing.T) {
	root := t.TempDir()
	result, err := Scan(context.Background(), Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary.DirectoriesScanned != 1 {
		t.Fatalf("directories=%d, want 1", result.Summary.DirectoriesScanned)
	}
}

func TestScanNestedAndSizes(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a", "b", "data.bin"), []byte("12345"), 0o640); err != nil {
		t.Fatal(err)
	}

	var entries []Entry
	result, err := Scan(context.Background(), Options{
		Root: root,
		OnEntry: func(entry Entry) error {
			entries = append(entries, entry)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary.FilesScanned != 1 || result.Summary.TotalSize != 5 {
		t.Fatalf("unexpected summary: %+v", result.Summary)
	}
	if result.Summary.DirectoriesScanned != 3 {
		t.Fatalf("directories=%d, want 3", result.Summary.DirectoriesScanned)
	}
	if len(entries) != 4 {
		t.Fatalf("entries=%d, want 4", len(entries))
	}
}

func TestScanExcludesDirectoryAndFile(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "node_modules", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "node_modules", "nested", "ignored.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ignored.tmp"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	exclusions := NewExclusions(root)
	exclusions.AddPattern("node_modules/")
	exclusions.AddPattern("*.tmp")

	var entries []Entry
	result, err := Scan(context.Background(), Options{Root: root, Exclusions: exclusions, OnEntry: func(entry Entry) error {
		entries = append(entries, entry)
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary.FilesScanned != 0 {
		t.Fatalf("files=%d, want 0", result.Summary.FilesScanned)
	}
	if result.Summary.SkippedEntries < 2 {
		t.Fatalf("skipped=%d, want at least 2", result.Summary.SkippedEntries)
	}
}

func TestScanRejectsMissingAndFileRoots(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := Scan(context.Background(), Options{Root: missing}); err == nil {
		t.Fatal("missing root should fail")
	}

	file := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Scan(context.Background(), Options{Root: file}); err == nil {
		t.Fatal("file root should fail")
	}
}

func TestScanCancellation(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 20; i++ {
		if err := os.WriteFile(filepath.Join(root, "file"+string(rune('a'+i))+".txt"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Scan(ctx, Options{Root: root})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}

func TestScanDoesNotFollowSymlinks(t *testing.T) {
	if os.PathSeparator == '\\' {
		t.Skip("symlink creation is environment dependent on Windows")
	}
	root := t.TempDir()
	target := filepath.Join(root, "target.txt")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}

	var sawSymlink bool
	result, err := Scan(context.Background(), Options{Root: root, OnEntry: func(entry Entry) error {
		if entry.Type == EntrySymlink {
			sawSymlink = true
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !sawSymlink {
		t.Fatal("symlink was not reported")
	}
	if result.Summary.FilesScanned != 1 {
		t.Fatalf("files=%d, want 1 regular file", result.Summary.FilesScanned)
	}
}

func TestEntryFromInfoSizeAndType(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "zero.txt")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	entry := EntryFromInfo(root, file, info)
	if entry.Type != EntryFile || entry.Size != info.Size() {
		t.Fatalf("regular entry = %+v, size want %d", entry, info.Size())
	}

	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	rootEntry := EntryFromInfo(root, root, rootInfo)
	if rootEntry.Type != EntryDirectory || rootEntry.Size != 0 {
		t.Fatalf("directory entry = %+v, want directory size 0", rootEntry)
	}
}

func TestClassifyReparseEntry(t *testing.T) {
	symlink := classifyReparseEntry(Entry{Type: EntrySymlink}, "symlink")
	if symlink.Type != EntrySymlink || !symlink.IsReparsePoint || symlink.ReparseType != "symlink" {
		t.Fatalf("symlink classification = %+v", symlink)
	}

	for _, reparseType := range []string{"directory_junction", "unknown_reparse_point"} {
		reparse := classifyReparseEntry(Entry{Type: EntryFile, Size: 123}, reparseType)
		if reparse.Type != EntryReparsePoint || !reparse.IsReparsePoint || reparse.ReparseType != reparseType {
			t.Fatalf("reparse classification = %+v", reparse)
		}
	}
}

func TestApplyNativeMetadataToEntry(t *testing.T) {
	created := time.Date(2024, 5, 10, 12, 30, 0, 123456789, time.FixedZone("offset", 3600)).UTC()
	metadata := platform.NativeMetadata{
		CreatedAt: &created,
		Attributes: &platform.NativeFileAttributes{
			Hidden:    true,
			System:    false,
			ReadOnly:  true,
			Archive:   true,
			Temporary: false,
		},
	}
	entry := applyNativeMetadata(Entry{Type: EntryFile}, metadata)
	if entry.CreatedAt == nil || entry.CreatedAt.Location() != time.UTC {
		t.Fatalf("created_at should be UTC: %+v", entry.CreatedAt)
	}
	if entry.Attributes == nil {
		t.Fatal("attributes should be present")
	}
	if entry.Attributes.Hidden == nil || !*entry.Attributes.Hidden {
		t.Fatal("hidden should be true")
	}
	if entry.Attributes.System == nil || *entry.Attributes.System {
		t.Fatal("system should be explicitly false")
	}
	if entry.Attributes.Temporary == nil || *entry.Attributes.Temporary {
		t.Fatal("temporary should be explicitly false")
	}

	unavailable := applyNativeMetadata(Entry{Type: EntryDirectory}, platform.NativeMetadata{})
	if unavailable.CreatedAt != nil || unavailable.Attributes != nil {
		t.Fatalf("unavailable metadata should remain absent: %+v", unavailable)
	}
}
