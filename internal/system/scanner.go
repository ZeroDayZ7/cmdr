package system

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

type Result struct {
	Summary Summary
}

func Scan(ctx context.Context, options Options) (Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	root := filepath.Clean(options.Root)
	if root == "" {
		return Result{}, fmt.Errorf("scan root is empty")
	}
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return Result{}, fmt.Errorf("resolve scan root %q: %w", root, err)
	}

	rootInfo, err := os.Lstat(absoluteRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return Result{}, fmt.Errorf("scan root does not exist: %q", absoluteRoot)
		}
		return Result{}, fmt.Errorf("cannot access scan root %q: %w", absoluteRoot, err)
	}
	if !rootInfo.IsDir() {
		if rootInfo.Mode().IsRegular() {
			return Result{}, fmt.Errorf("scan root must be a directory: %q", absoluteRoot)
		}
		return Result{}, fmt.Errorf("scan root must be a directory: %q", absoluteRoot)
	}

	if isReparse, reparseType := platformReparse(absoluteRoot, rootInfo); isReparse {
		return Result{}, fmt.Errorf("scan root is a reparse point (%s) and will not be traversed: %q", reparseType, absoluteRoot)
	}

	if options.Exclusions == nil {
		options.Exclusions = NewExclusions(absoluteRoot)
	}

	result := Result{}
	emitError := func(scanErr ScanError) error {
		result.Summary.ErrorsCount++
		if options.OnError != nil {
			return options.OnError(scanErr)
		}
		return nil
	}

	walkErr := filepath.WalkDir(absoluteRoot, func(path string, dirEntry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}

		if walkErr != nil {
			if path == absoluteRoot {
				return fmt.Errorf("cannot read scan root %q: %w", absoluteRoot, walkErr)
			}
			if err := emitError(ScanError{
				Type:    ErrorReadDirectory,
				Path:    path,
				Message: walkErr.Error(),
			}); err != nil {
				return err
			}
			if dirEntry != nil && dirEntry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		isRoot := path == absoluteRoot
		if isRoot {
			// The explicitly selected root is not matched against ignore rules.
		} else if options.Exclusions.Match(path, dirEntry.IsDir()) {
			result.Summary.SkippedEntries++
			if options.OnSkip != nil {
				if err := options.OnSkip(path, dirEntry.IsDir()); err != nil {
					return err
				}
			}
			if dirEntry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		info, infoErr := dirEntry.Info()
		if infoErr != nil {
			entry := baseUnknownEntry(absoluteRoot, path)
			entry.Mode = dirEntry.Type().String()
			if options.OnEntry != nil {
				if err := options.OnEntry(entry); err != nil {
					return err
				}
			}
			if err := emitError(ScanError{
				Type:    ErrorMetadata,
				Path:    path,
				Message: infoErr.Error(),
			}); err != nil {
				return err
			}
			return nil
		}

		entry := EntryFromInfo(absoluteRoot, path, info)
		isReparse, reparseType := platformReparse(path, info)
		if isReparse {
			entry = classifyReparseEntry(entry, reparseType)
		} else {
			entry = applyNativeMetadata(entry, platformNativeMetadata(path, info))
		}

		if options.OnEntry != nil {
			if err := options.OnEntry(entry); err != nil {
				return err
			}
		}

		switch entry.Type {
		case EntryDirectory:
			result.Summary.DirectoriesScanned++
		case EntryFile:
			result.Summary.FilesScanned++
			result.Summary.TotalSize += entry.Size
		}

		if isReparse {
			result.Summary.SkippedEntries++
			if options.OnSkip != nil {
				if err := options.OnSkip(path, dirEntry.IsDir() || info.IsDir()); err != nil {
					return err
				}
			}
			if dirEntry.IsDir() || info.IsDir() {
				return filepath.SkipDir
			}
		}
		return nil
	})

	if walkErr != nil {
		if errors.Is(walkErr, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
			_ = emitError(ScanError{Type: ErrorCanceled, Path: absoluteRoot, Message: "scan canceled"})
			return result, context.Canceled
		}
		if errors.Is(walkErr, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			_ = emitError(ScanError{Type: ErrorCanceled, Path: absoluteRoot, Message: "scan deadline exceeded"})
			return result, context.DeadlineExceeded
		}
		return result, walkErr
	}
	return result, nil
}

func classifyReparseEntry(entry Entry, reparseType string) Entry {
	if reparseType == "symlink" {
		entry.Type = EntrySymlink
	} else {
		entry.Type = EntryReparsePoint
	}
	entry.IsReparsePoint = true
	entry.ReparseType = reparseType
	return entry
}
