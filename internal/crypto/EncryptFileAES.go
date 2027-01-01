package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func EncryptFileAES(inputPath string, key []byte, outDir string) (string, string, error) {
	return EncryptFileAESWithOverwrite(inputPath, key, outDir, false)
}

func EncryptFileAESWithOverwrite(inputPath string, key []byte, outDir string, overwrite bool) (string, string, error) {
	if err := os.MkdirAll(outDir, 0700); err != nil {
		return "", "", fmt.Errorf("failed to create folder: %w", err)
	}

	fileName := filepath.Base(inputPath)
	encPath := filepath.Join(outDir, fileName+".enc")
	keyPath := filepath.Join(outDir, "key.txt")
	sidecarPath := CipherKeySidecarPath(encPath)
	if err := checkFileDestination(encPath, overwrite); err != nil {
		return "", "", err
	}
	if err := checkFileDestination(sidecarPath, overwrite); err != nil {
		return "", "", err
	}

	cipherTemp, err := prepareEncryptedFile(inputPath, key, encPath)
	if err != nil {
		return "", "", fmt.Errorf("prepare encrypted file: %w", err)
	}

	sidecarTemp, err := prepareKeyFile(sidecarPath, key)
	if err != nil {
		_ = os.Remove(cipherTemp)
		return "", "", fmt.Errorf("prepare AES key sidecar: %w", err)
	}
	if err := publishEncryptedPairWithOverwrite(cipherTemp, sidecarTemp, encPath, sidecarPath, overwrite); err != nil {
		return "", "", err
	}

	legacyKeyTemp, err := prepareKeyFile(keyPath, key)
	if err != nil {
		return encPath, CipherKeySidecarPath(encPath), nil
	}
	if err := publishSingleFileWithOverwrite(legacyKeyTemp, keyPath, overwrite); err != nil {
		return encPath, CipherKeySidecarPath(encPath), nil
	}

	return encPath, keyPath, nil
}

