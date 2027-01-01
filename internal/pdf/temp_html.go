package pdf

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// WithTempHTML writes a temporary HTML document, passes its path to consume, and removes it on
// every return path. Creation, write, close, consume, and cleanup errors are returned to the caller.
func WithTempHTML(dir, pattern string, content []byte, consume func(string) error) (resultErr error) {
	if consume == nil {
		return errors.New("temporary HTML consumer is required")
	}
	file, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return fmt.Errorf("create temporary HTML file: %w", err)
	}
	path := file.Name()
	defer func() {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			resultErr = errors.Join(resultErr, fmt.Errorf("remove temporary HTML file %s: %w", path, err))
		}
	}()

	written, writeErr := file.Write(content)
	if writeErr == nil && written != len(content) {
		writeErr = io.ErrShortWrite
	}
	if writeErr != nil {
		closeErr := file.Close()
		return errors.Join(fmt.Errorf("write temporary HTML file: %w", writeErr), closeErr)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close temporary HTML file: %w", err)
	}
	return consume(path)
}
