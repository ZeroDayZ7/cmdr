package crypto

import (
	"encoding/hex"
	"errors"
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
	gotEnc, gotKey, err := EncryptFileAESWithOverwrite(missingSource, make([]byte, 32), outDir, true)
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
	gotEnc, gotKey, err := EncryptFileAESWithOverwrite(source, key, outDir, true)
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

func TestEncryptFileAESRefusesCollisionAndExplicitlyOverwrites(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "secret.txt")
	outDir := filepath.Join(root, "encrypted")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("new content"), 0o600); err != nil {
		t.Fatal(err)
	}
	encPath := filepath.Join(outDir, "secret.txt.enc")
	sidecarPath := CipherKeySidecarPath(encPath)
	if err := os.WriteFile(encPath, []byte("old ciphertext"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sidecarPath, []byte("old sidecar"), 0o600); err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	if _, _, err := EncryptFileAES(source, key, outDir); err == nil {
		t.Fatal("encryption unexpectedly overwrote an existing pair")
	}
	gotCiphertext, err := os.ReadFile(encPath)
	if err != nil {
		t.Fatal(err)
	}
	gotSidecar, err := os.ReadFile(sidecarPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotCiphertext) != "old ciphertext" || string(gotSidecar) != "old sidecar" {
		t.Fatalf("collision changed existing pair: ciphertext=%q sidecar=%q", gotCiphertext, gotSidecar)
	}
	if _, _, err := EncryptFileAESWithOverwrite(source, key, outDir, true); err != nil {
		t.Fatalf("explicit overwrite failed: %v", err)
	}
	gotCiphertext, err = os.ReadFile(encPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotCiphertext) == "old ciphertext" || len(gotCiphertext) == 0 {
		t.Fatal("explicit overwrite did not publish ciphertext")
	}
}

func TestEncryptFileAESRefusesSymlinkDestination(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "secret.txt")
	outDir := filepath.Join(root, "encrypted")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("new content"), 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "outside.txt")
	if err := os.WriteFile(target, []byte("preserve"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(outDir, "secret.txt.enc")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if _, _, err := EncryptFileAESWithOverwrite(source, make([]byte, 32), outDir, true); err == nil {
		t.Fatal("encryption unexpectedly replaced a symlink destination")
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "preserve" {
		t.Fatalf("symlink target changed: %q", got)
	}
}

func TestEncryptFileAESDoesNotOverwriteLegacyKeyMirrorWithoutForce(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "secret.txt")
	outDir := filepath.Join(root, "encrypted")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	legacyKey := filepath.Join(outDir, "key.txt")
	if err := os.WriteFile(legacyKey, []byte("preserve existing key"), 0o600); err != nil {
		t.Fatal(err)
	}
	encPath, keyPath, err := EncryptFileAES(source, make([]byte, 32), outDir)
	if err != nil {
		t.Fatal(err)
	}
	if keyPath != CipherKeySidecarPath(encPath) {
		t.Fatalf("key path = %q, want per-cipher sidecar %q", keyPath, CipherKeySidecarPath(encPath))
	}
	got, err := os.ReadFile(legacyKey)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "preserve existing key" {
		t.Fatalf("legacy key mirror was overwritten: %q", got)
	}
}

func TestEncryptFileAESUsesIndependentKeySidecars(t *testing.T) {
	root := t.TempDir()
	outDir := filepath.Join(root, "encrypted")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		t.Fatal(err)
	}

	firstSource := filepath.Join(root, "first.txt")
	secondSource := filepath.Join(root, "second.txt")
	if err := os.WriteFile(firstSource, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secondSource, []byte("second"), 0o600); err != nil {
		t.Fatal(err)
	}

	firstKey := make([]byte, 32)
	for i := range firstKey {
		firstKey[i] = 1
	}
	secondKey := make([]byte, 32)
	for i := range secondKey {
		secondKey[i] = 2
	}

	firstEnc, _, err := EncryptFileAES(firstSource, firstKey, outDir)
	if err != nil {
		t.Fatal(err)
	}
	secondEnc, _, err := EncryptFileAES(secondSource, secondKey, outDir)
	if err != nil {
		t.Fatal(err)
	}

	firstSidecar, err := ReadCipherKey(firstEnc)
	if err != nil {
		t.Fatal(err)
	}
	secondSidecar, err := ReadCipherKey(secondEnc)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstSidecar) != string(firstKey) {
		t.Fatal("first sidecar returned a different key")
	}
	if string(secondSidecar) != string(secondKey) {
		t.Fatal("second sidecar returned a different key")
	}

	if err := DecryptFileAES(firstEnc, firstSidecar, filepath.Join(root, "first.dec")); err != nil {
		t.Fatal(err)
	}
	if err := DecryptFileAES(secondEnc, secondSidecar, filepath.Join(root, "second.dec")); err != nil {
		t.Fatal(err)
	}
}

