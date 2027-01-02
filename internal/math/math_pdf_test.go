package math_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/zerodayz7/cmdr/internal/book"
	pdfengine "github.com/zerodayz7/cmdr/internal/pdf"
	"github.com/zerodayz7/cmdr/internal/quickpdf"
)

func chromiumForMathTest(t *testing.T) string {
	t.Helper()
	browser, err := pdfengine.FindBrowserWithConfig("", "")
	if err != nil {
		t.Skipf("real Chromium integration test requires Chrome/Edge/Brave/Chromium: %v", err)
	}
	return browser
}

func validateRenderedPDF(t *testing.T, path string) []byte {
	t.Helper()
	if err := api.ValidateFile(path, model.NewDefaultConfiguration()); err != nil {
		t.Fatalf("pdfcpu rejected generated PDF: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func extractPDFText(t *testing.T, path string) string {
	t.Helper()
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is required to inspect rendered PDF text")
	}
	output, err := exec.Command("pdftotext", "-layout", path, "-").Output()
	if err != nil {
		t.Fatalf("extract generated PDF text: %v", err)
	}
	return string(output)
}

func preservePDFForVisualCheck(t *testing.T, path, name string) {
	t.Helper()
	dir := os.Getenv("CMDR_MATH_PDF_ARTIFACT_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	source, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	target, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		_ = source.Close()
		t.Fatal(err)
	}
	_, copyErr := io.Copy(target, source)
	sourceCloseErr := source.Close()
	targetCloseErr := target.Close()
	if copyErr != nil {
		t.Fatal(copyErr)
	}
	if sourceCloseErr != nil {
		t.Fatal(sourceCloseErr)
	}
	if targetCloseErr != nil {
		t.Fatal(targetCloseErr)
	}
	if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}

func TestQuickMathPDFOfflineIntegration(t *testing.T) {
	browser := chromiumForMathTest(t)
	dir := t.TempDir()
	markdownPath := filepath.Join(dir, "math.md")
	source := "# Math PDF\n\n" +
		"Inline \\(a^2 + b^2 = c^2\\).\n\n" +
		"\\[ E = mc^2 \\]\n\n" +
		"\\[\\begin{aligned}x_i^2 + y_i^2 &= z_i^2\\\\\\sum_{i=1}^{n} i &= \\frac{n(n+1)}{2}\\end{aligned}\\]\n\n" +
		"Invalid formula: \\(\\frac{1}{\\).\n\n" +
		"\\[\\begin{matrix}a&b\\\\c&d\\end{matrix}\\quad \\int_0^1 x^2\\,dx\\quad \\alpha\\]\n\n" +
		"\\[\\begin{split}f(x) &= x^2 + 2x + 1 \\\\ &= (x+1)^2\\end{split}\\]\n\n" +
		"\\[\\begin{gathered}x = 1 \\\\ y = 2\\end{gathered}\\]\n\n" +
		"\\[\\begin{aligned}\n" + strings.Repeat("x_i + ", 18) + "x_{19} &= y \\\\\n" +
		"a &= b\n\\end{aligned}\\]\n"
	if err := os.WriteFile(markdownPath, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	htmlData, err := quickpdf.RenderMarkdownHTMLWithTheme(markdownPath, "technical")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(htmlData, []byte(`src="https://`)) || bytes.Contains(htmlData, []byte(`href="https://cdn`)) {
		t.Fatal("math HTML contains an external resource")
	}
	htmlPath := filepath.Join(dir, "math.html")
	pdfPath := filepath.Join(dir, "math.pdf")
	if err := os.WriteFile(htmlPath, htmlData, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	diagnostics, err := pdfengine.PrintHTMLWithMath(ctx, htmlPath, pdfPath, browser)
	if err != nil {
		t.Fatalf("offline Chromium math PDF failed: %v", err)
	}
	if len(diagnostics) != 1 || diagnostics[0].Line != 9 || diagnostics[0].Source != "math.md" || !strings.Contains(diagnostics[0].Message, "KaTeX parse error") {
		t.Fatalf("unexpected math diagnostics: %+v", diagnostics)
	}
	pdfData := validateRenderedPDF(t, pdfPath)
	if !bytes.Contains(pdfData, []byte("/FontFile2")) || !bytes.Contains(pdfData, []byte("KaTeX_Math-Italic")) {
		t.Fatal("Quick PDF does not contain an embedded KaTeX font program")
	}
	for _, fontName := range []string{"KaTeX_Math-Italic", "KaTeX_Main-Regular"} {
		if !bytes.Contains(pdfData, []byte(fontName)) {
			t.Fatalf("generated PDF is missing embedded KaTeX font subset %s", fontName)
		}
	}
	preservePDFForVisualCheck(t, pdfPath, "quick-math.pdf")
	if !bytes.Contains(pdfData, []byte("KaTeX")) {
		t.Log("PDF font subset names do not expose the KaTeX family; embedded font programs were verified")
	}
	text := extractPDFText(t, pdfPath)
	if !strings.Contains(text, "KaTeX error at math.md:9") || !strings.Contains(text, `\frac{1}{`) {
		t.Fatalf("PDF does not contain visible math error/source text: %s", text)
	}
	pages, err := api.PageCountFile(pdfPath)
	if err != nil || pages < 1 {
		t.Fatalf("invalid PDF page count %d: %v", pages, err)
	}
}

func TestBookMathPDFPaginationIntegration(t *testing.T) {
	browser := chromiumForMathTest(t)
	root, err := book.Create(book.CreateOptions{Name: "math-book", Directory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	chapterPath := filepath.Join(root, "chapters", "01-introduction", "01-getting-started.md")
	var source strings.Builder
	source.WriteString("# Mathematical chapter\n\nDisplay equation:\n\n\\[\\begin{aligned}a^2+b^2 &= c^2\\\\E &= mc^2\\end{aligned}\\]\n\n")
	for i := 1; i <= 45; i++ {
		source.WriteString("This paragraph verifies stable pagination with a localized KaTeX expression \\(x_i^2 + y_i^2 = z_i^2\\), enough body text to span multiple printed pages, and repeated searchable words for the page-content checks. ")
		source.WriteString(strings.Repeat("Additional publication text tests wrapping and pagination. ", 3))
		source.WriteString("\n\n")
	}
	if err := os.WriteFile(chapterPath, []byte(source.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	result, err := book.BuildProjectPDF(ctx, root, book.ProjectBuildOptions{Browser: browser, Mode: book.BuildModeFull, Force: true})
	if err != nil {
		t.Fatalf("Book full-mode PDF generation/pagination failed: %v", err)
	}
	bookPDF := validateRenderedPDF(t, result.OutputPath)
	if len(bookPDF) == 0 {
		t.Fatal("Book PDF is empty")
	}
	preservePDFForVisualCheck(t, result.OutputPath, "book-math.pdf")
	pages, err := api.PageCountFile(result.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	if pages < 2 {
		t.Fatalf("Book fixture should span multiple pages; got %d", pages)
	}
	text := extractPDFText(t, result.OutputPath)
	if !strings.Contains(text, "Mathematical chapter") || !strings.Contains(text, "pagination") || !strings.Contains(text, "mc") {
		t.Fatalf("Book PDF is missing chapter, paginated body, or equation text: %s", text)
	}
}
