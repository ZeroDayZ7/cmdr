package book

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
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
	for _, expected := range []string{"data:image/png;base64,", "href=\"#repeated-heading\"", "href=\"#subheading\"", "<table>", "toc-pagination-note"} {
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
	_, err := FindBrowser(missing)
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

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
