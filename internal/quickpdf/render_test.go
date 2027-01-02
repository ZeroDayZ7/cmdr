package quickpdf

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zerodayz7/cmdr/internal/globalconfig"
	"github.com/zerodayz7/cmdr/internal/pdf"
)

func writeQuickFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func setQuickHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
}

func TestRenderMarkdownHTMLAndLocalImages(t *testing.T) {
	dir := t.TempDir()
	writeQuickFixture(t, filepath.Join(dir, "small.png"), string([]byte{0x89, 'P', 'N', 'G'}))
	markdown := filepath.Join(dir, "chapter.md")
	writeQuickFixture(t, markdown, "# Zażółć gęślą jaźń\n\nTekst **Quick**.\n\n![small](small.png)\n\n```go\nfunc main() {}\n```\n")

	got, err := RenderMarkdownHTML(markdown)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	for _, expected := range []string{"Zażółć gęślą jaźń", "data:image/png;base64,", "<strong>Quick</strong>", "@page { size: A4 portrait; margin: 20mm; }"} {
		if !strings.Contains(text, expected) {
			t.Errorf("rendered HTML missing %q", expected)
		}
	}
	if strings.Contains(text, "CMDRPAGE:") || strings.Contains(text, `class="toc"`) {
		t.Fatal("Quick output unexpectedly contains Book TOC/pagination markup")
	}
}

func TestQuickRendererIncludesMathAssetsOnlyForMathDocuments(t *testing.T) {
	setQuickHome(t, t.TempDir())
	dir := t.TempDir()
	markdown := filepath.Join(dir, "document.md")
	writeQuickFixture(t, markdown, "Plain Markdown.\n")
	plain, err := RenderMarkdownHTMLWithTheme(markdown, "technical")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), "data-cmdr-math=") || strings.Contains(string(plain), "data:font/woff2") {
		t.Fatal("document without math unexpectedly includes KaTeX assets")
	}

	writeQuickFixture(t, markdown, "Inline \\(\\frac{a}{b}\\).\n\n\\[ E = mc^2 \\]\n")
	withMath, err := RenderMarkdownHTMLWithTheme(markdown, "technical")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{`data-cmdr-math="inline"`, `data-cmdr-math="block"`, "data:font/woff2;base64,", "katex.render", "document.fonts.ready"} {
		if !strings.Contains(string(withMath), expected) {
			t.Errorf("math HTML missing %q", expected)
		}
	}
}

func TestRenderThemesCSSAndImageFit(t *testing.T) {
	setQuickHome(t, t.TempDir())
	dir := t.TempDir()
	writeQuickFixture(t, filepath.Join(dir, "local.css"), "body { color: rgb(1, 2, 3); }")
	writeQuickFixture(t, filepath.Join(dir, "image.png"), string([]byte{0x89, 'P', 'N', 'G'}))
	markdown := filepath.Join(dir, "input.md")
	writeQuickFixture(t, markdown, "![image](image.png)\n")

	for _, profile := range []string{"quick", "technical", "academic", "history", "classic", "modern", "minimal"} {
		if _, err := RenderMarkdownHTMLWithTheme(markdown, profile); err != nil {
			t.Errorf("theme %s: %v", profile, err)
		}
	}
	custom, err := RenderMarkdownHTMLWithTheme(markdown, "local.css")
	if err != nil || !strings.Contains(string(custom), "rgb(1, 2, 3)") {
		t.Fatalf("local CSS was not applied: err=%v", err)
	}

	for _, fit := range []string{"", "cover", "contain"} {
		got, err := RenderMarkdownHTMLWithThemeAndImageFitAndMargin(markdown, "quick", fit, 10)
		if err != nil {
			t.Fatalf("image fit %q: %v", fit, err)
		}
		text := string(got)
		switch fit {
		case "cover":
			if !strings.Contains(text, "object-fit: cover") || !strings.Contains(text, "margin: 0 !important") {
				t.Fatal("cover layout rules are missing")
			}
		case "contain":
			if !strings.Contains(text, "object-fit: contain") || !strings.Contains(text, "max-height: 277mm") {
				t.Fatal("contain layout rules are missing")
			}
		default:
			if !strings.Contains(text, "max-height: 257mm") || !strings.Contains(text, "margin: 10mm !important") {
				t.Fatal("standard image/margin rules are missing")
			}
		}
	}
	if _, err := RenderMarkdownHTMLWithThemeAndImageFit(markdown, "quick", "fill"); err == nil {
		t.Fatal("unsupported image fit was accepted")
	}
}

