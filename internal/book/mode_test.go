package book

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zerodayz7/cmdr/internal/globalconfig"
	"github.com/zerodayz7/cmdr/internal/quickpdf"
)

func TestParseBuildMode(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  BuildMode
	}{
		{"", BuildModeFull}, {"full", BuildModeFull}, {"FULL", BuildModeFull}, {"fast", BuildModeFast},
	} {
		got, err := ParseBuildMode(tc.value)
		if err != nil {
			t.Fatalf("ParseBuildMode(%q): %v", tc.value, err)
		}
		if got != tc.want {
			t.Fatalf("ParseBuildMode(%q)=%q, want %q", tc.value, got, tc.want)
		}
	}
	if _, err := ParseBuildMode("turbo"); err == nil {
		t.Fatal("invalid build mode was accepted")
	}
}

func TestBuildPlans(t *testing.T) {
	fullProject := &Project{Manifest: Manifest{
		Pagination: PaginationConfig{Enabled: boolPtr(true)},
		TOC:        TOCConfig{PageNumbers: boolPtr(true)},
	}}
	fast := PlanBuild(fullProject, BuildModeFast)
	if fast.ChromiumPasses != 1 || fast.TextAnalysis || fast.TOCPageNumbers {
		t.Fatalf("unexpected FAST plan: %+v", fast)
	}
	full := PlanBuild(fullProject, BuildModeFull)
	if full.ChromiumPasses != 3 || !full.TextAnalysis {
		t.Fatalf("unexpected FULL plan: %+v", full)
	}
	disabled := &Project{Manifest: Manifest{Pagination: PaginationConfig{Enabled: boolPtr(false)}, TOC: TOCConfig{PageNumbers: boolPtr(false)}}}
	plan := PlanBuild(disabled, BuildModeFull)
	if plan.ChromiumPasses != 1 || plan.TextAnalysis || plan.TOCPageNumbers {
		t.Fatalf("disabled page numbers should avoid extra pipeline: %+v", plan)
	}
}

func TestPDFPageNumbersDisabledAndDefault(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "01.md"), "# Test\n")
	manifest := "title: Test\npdf:\n  pageNumbers: false\nsource:\n  chapters:\n    - title: Test\n      files:\n        - 01.md\n"
	writeFile(t, filepath.Join(dir, ManifestName), manifest)
	project, err := LoadProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if boolValue(project.Manifest.Pagination.Enabled, true) {
		t.Fatal("pdf.pageNumbers:false did not disable pagination")
	}
	if boolValue(project.Manifest.TOC.PageNumbers, true) {
		t.Fatal("pdf.pageNumbers:false did not disable TOC page numbers")
	}

	writeFile(t, filepath.Join(dir, ManifestName), "title: Test\nsource:\n  chapters:\n    - title: Test\n      files:\n        - 01.md\n")
	project, err = LoadProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !boolValue(project.Manifest.Pagination.Enabled, false) {
		t.Fatal("missing pageNumbers setting did not preserve enabled pagination")
	}
}

func TestStandaloneMarkdownRender(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "polski.md")
	writeFile(t, md, "# Zażółć gęślą jaźń\n\nZwykły dokument.\n")
	html, err := quickpdf.RenderMarkdownHTML(md)
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	for _, want := range []string{"Zażółć gęślą jaźń", "Zwykły dokument", "@page", "A4", "Zażółć"} {
		if !strings.Contains(text, want) {
			t.Fatalf("standalone HTML missing %q", want)
		}
	}
	if strings.Contains(text, "CMDRPAGE:") || strings.Contains(text, "class=\"toc\"") {
		t.Fatal("standalone Markdown unexpectedly included book pagination or TOC elements")
	}
}

