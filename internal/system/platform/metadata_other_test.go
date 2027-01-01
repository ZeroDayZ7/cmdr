//go:build !windows

package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGetNativeMetadataUnsupportedPlatform(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ordinary.txt")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	metadata := GetNativeMetadata(path, info)
	if metadata.CreatedAt != nil || metadata.Attributes != nil {
		t.Fatalf("unsupported native metadata should be unavailable: %+v", metadata)
	}
}
