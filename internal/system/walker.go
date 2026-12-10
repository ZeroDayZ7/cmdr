package system

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/zerodayz7/cmdr/internal/system/platform"
)

func platformReparse(path string, info fs.FileInfo) (bool, string) {
	return platform.DetectReparsePoint(path, info)
}

func EntryFromInfo(root, path string, info fs.FileInfo) Entry {
	entry := baseEntry(root, path, info)
	if info.Mode()&os.ModeSymlink != 0 {
		entry.Type = EntrySymlink
	} else if info.IsDir() {
		entry.Type = EntryDirectory
	} else if info.Mode().IsRegular() {
		entry.Type = EntryFile
		size := info.Size()
		if size > 0 {
			entry.Size = size
		}
	} else {
		entry.Type = EntryUnknown
	}
	return entry
}

func baseEntry(root, path string, info fs.FileInfo) Entry {
	entry := baseUnknownEntry(root, path)
	modified := info.ModTime()
	if !modified.IsZero() {
		entry.ModifiedAt = &modified
	}
	entry.Mode = info.Mode().String()
	if info.Mode().IsRegular() {
		entry.Size = info.Size()
	}
	return entry
}

func baseUnknownEntry(root, path string) Entry {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		relative = path
	}
	if relative == "" {
		relative = "."
	}
	return Entry{
		Path:         filepath.Clean(path),
		RelativePath: filepath.ToSlash(relative),
		Name:         filepath.Base(path),
		Type:         EntryUnknown,
	}
}
