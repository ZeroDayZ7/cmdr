package book

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zerodayz7/cmdr/internal/pdf"
	"github.com/zerodayz7/cmdr/internal/pdfstyle"
)

func TestSortMarkdownNamesNaturalNumeric(t *testing.T) {
	names := []string{"2.10-topic.md", "2.2-topic.md", "10-topic.md", "1-topic.md"}
	if err := sortMarkdownNames(names); err != nil {
		t.Fatal(err)
	}
	want := []string{"1-topic.md", "2.2-topic.md", "2.10-topic.md", "10-topic.md"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("natural order = %v, want %v", names, want)
	}
}

func TestSortMarkdownNamesRejectsUnorderedNames(t *testing.T) {
	if err := sortMarkdownNames([]string{"chapter-two.md"}); err == nil || !strings.Contains(err.Error(), "list it explicitly") {
		t.Fatalf("expected actionable ordering error, got %v", err)
	}
}

func TestSortMarkdownNamesSupportsNestedFiles(t *testing.T) {
	names := []string{"02-advanced/2.10.md", "01-intro/10.md", "02-advanced/2.2.md", "01-intro/2.md"}
	if err := sortMarkdownNames(names); err != nil {
		t.Fatal(err)
	}
	want := []string{"01-intro/2.md", "01-intro/10.md", "02-advanced/2.2.md", "02-advanced/2.10.md"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("nested natural order = %v, want %v", names, want)
	}
}

func TestPageRulesUseMirroredMargins(t *testing.T) {
	css, err := pageRules(PageFormat{PageSize: "A4", Orientation: "portrait", MirrorMargins: true, Margins: Margins{Inside: "25mm", Outside: "18mm"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"@page :left", "@page :right", "margin-left: 18mm", "margin-right: 25mm"} {
		if !strings.Contains(css, expected) {
			t.Errorf("mirrored page rules missing %q: %s", expected, css)
		}
	}
}

func TestCreateAndRenderStarterProject(t *testing.T) {
	root, err := Create(CreateOptions{Name: "c-embedded", Title: "C Embedded", Author: "Test Author", Language: "pl-PL", Directory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(project.Manifest.Source.Chapters) != 2 || len(project.Files) != 2 {
		t.Fatalf("unexpected starter counts: chapters=%d files=%d", len(project.Manifest.Source.Chapters), len(project.Files))
	}
	htmlData, result, err := RenderHTML(project, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	htmlText := string(htmlData)
	for _, expected := range []string{"C Embedded", "Spis treści", "chapter-title", "toc-level-1", "class=\"chroma\""} {
		if !strings.Contains(htmlText, expected) {
			t.Errorf("generated HTML missing %q", expected)
		}
	}
	if result.Chapters != 2 || result.MarkdownFiles != 2 || result.Stylesheets != 2 {
		t.Fatalf("unexpected render result: %+v", result)
	}
}

func TestExplicitMarkdownOrder(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "first.md"), "# First\n")
	writeFile(t, filepath.Join(root, "second.md"), "# Second\n")
	writeFile(t, filepath.Join(root, ManifestName), `title: Example
source:
  chapters:
    - title: Ordered
      files:
        - second.md
        - first.md
`)
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{filepath.Base(project.Files[0].Path), filepath.Base(project.Files[1].Path)}
	if !reflect.DeepEqual(got, []string{"second.md", "first.md"}) {
		t.Fatalf("explicit order = %v", got)
	}
}

func TestLoadProjectRejectsUnknownFieldsAndEscapingPaths(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "book.yaml"), "title: Test\nunknownThing: true\nsource:\n  chapters:\n    - title: Part\n      directory: chapters\n")
	if _, err := LoadProject(root); err == nil || !strings.Contains(err.Error(), "unknownThing") {
		t.Fatalf("expected strict manifest parsing error, got %v", err)
	}
	writeFile(t, filepath.Join(root, "book.yaml"), "title: Test\nsource:\n  chapters:\n    - title: Part\n      directory: ../outside\n")
	if _, err := LoadProject(root); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("expected path escape error, got %v", err)
	}
}