func TestQuickExternalCSSAndConfiguredTheme(t *testing.T) {
	home := t.TempDir()
	setQuickHome(t, home)
	config, err := globalconfig.LoadQuickConfig(DefaultQuickCSS)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.CSSPath, []byte("/* user edit */\nbody { color: rgb(9, 8, 7); }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	markdown := filepath.Join(t.TempDir(), "document.md")
	writeQuickFixture(t, markdown, "# Custom\n")
	got, err := RenderMarkdownHTMLWithTheme(markdown, "quick")
	if err != nil || !strings.Contains(string(got), "rgb(9, 8, 7)") {
		t.Fatalf("external Quick CSS was not used: %v", err)
	}
	if _, err := globalconfig.Set("quick.theme", "academic"); err != nil {
		t.Fatal(err)
	}
	got, err = RenderMarkdownHTMLWithTheme(markdown, "")
	if err != nil || !strings.Contains(string(got), "Academic publication profile") {
		t.Fatalf("configured theme was not used: %v", err)
	}
}

func TestLocalCSSResourcesStayWithinMarkdownRoot(t *testing.T) {
	root := t.TempDir()
	writeQuickFixture(t, filepath.Join(root, "asset.bin"), "asset")
	writeQuickFixture(t, filepath.Join(root, "style.css"), "body { background-image: url(asset.bin); }")
	markdown := filepath.Join(root, "document.md")
	writeQuickFixture(t, markdown, "# local CSS\n")
	got, err := RenderMarkdownHTMLWithTheme(markdown, "style.css")
	if err != nil || !strings.Contains(string(got), "data:application/octet-stream;base64,YXNzZXQ=") {
		t.Fatalf("local CSS resource was not embedded: %v", err)
	}

	outside := t.TempDir()
	outsideAsset := filepath.Join(outside, "private.bin")
	writeQuickFixture(t, outsideAsset, "private")
	link := filepath.Join(root, "escape.bin")
	if err := os.Symlink(outsideAsset, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink creation unavailable: %v", err)
		}
		t.Fatal(err)
	}
	writeQuickFixture(t, filepath.Join(root, "escape.css"), "body { background-image: url(escape.bin); }")
	if _, err := RenderMarkdownHTMLWithTheme(markdown, "escape.css"); err == nil {
		t.Fatal("CSS symlink escape was accepted")
	}
}

func TestQuickPDFWithInstalledChromium(t *testing.T) {
	browser, err := pdf.FindBrowserWithConfig("", "")
	if err != nil {
		t.Skipf("no supported Chromium browser available: %v", err)
	}
	dir := t.TempDir()
	markdown := filepath.Join(dir, "render.md")
	writeQuickFixture(t, markdown, "# Real PDF\n\nThis verifies a real Chromium PDF render.\n")
	data, err := RenderMarkdownHTMLWithTheme(markdown, "quick")
	if err != nil {
		t.Fatal(err)
	}
	htmlPath := filepath.Join(dir, "render.html")
	if err := os.WriteFile(htmlPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	pdfPath := filepath.Join(dir, "render.pdf")
	ctx, cancel := context.WithTimeout(context.Background(), pdf.BuildTimeout)
	defer cancel()
	if err := pdf.PrintHTML(ctx, htmlPath, pdfPath, browser, ""); err != nil {
		t.Fatal(err)
	}
	if err := pdf.ValidateFile(pdfPath); err != nil {
		t.Fatalf("real Chromium output was invalid: %v", err)
	}
}
