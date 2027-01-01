package pdfconnection

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	fpdf "github.com/go-pdf/fpdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func writeTestPDF(t *testing.T, path string, width, height float64, texts []string) {
	t.Helper()
	pdf := fpdf.NewCustom(&fpdf.InitType{UnitStr: "pt", Size: fpdf.SizeType{Wd: width, Ht: height}})
	for _, text := range texts {
		pdf.AddPage()
		pdf.SetFont("Helvetica", "", 12)
		pdf.SetXY(20, 20)
		pdf.CellFormat(width-40, 20, text, "", 0, "", false, 0, "")
	}
	if err := pdf.OutputFileAndClose(path); err != nil {
		t.Fatal(err)
	}
}

func writeConfig(t *testing.T, dir, output string, files []string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("extension: pdf\noutput: ")
	b.WriteString(output)
	b.WriteString("\nfiles:\n")
	for _, file := range files {
		b.WriteString("  - \"")
		b.WriteString(file)
		b.WriteString("\"\n")
	}
	path := filepath.Join(dir, "connection.yaml")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInitCreatesDefaultConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "connection.yaml")
	got, err := Init(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if got != path {
		t.Fatalf("init path=%q, want %q", got, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"extension: pdf", "output: combined.pdf", `- "00"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("config missing %q", want)
		}
	}
	if _, err := Init(path, false); err == nil {
		t.Fatal("existing config was overwritten without --force")
	}
}

func TestBuildTwoAndThreePDFs(t *testing.T) {
	for _, count := range []int{2, 3} {
		dir := t.TempDir()
		files := make([]string, count)
		for i := range count {
			name := string(rune('A' + i))
			files[i] = name
			writeTestPDF(t, filepath.Join(dir, name+".pdf"), 612, 792, []string{name + "-page"})
		}
		config := writeConfig(t, dir, "combined.pdf", files)
		result, err := Build(config, false)
		if err != nil {
			t.Fatal(err)
		}
		pages, err := api.PageCountFile(result.OutputPath)
		if err != nil {
			t.Fatal(err)
		}
		if pages != count {
			t.Fatalf("merged pages=%d, want %d", pages, count)
		}
		if err := api.ValidateFile(result.OutputPath, model.NewDefaultConfiguration()); err != nil {
			t.Fatalf("merged PDF invalid: %v", err)
		}
	}
}

func TestBuildPreservesYAMLOrderAndMixedPageSizes(t *testing.T) {
	dir := t.TempDir()
	writeTestPDF(t, filepath.Join(dir, "03.pdf"), 612, 792, []string{"third"})
	writeTestPDF(t, filepath.Join(dir, "01.pdf"), 595, 842, []string{"first"})
	writeTestPDF(t, filepath.Join(dir, "02.pdf"), 792, 612, []string{"second-a", "second-b"})
	config := writeConfig(t, dir, "ordered.pdf", []string{"01", "02", "03"})
	result, err := Build(config, false)
	if err != nil {
		t.Fatal(err)
	}
	if result.OutputPages != 4 {
		t.Fatalf("output pages=%d, want 4", result.OutputPages)
	}
	if len(result.InputPages) != 3 || result.InputPages[0] != 1 || result.InputPages[1] != 2 || result.InputPages[2] != 1 {
		t.Fatalf("input page counts=%v", result.InputPages)
	}
}

func TestBuildValidationErrors(t *testing.T) {
	dir := t.TempDir()
	missingConfig := filepath.Join(dir, "missing.yaml")
	if _, err := Build(missingConfig, false); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("missing config error=%v", err)
	}

	missingInput := writeConfig(t, dir, "out.pdf", []string{"missing"})
	if _, err := Build(missingInput, false); err == nil || !strings.Contains(err.Error(), "missing.pdf") {
		t.Fatalf("missing input error=%v", err)
	}

	badInput := filepath.Join(dir, "bad.pdf")
	if err := os.WriteFile(badInput, []byte("not a pdf"), 0o600); err != nil {
		t.Fatal(err)
	}
	badConfig := writeConfig(t, dir, "out.pdf", []string{"bad"})
	if _, err := Build(badConfig, false); err == nil || !strings.Contains(err.Error(), "invalid PDF") {
		t.Fatalf("invalid PDF error=%v", err)
	}

	if err := os.WriteFile(filepath.Join(dir, "bad.yaml"), []byte("files: ["), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(filepath.Join(dir, "bad.yaml"), false); err == nil || !strings.Contains(err.Error(), "invalid YAML") {
		t.Fatalf("invalid YAML error=%v", err)
	}

	emptyConfig := writeConfig(t, dir, "out.pdf", nil)
	if _, err := Build(emptyConfig, false); err == nil || !strings.Contains(err.Error(), "files") {
		t.Fatalf("empty files error=%v", err)
	}
}

func TestBuildDoesNotOverwriteAndUsesRelativePaths(t *testing.T) {
	dir := t.TempDir()
	writeTestPDF(t, filepath.Join(dir, "one.pdf"), 612, 792, []string{"one"})
	config := writeConfig(t, dir, "nested/result.pdf", []string{"one"})
	result, err := Build(config, false)
	if err != nil {
		t.Fatal(err)
	}
	if result.OutputPath != filepath.Join(dir, "nested", "result.pdf") {
		t.Fatalf("relative output=%q", result.OutputPath)
	}
	if _, err := Build(config, false); err == nil || !strings.Contains(err.Error(), "use --force") {
		t.Fatalf("existing output error=%v", err)
	}
	if _, err := Build(config, true); err != nil {
		t.Fatal(err)
	}
}
