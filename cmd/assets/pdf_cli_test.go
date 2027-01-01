package assets

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var pdfPageObjectPattern = regexp.MustCompile(`/Type\s*/Page\b`)

func writePDFCommandImage(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	imageData := image.NewNRGBA(image.Rect(0, 0, 4, 6))
	imageData.SetNRGBA(1, 2, color.NRGBA{R: 20, G: 80, B: 140, A: 255})
	if err := png.Encode(file, imageData); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func executeAssetsPDF(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := NewPDFCmd()
	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetErr(&output)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return output.String(), err
}

func TestAssetsPDFCommandRequiresExistingNonEmptyDirectory(t *testing.T) {
	if _, err := NewPDFCmd().ExecuteC(); err == nil {
		t.Fatal("assets pdf accepted a missing directory argument")
	}
	if _, err := executeAssetsPDF(t, filepath.Join(t.TempDir(), "missing")); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("missing directory error = %v", err)
	}
	if _, err := executeAssetsPDF(t, t.TempDir()); err == nil || !strings.Contains(err.Error(), "no supported images") {
		t.Fatalf("empty directory error = %v", err)
	}
}

func TestAssetsPDFCommandRecursiveControlsImageCollection(t *testing.T) {
	dir := t.TempDir()
	writePDFCommandImage(t, filepath.Join(dir, "001.png"))
	writePDFCommandImage(t, filepath.Join(dir, "nested", "002.png"))

	nonRecursiveOutput := filepath.Join(dir, "non-recursive.pdf")
	out, err := executeAssetsPDF(t, dir, "--output", nonRecursiveOutput)
	if err != nil {
		t.Fatalf("non-recursive command failed: %v\n%s", err, out)
	}
	data, err := os.ReadFile(nonRecursiveOutput)
	if err != nil {
		t.Fatal(err)
	}
	if pages := len(pdfPageObjectPattern.FindAll(data, -1)); pages != 1 {
		t.Fatalf("non-recursive PDF pages=%d, want 1", pages)
	}

	recursiveOutput := filepath.Join(dir, "recursive.pdf")
	out, err = executeAssetsPDF(t, dir, "--recursive", "--output", recursiveOutput)
	if err != nil {
		t.Fatalf("recursive command failed: %v\n%s", err, out)
	}
	data, err = os.ReadFile(recursiveOutput)
	if err != nil {
		t.Fatal(err)
	}
	if pages := len(pdfPageObjectPattern.FindAll(data, -1)); pages != 2 {
		t.Fatalf("recursive PDF pages=%d, want 2", pages)
	}
}

func TestAssetsPDFCommandPresetAndInvalidMaxSize(t *testing.T) {
	dir := t.TempDir()
	writePDFCommandImage(t, filepath.Join(dir, "001.png"))
	output := filepath.Join(t.TempDir(), "balanced-output.pdf")
	out, err := executeAssetsPDF(t, dir, "--preset", "balanced", "--output", output)
	if err != nil {
		t.Fatalf("valid preset command failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Preset: Balanced") {
		t.Fatalf("command did not report selected preset: %s", out)
	}
	if _, err := os.Stat(output); err != nil {
		t.Fatalf("--output path was not honored: %v", err)
	}

	if _, err := executeAssetsPDF(t, dir, "--max-size", "not-a-size", "--output", filepath.Join(t.TempDir(), "invalid.pdf")); err == nil || !strings.Contains(err.Error(), "invalid max size") {
		t.Fatalf("invalid --max-size error = %v", err)
	}
}

func TestAssetsPDFCommandForceControlsOutputCollision(t *testing.T) {
	dir := t.TempDir()
	writePDFCommandImage(t, filepath.Join(dir, "001.png"))
	output := filepath.Join(dir, "chosen-name.pdf")
	if err := os.WriteFile(output, []byte("preserve existing result"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := executeAssetsPDF(t, dir, "--output", output); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("collision without --force = %v", err)
	}
	previous, err := os.ReadFile(output)
	if err != nil || string(previous) != "preserve existing result" {
		t.Fatalf("existing output was changed after collision: %q, %v", previous, err)
	}
	out, err := executeAssetsPDF(t, dir, "--output", output, "--force")
	if err != nil {
		t.Fatalf("--force did not replace the output: %v\n%s", err, out)
	}
	generated, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(generated, previous) || !bytes.HasPrefix(generated, []byte("%PDF-")) {
		t.Fatal("--force did not publish a PDF at the requested output path")
	}
}

func TestAssetsPDFCommandReturnsGeneratorImageError(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "001-broken.png"), []byte("not a PNG"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := executeAssetsPDF(t, dir)
	if err == nil || !strings.Contains(err.Error(), "decode image 001-broken.png") {
		t.Fatalf("generator error was not propagated through CLI: %v", err)
	}
}
