package system

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"time"
)

type Report struct {
	SchemaVersion string      `json:"schema_version"`
	GeneratedAt   string      `json:"generated_at"`
	Platform      string      `json:"platform"`
	Scan          ScanInfo    `json:"scan"`
	Summary       Summary     `json:"summary"`
	Entries       []Entry     `json:"entries"`
	Errors        []ScanError `json:"errors"`
}

// WriteJSON streams Entry values into the entries array and keeps only scan
// errors in memory. Ordinary files are never retained by the report writer.
func WriteJSON(ctx context.Context, w io.Writer, root string, exclusions *Exclusions) (Result, error) {
	absoluteRoot, err := filepath.Abs(filepath.Clean(root))
	if err != nil {
		return Result{}, fmt.Errorf("resolve report root %q: %w", root, err)
	}

	started := time.Now().UTC()
	errorsList := make([]ScanError, 0)
	firstEntry := true

	if _, err := fmt.Fprintf(w,
		"{\n  \"schema_version\": %q,\n  \"generated_at\": %q,\n  \"platform\": %q,\n  \"entries\": [",
		SchemaVersion, started.Format(time.RFC3339Nano), runtime.GOOS+"/"+runtime.GOARCH); err != nil {
		return Result{}, fmt.Errorf("write JSON report header: %w", err)
	}

	options := Options{
		Root:       absoluteRoot,
		Exclusions: exclusions,
		OnEntry: func(entry Entry) error {
			data, err := json.Marshal(entry)
			if err != nil {
				return fmt.Errorf("marshal scan entry: %w", err)
			}
			if !firstEntry {
				if _, err := io.WriteString(w, ",\n"); err != nil {
					return fmt.Errorf("write JSON entry separator: %w", err)
				}
			}
			if _, err := w.Write(data); err != nil {
				return fmt.Errorf("write JSON entry: %w", err)
			}
			firstEntry = false
			return nil
		},
		OnError: func(scanErr ScanError) error {
			errorsList, _ = appendDetailedError(errorsList, scanErr)
			return nil
		},
	}

	result, scanErr := Scan(ctx, options)
	if scanErr != nil && scanErr != context.Canceled && len(errorsList) == 0 && result.Summary.ErrorsCount == 0 {
		errorsList, _ = appendDetailedError(errorsList, ScanError{
			Type:    ErrorRootDirectory,
			Path:    absoluteRoot,
			Message: scanErr.Error(),
		})
		result.Summary.ErrorsCount = 1
	}
	if result.Summary.ErrorsCount > DetailedErrorLimit {
		result.Summary.DetailsLimitHit = true
	}
	finished := time.Now().UTC()

	if _, err := io.WriteString(w, "]"); err != nil {
		return result, fmt.Errorf("close JSON entries array: %w", err)
	}

	scanObject, err := json.Marshal(ScanInfo{
		Root:       absoluteRoot,
		StartedAt:  started.Format(time.RFC3339Nano),
		FinishedAt: finished.Format(time.RFC3339Nano),
		Duration:   finished.Sub(started).Round(time.Millisecond).String(),
	})
	if err != nil {
		return result, fmt.Errorf("marshal scan information: %w", err)
	}
	summaryObject, err := json.Marshal(result.Summary)
	if err != nil {
		return result, fmt.Errorf("marshal scan summary: %w", err)
	}
	errorsObject, err := json.Marshal(errorsList)
	if err != nil {
		return result, fmt.Errorf("marshal scan errors: %w", err)
	}

	if _, err := fmt.Fprintf(w, ",\n  \"scan\": %s,\n  \"summary\": %s,\n  \"errors\": %s\n}\n",
		scanObject, summaryObject, errorsObject); err != nil {
		return result, fmt.Errorf("finish JSON report: %w", err)
	}

	return result, scanErr
}

// WriteText writes only aggregate scan data and never lists individual entries.
func WriteText(w io.Writer, root string, result Result, started, finished time.Time) error {
	if _, err := fmt.Fprintf(w, "Scan location: %s\n", root); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Scan time: %s\n", finished.Sub(started).Round(time.Millisecond)); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Directories scanned: %d\n", result.Summary.DirectoriesScanned); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Files scanned: %d\n", result.Summary.FilesScanned); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Total size: %d bytes\n", result.Summary.TotalSize); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Skipped entries: %d\n", result.Summary.SkippedEntries); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Errors: %d\n", result.Summary.ErrorsCount); err != nil {
		return err
	}
	return nil
}

const DetailedErrorLimit = 100

// appendDetailedError keeps a bounded list of diagnostic details.
func appendDetailedError(errorsList []ScanError, scanErr ScanError) ([]ScanError, bool) {
	if len(errorsList) >= DetailedErrorLimit {
		return errorsList, false
	}
	return append(errorsList, scanErr), true
}
