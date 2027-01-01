package crypto

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// GenerateRSAKey generuje parę kluczy RSA i zapisuje je w plikach PEM
func GenerateRSAKey(bits int, privatePath, publicPath string) error {
	return GenerateRSAKeyWithOverwrite(bits, privatePath, publicPath, false)
}

func GenerateRSAKeyWithOverwrite(bits int, privatePath, publicPath string, overwrite bool) error {
	if bits != 2048 && bits != 3072 && bits != 4096 {
		return fmt.Errorf("niewspierany rozmiar klucza: %d (użyj 2048, 3072 lub 4096)", bits)
	}
	privateAbs, err := filepath.Abs(privatePath)
	if err != nil {
		return fmt.Errorf("resolve private key path: %w", err)
	}
	publicAbs, err := filepath.Abs(publicPath)
	if err != nil {
		return fmt.Errorf("resolve public key path: %w", err)
	}
	if filepath.Clean(privateAbs) == filepath.Clean(publicAbs) {
		return fmt.Errorf("private and public key paths must be different")
	}
	if err := checkFileDestination(privatePath, overwrite); err != nil {
		return fmt.Errorf("private key destination: %w", err)
	}
	if err := checkFileDestination(publicPath, overwrite); err != nil {
		return fmt.Errorf("public key destination: %w", err)
	}

	// Generowanie klucza prywatnego
	privateKey, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		return fmt.Errorf("błąd generowania klucza: %w", err)
	}

	// Kodowanie klucza prywatnego do PEM
	privateKeyPEM := pem.EncodeToMemory(
		&pem.Block{
			Type:  "RSA PRIVATE KEY",
			Bytes: x509.MarshalPKCS1PrivateKey(privateKey),
		},
	)

	// Generowanie klucza publicznego
	publicKeyBytes, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	if err != nil {
		return fmt.Errorf("błąd serializacji klucza publicznego: %w", err)
	}

	publicKeyPEM := pem.EncodeToMemory(
		&pem.Block{
			Type:  "PUBLIC KEY",
			Bytes: publicKeyBytes,
		},
	)

	privateTemp, err := prepareRSAKeyFile(privatePath, privateKeyPEM, 0o600)
	if err != nil {
		return fmt.Errorf("prepare private key file: %w", err)
	}
	publicTemp, err := prepareRSAKeyFile(publicPath, publicKeyPEM, 0o644)
	if err != nil {
		_ = os.Remove(privateTemp)
		return fmt.Errorf("prepare public key file: %w", err)
	}
	if err := publishRSAKeyPair(privateTemp, publicTemp, privatePath, publicPath, overwrite); err != nil {
		return err
	}

	return nil
}

func prepareRSAKeyFile(destination string, data []byte, mode os.FileMode) (string, error) {
	file, err := os.CreateTemp(filepath.Dir(destination), ".cmdr-rsa-*.tmp")
	if err != nil {
		return "", err
	}
	tempPath := file.Name()
	cleanup := func() {
		_ = file.Close()
		_ = os.Remove(tempPath)
	}
	if err := file.Chmod(mode); err != nil {
		cleanup()
		return "", err
	}
	if written, err := file.Write(data); err != nil {
		cleanup()
		return "", err
	} else if written != len(data) {
		cleanup()
		return "", fmt.Errorf("short write: %d of %d bytes", written, len(data))
	}
	if err := file.Sync(); err != nil {
		cleanup()
		return "", err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tempPath)
		return "", err
	}
	return tempPath, nil
}

func publishRSAKeyPair(privateTemp, publicTemp, privatePath, publicPath string, overwrite bool) error {
	return publishRSAKeyPairWith(privateTemp, publicTemp, privatePath, publicPath, overwrite, func(src, dst string, replace bool) error {
		if replace {
			return replaceEncryptedFile(src, dst)
		}
		return publishNewEncryptedFile(src, dst)
	})
}

func publishRSAKeyPairWith(privateTemp, publicTemp, privatePath, publicPath string, overwrite bool, publish func(string, string, bool) error) error {
	if !overwrite {
		if err := publish(privateTemp, privatePath, false); err != nil {
			_ = os.Remove(privateTemp)
			_ = os.Remove(publicTemp)
			return fmt.Errorf("publish private key: %w", err)
		}
		if err := publish(publicTemp, publicPath, false); err != nil {
			rollbackErr := os.Remove(privatePath)
			_ = os.Remove(publicTemp)
			if rollbackErr != nil && !os.IsNotExist(rollbackErr) {
				return errors.Join(fmt.Errorf("publish public key: %w", err), fmt.Errorf("could not remove partial private key %s; key pair is incomplete: %w", privatePath, rollbackErr))
			}
			return fmt.Errorf("publish public key: %w; partial private key was removed", err)
		}
		return nil
	}

	privateBackup, privateHadOld, err := backupExistingFile(privatePath)
	if err != nil {
		_ = os.Remove(privateTemp)
		_ = os.Remove(publicTemp)
		return fmt.Errorf("backup existing private key: %w", err)
	}
	publicBackup, publicHadOld, err := backupExistingFile(publicPath)
	if err != nil {
		if privateHadOld {
			_ = os.Remove(privateBackup)
		}
		_ = os.Remove(privateTemp)
		_ = os.Remove(publicTemp)
		return fmt.Errorf("backup existing public key: %w", err)
	}
	cleanupBackups := func() {
		if privateHadOld {
			_ = os.Remove(privateBackup)
		}
		if publicHadOld {
			_ = os.Remove(publicBackup)
		}
	}
	rollback := func(cause error) error {
		rollbackErr := errors.Join(
			restoreBackupIfPresent(privatePath, privateBackup, privateHadOld),
			restoreBackupIfPresent(publicPath, publicBackup, publicHadOld),
		)
		if rollbackErr != nil {
			return errors.Join(fmt.Errorf("RSA key pair publication failed: %w", cause), fmt.Errorf("RSA key pair rollback failed; key pair may be incomplete: %w", rollbackErr))
		}
		cleanupBackups()
		return fmt.Errorf("RSA key pair publication failed; previous key pair was restored: %w", cause)
	}
	if err := publish(privateTemp, privatePath, true); err != nil {
		cleanupBackups()
		_ = os.Remove(privateTemp)
		_ = os.Remove(publicTemp)
		return fmt.Errorf("publish private key: %w", err)
	}
	if err := publish(publicTemp, publicPath, true); err != nil {
		_ = os.Remove(publicTemp)
		return rollback(err)
	}
	cleanupBackups()
	return nil
}
