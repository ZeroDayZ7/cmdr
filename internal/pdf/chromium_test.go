package pdf

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateFile(t *testing.T) {
	valid := filepath.Join(t.TempDir(), "valid.pdf")
	if err := os.WriteFile(valid, []byte("%PDF-1.7\n% payload\n%%EOF"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateFile(valid); err != nil {
		t.Fatal(err)
	}

	invalid := filepath.Join(t.TempDir(), "invalid.pdf")
	if err := os.WriteFile(invalid, []byte("not a pdf"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateFile(invalid); err == nil {
		t.Fatal("invalid PDF was accepted")
	}
}
