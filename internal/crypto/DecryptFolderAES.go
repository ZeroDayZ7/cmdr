package crypto

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func DecryptFolderAES(encZipPath string, key []byte, outDir string) (retErr error) {
	return DecryptFolderAESWithOverwrite(encZipPath, key, outDir, false)
}

func DecryptFolderAESWithOverwrite(encZipPath string, key []byte, outDir string, overwrite bool) (retErr error) {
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

	if err := DecryptFileAESWithOverwrite(encZipPath, key, tmpZipPath, true); err != nil {
		return fmt.Errorf("failed to decrypt zip: %w", err)
	}
	return ExtractFolderZipWithOverwrite(tmpZipPath, absOutDir, overwrite)
}

const (
	maxZipEntries    = 10000
	maxZipFileBytes  = 1 << 30
	maxZipTotalBytes = 4 << 30
)

func ExtractFolderZip(zipPath, outDir string) (retErr error) {
	return ExtractFolderZipWithOverwrite(zipPath, outDir, false)
}

type zipExtractionTarget struct {
	file *zip.File
	path string
	dir  bool
}

type publishedZipFile struct {
	path    string
	backup  string
	existed bool
}

func ExtractFolderZipWithOverwrite(zipPath, outDir string, overwrite bool) (retErr error) {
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
	}
	targets, err := planZipExtraction(absOutDir, r.File, overwrite)
	if err != nil {
		return err
	}
	createdDirs, err := planNewZipDirectories(absOutDir, targets)
	if err != nil {
		return err
	}
	stageDir, err := os.MkdirTemp(absOutDir, ".cmdr-extract-stage-*")
	if err != nil {
		return fmt.Errorf("create ZIP staging directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(stageDir); err != nil && retErr == nil {
			retErr = fmt.Errorf("remove ZIP staging directory: %w", err)
		}
	}()
	stageName := filepath.Base(stageDir)
	for _, target := range targets {
		first := strings.Split(filepath.ToSlash(target.path), "/")[0]
		if strings.EqualFold(first, stageName) {
			return fmt.Errorf("ZIP entry uses reserved staging path: %s", target.file.Name)
		}
		if err := extractZipEntry(stageDir, target.file); err != nil {
			return fmt.Errorf("stage ZIP entry %s: %w", target.file.Name, err)
		}
	}

	published := make([]publishedZipFile, 0, len(targets))
	rollback := func(cause error) error {
		var rollbackErr error
		for i := len(published) - 1; i >= 0; i-- {
			item := published[i]
			if item.existed {
				if err := restoreBackup(item.path, item.backup); err != nil {
					rollbackErr = errors.Join(rollbackErr, fmt.Errorf("restore %s: %w", item.path, err))
				}
			} else if err := os.Remove(item.path); err != nil && !os.IsNotExist(err) {
				rollbackErr = errors.Join(rollbackErr, fmt.Errorf("remove published %s: %w", item.path, err))
			}
		}
		for _, dir := range createdDirs {
			if err := os.Remove(dir); err != nil && !os.IsNotExist(err) {
				rollbackErr = errors.Join(rollbackErr, fmt.Errorf("remove created directory %s: %w", dir, err))
			}
		}
		if rollbackErr != nil {
			return errors.Join(fmt.Errorf("ZIP publication failed: %w", cause), fmt.Errorf("rollback partially published files: %w", rollbackErr))
		}
		return fmt.Errorf("ZIP publication failed; published files and new empty directories were rolled back: %w", cause)
	}

	for _, target := range targets {
		if target.dir {
			if err := secureMkdirAll(absOutDir, filepath.Join(absOutDir, target.path)); err != nil {
				return rollback(err)
			}
			continue
		}
		full := filepath.Join(absOutDir, target.path)
		if err := secureMkdirAll(absOutDir, filepath.Dir(full)); err != nil {
			return rollback(err)
		}
		backup, existed, err := backupExistingFile(full)
		if err != nil {
			if !overwrite && os.IsNotExist(err) {
				// No prior file: the atomic no-replace publisher handles races.
			} else {
				return rollback(err)
			}
		}
		stagedPath := filepath.Join(stageDir, target.path)
		if overwrite {
			err = replaceEncryptedFile(stagedPath, full)
		} else {
			err = publishNewEncryptedFile(stagedPath, full)
		}
		if err != nil {
			if existed {
				_ = os.Remove(backup)
			}
			return rollback(err)
		}
		published = append(published, publishedZipFile{path: full, backup: backup, existed: existed})
	}
	for _, item := range published {
		if item.existed {
			if err := os.Remove(item.backup); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("ZIP extracted successfully but could not remove backup %s: %w", item.backup, err)
			}
		}
	}
	return nil
}

