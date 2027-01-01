package crypto

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteDecryptedAtomicExplicitOverwrite(t *testing.T) {
	root := t.TempDir()
	outPath := filepath.Join(root, "plaintext.txt")
	if err := os.WriteFile(outPath, []byte("old plaintext"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeDecryptedAtomicWithOverwrite(outPath, []byte("new plaintext"), true); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new plaintext" {
		t.Fatalf("content = %q", got)
	}
}

func TestDecryptFileAESRefusesCollisionAndExplicitlyOverwrites(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "plain.txt")
	encPath := filepath.Join(root, "plain.txt.enc")
	if err := os.WriteFile(source, []byte("new plaintext"), 0o600); err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	if _, _, err := EncryptFileAES(source, key, root); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "plain.txt")
	if err := os.WriteFile(output, []byte("existing plaintext"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := DecryptFileAES(encPath, key, output); err == nil {
		t.Fatal("decryption unexpectedly replaced an existing file")
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "existing plaintext" {
		t.Fatalf("existing output changed: %q", got)
	}
	if err := DecryptFileAESWithOverwrite(encPath, key, output, true); err != nil {
		t.Fatalf("explicit overwrite failed: %v", err)
	}
	got, err = os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new plaintext" {
		t.Fatalf("decrypted output = %q", got)
	}
}
