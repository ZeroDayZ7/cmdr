package book

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateCheckAndPreviewCommands(t *testing.T) {
	parent := t.TempDir()
	var output bytes.Buffer
	cmd := NewBookCmd()
	cmd.SetOut(&output)
	cmd.SetErr(&output)
	cmd.SetArgs([]string{"create", "sample-book", "--title", "Sample Book", "--author", "Test", "--template", "minimal", "--dir", parent})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(parent, "sample-book")
	output.Reset()
	cmd = NewBookCmd()
	cmd.SetOut(&output)
	cmd.SetErr(&output)
	cmd.SetArgs([]string{"check", project})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Book project is valid") {
		t.Fatalf("unexpected check output: %s", output.String())
	}
	output.Reset()
	cmd = NewBookCmd()
	cmd.SetOut(&output)
	cmd.SetErr(&output)
	cmd.SetArgs([]string{"preview", project})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	previewPath := filepath.Join(project, "output", "preview.html")
	if _, err := os.Stat(previewPath); err != nil {
		t.Fatalf("preview was not generated: %v", err)
	}
	if !strings.Contains(output.String(), "HTML preview generated") {
		t.Fatalf("unexpected preview output: %s", output.String())
	}
}