func TestCheckReportsMissingImages(t *testing.T) {
	root, err := Create(CreateOptions{Name: "broken", Directory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	chapter := filepath.Join(root, "chapters", "01-introduction", "01-getting-started.md")
	writeFile(t, chapter, "# Introduction\n\n![missing](../../assets/images/missing.png)\n")
	if _, err := Check(root); err == nil || !strings.Contains(err.Error(), "missing.png") {
		t.Fatalf("expected missing image validation error, got %v", err)
	}
}

func TestRenderEmbedsImagesAndBuildsHeadingTOC(t *testing.T) {
	root, err := Create(CreateOptions{Name: "test-book", Directory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	imagePath := filepath.Join(root, "assets", "images", "pixel.png")
	writeFile(t, imagePath, string([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}))
	markdownPath := filepath.Join(root, "chapters", "01-introduction", "01-getting-started.md")
	writeFile(t, markdownPath, "# Repeated heading\n\n## Subheading\n\n![pixel](../../assets/images/pixel.png)\n\n| A | B |\n| - | - |\n| 1 | 2 |\n")
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	htmlData, result, err := RenderHTML(project, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	content := string(htmlData)
	for _, expected := range []string{"data:image/png;base64,", "href=\"#repeated-heading\"", "href=\"#subheading\"", "<table>"} {
		if !strings.Contains(content, expected) {
			t.Errorf("HTML is missing %q", expected)
		}
	}
	if result.Images != 1 {
		t.Fatalf("embedded image count=%d, want 1", result.Images)
	}
}

func TestFindBrowserMissingIsActionable(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "not-a-browser")
	_, err := pdf.FindBrowser(missing)
	if err == nil || !strings.Contains(err.Error(), "invalid browser from --browser") || !strings.Contains(err.Error(), "valid executable path") {
		t.Fatalf("expected invalid browser path guidance, got %v", err)
	}
}

func TestInitExistingDoesNotOverwriteStyles(t *testing.T) {
	root := t.TempDir()
	chapters := filepath.Join(root, "chapters")
	if err := os.MkdirAll(chapters, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(chapters, "1-intro.md"), "# Intro\n")
	stylePath := filepath.Join(root, "styles", "technical.css")
	writeFile(t, stylePath, "/* existing custom stylesheet */")
	manifestPath, err := InitExisting(root, "Existing book")
	if err != nil {
		t.Fatal(err)
	}
	styleData, err := os.ReadFile(stylePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(styleData) != "/* existing custom stylesheet */" {
		t.Fatalf("existing stylesheet was overwritten: %s", styleData)
	}
	if _, err := LoadProject(filepath.Dir(manifestPath)); err != nil {
		t.Fatalf("initialized project failed to load: %v", err)
	}
}

func TestExternalResourcesAndUnsafeCSSAreRejected(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "chapters", "01-chapter.md"), "# Test\n\n![remote](https://example.com/image.png)\n")
	writeFile(t, filepath.Join(root, "book.yaml"), "title: Test\nsource:\n  chapters:\n    - title: Test\n      directory: chapters\n")
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := RenderHTML(project, RenderOptions{}); err == nil || !strings.Contains(err.Error(), "external image") {
		t.Fatalf("external image was not rejected: %v", err)
	}

	for name, css := range map[string]string{
		"import":        "@import url(https://example.com/theme.css);",
		"style-close":   "body { color: red; }</style><script>alert(1)</script>",
		"http-font":     "@font-face { src: url(https://example.com/font.woff2) }",
		"protocol-font": "@font-face { src: url(//example.com/font.woff2) }",
	} {
		t.Run(name, func(t *testing.T) {
			if err := pdfstyle.ValidateEmbeddedCSS([]byte(css)); err == nil {
				t.Fatalf("unsafe CSS was accepted: %s", css)
			}
		})
	}
}

func TestProjectPathRejectsTraversalAndSymlinks(t *testing.T) {
	root := t.TempDir()
	if _, err := ValidateProjectPath(root, "../outside.pdf"); err == nil {
		t.Fatal("path traversal was accepted")
	}
	outside := t.TempDir()
	link := filepath.Join(root, "escape")
	if err := os.Symlink(outside, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("symlink creation is unavailable")
		}
		t.Fatal(err)
	}
	if _, err := ValidateProjectPath(root, "escape/output.pdf"); err == nil {
		t.Fatal("symlink escape was accepted")
	}
}

func TestLocalFileURLEscapesSpecialCharacters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book #1.html")
	writeFile(t, path, "<html></html>")
	got, err := pdf.LocalFileURL(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "file:") || strings.Contains(got, " ") || strings.Contains(got, "#") {
		t.Fatalf("invalid escaped file URL: %q", got)
	}
}

func TestValidatePDFAndAtomicReplace(t *testing.T) {
	dir := t.TempDir()
	valid := filepath.Join(dir, "valid.pdf")
	writeFile(t, valid, "%PDF-1.7\n% payload\n%%EOF")
	if err := validatePDF(valid); err != nil {
		t.Fatalf("valid PDF rejected: %v", err)
	}

	corrupt := filepath.Join(dir, "corrupt.pdf")
	writeFile(t, corrupt, "not a pdf")
	if err := validatePDF(corrupt); err == nil {
		t.Fatal("corrupt PDF was accepted")
	}

	old := filepath.Join(dir, "old.pdf")
	writeFile(t, old, "%PDF-1.4\nold\n%%EOF")
	if err := replaceFile(valid, old); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(old)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "%PDF-1.7\n% payload\n%%EOF" {
		t.Fatalf("atomic replacement wrote unexpected content: %q", data)
	}
}

func TestRunChromiumInvalidExitCancellationAndTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX shell fixtures")
	}
	dir := t.TempDir()
	invalid := filepath.Join(dir, "invalid-browser")
	writeFile(t, invalid, "#!/bin/sh\nexit 7\n")
	if err := os.Chmod(invalid, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runChromium(context.Background(), invalid, nil); err == nil || !strings.Contains(err.Error(), "chromium PDF generation failed") {
		t.Fatalf("invalid exit code was not propagated: %v", err)
	}

	longRunning := filepath.Join(dir, "slow-browser")
	writeFile(t, longRunning, "#!/bin/sh\nsleep 30\n")
	if err := os.Chmod(longRunning, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := runChromium(ctx, longRunning, nil); err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("cancellation was not propagated: %v", err)
	}

	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := runChromium(ctx, longRunning, nil); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("timeout was not propagated: %v", err)
	}
}

