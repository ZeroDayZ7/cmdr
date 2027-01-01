package crypto

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ZipFolder creates a ZIP archive without replacing an existing destination.
func ZipFolder(folderPath, zipPath string) error {
	return ZipFolderWithOverwrite(folderPath, zipPath, false)
}

func ZipFolderWithOverwrite(folderPath, zipPath string, overwrite bool) (retErr error) {
	if err := checkFileDestination(zipPath, overwrite); err != nil {
		return err
	}
	outFile, err := os.CreateTemp(filepath.Dir(zipPath), ".cmdr-zip-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary ZIP: %w", err)
	}
	tmpPath := outFile.Name()
	defer func() {
		if err := os.Remove(tmpPath); err != nil && !os.IsNotExist(err) {
			retErr = joinCleanupError(retErr, fmt.Errorf("remove temporary ZIP: %w", err))
		}
	}()

	zipWriter := zip.NewWriter(outFile)
	walkErr := filepath.Walk(folderPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if isSymlinkOrReparsePoint(info) {
			return fmt.Errorf("refusing to archive symlink or reparse point: %s", path)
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
		return closeErr
	})
	if walkErr != nil {
		_ = zipWriter.Close()
		_ = outFile.Close()
		return fmt.Errorf("create ZIP: %w", walkErr)
	}
	if err := zipWriter.Close(); err != nil {
		_ = outFile.Close()
		return fmt.Errorf("close ZIP writer: %w", err)
	}
	if err := outFile.Sync(); err != nil {
		_ = outFile.Close()
		return fmt.Errorf("sync temporary ZIP: %w", err)
	}
	if err := outFile.Close(); err != nil {
		return fmt.Errorf("close temporary ZIP: %w", err)
	}
	if overwrite {
		err = replaceEncryptedFile(tmpPath, zipPath)
	} else {
		err = publishNewEncryptedFile(tmpPath, zipPath)
	}
	if err != nil {
		return fmt.Errorf("publish ZIP %s: %w", zipPath, err)
	}
	return nil
}