func TestQuickPDFThemeRendersMarkdownAndPrintStyles(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "quick.md")
	writeFile(t, md, "# Zażółć gęślą jaźń\n\n## Sekcja\n\nTekst `cmdr pdf` oraz **pogrubienie** i [link](https://example.com).\n\n### Kod\n\n```go\nfunc main() {\n\tprintln(\"Cześć\")\n}\n```\n\n#### Poziom czwarty\n\n##### Poziom piąty\n\n###### Poziom szósty\n\n- pierwszy\n- drugi\n\n1. pierwszy\n2. drugi\n\n| Kolumna | Wartość |\n| --- | --- |\n| polska | Łódź |\n\n> Cytat techniczny\n\n---\n")

	html, err := quickpdf.RenderMarkdownHTMLWithTheme(md, "")
	if err != nil {
		t.Fatal(err)
	}
	content := string(html)
	for _, want := range []string{
		"Zażółć gęślą jaźń", "Cześć", "<h1", "<h2", "<h3", "<h4", "<h5", "<h6", "<code>cmdr pdf</code>",
		"<ul>", "<ol>", "<table>", "<blockquote>", "<hr", "href=\"https://example.com\"", "padding: 1em 1.15em", "border-radius: 4px",
		"background: #edf3f8", "@page { size: A4 portrait; margin: 20mm 18mm; }",
		"break-inside: avoid-page", "color: #203b59", "<meta charset=\"utf-8\"",
		"table { width: 100%; margin: 0.85em 0", "font-size: 9pt", "thead { display: table-header-group; }",
		"tr { break-inside: avoid; page-break-inside: avoid; }", "padding: 3px 6px", "vertical-align: middle",
		"border: 1px solid #d7e0e7", "tr:nth-child(even) td", "#f8fafc",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("quick standalone HTML missing %q", want)
		}
	}
	if strings.Contains(content, "CMDRPAGE:") || strings.Contains(content, "class=\"toc\"") {
		t.Fatal("quick standalone PDF unexpectedly used Book TOC or pagination markup")
	}
}

func TestStandalonePDFThemeSelectionDoesNotChangeBookProfiles(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "themes.md")
	writeFile(t, md, "# Motywy\n\nKod `inline`.\n")
	quick, err := quickpdf.RenderMarkdownHTMLWithTheme(md, "quick")
	if err != nil {
		t.Fatal(err)
	}
	technical, err := quickpdf.RenderMarkdownHTMLWithTheme(md, "technical")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(technical), "CMDR quick-export profile") || !strings.Contains(string(technical), "Technical publication profile") {
		t.Fatal("selecting quick altered the technical Book profile")
	}
	if !strings.Contains(string(quick), "CMDR quick-export profile") || strings.Contains(string(quick), "Technical publication profile") {
		t.Fatal("quick export did not use its isolated stylesheet")
	}
	for _, profile := range []string{"academic", "history", "classic", "modern"} {
		if _, err := quickpdf.RenderMarkdownHTMLWithTheme(md, profile); err != nil {
			t.Errorf("theme %q: %v", profile, err)
		}
	}
}

func TestStandaloneMarkdownEmbedsLocalImage(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "small.png"), string([]byte{0x89, 'P', 'N', 'G'}))
	md := filepath.Join(dir, "image.md")
	writeFile(t, md, "![small](small.png)")
	html, err := quickpdf.RenderMarkdownHTML(md)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "data:image/png;base64,") {
		t.Fatal("standalone Markdown did not embed a local image")
	}
}

func TestFooterOffsetKeepsPageNumberOutside10mmContentBox(t *testing.T) {
	project := &Project{Manifest: Manifest{
		Page:    PageConfig{Margins: Margins{Bottom: "10mm"}},
		Footers: HeaderFooterConfig{BottomGap: "2mm"},
	}}
	offset := footerOffsetPoints(project)
	if offset < 34.0 {
		t.Fatalf("footer offset %.2f pt is too close to a 10 mm content box", offset)
	}
}

func TestDisabledPageNumbersLeaveNoTemporaryOverlay(t *testing.T) {
	dir := t.TempDir()
	candidate := filepath.Join(dir, ".cmdr-candidate-test.pdf")
	output := filepath.Join(dir, "book.pdf")
	if err := os.WriteFile(candidate, []byte("%PDF-1.7\n%%EOF"), 0o600); err != nil {
		t.Fatal(err)
	}
	project := &Project{Manifest: Manifest{Pagination: PaginationConfig{Enabled: boolPtr(false)}}}
	if boolValue(project.Manifest.Pagination.Enabled, true) {
		t.Fatal("test project should have disabled pagination")
	}
	if err := replaceFile(candidate, output); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(candidate); !os.IsNotExist(err) {
		t.Fatal("candidate was not cleaned or moved during atomic publication")
	}
}