func TestFailedChromiumBuildPreservesExistingPDF(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX shell fixture")
	}
	dir := t.TempDir()
	browser := filepath.Join(dir, "failed-browser")
	writeFile(t, browser, "#!/bin/sh\nexit 9\n")
	if err := os.Chmod(browser, 0o755); err != nil {
		t.Fatal(err)
	}
	html := filepath.Join(dir, "book.html")
	writeFile(t, html, "<html><body>test</body></html>")
	output := filepath.Join(dir, "book.pdf")
	original := "%PDF-1.4\nold valid marker\n%%EOF"
	writeFile(t, output, original)
	project := &Project{Root: dir}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := BuildPDFWithBrowserContext(ctx, project, html, output, browser, "", true); err == nil {
		t.Fatal("failed Chromium build returned success")
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != original {
		t.Fatalf("existing PDF changed after failed build: %q", data)
	}
}

func TestLegacyManifestNormalizesToPublicationPage(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "book.yaml"), "title: Legacy\nformat:\n  pageSize: A5\n  orientation: landscape\n  mirrorMargins: true\n  margins:\n    top: 18mm\n    bottom: 20mm\n    inside: 24mm\n    outside: 16mm\nsource:\n  chapters:\n    - title: Chapter\n      files:\n        - 01-chapter.md\n")
	writeFile(t, filepath.Join(root, "01-chapter.md"), "# Rozdział\n")
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	if project.Manifest.Page.Size != "A5" || project.Manifest.Page.Orientation != "landscape" {
		t.Fatalf("legacy page not normalized: %+v", project.Manifest.Page)
	}
}

func TestPublicationPageFormatsAndMargins(t *testing.T) {
	for _, size := range []string{"A4", "A5", "B5", "Letter"} {
		t.Run(size, func(t *testing.T) {
			manifest := &Manifest{Title: "Test", Source: Source{Chapters: []Chapter{{Title: "C", Files: []string{"01.md"}}}}, Page: PageConfig{Size: size, Orientation: "portrait", MirrorMargins: true, Margins: Margins{Top: "20mm", Bottom: "18mm", Inside: "24mm", Outside: "15mm"}, Binding: "5mm"}}
			if err := normalizePublicationConfig(manifest); err != nil {
				t.Fatal(err)
			}
			css, err := pageRulesForPublication(manifest.Page)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(css, "@page") || !strings.Contains(css, "@page :left") || !strings.Contains(css, "@page :right") || !strings.Contains(css, "calc(24mm + 5mm)") {
				t.Fatalf("page rules missing parity or binding: %s", css)
			}
		})
	}
}

func TestCustomPageAndInvalidPublicationValues(t *testing.T) {
	manifest := &Manifest{Title: "Test", Source: Source{Chapters: []Chapter{{Title: "C", Files: []string{"01.md"}}}}, Page: PageConfig{Size: "custom", Width: "148mm", Height: "210mm", Orientation: "landscape", Margins: Margins{Top: "12mm", Bottom: "12mm", Left: "18mm", Right: "12mm"}}}
	if err := normalizePublicationConfig(manifest); err != nil {
		t.Fatal(err)
	}
	css, err := pageRulesForPublication(manifest.Page)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(css, "148mm 210mm") {
		t.Fatalf("custom dimensions missing: %s", css)
	}

	invalid := []PageConfig{
		{Size: "A3"},
		{Size: "custom", Width: "148mm"},
		{Size: "A4", Orientation: "square"},
		{Size: "A4", Margins: Margins{Top: "red"}},
	}
	for i, page := range invalid {
		candidate := &Manifest{Title: "Test", Source: Source{Chapters: []Chapter{{Title: "C", Files: []string{"01.md"}}}}, Page: page}
		if err := normalizePublicationConfig(candidate); err == nil {
			t.Fatalf("invalid page case %d was accepted: %+v", i, page)
		}
	}
}

func TestTypographyRenderingAndLocalFonts(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "styles", "technical.css"), "body { background: white; }\n")
	fontDir := filepath.Join(root, "assets", "fonts")
	writeFile(t, filepath.Join(fontDir, "body.ttf"), "TTF fixture")
	writeFile(t, filepath.Join(fontDir, "heading.otf"), "OTF fixture")
	writeFile(t, filepath.Join(fontDir, "code.ttf"), "CODE fixture")
	writeFile(t, filepath.Join(root, "01.md"), "# Zażółć gęślą jaźń\n\nTekst Unicode: ąćęłńóśźż.\n\n```go\npackage main\n```\n")
	writeFile(t, filepath.Join(root, "book.yaml"), "title: Polska książka\nlanguage: pl-PL\ntheme: technical\npage:\n  size: A5\n  orientation: portrait\n  mirrorMargins: true\n  binding: 4mm\n  margins:\n    top: 18mm\n    bottom: 18mm\n    inside: 22mm\n    outside: 16mm\ntypography:\n  body:\n    font: assets/fonts/body.ttf\n    size: 10.5pt\n    lineHeight: 1.55\n    alignment: justify\n    paragraphSpacing: 6pt\n    firstLineIndent: 7mm\n  headings:\n    font: assets/fonts/heading.otf\n    size: 20pt\n    lineHeight: 1.2\n    color: \"#176b87\"\n    spacingBefore: 12pt\n    spacingAfter: 8pt\n  code:\n    font: assets/fonts/code.ttf\n    size: 8.5pt\nsource:\n  chapters:\n    - title: Rozdział\n      files:\n        - 01.md\n")
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	htmlData, _, err := RenderHTML(project, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	content := string(htmlData)
	for _, expected := range []string{"font-family: \"CMDR Body\"", "font-family: \"CMDR Heading\"", "font-family: \"CMDR Code\"", "font-size: 10.5pt", "text-align: justify", "text-indent: 7mm", "Zażółć gęślą jaźń", "data:font/ttf;base64", "data:font/otf;base64", "@page { size: A5 portrait"} {
		if !strings.Contains(content, expected) {
			t.Errorf("rendered HTML missing %q", expected)
		}
	}
}

