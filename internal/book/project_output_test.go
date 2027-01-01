package book

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zerodayz7/cmdr/internal/pdf"
)

func TestProjectOutputAPIsOwnPreviewAndBuildIO(t *testing.T) {
	root, err := Create(CreateOptions{Name: "output-api", Title: "Output API", Directory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}

	preview, err := GenerateProjectPreview(root, ProjectOutputOptions{Output: filepath.Join("custom", "preview.html")})
	if err != nil {
		t.Fatal(err)
	}
	if preview.OutputPath != filepath.Join(root, "custom", "preview.html") || preview.Render.MarkdownFiles == 0 {
		t.Fatalf("unexpected preview result: %+v", preview)
	}
	if _, err := os.Stat(preview.OutputPath); err != nil {
		t.Fatalf("preview output missing: %v", err)
	}

	outsidePreview := filepath.Join(t.TempDir(), "outside.html")
	if _, err := GenerateProjectPreview(root, ProjectOutputOptions{Output: outsidePreview}); err == nil || !strings.Contains(err.Error(), "outside the book directory") {
		t.Fatalf("outside preview path error=%v", err)
	}
	if _, err := BuildProjectPDF(context.Background(), root, ProjectBuildOptions{Output: "output/not-a-pdf.txt"}); err == nil || !strings.Contains(err.Error(), "must end with .pdf") {
		t.Fatalf("invalid PDF output extension error=%v", err)
	}
	if _, err := BuildProjectPDF(context.Background(), root, ProjectBuildOptions{Output: filepath.Join(t.TempDir(), "outside.pdf")}); err == nil || !strings.Contains(err.Error(), "outside the book directory") {
		t.Fatalf("outside PDF path error=%v", err)
	}

	_, err = BuildProjectPDF(context.Background(), root, ProjectBuildOptions{Output: "output/test.pdf", Browser: filepath.Join(t.TempDir(), "missing-browser.exe")})
	if err == nil || !strings.Contains(err.Error(), "invalid browser") {
		t.Fatalf("invalid browser error=%v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".cmdr-book-") {
			t.Fatalf("temporary HTML file was not cleaned: %s", entry.Name())
		}
	}
}

func TestBookFastPDFWithInstalledChromium(t *testing.T) {
	browser, err := pdf.FindBrowserWithConfig("", "")
	if err != nil {
		t.Skipf("no supported Chromium browser available: %v", err)
	}
	root, err := Create(CreateOptions{Name: "book-real-pdf", Directory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	result, err := BuildProjectPDF(ctx, root, ProjectBuildOptions{
		Output: "output/book.pdf", Browser: browser, Mode: BuildModeFast,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := pdf.ValidateFile(result.OutputPath); err != nil {
		t.Fatalf("Book renderer produced invalid PDF: %v", err)
	}
}
