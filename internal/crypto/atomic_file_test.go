package crypto

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestAtomicEncryptedFileFailurePreservesExistingDataAndCleansTemp(t *testing.T) {
	for _, stage := range []string{"write", "publish"} {
		t.Run(stage, func(t *testing.T) {
			dir := t.TempDir()
			destination := filepath.Join(dir, "output.enc")
			if err := os.WriteFile(destination, []byte("old data"), 0o600); err != nil {
				t.Fatal(err)
			}
			wantErr := errors.New("simulated " + stage + " failure")
			write := func(file *os.File, data []byte) (int, error) {
				if stage == "write" {
					return 0, wantErr
				}
				return file.Write(data)
			}
			publish := func(src, dst string, replace bool) error {
				if stage == "publish" {
					return wantErr
				}
				return replaceEncryptedFile(src, dst)
			}
			err := writeEncryptedFileAtomicWith(destination, []byte("new data"), true, write, publish)
			if !errors.Is(err, wantErr) {
				t.Fatalf("operation error = %v, want %v", err, wantErr)
			}
			got, err := os.ReadFile(destination)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != "old data" {
				t.Fatalf("existing data changed: %q", got)
			}
			matches, err := filepath.Glob(filepath.Join(dir, ".cmdr-output-*.tmp"))
			if err != nil {
				t.Fatal(err)
			}
			if len(matches) != 0 {
				t.Fatalf("temporary files remain: %v", matches)
			}
		})
	}

	dir := t.TempDir()
	err := writeEncryptedFileAtomicWith(filepath.Join(dir, "short.enc"), []byte("expected"), false,
		func(*os.File, []byte) (int, error) { return 1, nil },
		func(string, string, bool) error { return nil },
	)
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write error = %v, want %v", err, io.ErrShortWrite)
	}
}