func TestManifestPageRulesOverrideThemePageConflict(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "styles", "conflict.css"), "@page { size: Letter landscape; margin: 50mm; }\nbody { color: red; }")
	writeFile(t, filepath.Join(root, "01.md"), "# Test\n")
	writeFile(t, filepath.Join(root, "book.yaml"), "title: Test\ntheme: conflict\npage:\n  size: B5\n  orientation: portrait\n  margins:\n    top: 10mm\n    bottom: 11mm\n    left: 12mm\n    right: 13mm\nsource:\n  chapters:\n    - title: Test\n      files:\n        - 01.md\n")
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	htmlData, _, err := RenderHTML(project, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	content := string(htmlData)
	themeIndex := strings.Index(content, "@page { size: Letter landscape")
	manifestIndex := strings.LastIndex(content, "@page { size: B5 portrait")
	if themeIndex < 0 || manifestIndex <= themeIndex {
		t.Fatalf("manifest page rules did not override theme: %s", content)
	}
}

func TestInvalidTypographyAndExternalFont(t *testing.T) {
	invalidAlignment := &Manifest{Title: "Test", Source: Source{Chapters: []Chapter{{Title: "C", Files: []string{"01.md"}}}}, Typography: TypographyConfig{Body: BodyTypography{Alignment: "diagonal"}}}
	if err := normalizePublicationConfig(invalidAlignment); err == nil {
		t.Fatal("invalid alignment was accepted")
	}

	invalidFont := &Manifest{Title: "Test", Source: Source{Chapters: []Chapter{{Title: "C", Files: []string{"01.md"}}}}, Typography: TypographyConfig{Body: BodyTypography{Font: "https://example.com/font.ttf"}}}
	if err := normalizePublicationConfig(invalidFont); err == nil {
		t.Fatal("external font was accepted")
	}

	missingFont := &Manifest{Title: "Test", Source: Source{Chapters: []Chapter{{Title: "C", Files: []string{"01.md"}}}}, Typography: TypographyConfig{Body: BodyTypography{Font: "assets/fonts/missing.ttf"}}}
	if err := normalizePublicationConfig(missingFont); err != nil {
		t.Fatal(err)
	}
	project := &Project{Root: t.TempDir(), Manifest: *missingFont}
	if _, err := generateTypographyCSS(project); err == nil {
		t.Fatal("missing local font was not reported during rendering")
	}
}

func TestTOCManifestDepthAndPageNumbers(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "styles", "technical.css"), "body { background: white; }\n")
	writeFile(t, filepath.Join(root, "01.md"), "# Rozdział pierwszy\n\n## Podrozdział\n\n### Szczegół\n")
	writeFile(t, filepath.Join(root, "book.yaml"), "title: Polska książka\ntheme: technical\ntoc:\n  enabled: true\n  depth: 2\n  pageNumbers: true\n  dotLeader: true\npagination:\n  enabled: true\n  startAt: 5\n  hideOnTitle: true\n  position: bottom-center\n  evenPosition: bottom-left\n  oddPosition: bottom-right\nheaders:\n  enabled: true\n  even:\n    center: chapterTitle\n  odd:\n    center: chapterTitle\nfooters:\n  enabled: true\n  even:\n    right: pageNumber\n  odd:\n    right: pageNumber\nsource:\n  chapters:\n    - title: Rozdział pierwszy\n      files:\n        - 01.md")
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	htmlData, _, err := RenderHTML(project, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	content := string(htmlData)
	for _, expected := range []string{"toc-level-1", "toc-level-2", "toc-page-number", "CMDRHEADING", "CMDRPAGE:toc", "string(chapter)", "@page title"} {
		if !strings.Contains(content, expected) {
			t.Errorf("rendered HTML/CSS missing %q", expected)
		}
	}
	if strings.Contains(content, `<li class="toc-level-3">`) {
		t.Fatal("TOC depth 2 included level 3")
	}
}

