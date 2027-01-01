package crypto

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEncryptFolderAESCreatesExpectedOutputAndRoundTrips(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "sample-folder")
	outDir := filepath.Join(root, "encrypted")
	if err := os.MkdirAll(filepath.Join(source, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "root.txt"), []byte("root content"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "nested", "child.txt"), []byte("child content"), 0o600); err != nil {
		t.Fatal(err)
	}

	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	encPath, keyPath, err := EncryptFolderAES(source, key, outDir)
	if err != nil {
		t.Fatalf("EncryptFolderAES returned error: %v", err)
	}

	wantEncPath := filepath.Join(outDir, "sample-folder.zip.enc")
	if encPath != wantEncPath {
		t.Fatalf("returned path = %q, want %q", encPath, wantEncPath)
	}
	if filepath.Base(keyPath) != "key.txt" {
		t.Fatalf("key path = %q, want key.txt", keyPath)
	}
	if _, err := os.Stat(encPath); err != nil {
		t.Fatalf("returned encrypted file does not exist: %v", err)
	}
	if _, err := os.Stat(keyPath); err != nil {
		t.Fatalf("key file does not exist: %v", err)
	}

	temps, err := filepath.Glob(filepath.Join(outDir, ".cmdr-folder-*.tmpzip"))
	if err != nil {
		t.Fatal(err)
	}
	if len(temps) != 0 {
		t.Fatalf("temporary ZIP files remain: %v", temps)
	}

	decryptDir := filepath.Join(root, "decrypted")
	if err := DecryptFolderAES(encPath, key, decryptDir); err != nil {
		t.Fatalf("DecryptFolderAES returned error: %v", err)
	}

	rootContent, err := os.ReadFile(filepath.Join(decryptDir, "root.txt"))
	if err != nil {
		t.Fatalf("read decrypted root file: %v", err)
	}
	if string(rootContent) != "root content" {
		t.Fatalf("decrypted root content = %q", rootContent)
	}

	childContent, err := os.ReadFile(filepath.Join(decryptDir, "nested", "child.txt"))
	if err != nil {
		t.Fatalf("read decrypted nested file: %v", err)
	}
	if string(childContent) != "child content" {
		t.Fatalf("decrypted nested content = %q", childContent)
	}

	tmpDecryptedZip := encPath + ".tmpzip"
	if _, err := os.Lstat(tmpDecryptedZip); !os.IsNotExist(err) {
		t.Fatalf("decryption temporary ZIP remains or cannot be inspected: %v", err)
	}
}

func TestEncryptFolderAESFailureDoesNotLeaveStaleSuccessOutput(t *testing.T) {
	root := t.TempDir()
	outDir := filepath.Join(root, "encrypted")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		t.Fatal(err)
	}

	missingFolder := filepath.Join(root, "missing-folder")
	encPath := filepath.Join(outDir, "missing-folder.zip.enc")
	if err := os.WriteFile(encPath, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(outDir, "key.txt")
	if err := os.WriteFile(keyPath, []byte("stale-key"), 0o600); err != nil {
		t.Fatal(err)
	}

	gotPath, _, err := EncryptFolderAESWithOverwrite(missingFolder, make([]byte, 32), outDir, true)
	if err == nil {
		t.Fatal("EncryptFolderAES should fail for a missing source folder")
	}
	if gotPath != "" {
		t.Fatalf("failure returned success path %q", gotPath)
	}
	existingContent, statErr := os.ReadFile(encPath)
	if statErr != nil {
		t.Fatalf("previous encrypted output was removed after failure: %v", statErr)
	}
	if string(existingContent) != "stale" {
		t.Fatalf("previous encrypted output changed after failure: %q", existingContent)
	}
	keyContent, keyErr := os.ReadFile(keyPath)
	if keyErr != nil {
		t.Fatalf("previous AES key was removed after failure: %v", keyErr)
	}
	if string(keyContent) != "stale-key" {
		t.Fatalf("previous AES key changed after failure: %q", keyContent)
	}

	temps, err := filepath.Glob(filepath.Join(outDir, ".cmdr-folder-*.tmpzip"))
	if err != nil {
		t.Fatal(err)
	}
	if len(temps) != 0 {
		t.Fatalf("temporary ZIP files remain after failure: %v", temps)
	}
}

func TestEncryptFolderAESLegacyMirrorPublicationFailureDoesNotFailArtifact(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "folder")
	outDir := filepath.Join(root, "encrypted")
	if err := os.MkdirAll(filepath.Join(source, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "nested", "file.txt"), []byte("folder mirror test"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(outDir, "key.txt"), 0o700); err != nil {
		t.Fatal(err)
	}

	encPath, _, err := EncryptFolderAES(source, make([]byte, 32), outDir)
	if err != nil {
		t.Fatalf("mirror failure should not fail folder encryption: %v", err)
	}
	if _, err := os.Stat(encPath); err != nil {
		t.Fatalf("ciphertext missing: %v", err)
	}
	if _, err := os.Stat(CipherKeySidecarPath(encPath)); err != nil {
		t.Fatalf("sidecar missing: %v", err)
	}
}

func TestEncryptFolderAESRejectsInternalAndExternalSymlinks(t *testing.T) {
	for _, linkOutside := range []bool{false, true} {
		name := "internal"
		if linkOutside {
			name = "external"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			source := filepath.Join(root, "source")
			outDir := filepath.Join(root, "encrypted")
			if err := os.MkdirAll(source, 0o700); err != nil {
				t.Fatal(err)
			}
			inside := filepath.Join(source, "inside.txt")
			outside := filepath.Join(root, "outside-secret.txt")
			if err := os.WriteFile(inside, []byte("inside"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(outside, []byte("outside secret"), 0o600); err != nil {
				t.Fatal(err)
			}
			target := inside
			if linkOutside {
				target = outside
			}
			if err := os.Symlink(target, filepath.Join(source, "linked.txt")); err != nil {
				t.Skipf("symlink creation unavailable: %v", err)
			}
			if _, _, err := EncryptFolderAES(source, make([]byte, 32), outDir); err == nil {
				t.Fatal("folder encryption accepted a symlink")
			} else if !strings.Contains(err.Error(), "symlink or reparse point") {
				t.Fatalf("folder encryption failed for unexpected reason: %v", err)
			}
			if _, err := os.Lstat(filepath.Join(outDir, "source.zip.enc")); !os.IsNotExist(err) {
				t.Fatalf("failed symlink encryption left output: %v", err)
			}
			got, err := os.ReadFile(outside)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != "outside secret" {
				t.Fatalf("external target changed: %q", got)
			}
		})
	}
}

func TestDecryptFolderAESRefusesCollisionAndExplicitlyOverwrites(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "folder")
	if err := os.Mkdir(source, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "existing.txt"), []byte("new content"), 0o600); err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	encPath, _, err := EncryptFolderAES(source, key, filepath.Join(root, "encrypted"))
	if err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(root, "decrypted")
	if err := os.Mkdir(outDir, 0o700); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(outDir, "existing.txt")
	if err := os.WriteFile(output, []byte("old content"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := DecryptFolderAES(encPath, key, outDir); err == nil {
		t.Fatal("folder decryption unexpectedly overwrote an existing file")
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old content" {
		t.Fatalf("existing output changed: %q", got)
	}
	if err := DecryptFolderAESWithOverwrite(encPath, key, outDir, true); err != nil {
		t.Fatalf("explicit folder overwrite failed: %v", err)
	}
	got, err = os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new content" {
		t.Fatalf("decrypted output = %q", got)
	}
}
