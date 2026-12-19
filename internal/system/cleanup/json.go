package cleanup

import (
	"encoding/json"
	"fmt"
	"io"
)

// WriteJSON serializes the cache report using its own schema, leaving the
// existing system scan JSON contract unchanged.
func WriteJSON(writer io.Writer, report ScanReport) error {
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return fmt.Errorf("write cache scan JSON: %w", err)
	}
	return nil
}
