package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"fmt"
	"os"
	"path/filepath"
)

// DecryptFileAES decrypts a file previously encrypted with AES-GCM
func DecryptFileAES(inputPath string, key []byte, outPath string) error {
	ciphertext, err := os.ReadFile(inputPath)
	if err != nil {
		return fmt.Errorf("failed to read input file: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return fmt.Errorf("failed to create cipher: %w", err)
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return fmt.Errorf("failed to create AEAD: %w", err)
	}

	nonceSize := aead.NonceSize()
	if len(ciphertext) < nonceSize {
		return fmt.Errorf("ciphertext too short")
	}

	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return fmt.Errorf("decryption failed: %w", err)
	}

	if err := writeDecryptedAtomic(outPath, plaintext); err != nil {
		return err
	}

	return nil
}

func writeDecryptedAtomic(outPath string, plaintext []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(outPath), ".cmdr-decrypted-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary decrypted file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("set decrypted file permissions: %w", err)
	}
	if _, err := tmp.Write(plaintext); err != nil {
		cleanup()
		return fmt.Errorf("write temporary decrypted file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temporary decrypted file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close temporary decrypted file: %w", err)
	}
	if err := replaceEncryptedFile(tmpPath, outPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("publish decrypted file: %w", err)
	}
	return nil
}
