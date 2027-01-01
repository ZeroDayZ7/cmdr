package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"fmt"
	"os"
)

// DecryptFileAES decrypts a file previously encrypted with AES-GCM
func DecryptFileAES(inputPath string, key []byte, outPath string) error {
	return DecryptFileAESWithOverwrite(inputPath, key, outPath, false)
}

func DecryptFileAESWithOverwrite(inputPath string, key []byte, outPath string, overwrite bool) error {
	if err := checkFileDestination(outPath, overwrite); err != nil {
		return err
	}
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

	if err := writeDecryptedAtomicWithOverwrite(outPath, plaintext, overwrite); err != nil {
		return err
	}

	return nil
}

func writeDecryptedAtomicWithOverwrite(outPath string, plaintext []byte, overwrite bool) error {
	if err := writeEncryptedFileAtomic(outPath, plaintext, overwrite); err != nil {
		return fmt.Errorf("publish decrypted file: %w", err)
	}
	return nil
}