func TestStandaloneImageFitCSSModes(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "images.md")
	writeFile(t, md, "![wide](wide.png)")
	writeFile(t, filepath.Join(dir, "wide.png"), string([]byte{0x89, 'P', 'N', 'G'}))

	for _, fit := range []string{"", "cover", "contain"} {
		html, err := quickpdf.RenderMarkdownHTMLWithThemeAndImageFit(md, "quick", fit)
		if err != nil {
			t.Fatalf("image fit %q: %v", fit, err)
		}
		text := string(html)
		switch fit {
		case "cover":
			if !strings.Contains(text, "object-fit: cover") || !strings.Contains(text, "@page { size: A4 portrait; margin: 0") {
				t.Fatalf("cover CSS missing full-bleed rules")
			}
		case "contain":
			if !strings.Contains(text, "object-fit: contain") || !strings.Contains(text, "max-height: 297mm") {
				t.Fatalf("contain CSS missing one-page fit rules")
			}
		default:
			if !strings.Contains(text, "break-inside: avoid-page") || !strings.Contains(text, "max-height: 257mm") {
				t.Fatalf("standard image CSS missing pagination safeguards")
			}
		}
	}
	if _, err := quickpdf.RenderMarkdownHTMLWithThemeAndImageFit(md, "quick", "fill"); err == nil {
		t.Fatal("unsupported image fit was accepted")
	}
}

func TestStandalonePDFMarginCSS(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "margin.md")
	writeFile(t, md, "# Margines\n\nTekst dokumentu.")
	for _, margin := range []float64{0, 10, 15} {
		html, err := quickpdf.RenderMarkdownHTMLWithThemeAndImageFitAndMargin(md, "quick", "", margin)
		if err != nil {
			t.Fatalf("margin %g: %v", margin, err)
		}
		if !strings.Contains(string(html), fmt.Sprintf("margin: %gmm", margin)) {
			t.Fatalf("margin %g mm was not applied", margin)
		}
	}
	cover, err := quickpdf.RenderMarkdownHTMLWithThemeAndImageFitAndMargin(md, "quick", "cover", 20)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cover), "@page { size: A4 portrait; margin: 0") {
		t.Fatal("cover ignored margin precedence and was not full bleed")
	}
	defaultHTML, err := quickpdf.RenderMarkdownHTMLWithThemeAndImageFitAndMargin(md, "quick", "", -1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(defaultHTML), "@page { size: A4 portrait; margin: 20mm 18mm; }") {
		t.Fatal("default quick PDF margins changed")
	}
	if _, err := quickpdf.RenderMarkdownHTMLWithThemeAndImageFitAndMargin(md, "quick", "", -2); err == nil {
		t.Fatal("negative margin was accepted")
	}
}

func TestExternalQuickCSSAndFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))

	dir := t.TempDir()
	md := filepath.Join(dir, "quick-external.md")
	writeFile(t, md, "# Custom\n\nTekst.")

	quickConfig, err := globalconfig.LoadQuickConfig(quickpdf.DefaultQuickCSS)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(quickConfig.CSSPath, []byte("/* user edit */\nbody { color: rgb(1, 2, 3); }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	html, err := quickpdf.RenderMarkdownHTMLWithThemeAndImageFit(md, "quick", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "body { color: rgb(1, 2, 3); }") {
		t.Fatal("edited external Quick CSS was not used")
	}
	if _, err := globalconfig.Set("quick.theme", "academic"); err != nil {
		t.Fatal(err)
	}
	if _, err := globalconfig.Set("quick.css.path", "quick/quick.css"); err != nil {
		t.Fatal(err)
	}
	configuredTheme, err := quickpdf.RenderMarkdownHTMLWithThemeAndImageFit(md, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(configuredTheme), "Academic publication profile") {
		t.Fatal("Quick config theme was not used when no --theme override was supplied")
	}

	if _, err := globalconfig.Set("quick.css.path", "missing/does-not-exist.css"); err != nil {
		t.Fatal(err)
	}
	if _, err := quickpdf.RenderMarkdownHTMLWithThemeAndImageFit(md, "quick", ""); err == nil || !strings.Contains(err.Error(), "configured Quick PDF CSS does not exist") {
		t.Fatalf("missing external Quick CSS error=%v", err)
	}

	technical, err := quickpdf.RenderMarkdownHTMLWithTheme(md, "technical")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(technical), "Technical publication profile") {
		t.Fatal("explicit technical theme did not override Quick CSS")
	}
}
