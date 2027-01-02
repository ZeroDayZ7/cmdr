package pdfconnection

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	fpdf "github.com/go-pdf/fpdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func writeTestPDF(t *testing.T, path string, width, height float64, texts []string) {
	t.Helper()
	pdf := fpdf.NewCustom(&fpdf.InitType{UnitStr: "pt", Size: fpdf.SizeType{Wd: width, Ht: height}})
	for _, text := range texts {
		pdf.AddPage()
		pdf.Bookmark(text+" source section", 0, 20)
		pdf.Bookmark(text+" nested topic", 1, 40)
		pdf.SetFont("Helvetica", "", 12)
		pdf.SetXY(20, 20)
		pdf.CellFormat(width-40, 20, text, "", 0, "", false, 0, "")
	}
	if err := pdf.OutputFileAndClose(path); err != nil {
		t.Fatal(err)
	}
}

func writeRawConfig(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "connection.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readPDFBookmarks(t *testing.T, path string) []pdfcpu.Bookmark {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	bookmarks, bookmarkErr := api.Bookmarks(file, model.NewDefaultConfiguration())
	closeErr := file.Close()
	if bookmarkErr != nil {
		t.Fatal(bookmarkErr)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	return bookmarks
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
	for _, want := range []string{"extension: pdf", "output: combined.pdf", "name: Wprowadzenie", `file: "00"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("config missing %q", want)
		}
	}
	if _, err := Init(path, false); err == nil {
		t.Fatal("existing config was overwritten without --force")
	}
	if err := os.WriteFile(path, []byte("user configuration"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Init(path, true); err != nil {
		t.Fatalf("init --force did not replace the existing config: %v", err)
	}
	data, err = os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "name: Wprowadzenie") {
		t.Fatalf("init --force did not install the new template: err=%v data=%s", err, data)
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
	dimensions, err := api.PageDimsFile(result.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	wantDimensions := []struct{ width, height float64 }{{595, 842}, {792, 612}, {792, 612}, {612, 792}}
	if len(dimensions) != len(wantDimensions) {
		t.Fatalf("merged page dimensions=%v", dimensions)
	}
	for i, want := range wantDimensions {
		if dimensions[i].Width != want.width || dimensions[i].Height != want.height {
			t.Fatalf("page %d dimensions=%v, want %dx%d (YAML order mismatch)", i+1, dimensions[i], int(want.width), int(want.height))
		}
	}
}

func TestBuildNamedAndMixedEntriesPreserveOutlineHierarchyAndDestinations(t *testing.T) {
	dir := t.TempDir()
	writeTestPDF(t, filepath.Join(dir, "01.pdf"), 595, 842, []string{"first-page-1", "first-page-2"})
	writeTestPDF(t, filepath.Join(dir, "02.pdf"), 792, 612, []string{"second-page"})
	writeTestPDF(t, filepath.Join(dir, "03.pdf"), 612, 792, []string{"third-page"})
	longName := "Dokumentacja — Zażółć gęślą jaźń " + strings.Repeat("długa-nazwa-", 16)
	configData := fmt.Sprintf("extension: pdf\noutput: named.pdf\nfiles:\n  - name: %q\n    file: \"01\"\n  - file: \"02\"\n  - name: %q\n    file: \"03\"\n", "Wprowadzenie — Zażółć gęślą jaźń", longName)
	config := writeRawConfig(t, dir, configData)
	result, err := Build(config, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := api.ValidateFile(result.OutputPath, model.NewDefaultConfiguration()); err != nil {
		t.Fatalf("generated combined PDF is invalid: %v", err)
	}
	if result.OutputPages != 4 {
		t.Fatalf("output pages=%d, want 4", result.OutputPages)
	}

	bookmarks := readPDFBookmarks(t, result.OutputPath)
	if len(bookmarks) != 3 {
		t.Fatalf("top-level bookmarks=%d, want one per input document: %+v", len(bookmarks), bookmarks)
	}
	wantTitles := []string{"Wprowadzenie — Zażółć gęślą jaźń", "02.pdf", longName}
	wantPages := []int{1, 3, 4}
	wantChildCounts := []int{2, 1, 1}
	for i, bookmark := range bookmarks {
		if bookmark.Title != wantTitles[i] {
			t.Errorf("bookmark %d title=%q, want %q", i+1, bookmark.Title, wantTitles[i])
		}
		if bookmark.PageFrom != wantPages[i] {
			t.Errorf("bookmark %d page=%d, want %d", i+1, bookmark.PageFrom, wantPages[i])
		}
		if len(bookmark.Kids) != wantChildCounts[i] {
			t.Fatalf("bookmark %d source outline children=%d, want %d", i+1, len(bookmark.Kids), wantChildCounts[i])
		}
		for j, child := range bookmark.Kids {
			wantPage := wantPages[i] + j
			if child.PageFrom != wantPage || len(child.Kids) != 1 {
				t.Fatalf("bookmark %d child hierarchy/destination was not preserved: %+v", i+1, child)
			}
			if child.Kids[0].PageFrom != wantPage {
				t.Fatalf("bookmark %d nested destination=%d, want %d", i+1, child.Kids[0].PageFrom, wantPage)
			}
		}
	}

	dimensions, err := api.PageDimsFile(result.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	wantDimensions := []struct{ width, height float64 }{{595, 842}, {595, 842}, {792, 612}, {612, 792}}
	if len(dimensions) != len(wantDimensions) {
		t.Fatalf("merged page dimensions=%v", dimensions)
	}
	for i, want := range wantDimensions {
		if dimensions[i].Width != want.width || dimensions[i].Height != want.height {
			t.Fatalf("page %d dimensions=%v, want %dx%d", i+1, dimensions[i], int(want.width), int(want.height))
		}
	}
}

func TestBuildKeepsRepeatedFileEntries(t *testing.T) {
	dir := t.TempDir()
	writeTestPDF(t, filepath.Join(dir, "repeat.pdf"), 612, 792, []string{"repeat"})
	config := writeConfig(t, dir, "repeated.pdf", []string{"repeat", "repeat"})
	result, err := Build(config, false)
	if err != nil {
		t.Fatal(err)
	}
	if result.OutputPages != 2 || len(result.InputPaths) != 2 {
		t.Fatalf("repeated entry semantics changed: result=%+v", result)
	}
}

func TestLegacyScalarConfigKeepsExistingOutlineSemantics(t *testing.T) {
	dir := t.TempDir()
	writeTestPDF(t, filepath.Join(dir, "A.pdf"), 612, 792, []string{"A"})
	writeTestPDF(t, filepath.Join(dir, "B.pdf"), 612, 792, []string{"B"})
	config := writeConfig(t, dir, "legacy.pdf", []string{"A", "B"})
	result, err := Build(config, false)
	if err != nil {
		t.Fatal(err)
	}
	bookmarks := readPDFBookmarks(t, result.OutputPath)
	if len(bookmarks) != 2 || bookmarks[0].Title != "A.pdf" || bookmarks[1].Title != "B.pdf" {
		t.Fatalf("legacy scalar outline semantics changed: %+v", bookmarks)
	}
	for i, bookmark := range bookmarks {
		if bookmark.PageFrom != i+1 || len(bookmark.Kids) != 1 || bookmark.Kids[0].Title != string(rune('A'+i))+" source section" {
			t.Fatalf("legacy bookmark hierarchy/destination changed: %+v", bookmark)
		}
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

func TestBuildRejectsInvalidNamedEntries(t *testing.T) {
	dir := t.TempDir()
	writeTestPDF(t, filepath.Join(dir, "one.pdf"), 612, 792, []string{"one"})
	cases := map[string]string{
		"empty name":      "files:\n  - name: \"   \"\n    file: one\n",
		"missing file":    "files:\n  - name: Intro\n",
		"unknown field":   "files:\n  - name: Intro\n    file: one\n    title: Other\n",
		"duplicate field": "files:\n  - name: Intro\n    name: Duplicate\n    file: one\n",
		"null entry":      "files:\n  - null\n",
		"null name":       "files:\n  - name: null\n    file: one\n",
		"non-scalar file": "files:\n  - file: [one]\n",
		"missing input":   "files:\n  - name: Intro\n    file: absent\n",
	}
	for name, filesYAML := range cases {
		t.Run(name, func(t *testing.T) {
			content := "extension: pdf\noutput: out.pdf\n" + filesYAML
			config := writeRawConfig(t, t.TempDir(), content)
			if _, err := Build(config, false); err == nil {
				t.Fatalf("invalid %s entry was accepted", name)
			}
		})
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
