package crypto

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// EncryptFolderAES tworzy zip folderu i szyfruje go AES
func EncryptFolderAES(folderPath string, key []byte, outDir string) (encPathResult, keyPathResult string, retErr error) {
	return EncryptFolderAESWithOverwrite(folderPath, key, outDir, false)
}

func EncryptFolderAESWithOverwrite(folderPath string, key []byte, outDir string, overwrite bool) (encPathResult, keyPathResult string, retErr error) {
	folderName := filepath.Base(filepath.Clean(folderPath))
	encPath := filepath.Join(outDir, folderName+".zip.enc")
	keyPath := filepath.Join(outDir, "key.txt")
	sidecarPath := CipherKeySidecarPath(encPath)
	if err := checkFileDestination(encPath, overwrite); err != nil {
		return "", "", err
	}
	if err := checkFileDestination(sidecarPath, overwrite); err != nil {
		return "", "", err
	}

	if err := os.MkdirAll(outDir, 0700); err != nil {
		return "", "", fmt.Errorf("failed to create output folder: %w", err)
	}

	tmpZip, err := os.CreateTemp(outDir, ".cmdr-folder-*.tmpzip")
	if err != nil {
		return "", "", fmt.Errorf("failed to create temporary zip: %w", err)
	}
	tmpZipPath := tmpZip.Name()
	defer func() {
		if err := os.Remove(tmpZipPath); err != nil && !os.IsNotExist(err) && retErr == nil {
			retErr = fmt.Errorf("remove temporary zip: %w", err)
		}
	}()

	zipWriter := zip.NewWriter(tmpZip)
	walkErr := filepath.Walk(folderPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if isSymlinkOrReparsePoint(info) {
			return fmt.Errorf("refusing to encrypt symlink or reparse point: %s", path)
		}
		if info.IsDir() {
			return nil
		}

		relPath, err := filepath.Rel(folderPath, path)
		if err != nil {
			return err
		}

		entry, err := zipWriter.Create(relPath)
		if err != nil {
			return err
		}

		inFile, err := os.Open(path)
		if err != nil {
			return err
		}

		_, copyErr := io.Copy(entry, inFile)
		closeErr := inFile.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return fmt.Errorf("close input file: %w", closeErr)
		}
		return nil
	})
	if walkErr != nil {
		_ = zipWriter.Close()
		_ = tmpZip.Close()
		return "", "", fmt.Errorf("failed to create zip: %w", walkErr)
	}

	if err := zipWriter.Close(); err != nil {
		_ = tmpZip.Close()
		return "", "", fmt.Errorf("failed to close zip: %w", err)
	}
	if err := tmpZip.Sync(); err != nil {
		_ = tmpZip.Close()
		return "", "", fmt.Errorf("failed to sync temporary zip: %w", err)
	}
	if err := tmpZip.Close(); err != nil {
		return "", "", fmt.Errorf("failed to close temporary zip: %w", err)
	}

	cipherTemp, err := prepareEncryptedFile(tmpZipPath, key, encPath)
	if err != nil {
		return "", "", fmt.Errorf("prepare encrypted folder: %w", err)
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
