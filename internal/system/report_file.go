package system

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// WriteJSONFile writes through a same-directory temporary file and publishes it
// atomically after the JSON document and temporary file close successfully.
func WriteJSONFile(ctx context.Context, root, output string, exclusions *Exclusions) (Result, error) {
	return writeJSONFile(ctx, root, output, exclusions, replaceReportFile)
}

func writeJSONFile(ctx context.Context, root, output string, exclusions *Exclusions, replace func(string, string) error) (Result, error) {
	absoluteOutput, err := filepath.Abs(filepath.Clean(output))
	if err != nil {
		return Result{}, fmt.Errorf("resolve report output %q: %w", output, err)
	}

	dir := filepath.Dir(absoluteOutput)
	tmp, err := os.CreateTemp(dir, ".cmdr-report-*"+filepath.Ext(absoluteOutput))
	if err != nil {
		return Result{}, fmt.Errorf("create temporary JSON report in %q: %w", dir, err)
	}
	tmpPath := tmp.Name()
	published := false
	defer func() {
		if !published {
			_ = os.Remove(tmpPath)
		}
	}()

	if exclusions == nil {
		exclusions = NewExclusions(filepath.Clean(root))
	}
	// Exclude both the final and temporary paths by absolute normalized paths.
	exclusions.AddPattern(absoluteOutput)
	exclusions.AddPattern(tmpPath)

	result, scanErr := WriteJSON(ctx, tmp, root, exclusions)
	closeErr := tmp.Close()
	if scanErr != nil && closeErr != nil {
		return result, fmt.Errorf("%w; close temporary JSON report %q: %v", scanErr, tmpPath, closeErr)
	}
	if scanErr != nil {
		return result, scanErr
	}
	if closeErr != nil {
		return result, fmt.Errorf("close temporary JSON report %q: %w", tmpPath, closeErr)
	}
	if err := replace(tmpPath, absoluteOutput); err != nil {
		return result, fmt.Errorf("publish JSON report %q: %w", absoluteOutput, err)
	}
	published = true
	return result, nil
}