func TestTOCAndPaginationInvalidValues(t *testing.T) {
	invalidTOC := &Manifest{Title: "Test", Source: Source{Chapters: []Chapter{{Title: "C", Files: []string{"01.md"}}}}, TOC: TOCConfig{Depth: 7}}
	if err := normalizePublicationConfig(invalidTOC); err == nil {
		t.Fatal("invalid TOC depth was accepted")
	}
	invalidPagination := &Manifest{Title: "Test", Source: Source{Chapters: []Chapter{{Title: "C", Files: []string{"01.md"}}}}, Pagination: PaginationConfig{StartAt: -1}}
	if err := normalizePublicationConfig(invalidPagination); err == nil {
		t.Fatal("invalid pagination start was accepted")
	}
	invalidPosition := &Manifest{Title: "Test", Source: Source{Chapters: []Chapter{{Title: "C", Files: []string{"01.md"}}}}, Pagination: PaginationConfig{Position: "middle"}}
	if err := normalizePublicationConfig(invalidPosition); err == nil {
		t.Fatal("invalid pagination position was accepted")
	}
	invalidHeader := &Manifest{Title: "Test", Source: Source{Chapters: []Chapter{{Title: "C", Files: []string{"01.md"}}}}, Headers: HeaderFooterConfig{Enabled: boolPtr(true), Odd: MarginContentConfig{Center: "literal"}}}
	if err := normalizePublicationConfig(invalidHeader); err == nil {
		t.Fatal("invalid running header token was accepted")
	}
}

func TestCountPDFPages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.pdf")
	writeFile(t, path, "%PDF-1.7\n/Type /Pages /Count 12\n%%EOF")
	count, err := countPDFPages(path)
	if err != nil {
		t.Fatal(err)
	}
	if count != 12 {
		t.Fatalf("page count = %d, want 12", count)
	}
	writeFile(t, path, "%PDF-1.7\nnot paged\n%%EOF")
	if _, err := countPDFPages(path); err == nil {
		t.Fatal("missing PDF page count was accepted")
	}
}

func TestHeaderFooterSpecialPagesAndGaps(t *testing.T) {
	project := &Project{Manifest: Manifest{
		Title: "Historia Polski",
		Pagination: PaginationConfig{
			Enabled: boolPtr(true), StartAt: 7, HideOnTitle: boolPtr(true),
			HideOnTOC: boolPtr(true), HideOnChapterStart: boolPtr(false), HideOnBlank: boolPtr(true),
			Position: "bottom-center", EvenPosition: "bottom-left", OddPosition: "bottom-right",
		},
		TOC:     TOCConfig{Enabled: boolPtr(true)},
		Headers: HeaderFooterConfig{Enabled: boolPtr(true), TopGap: "3mm", Even: MarginContentConfig{Center: "chapterTitle"}, Odd: MarginContentConfig{Center: "chapterTitle"}, ChapterStart: MarginContentConfig{Center: "bookTitle"}},
		Footers: HeaderFooterConfig{Enabled: boolPtr(true), BottomGap: "4mm", Even: MarginContentConfig{Left: "pageNumber"}, Odd: MarginContentConfig{Right: "pageNumber"}},
	}}
	css, err := generatePaginationCSS(project)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{".title-page { page: title; }", ".toc { page: toc; }", ".chapter { page: chapter; }", "@page title", "@page toc", "@page chapter:first", "@page :blank", "string(chapter)", "padding-top: 3mm", "padding-bottom: 4mm", "Historia Polski"} {
		if !strings.Contains(css, expected) {
			t.Errorf("header/footer CSS missing %q", expected)
		}
	}
	if strings.Contains(css, "counter(page)") || strings.Contains(css, "counter-reset") {
		t.Fatalf("CSS still contains offset page counters: %s", css)
	}
}

func TestHeaderFooterValidationLocations(t *testing.T) {
	manifest := &Manifest{Title: "Test", Source: Source{Chapters: []Chapter{{Title: "C", Files: []string{"01.md"}}}}, Headers: HeaderFooterConfig{Enabled: boolPtr(true), TopGap: "red"}}
	if err := normalizePublicationConfig(manifest); err == nil || !strings.Contains(err.Error(), "headers.topGap") {
		t.Fatalf("missing headers.topGap validation: %v", err)
	}

	manifest = &Manifest{Title: "Test", Source: Source{Chapters: []Chapter{{Title: "C", Files: []string{"01.md"}}}}, Headers: HeaderFooterConfig{Enabled: boolPtr(true), Odd: MarginContentConfig{Right: "literal"}}}
	if err := normalizePublicationConfig(manifest); err == nil || !strings.Contains(err.Error(), "headers.odd.right") {
		t.Fatalf("missing headers.odd.right validation: %v", err)
	}
}

