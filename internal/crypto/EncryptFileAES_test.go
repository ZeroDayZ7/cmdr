package crypto

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestEncryptFileAESRoundTripAndPreservesKeyPair(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "secret.txt")
	outDir := filepath.Join(root, "encrypted")
	if err := os.WriteFile(source, []byte("secret file content"), 0o600); err != nil {
		t.Fatal(err)
	}

	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}

	encPath, keyPath, err := EncryptFileAES(source, key, outDir)
	if err != nil {
		t.Fatalf("EncryptFileAES: %v", err)
	}
	ciphertext, err := os.ReadFile(encPath)
	if err != nil {
		t.Fatal(err)
	}
	keyData, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(ciphertext) == 0 {
		t.Fatal("ciphertext is empty")
	}
	if len(keyData) != 64 {
		t.Fatalf("key.txt length = %d, want 64 hex characters", len(keyData))
	}

	plainPath := filepath.Join(root, "decrypted.txt")
	if err := DecryptFileAES(encPath, key, plainPath); err != nil {
		t.Fatalf("DecryptFileAES: %v", err)
	}
	plain, err := os.ReadFile(plainPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != "secret file content" {
		t.Fatalf("decrypted content = %q", plain)
	}
}

func TestEncryptFileAESFailurePreservesPreviousPair(t *testing.T) {
	root := t.TempDir()
	outDir := filepath.Join(root, "encrypted")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		t.Fatal(err)
	}

	encPath := filepath.Join(outDir, "missing.txt.enc")
	keyPath := filepath.Join(outDir, "key.txt")
	if err := os.WriteFile(encPath, []byte("old ciphertext"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, []byte("old key"), 0o600); err != nil {
		t.Fatal(err)
	}

	missingSource := filepath.Join(root, "missing.txt")
	gotEnc, gotKey, err := EncryptFileAES(missingSource, make([]byte, 32), outDir)
	if err == nil {
		t.Fatal("EncryptFileAES should fail for missing input")
	}
	if gotEnc != "" || gotKey != "" {
		t.Fatalf("failure returned paths enc=%q key=%q", gotEnc, gotKey)
	}

	ciphertext, err := os.ReadFile(encPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(ciphertext) != "old ciphertext" {
		t.Fatalf("previous ciphertext changed: %q", ciphertext)
	}
	keyData, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(keyData) != "old key" {
		t.Fatalf("previous key changed: %q", keyData)
	}

	for _, pattern := range []string{".cmdr-aes-*.tmp", ".cmdr-key-*.tmp", ".cmdr-backup-*.tmp"} {
		matches, err := filepath.Glob(filepath.Join(outDir, pattern))
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 0 {
			t.Fatalf("temporary files remain for %s: %v", pattern, matches)
		}
	}
}

func TestEncryptFileAESSafelyReplacesExistingPair(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "secret.txt")
	outDir := filepath.Join(root, "encrypted")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("new secret content"), 0o600); err != nil {
		t.Fatal(err)
	}

	encPath := filepath.Join(outDir, "secret.txt.enc")
	keyPath := filepath.Join(outDir, "key.txt")
	if err := os.WriteFile(encPath, []byte("old ciphertext"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, []byte("old-key"), 0o600); err != nil {
		t.Fatal(err)
	}

	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	gotEnc, gotKey, err := EncryptFileAES(source, key, outDir)
	if err != nil {
		t.Fatalf("EncryptFileAES replacement failed: %v", err)
	}
	if gotEnc != encPath || gotKey != keyPath {
		t.Fatalf("returned paths enc=%q key=%q", gotEnc, gotKey)
	}

	ciphertext, err := os.ReadFile(encPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(ciphertext) == 0 || string(ciphertext) == "old ciphertext" {
		t.Fatal("ciphertext was not replaced with valid new ciphertext")
	}
	keyData, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(keyData) != hex.EncodeToString(key) {
		t.Fatalf("key.txt = %q, want new key", keyData)
	}

	plainPath := filepath.Join(root, "decrypted.txt")
	if err := DecryptFileAES(encPath, key, plainPath); err != nil {
		t.Fatalf("new pair does not decrypt: %v", err)
	}
	plain, err := os.ReadFile(plainPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != "new secret content" {
		t.Fatalf("decrypted content = %q", plain)
	}

	for _, pattern := range []string{".cmdr-aes-*.tmp", ".cmdr-key-*.tmp", ".cmdr-backup-*.tmp"} {
		matches, err := filepath.Glob(filepath.Join(outDir, pattern))
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 0 {
			t.Fatalf("temporary files remain for %s: %v", pattern, matches)
		}
	}
}