func planNewZipDirectories(outDir string, targets []zipExtractionTarget) ([]string, error) {
	missing := make(map[string]struct{})
	for _, target := range targets {
		current := filepath.Join(outDir, target.path)
		if !target.dir {
			current = filepath.Dir(current)
		}
		for current != outDir && strings.HasPrefix(current, outDir+string(filepath.Separator)) {
			info, err := os.Lstat(current)
			if err == nil {
				if isSymlinkOrReparsePoint(info) || !info.IsDir() {
					return nil, fmt.Errorf("unsafe ZIP output directory: %s", current)
				}
				break
			}
			if !os.IsNotExist(err) {
				return nil, fmt.Errorf("inspect ZIP output directory %s: %w", current, err)
			}
			missing[current] = struct{}{}
			current = filepath.Dir(current)
		}
	}
	dirs := make([]string, 0, len(missing))
	for dir := range missing {
		dirs = append(dirs, dir)
	}
	slices.SortFunc(dirs, func(left, right string) int {
		return len(right) - len(left)
	})
	return dirs, nil
}

func planZipExtraction(outDir string, files []*zip.File, overwrite bool) ([]zipExtractionTarget, error) {
	targets := make([]zipExtractionTarget, 0, len(files))
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		if err := validateZipEntry(outDir, f); err != nil {
			return nil, err
		}
		name := strings.ReplaceAll(f.Name, "\\", "/")
		clean := filepath.Clean(filepath.FromSlash(name))
		key := strings.ToLower(filepath.ToSlash(clean))
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("duplicate or colliding ZIP entry path: %s", f.Name)
		}
		seen[key] = f.FileInfo().IsDir()
		targets = append(targets, zipExtractionTarget{file: f, path: clean, dir: f.FileInfo().IsDir()})
	}
	for _, target := range targets {
		for parent := filepath.Dir(target.path); parent != "."; parent = filepath.Dir(parent) {
			if isDir, exists := seen[strings.ToLower(filepath.ToSlash(parent))]; exists && !isDir {
				return nil, fmt.Errorf("ZIP file/directory path conflict: %s", target.file.Name)
			}
		}
		if !target.dir {
			prefix := strings.ToLower(filepath.ToSlash(target.path)) + "/"
			for candidate := range seen {
				if strings.HasPrefix(candidate, prefix) {
					return nil, fmt.Errorf("ZIP file/directory path conflict: %s", target.file.Name)
				}
			}
		}
		if err := validateExistingZipTarget(outDir, target, overwrite); err != nil {
			return nil, err
		}
	}
	return targets, nil
}

func validateExistingZipTarget(outDir string, target zipExtractionTarget, overwrite bool) error {
	full := filepath.Join(outDir, target.path)
	for parent := filepath.Dir(full); parent != outDir && strings.HasPrefix(parent, outDir+string(filepath.Separator)); parent = filepath.Dir(parent) {
		info, err := os.Lstat(parent)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if isSymlinkOrReparsePoint(info) || !info.IsDir() {
			return fmt.Errorf("unsafe existing ZIP parent path: %s", parent)
		}
	}
	info, err := os.Lstat(full)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if isSymlinkOrReparsePoint(info) {
		return fmt.Errorf("refusing to extract over symlink or reparse point: %s", full)
	}
	if target.dir {
		if !info.IsDir() {
			return fmt.Errorf("file/directory conflict: %s", full)
		}
		return nil
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing to replace non-regular ZIP destination: %s", full)
	}
	if !overwrite {
		return fmt.Errorf("ZIP destination already exists: %s", full)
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
	if slices.Contains(strings.Split(name, "/"), "..") {
		return fmt.Errorf("unsafe ZIP entry path: %s", f.Name)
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
		if isSymlinkOrReparsePoint(info) {
			return fmt.Errorf("refusing to overwrite symlink or reparse point: %s", f.Name)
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
	for part := range strings.SplitSeq(rel, string(filepath.Separator)) {
		if part == "" || part == "." {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err == nil {
			if isSymlinkOrReparsePoint(info) || !info.IsDir() {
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
