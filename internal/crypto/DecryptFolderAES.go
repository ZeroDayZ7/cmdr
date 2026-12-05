package crypto

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func DecryptFolderAES(encZipPath string, key []byte, outDir string) (retErr error) {
	absOutDir, err := filepath.Abs(outDir)
	if err != nil {
		return fmt.Errorf("resolve output directory: %w", err)
	}
	if err := os.MkdirAll(absOutDir, 0o700); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	absOutDir, err = filepath.EvalSymlinks(absOutDir)
	if err != nil {
		return fmt.Errorf("resolve output directory: %w", err)
	}

	tmpZip, err := os.CreateTemp(filepath.Dir(encZipPath), ".cmdr-decrypt-*.tmpzip")
	if err != nil {
		return fmt.Errorf("create temporary plaintext ZIP: %w", err)
	}
	tmpZipPath := tmpZip.Name()
	if err := tmpZip.Chmod(0o600); err != nil {
		_ = tmpZip.Close()
		_ = os.Remove(tmpZipPath)
		return fmt.Errorf("set temporary ZIP permissions: %w", err)
	}
	if err := tmpZip.Close(); err != nil {
		_ = os.Remove(tmpZipPath)
		return fmt.Errorf("close temporary plaintext ZIP: %w", err)
	}
	defer func() {
		if err := os.Remove(tmpZipPath); err != nil && !os.IsNotExist(err) && retErr == nil {
			retErr = fmt.Errorf("remove temporary ZIP: %w", err)
		}
	}()

	if err := DecryptFileAES(encZipPath, key, tmpZipPath); err != nil {
		return fmt.Errorf("failed to decrypt zip: %w", err)
	}
	return ExtractFolderZip(tmpZipPath, absOutDir)
}

const (
	maxZipEntries    = 10000
	maxZipFileBytes  = 1 << 30
	maxZipTotalBytes = 4 << 30
)

func ExtractFolderZip(zipPath, outDir string) (retErr error) {
	absOutDir, err := filepath.Abs(outDir)
	if err != nil {
		return fmt.Errorf("resolve output directory: %w", err)
	}
	absOutDir, err = filepath.EvalSymlinks(absOutDir)
	if err != nil {
		return fmt.Errorf("resolve output directory: %w", err)
	}

	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open ZIP archive: %w", err)
	}
	defer func() {
		if err := r.Close(); err != nil && retErr == nil {
			retErr = fmt.Errorf("close ZIP reader: %w", err)
		}
	}()

	if len(r.File) > maxZipEntries {
		return fmt.Errorf("ZIP entry count exceeds limit: %d", len(r.File))
	}

	totalSize := int64(0)
	for _, f := range r.File {
		totalSize += int64(f.UncompressedSize64)
		if totalSize > maxZipTotalBytes {
			return fmt.Errorf("ZIP total extracted size exceeds limit")
		}
		if err := validateZipEntry(absOutDir, f); err != nil {
			return err
		}
	}

	for _, f := range r.File {
		if err := extractZipEntry(absOutDir, f); err != nil {
			return fmt.Errorf("error extracting %s: %w", f.Name, err)
		}
	}
	return nil
}

func validateZipEntry(outDir string, f *zip.File) error {
	name := strings.ReplaceAll(f.Name, "\\", "/")
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "\x00") {
		return fmt.Errorf("unsafe ZIP entry path: %s", f.Name)
	}
	if strings.Contains(name, ":") {
		return fmt.Errorf("unsafe ZIP entry path: %s", f.Name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return fmt.Errorf("unsafe ZIP entry path: %s", f.Name)
		}
	}
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || clean == ".." || filepath.IsAbs(clean) || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("unsafe ZIP entry path: %s", f.Name)
	}
	full := filepath.Join(outDir, clean)
	rel, err := filepath.Rel(outDir, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("unsafe ZIP entry path: %s", f.Name)
	}
	if f.FileInfo().Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("symlinks are not allowed in ZIP entries: %s", f.Name)
	}
	if f.FileInfo().IsDir() {
		return nil
	}
	if !f.FileInfo().Mode().IsRegular() {
		return fmt.Errorf("unsupported ZIP entry type: %s", f.Name)
	}
	if f.UncompressedSize64 > maxZipFileBytes {
		return fmt.Errorf("ZIP entry exceeds size limit: %s", f.Name)
	}
	return nil
}

func extractZipEntry(outDir string, f *zip.File) (retErr error) {
	name := strings.ReplaceAll(f.Name, "\\", "/")
	full := filepath.Join(outDir, filepath.FromSlash(filepath.Clean(name)))

	if f.FileInfo().IsDir() {
		if err := secureMkdirAll(outDir, full); err != nil {
			return err
		}
		return nil
	}

	if err := secureMkdirAll(outDir, filepath.Dir(full)); err != nil {
		return err
	}
	if info, err := os.Lstat(full); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to overwrite symlink: %s", f.Name)
		}
		if info.IsDir() {
			return fmt.Errorf("file/directory conflict: %s", f.Name)
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	r, err := f.Open()
	if err != nil {
		return fmt.Errorf("open ZIP entry: %w", err)
	}
	defer func() {
		if err := r.Close(); err != nil && retErr == nil {
			retErr = fmt.Errorf("close ZIP entry: %w", err)
		}
	}()

	tmp, err := os.CreateTemp(filepath.Dir(full), ".cmdr-extract-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary extracted file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		if err := os.Remove(tmpPath); err != nil && !os.IsNotExist(err) && retErr == nil {
			retErr = fmt.Errorf("remove temporary extracted file: %w", err)
		}
	}()

	limit := io.LimitReader(r, int64(f.UncompressedSize64)+1)
	written, err := io.Copy(tmp, limit)
	if err != nil {
		return fmt.Errorf("copy ZIP entry: %w", err)
	}
	if written != int64(f.UncompressedSize64) {
		return fmt.Errorf("ZIP entry size mismatch: %s", f.Name)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("sync extracted file: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		return fmt.Errorf("set extracted file permissions: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close extracted file: %w", err)
	}
	if err := replaceEncryptedFile(tmpPath, full); err != nil {
		return fmt.Errorf("publish extracted file: %w", err)
	}
	return nil
}

func secureMkdirAll(outDir, target string) error {
	rel, err := filepath.Rel(outDir, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path escapes output directory")
	}
	current := outDir
	if rel == "." {
		return nil
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == "" || part == "." {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return fmt.Errorf("unsafe existing path component: %s", current)
			}
			continue
		}
		if !os.IsNotExist(err) {
			return err
		}
		if err := os.Mkdir(current, 0o700); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}
	}
	return nil
}