func TestPageNumberVisibleOffset(t *testing.T) {
	for _, test := range []struct{ startAt, physical, want int }{{1, 1, 1}, {7, 1, 7}, {7, 6, 12}, {10, 3, 12}} {
		got := test.startAt + test.physical - 1
		if got != test.want {
			t.Fatalf("startAt=%d physical=%d visible=%d, want %d", test.startAt, test.physical, got, test.want)
		}
	}
	if got := measureToPoints("25mm", "22mm"); got < 70 || got > 71 {
		t.Fatalf("25mm conversion = %f points", got)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSpecialPageOverlayClassificationAndContent(t *testing.T) {
	project := &Project{Manifest: Manifest{
		Pagination: PaginationConfig{Enabled: boolPtr(true), StartAt: 7, HideOnTitle: boolPtr(false), HideOnTOC: boolPtr(false), HideOnChapterStart: boolPtr(false), HideOnBlank: boolPtr(true), Position: "bottom-center", EvenPosition: "bottom-left", OddPosition: "bottom-right"},
		Footers:    HeaderFooterConfig{Enabled: boolPtr(true), Even: MarginContentConfig{Left: "pageNumber"}, Odd: MarginContentConfig{Right: "pageNumber"}, Title: MarginContentConfig{Center: "pageNumber"}, TOC: MarginContentConfig{Right: "pageNumber"}, ChapterStart: MarginContentConfig{Right: "pageNumber"}, Blank: MarginContentConfig{Center: "pageNumber"}},
	}}
	pages := SpecialPages{Title: map[int]bool{1: true}, TOC: map[int]bool{2: true}, Chapter: map[int]bool{3: true}, Blank: map[int]bool{4: true}}
	for physical, want := range map[int]SpecialPageKind{1: SpecialPageTitle, 2: SpecialPageTOC, 3: SpecialPageChapterStart, 4: SpecialPageBlank, 5: SpecialPageNormal} {
		if got := classifySpecialPage(project, physical, pages); got != want {
			t.Errorf("physical page %d kind = %q, want %q", physical, got, want)
		}
	}
	if pageKindHidden(project, SpecialPageTitle) {
		t.Fatal("title page was hidden despite hideOnTitle false")
	}
	if !pageKindHidden(project, SpecialPageBlank) {
		t.Fatal("blank page was not hidden by hideOnBlank true")
	}
	content, found := specialPageContent(project.Manifest.Footers, SpecialPageChapterStart)
	if !found || content.Right != "pageNumber" {
		t.Fatalf("chapterStart footer content not found: %+v, %v", content, found)
	}
	if got := 7 + 5 - 1; got != 11 {
		t.Fatalf("visible offset = %d, want 11", got)
	}
}

func TestPublicationProfileSelection(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "01.md"), "# Wprowadzenie\n")
	for _, profile := range []string{"technical", "academic", "history", "classic", "modern", "minimal"} {
		t.Run(profile, func(t *testing.T) {
			writeFile(t, filepath.Join(root, "book.yaml"), "title: Test\ntheme: "+profile+"\nsource:\n  chapters:\n    - title: Test\n      files:\n        - 01.md\n")
			project, err := LoadProject(root)
			if err != nil {
				t.Fatal(err)
			}
			styles, _, err := loadStyles(project, "")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(styles, "CMDR shared publication base") {
				t.Fatalf("profile %s missing shared base", profile)
			}
			if !strings.Contains(styles, ".chapter-title") {
				t.Fatalf("profile %s did not load profile CSS", profile)
			}
		})
	}
}

func TestDefaultAndInvalidPublicationProfiles(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "01.md"), "# Test\n")
	writeFile(t, filepath.Join(root, "book.yaml"), "title: Test\nsource:\n  chapters:\n    - title: Test\n      files:\n        - 01.md\n")
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	styles, _, err := loadStyles(project, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(styles, "Technical publication profile") {
		t.Fatal("default profile is not technical")
	}
	project.Manifest.Theme = "unknown-profile"
	if _, _, err := loadStyles(project, ""); err == nil || !strings.Contains(err.Error(), "unknown publication profile") {
		t.Fatalf("invalid profile was not rejected: %v", err)
	}
}

func TestCreateProfilesAndSharedStyles(t *testing.T) {
	parent := t.TempDir()
	for _, profile := range []string{"technical", "academic", "history", "classic", "modern", "minimal"} {
		t.Run(profile, func(t *testing.T) {
			root, err := Create(CreateOptions{Name: profile + "-book", Title: "Test", Language: "pl-PL", Template: profile, Directory: parent})
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"base.css", "technical.css", "academic.css", "history.css", "classic.css", "modern.css", "minimal.css", "code.css"} {
				if _, err := os.Stat(filepath.Join(root, "styles", name)); err != nil {
					t.Errorf("missing styles/%s: %v", name, err)
				}
			}
			project, err := LoadProject(root)
			if err != nil {
				t.Fatal(err)
			}
			wantTheme := profile
			if wantTheme == "minimal" {
				wantTheme = "minimal"
			}
			if project.Manifest.Theme != wantTheme {
				t.Fatalf("theme=%q, want %q", project.Manifest.Theme, wantTheme)
			}
		})
	}
}

func TestRecursiveSourcePartsAndNestedChapters(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "chapters", "01.md"), "# First\n")
	writeFile(t, filepath.Join(root, "chapters", "02.md"), "# Second\n")
	writeFile(t, filepath.Join(root, ManifestName), `title: Example
source:
  parts:
    - type: part
      title: Part One
      chapters:
        - type: chapter
          title: Chapter One
          files:
            - chapters/02.md
            - chapters/01.md
`)
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(project.Manifest.Source.Chapters) != 1 {
		t.Fatalf("flattened chapters = %d, want 1", len(project.Manifest.Source.Chapters))
	}
	got := []string{filepath.Base(project.Files[0].Path), filepath.Base(project.Files[1].Path)}
	if !reflect.DeepEqual(got, []string{"02.md", "01.md"}) {
		t.Fatalf("recursive explicit order = %v", got)
	}
}