func prepareEncryptedFile(inputPath string, key []byte, encPath string) (tempPath string, retErr error) {
	plainData, err := os.ReadFile(inputPath)
	if err != nil {
		return "", fmt.Errorf("read input file: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("create cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("create AEAD: %w", err)
	}

	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	ciphertext := aead.Seal(nonce, nonce, plainData, nil)

	tempFile, err := os.CreateTemp(filepath.Dir(encPath), ".cmdr-aes-*.tmp")
	if err != nil {
		return "", fmt.Errorf("create temporary ciphertext file: %w", err)
	}
	tempPath = tempFile.Name()
	cleanup := func() {
		_ = tempFile.Close()
		_ = os.Remove(tempPath)
	}
	defer func() {
		if retErr != nil {
			cleanup()
		}
	}()

	if err := tempFile.Chmod(0o600); err != nil {
		return "", fmt.Errorf("set temporary ciphertext permissions: %w", err)
	}
	if _, err := tempFile.Write(ciphertext); err != nil {
		return "", fmt.Errorf("write temporary ciphertext: %w", err)
	}
	if err := tempFile.Sync(); err != nil {
		return "", fmt.Errorf("sync temporary ciphertext: %w", err)
	}
	if err := tempFile.Close(); err != nil {
		return "", fmt.Errorf("close temporary ciphertext: %w", err)
	}
	return tempPath, nil
}

func prepareKeyFile(keyPath string, key []byte) (tempPath string, retErr error) {
	tempFile, err := os.CreateTemp(filepath.Dir(keyPath), ".cmdr-key-*.tmp")
	if err != nil {
		return "", fmt.Errorf("create temporary key file: %w", err)
	}
	tempPath = tempFile.Name()
	defer func() {
		if retErr != nil {
			_ = tempFile.Close()
			_ = os.Remove(tempPath)
		}
	}()

	if err := tempFile.Chmod(0o600); err != nil {
		return "", fmt.Errorf("set temporary key permissions: %w", err)
	}
	if _, err := tempFile.Write([]byte(hex.EncodeToString(key))); err != nil {
		return "", fmt.Errorf("write temporary key: %w", err)
	}
	if err := tempFile.Sync(); err != nil {
		return "", fmt.Errorf("sync temporary key: %w", err)
	}
	if err := tempFile.Close(); err != nil {
		return "", fmt.Errorf("close temporary key: %w", err)
	}
	return tempPath, nil
}

func publishEncryptedPair(cipherTemp, keyTemp, encPath, keyPath string) error {
	return publishEncryptedPairWithPublisher(cipherTemp, keyTemp, encPath, keyPath, replaceEncryptedFile)
}

func publishEncryptedPairWithPublisher(cipherTemp, keyTemp, encPath, keyPath string, publish func(string, string) error) error {
	cipherBackup, cipherHadOld, err := backupExistingFile(encPath)
	if err != nil {
		_ = os.Remove(cipherTemp)
		_ = os.Remove(keyTemp)
		return fmt.Errorf("prepare existing ciphertext backup: %w", err)
	}
	keyBackup, keyHadOld, err := backupExistingFile(keyPath)
	if err != nil {
		if cipherHadOld {
			if rollbackErr := restoreBackup(encPath, cipherBackup); rollbackErr != nil {
				_ = os.Remove(cipherTemp)
				_ = os.Remove(keyTemp)
				return errors.Join(fmt.Errorf("prepare existing key backup: %w", err), fmt.Errorf("restore previous ciphertext: %w", rollbackErr))
			}
		}
		_ = os.Remove(cipherTemp)
		_ = os.Remove(keyTemp)
		return fmt.Errorf("prepare existing key backup: %w", err)
	}

	cleanupPairTemps := func() {
		_ = os.Remove(cipherTemp)
		_ = os.Remove(keyTemp)
		if cipherHadOld {
			_ = os.Remove(cipherBackup)
		}
		if keyHadOld {
			_ = os.Remove(keyBackup)
		}
	}

	if err := publish(cipherTemp, encPath); err != nil {
		rollbackErr := errors.Join(
			restoreBackupIfPresent(encPath, cipherBackup, cipherHadOld),
			restoreBackupIfPresent(keyPath, keyBackup, keyHadOld),
		)
		_ = os.Remove(cipherTemp)
		_ = os.Remove(keyTemp)
		if rollbackErr != nil {
			return errors.Join(fmt.Errorf("publish ciphertext %s: %w", encPath, err), fmt.Errorf("rollback encrypted pair: %w", rollbackErr))
		}
		return fmt.Errorf("publish ciphertext %s: %w", encPath, err)
	}

	if err := publish(keyTemp, keyPath); err != nil {
		rollbackErr := errors.Join(
			restoreBackupIfPresent(encPath, cipherBackup, cipherHadOld),
			restoreBackupIfPresent(keyPath, keyBackup, keyHadOld),
		)
		_ = os.Remove(keyTemp)
		if rollbackErr != nil {
			return errors.Join(fmt.Errorf("publish AES key %s: %w", keyPath, err), fmt.Errorf("rollback encrypted pair: %w", rollbackErr))
		}
		return fmt.Errorf("publish AES key %s: %w", keyPath, err)
	}

	cleanupPairTemps()
	return nil
}

func publishEncryptedPairWithOverwrite(cipherTemp, keyTemp, encPath, keyPath string, overwrite bool) error {
	if overwrite {
		return publishEncryptedPair(cipherTemp, keyTemp, encPath, keyPath)
	}
	if err := publishNewEncryptedFile(cipherTemp, encPath); err != nil {
		_ = os.Remove(cipherTemp)
		_ = os.Remove(keyTemp)
		return fmt.Errorf("publish ciphertext without overwriting: %w", err)
	}
	if err := publishNewEncryptedFile(keyTemp, keyPath); err != nil {
		removeErr := os.Remove(encPath)
		_ = os.Remove(keyTemp)
		if removeErr != nil && !os.IsNotExist(removeErr) {
			return errors.Join(fmt.Errorf("publish AES key without overwriting: %w", err), fmt.Errorf("remove incomplete ciphertext: %w", removeErr))
		}
		return fmt.Errorf("publish AES key without overwriting: %w", err)
	}
	return nil
}

func backupExistingFile(path string) (backup string, existed bool, err error) {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if !info.Mode().IsRegular() {
		return "", false, fmt.Errorf("existing destination is not a regular file")
	}

	source, err := os.Open(path)
	if err != nil {
		return "", false, err
	}

	backupFile, err := os.CreateTemp(filepath.Dir(path), ".cmdr-backup-*.tmp")
	if err != nil {
		closeErr := source.Close()
		if closeErr != nil {
			return "", false, errors.Join(err, fmt.Errorf("close source file: %w", closeErr))
		}
		return "", false, err
	}
	backup = backupFile.Name()
	if err := backupFile.Chmod(0o600); err != nil {
		_ = backupFile.Close()
		_ = os.Remove(backup)
		return "", false, err
	}
	if _, err := io.Copy(backupFile, source); err != nil {
		_ = backupFile.Close()
		_ = os.Remove(backup)
		return "", false, err
	}
	if err := backupFile.Sync(); err != nil {
		_ = backupFile.Close()
		_ = os.Remove(backup)
		return "", false, err
	}
	if err := backupFile.Close(); err != nil {
		_ = os.Remove(backup)
		return "", false, err
	}
	if err := source.Close(); err != nil {
		_ = os.Remove(backup)
		return "", false, err
	}
	return backup, true, nil
}

func restoreBackupIfPresent(path, backup string, existed bool) error {
	if !existed {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return restoreBackup(path, backup)
}

func restoreBackup(path, backup string) error {
	if err := replaceEncryptedFile(backup, path); err != nil {
		return err
	}
	return nil
}

func CipherKeySidecarPath(ciphertextPath string) string {
	return ciphertextPath + ".key"
}

func publishSingleFileWithOverwrite(tempPath, destination string, overwrite bool) error {
	if !overwrite {
		if err := publishNewEncryptedFile(tempPath, destination); err != nil {
			_ = os.Remove(tempPath)
			return fmt.Errorf("publish file %s without overwriting: %w", destination, err)
		}
		return nil
	}
	backup, hadOld, err := backupExistingFile(destination)
	if err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("prepare existing file backup: %w", err)
	}
	if err := replaceEncryptedFile(tempPath, destination); err != nil {
		rollbackErr := restoreBackupIfPresent(destination, backup, hadOld)
		if rollbackErr != nil {
			return errors.Join(fmt.Errorf("publish file %s: %w", destination, err), fmt.Errorf("rollback file: %w", rollbackErr))
		}
		return fmt.Errorf("publish file %s: %w", destination, err)
	}
	if hadOld {
		_ = os.Remove(backup)
	}
	return nil
}

func ReadCipherKey(ciphertextPath string) ([]byte, error) {
	keyData, err := os.ReadFile(CipherKeySidecarPath(ciphertextPath))
	if err == nil {
		return decodeKeyData(keyData)
	}
	keyData, err = os.ReadFile(filepath.Join(filepath.Dir(ciphertextPath), "key.txt"))
	if err != nil {
		return nil, err
	}
	return decodeKeyData(keyData)
}

func decodeKeyData(keyData []byte) ([]byte, error) {
	key, err := hex.DecodeString(string(keyData))
	if err != nil {
		return nil, fmt.Errorf("decode AES key: %w", err)
	}
	return key, nil
}
