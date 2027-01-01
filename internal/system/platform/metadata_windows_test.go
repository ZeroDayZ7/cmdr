//go:build windows

package platform

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestGetNativeMetadataWindowsAttributes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metadata.bin")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	attributes := uint32(windows.FILE_ATTRIBUTE_HIDDEN | windows.FILE_ATTRIBUTE_SYSTEM | windows.FILE_ATTRIBUTE_READONLY | windows.FILE_ATTRIBUTE_ARCHIVE | windows.FILE_ATTRIBUTE_TEMPORARY)
	if err := windows.SetFileAttributes(pathPtr, attributes); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.SetFileAttributes(pathPtr, windows.FILE_ATTRIBUTE_NORMAL) })

	metadata := GetNativeMetadata(path, info)
	if metadata.CreatedAt == nil {
		t.Fatal("created_at must be available from Windows native metadata")
	}
	if metadata.Attributes == nil {
		t.Fatal("Windows attributes must be available")
	}
	if !metadata.Attributes.Hidden || !metadata.Attributes.System || !metadata.Attributes.ReadOnly || !metadata.Attributes.Archive || !metadata.Attributes.Temporary {
		t.Fatalf("unexpected attributes: %+v", metadata.Attributes)
	}
}

func TestGetNativeMetadataWindowsOrdinaryFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ordinary.bin")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetFileAttributes(pathPtr, windows.FILE_ATTRIBUTE_NORMAL); err != nil {
		t.Fatal(err)
	}

	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	metadata := GetNativeMetadata(path, info)
	if metadata.Attributes == nil {
		t.Fatal("ordinary file should expose native attributes")
	}
	if metadata.Attributes.Hidden || metadata.Attributes.System || metadata.Attributes.ReadOnly || metadata.Attributes.Archive || metadata.Attributes.Temporary {
		t.Fatalf("ordinary file unexpectedly has attributes: %+v", metadata.Attributes)
	}
}

func TestGetNativeMetadataWindowsSymlinkMetadataUnavailable(t *testing.T) {
	target := filepath.Join(t.TempDir(), "target.txt")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	metadata := GetNativeMetadata(link, info)
	if metadata.CreatedAt != nil || metadata.Attributes != nil {
		t.Fatalf("symlink native metadata should be skipped: %+v", metadata)
	}
}