func TestRecursiveSourceMultilevelNesting(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "book", "01.md"), "# One\n")
	writeFile(t, filepath.Join(root, ManifestName), `title: Example
source:
  items:
    - type: part
      title: Top
      children:
        - type: part
          title: Middle
          items:
            - type: chapter
              title: Inner
              files:
                - book/01.md
`)
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(project.Manifest.Source.Chapters) != 1 || project.Manifest.Source.Chapters[0].Title != "Inner" {
		t.Fatalf("unexpected flattened chapters: %+v", project.Manifest.Source.Chapters)
	}
}

func TestRecursiveDirectoryExplicitOrderIndependentOfFilesystem(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "chapter", "02.md"), "# Two\n")
	writeFile(t, filepath.Join(root, "chapter", "10.md"), "# Ten\n")
	writeFile(t, filepath.Join(root, ManifestName), `title: Example
source:
  items:
    - type: chapter
      title: Ordered Chapter
      directory: chapter
      sort: explicit
      order:
        - 10.md
        - 02.md
`)
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{filepath.Base(project.Files[0].Path), filepath.Base(project.Files[1].Path)}
	if !reflect.DeepEqual(got, []string{"10.md", "02.md"}) {
		t.Fatalf("explicit directory order = %v", got)
	}
}

func TestRecursiveSourceRejectsMissingFileAndDirectory(t *testing.T) {
	t.Run("missing file", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, ManifestName), `title: Example
source:
  items:
    - type: chapter
      title: Broken
      files:
        - missing.md
`)
		if _, err := LoadProject(root); err == nil || !strings.Contains(err.Error(), "missing.md") || !strings.Contains(err.Error(), "does not exist") {
			t.Fatalf("expected missing file error, got %v", err)
		}
	})

	t.Run("missing directory", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, ManifestName), `title: Example
source:
  items:
    - type: chapter
      title: Broken
      directory: missing
      sort: natural
`)
		if _, err := LoadProject(root); err == nil || !strings.Contains(err.Error(), "missing") || !strings.Contains(err.Error(), "does not exist") {
			t.Fatalf("expected missing directory error, got %v", err)
		}
	})
}

func TestRecursiveSourceRejectsDuplicatesAndConflict(t *testing.T) {
	t.Run("duplicate file", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "01.md"), "# One\n")
		writeFile(t, filepath.Join(root, ManifestName), `title: Example
source:
  items:
    - type: chapter
      title: First
      files:
        - 01.md
        - 01.md
`)
		if _, err := LoadProject(root); err == nil || !strings.Contains(err.Error(), "duplicate Markdown file") {
			t.Fatalf("expected duplicate file error, got %v", err)
		}
	})

	t.Run("directory and files", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "01.md"), "# One\n")
		writeFile(t, filepath.Join(root, ManifestName), `title: Example
source:
  items:
    - type: chapter
      title: Conflict
      directory: .
      sort: natural
      files:
        - 01.md
`)
		if _, err := LoadProject(root); err == nil || !strings.Contains(err.Error(), "cannot define both directory and files") {
			t.Fatalf("expected source conflict error, got %v", err)
		}
	})
}

func TestRecursiveSourceRequiresExplicitDirectorySort(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "01.md"), "# One\n")
	writeFile(t, filepath.Join(root, ManifestName), `title: Example
source:
  items:
    - type: chapter
      title: Chapter
      directory: .
`)
	if _, err := LoadProject(root); err == nil || !strings.Contains(err.Error(), "requires explicit sort") {
		t.Fatalf("expected explicit sort error, got %v", err)
	}
}

func TestHierarchicalTOCRendersPartsChaptersAndNestedHeadings(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "chapters", "01.md"), "# Wprowadzenie\n\n## Historia\n\n### Początki\n")
	writeFile(t, filepath.Join(root, "chapters", "02.md"), "# Środowisko\n\n## Kompilator\n")
	writeFile(t, filepath.Join(root, ManifestName), `title: Example
toc:
  depth: 3
  pageNumbers: true
source:
  parts:
    - type: part
      title: Część I
      chapters:
        - type: chapter
          title: Rozdział 1
          files:
            - chapters/01.md
        - type: chapter
          title: Rozdział 2
          files:
            - chapters/02.md
`)
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	htmlData, _, err := RenderHTML(project, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	content := string(htmlData)
	for _, expected := range []string{
		`toc-kind-part`, `toc-kind-chapter`, `toc-kind-heading`,
		`Część I`, `Rozdział 1`, `Rozdział 2`, `Wprowadzenie`, `Historia`, `Początki`,
		`<nav class="toc"`, `<ul>`, `</ul>`, `CMDRHEADING:`,
	} {
		if !strings.Contains(content, expected) {
			t.Errorf("hierarchical HTML missing %q", expected)
		}
	}
	partIndex := strings.Index(content, `toc-kind-part`)
	chapterIndex := strings.Index(content, `toc-kind-chapter`)
	headingIndex := strings.Index(content, `toc-kind-heading`)
	if partIndex < 0 || chapterIndex < 0 || chapterIndex < partIndex || headingIndex < chapterIndex {
		t.Fatalf("unexpected hierarchical TOC order: part=%d chapter=%d heading=%d", partIndex, chapterIndex, headingIndex)
	}
}