func TestPublishEncryptedPairRejectsNonRegularDestination(t *testing.T) {
	root := t.TempDir()
	cipherTemp := filepath.Join(root, "cipher.tmp")
	keyTemp := filepath.Join(root, "key.tmp")
	encPath := filepath.Join(root, "cipher.enc")
	keyPath := filepath.Join(root, "key.txt")
	if err := os.WriteFile(cipherTemp, []byte("cipher"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyTemp, []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(encPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := publishEncryptedPair(cipherTemp, keyTemp, encPath, keyPath); err == nil {
		t.Fatal("publishEncryptedPair should reject a directory destination")
	}
	for _, temp := range []string{cipherTemp, keyTemp} {
		if _, err := os.Stat(temp); !os.IsNotExist(err) {
			t.Fatalf("temporary file was not cleaned: %s", temp)
		}
	}
}

func TestPublishEncryptedPairRollsBackFailureBetweenCipherAndKey(t *testing.T) {
	root := t.TempDir()
	encPath := filepath.Join(root, "cipher.enc")
	keyPath := filepath.Join(root, "key.txt")
	cipherTemp := filepath.Join(root, "cipher.tmp")
	keyTemp := filepath.Join(root, "key.tmp")
	for path, data := range map[string]string{
		encPath: "old ciphertext", keyPath: "old key",
		cipherTemp: "new ciphertext", keyTemp: "new key",
	} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	wantErr := errors.New("simulated key publication failure")
	calls := 0
	err := publishEncryptedPairWithPublisher(cipherTemp, keyTemp, encPath, keyPath, func(src, dst string) error {
		calls++
		if calls == 2 {
			return wantErr
		}
		return replaceEncryptedFile(src, dst)
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("publish error = %v, want %v", err, wantErr)
	}
	for path, want := range map[string]string{encPath: "old ciphertext", keyPath: "old key"} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	for _, pattern := range []string{"*.tmp", ".cmdr-backup-*.tmp"} {
		matches, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 0 {
			t.Errorf("temporary files remain for %s: %v", pattern, matches)
		}
	}
}

func TestReadCipherKeyPrefersSidecarOverLegacyKey(t *testing.T) {
	root := t.TempDir()
	ciphertextPath := filepath.Join(root, "secret.txt.enc")
	sidecarKey := make([]byte, 32)
	legacyKey := make([]byte, 32)
	for i := range sidecarKey {
		sidecarKey[i] = byte(i)
		legacyKey[i] = 9
	}
	if err := os.WriteFile(CipherKeySidecarPath(ciphertextPath), []byte(hex.EncodeToString(sidecarKey)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "key.txt"), []byte(hex.EncodeToString(legacyKey)), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := ReadCipherKey(ciphertextPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(sidecarKey) {
		t.Fatal("ReadCipherKey did not prefer the ciphertext sidecar")
	}

	if err := os.Remove(CipherKeySidecarPath(ciphertextPath)); err != nil {
		t.Fatal(err)
	}
	got, err = ReadCipherKey(ciphertextPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(legacyKey) {
		t.Fatal("ReadCipherKey did not fall back to legacy key.txt")
	}
}

func TestEncryptFileAESLegacyMirrorPublicationFailureDoesNotFailArtifact(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "secret.txt")
	outDir := filepath.Join(root, "encrypted")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("mirror publication test"), 0o600); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(outDir, "key.txt")
	if err := os.Mkdir(keyPath, 0o700); err != nil {
		t.Fatal(err)
	}

	key := make([]byte, 32)
	encPath, _, err := EncryptFileAES(source, key, outDir)
	if err != nil {
		t.Fatalf("mirror failure should not fail artifact encryption: %v", err)
	}
	if _, err := os.Stat(encPath); err != nil {
		t.Fatalf("ciphertext missing: %v", err)
	}
	if _, err := os.Stat(CipherKeySidecarPath(encPath)); err != nil {
		t.Fatalf("sidecar missing: %v", err)
	}
}
