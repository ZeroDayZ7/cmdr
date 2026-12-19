//go:build windows

package cleanup

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestDeleteFileByIdentitySkipsLockedFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "locked.tmp")
	if err := os.WriteFile(path, []byte("locked"), 0o600); err != nil {
		t.Fatal(err)
	}
	identity, err := captureFileIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	pathPointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := windows.CreateFile(pathPointer, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = windows.CloseHandle(lock) }()
	if err := deleteFileByIdentity(context.Background(), root, FileCandidate{Path: path, Size: identity.Size, Identity: identity}); err == nil {
		t.Fatal("expected a sharing violation for a locked file")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("locked file should remain: %v", err)
	}
}