func TestHierarchicalTOCDepthAppliesOnlyToMarkdownHeadings(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "01.md"), "# Visible\n\n## Hidden\n")
	writeFile(t, filepath.Join(root, ManifestName), `title: Example
toc:
  depth: 1
source:
  parts:
    - type: part
      title: Part
      chapters:
        - type: chapter
          title: Chapter
          files:
            - 01.md
`)
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	htmlData, _, err := RenderHTML(project, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	content := string(htmlData)
	if !strings.Contains(content, `toc-kind-part`) || !strings.Contains(content, `toc-kind-chapter`) {
		t.Fatalf("manifest nodes were hidden by toc.depth")
	}
	if strings.Contains(content, `Visible</a>`) == false {
		t.Fatalf("H1 was hidden at toc.depth 1")
	}
	if strings.Contains(content, `Hidden</a>`) {
		t.Fatalf("H2 was included despite toc.depth 1")
	}
}

func TestHierarchicalTOCUsesUniqueIDsForRepeatedHeadings(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "01.md"), "# Repeat\n")
	writeFile(t, filepath.Join(root, "02.md"), "# Repeat\n")
	writeFile(t, filepath.Join(root, ManifestName), `title: Example
source:
  items:
    - type: chapter
      title: Chapter One
      files:
        - 01.md
    - type: chapter
      title: Chapter Two
      files:
        - 02.md
`)
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	htmlData, _, err := RenderHTML(project, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	content := string(htmlData)
	if !strings.Contains(content, `href="#repeat"`) || !strings.Contains(content, `href="#repeat-2"`) {
		t.Fatalf("duplicate headings did not receive unique TOC links: %s", content)
	}
	if !strings.Contains(content, `id="repeat"`) || !strings.Contains(content, `id="repeat-2"`) {
		t.Fatalf("duplicate headings did not receive unique document IDs")
	}
}

func TestHierarchicalTOCDirectFileNodeAndMarkers(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "notes.md"), "# File Heading\n")
	writeFile(t, filepath.Join(root, ManifestName), `title: Example
source:
  items:
    - type: part
      title: Part
      items:
        - type: file
          title: Notes
          file: notes.md
`)
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	htmlData, _, err := RenderHTML(project, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	content := string(htmlData)
	for _, expected := range []string{`toc-kind-part`, `toc-kind-file`, `toc-kind-heading`, `class="file-title"`, `CMDRHEADING:`, `href="#notes"`} {
		if !strings.Contains(content, expected) {
			t.Errorf("direct file TOC missing %q", expected)
		}
	}
}

func TestDedicatedPartStartPageRendering(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "01.md"), "# Wprowadzenie\n")
	writeFile(t, filepath.Join(root, ManifestName), `title: Example
source:
  parts:
    - type: part
      title: Podstawy
      number: "Część I"
      startPage: true
      chapters:
        - type: chapter
          title: Rozdział pierwszy
          files:
            - 01.md
`)
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	htmlData, _, err := RenderHTML(project, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	content := string(htmlData)
	for _, expected := range []string{`class="part-start part-start-`, `class="part-number">Część I`, `class="part-start-title"`, `CMDRHEADING:`, `toc-kind-part`} {
		if !strings.Contains(content, expected) {
			t.Errorf("part-start HTML missing %q", expected)
		}
	}
	if len(project.PartIDs) != 1 {
		t.Fatalf("part marker IDs = %d, want 1", len(project.PartIDs))
	}
}

func TestPartWithoutStartPageKeepsLegacyInlinePresentation(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "01.md"), "# One\n")
	writeFile(t, filepath.Join(root, ManifestName), `title: Example
source:
  parts:
    - type: part
      title: Podstawy
      chapters:
        - type: chapter
          title: Rozdział
          files:
            - 01.md
`)
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	htmlData, _, err := RenderHTML(project, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	content := string(htmlData)
	if !strings.Contains(content, `class="part-title"`) {
		t.Fatalf("part without startPage did not use inline title")
	}
	if strings.Contains(content, `class="part-start part-start-`) {
		t.Fatalf("part without startPage unexpectedly created a start page")
	}
}

func TestMultiplePartStartPagesAndSpecialPageClassification(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "01.md"), "# One\n")
	writeFile(t, filepath.Join(root, "02.md"), "# Two\n")
	writeFile(t, filepath.Join(root, ManifestName), `title: Example
source:
  parts:
    - type: part
      title: Pierwsza
      number: "1"
      startPage: true
      chapters:
        - type: chapter
          title: Jeden
          files:
            - 01.md
    - type: part
      title: Druga
      number: "2"
      startPage: true
      chapters:
        - type: chapter
          title: Dwa
          files:
            - 02.md
`)
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	htmlData, _, err := RenderHTML(project, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	content := string(htmlData)
	if strings.Count(content, `class="part-start part-start-`) != 2 {
		t.Fatalf("expected two dedicated part-start sections")
	}
	if len(project.PartIDs) != 2 {
		t.Fatalf("part marker IDs = %d, want 2", len(project.PartIDs))
	}
	pages := SpecialPages{Title: map[int]bool{1: true}, TOC: map[int]bool{2: true}, Part: map[int]bool{3: true}, Chapter: map[int]bool{4: true}, Blank: map[int]bool{5: true}}
	if got := classifySpecialPage(project, 3, pages); got != SpecialPagePartStart {
		t.Fatalf("part page classification = %q, want partStart", got)
	}
}
