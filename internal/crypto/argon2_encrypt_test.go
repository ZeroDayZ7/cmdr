package crypto

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEncryptFileArgon2RefusesCollisionAndExplicitlyOverwrites(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "plain.txt")
	outDir := filepath.Join(root, "encrypted")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(outDir, "plain.txt.enc")
	if err := os.WriteFile(output, []byte("old ciphertext"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := EncryptFileArgon2(source, "test-password", outDir); err == nil {
		t.Fatal("Argon2 encryption unexpectedly overwrote an existing output")
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old ciphertext" {
		t.Fatalf("existing output changed: %q", got)
	}
	if _, err := EncryptFileArgon2WithOverwrite(source, "test-password", outDir, true); err != nil {
		t.Fatalf("explicit overwrite failed: %v", err)
	}
	got, err = os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) == "old ciphertext" || len(got) == 0 {
		t.Fatal("explicit overwrite did not publish encrypted output")
	}
	decrypted := filepath.Join(root, "decrypted.txt")
	if err := os.WriteFile(decrypted, []byte("old plaintext"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := DecryptFileArgon2(output, "test-password", decrypted); err == nil {
		t.Fatal("Argon2 decryption unexpectedly overwrote an existing output")
	}
	got, err = os.ReadFile(decrypted)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old plaintext" {
		t.Fatalf("existing plaintext changed: %q", got)
	}
	if err := DecryptFileArgon2WithOverwrite(output, "test-password", decrypted, true); err != nil {
		t.Fatalf("explicit decryption overwrite failed: %v", err)
	}
	got, err = os.ReadFile(decrypted)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "secret" {
		t.Fatalf("decrypted output = %q", got)
	}
}
