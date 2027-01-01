package book

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"math"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/zerodayz7/cmdr/internal/globalconfig"
)

type Heading struct {
	Level int
	Title string
	ID    string
}

type TOCNode struct {
	Kind         string
	Title        string
	ID           string
	Level        int
	ChapterIndex int
	Number       string
	StartPage    bool
	Children     []*TOCNode
}

type CheckResult struct {
	Chapters      int
	MarkdownFiles int
	Images        int
	Stylesheets   int
	Warnings      []string
}

type RenderOptions struct {
	Theme string
}

func Check(root string) (CheckResult, error) {
	project, err := LoadProject(root)
	if err != nil {
		return CheckResult{}, err
	}
	_, result, err := RenderHTML(project, RenderOptions{})
	return result, err
}

func RenderHTML(project *Project, options RenderOptions) ([]byte, CheckResult, error) {
	result := CheckResult{Chapters: len(project.Manifest.Source.Chapters), MarkdownFiles: len(project.Files)}
	var highlightCSS bytes.Buffer
	markdown := goldmark.New(
		goldmark.WithExtensions(extension.GFM, extension.Footnote, highlighting.NewHighlighting(
			highlighting.WithStyle("github"),
			highlighting.WithGuessLanguage(false),
			highlighting.WithFormatOptions(chromahtml.WithClasses(true)),
			highlighting.WithCSSWriter(&highlightCSS),
		)),
		goldmark.WithParserOptions(parser.WithAttribute()),
	)
	renderedFiles := make([]renderedFile, 0, len(project.Files))
	chapterHeadings := make(map[int][]Heading)
	chapterIDs := make(map[int]string)
	usedIDs := make(map[string]int)

	for _, file := range project.Files {
		source, err := os.ReadFile(file.Path)
		if err != nil {
			return nil, result, fmt.Errorf("read Markdown file %s: %w", relativePath(project.Root, file.Path), err)
		}
		document := markdown.Parser().Parse(text.NewReader(source))
		fileHeadings := make([]Heading, 0)
		if err := ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
			if !entering {
				return ast.WalkContinue, nil
			}
			switch typed := node.(type) {
			case *ast.Image:
				destination := string(typed.Destination)
				resolved, err := resolveImage(project.Root, file.Path, destination)
				if err != nil {
					return ast.WalkStop, err
				}
				typed.Destination = []byte(resolved)
				result.Images++
			case *ast.Heading:
				title := inlineText(typed, source)
				if title == "" {
					return ast.WalkContinue, nil
				}
				id := uniqueHeadingID(slug(title), usedIDs)
				typed.SetAttributeString("id", id)
				fileHeadings = append(fileHeadings, Heading{Level: typed.Level, Title: title, ID: id})
			}
			return ast.WalkContinue, nil
		}); err != nil {
			return nil, result, fmt.Errorf("process %s: %w", relativePath(project.Root, file.Path), err)
		}

		if _, exists := chapterIDs[file.ChapterIndex]; !exists {
			chapter := project.Manifest.Source.Chapters[file.ChapterIndex]
			if !strings.EqualFold(chapter.Kind, "file") {
				chapterIDs[file.ChapterIndex] = uniqueHeadingID(slug(chapter.Title), usedIDs)
			}
		}
		chapterHeadings[file.ChapterIndex] = append(chapterHeadings[file.ChapterIndex], fileHeadings...)

		var rendered bytes.Buffer
		if err := markdown.Renderer().Render(&rendered, source, document); err != nil {
			return nil, result, fmt.Errorf("render %s: %w", relativePath(project.Root, file.Path), err)
		}
		renderedFiles = append(renderedFiles, renderedFile{MarkdownFile: file, Rendered: insertHeadingMarkers(rendered.Bytes(), fileHeadings), Headings: fileHeadings})
	}

	project.PartIDs = nil
	tocNodes, partByChapter, chapterNodes := buildPublicationTOC(project, chapterHeadings, chapterIDs, usedIDs)
	project.ChapterIDs = make(map[int]string, len(chapterIDs))
	for chapterIndex, chapterID := range chapterIDs {
		project.ChapterIDs[chapterIndex] = chapterID
	}

	var body strings.Builder
	previousChapter := -1
	previousPartID := ""
	for _, item := range renderedFiles {
		file := item.MarkdownFile
		if previousChapter != file.ChapterIndex {
			if previousChapter >= 0 {
				body.WriteString("</section>\n")
			}

			partNode := partByChapter[file.ChapterIndex]
			partID := ""
			if partNode != nil {
				partID = partNode.ID
			}
			if partID != "" && partID != previousPartID {
				if previousPartID != "" {
					body.WriteString("</section>\n")
				}
				markerKey := hex.EncodeToString([]byte(partID))
				if partNode.StartPage {
					fmt.Fprintf(&body, `<section class="part-start part-start-%s" aria-label="%s">`+"\n", html.EscapeString(partID), html.EscapeString(partNode.Title))
					body.WriteString(`<span class="cmdr-page-marker">CMDRHEADING:`)
					body.WriteString(markerKey)
					body.WriteString("</span>\n")
					if partNode.Number != "" {
						fmt.Fprintf(&body, `<p class="part-number">%s</p>`+"\n", html.EscapeString(partNode.Number))
					}
					fmt.Fprintf(&body, `<h1 id="%s" class="part-start-title">%s</h1>`+"\n", html.EscapeString(partID), html.EscapeString(partNode.Title))
					body.WriteString("</section>\n")
				} else {
					fmt.Fprintf(&body, `<h1 id="%s" class="part-title">%s</h1>`+"\n", html.EscapeString(partID), html.EscapeString(partNode.Title))
				}
				fmt.Fprintf(&body, `<section class="part part-%s" aria-label="%s">`+"\n", html.EscapeString(partID), html.EscapeString(partNode.Title))
				previousPartID = partID
			}

			chapter := project.Manifest.Source.Chapters[file.ChapterIndex]
			chapterID := chapterIDs[file.ChapterIndex]
			chapterNode := chapterNodes[file.ChapterIndex]
			if chapterNode == nil {
				chapterNode = &TOCNode{Kind: "chapter", Title: chapter.Title, ID: chapterID}
			}
			if strings.EqualFold(chapter.Kind, "file") {
				markerKey := hex.EncodeToString([]byte(chapterNode.ID))
				fmt.Fprintf(&body, `<span class="cmdr-page-marker">CMDRHEADING:%s</span>`+"\n", markerKey)
				fmt.Fprintf(&body, `<h1 id="%s" class="file-title">%s</h1>`+"\n", html.EscapeString(chapterNode.ID), html.EscapeString(chapterNode.Title))
				fmt.Fprintf(&body, `<section class="file file-%s" aria-label="%s">`+"\n", html.EscapeString(chapterNode.ID), html.EscapeString(chapterNode.Title))
			} else {
				markerKey := hex.EncodeToString([]byte(chapterID))
				fmt.Fprintf(&body, `<span class="cmdr-page-marker">CMDRHEADING:%s</span>`+"\n", markerKey)
				fmt.Fprintf(&body, `<h1 id="%s" class="chapter-title">%s</h1>`+"\n", html.EscapeString(chapterID), html.EscapeString(chapter.Title))
				fmt.Fprintf(&body, `<section class="chapter chapter-%s" aria-label="%s">`+"\n", html.EscapeString(chapterID), html.EscapeString(chapter.Title))
			}
			previousChapter = file.ChapterIndex
		}
		body.Write(item.Rendered)
	}
	if previousChapter >= 0 {
		body.WriteString("</section>\n")
	}
	if previousPartID != "" {
		body.WriteString("</section>\n")
	}

	styles, count, err := loadStyles(project, options.Theme)
	if err != nil {
		return nil, result, err
	}
	result.Stylesheets = count
	pageCSS, err := pageRulesForPublication(project.Manifest.Page)
	if err != nil {
		return nil, result, err
	}
	typographyCSS, err := generateTypographyCSS(project)
	if err != nil {
		return nil, result, err
	}
	paginationCSS, err := generatePaginationCSS(project)
	if err != nil {
		return nil, result, err
	}
	combinedCSS := highlightCSS.String() + "\n" + styles + "\n" + typographyCSS + "\n" + paginationCSS + "\n" + pageCSS
	if err := validateEmbeddedCSS([]byte(combinedCSS)); err != nil {
		return nil, result, fmt.Errorf("generated CSS: %w", err)
	}
	var out strings.Builder
	out.WriteString("<!doctype html>\n<html lang=\"")
	out.WriteString(html.EscapeString(project.Manifest.Language))
	out.WriteString("\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	fmt.Fprintf(&out, "<title>%s</title>\n", html.EscapeString(project.Manifest.Title))
	out.WriteString("<style>")
	out.WriteString(highlightCSS.String())
	out.WriteByte('\n')
	out.WriteString(styles)
	out.WriteByte('\n')
	out.WriteString(typographyCSS)
	out.WriteByte('\n')
	out.WriteString(paginationCSS)
	out.WriteByte('\n')
	out.WriteString(pageCSS)
	out.WriteString("</style>\n</head>\n<body>\n")
	fmt.Fprintf(&out, `<header class="title-page"><span class="cmdr-page-marker">CMDRPAGE:title</span><p class="eyebrow">%s</p><h1>%s</h1>`, html.EscapeString(strings.ToUpper(project.Manifest.Language)), html.EscapeString(project.Manifest.Title))
	if project.Manifest.Subtitle != "" {
		fmt.Fprintf(&out, `<p class="subtitle">%s</p>`, html.EscapeString(project.Manifest.Subtitle))
	}
	if project.Manifest.Author != "" {
		fmt.Fprintf(&out, `<p class="author">%s</p>`, html.EscapeString(project.Manifest.Author))
	}
	if !boolValue(project.Manifest.TOC.Enabled, true) {
		out.WriteString("</header>\n")
	} else {
		out.WriteString("</header>\n<nav class=\"toc\" aria-label=\"Table of contents\"><span class=\"cmdr-page-marker\">CMDRPAGE:toc</span><h1>Spis treści</h1><ul>\n")
		writeHierarchicalTOC(&out, tocNodes, project.Manifest.TOC)
		out.WriteString("</ul></nav>\n")
	}
	out.WriteString("<main>\n")
	out.WriteString(body.String())
	out.WriteString("</main>\n</body>\n</html>\n")
	return []byte(out.String()), result, nil
}

func RenderMarkdownHTML(markdownPath string) ([]byte, error) {
	return RenderMarkdownHTMLWithThemeAndImageFitAndMargin(markdownPath, "technical", "", -1)
}

// RenderMarkdownHTMLWithTheme renders one Markdown document using a built-in publication profile,
// the quick-export profile, or a CSS file relative to the Markdown document.
func RenderMarkdownHTMLWithTheme(markdownPath, theme string) ([]byte, error) {
	return RenderMarkdownHTMLWithThemeAndImageFitAndMargin(markdownPath, theme, "", -1)
}

// RenderMarkdownHTMLWithThemeAndImageFit renders a standalone Markdown document and optionally
// applies an explicit full-page image layout. An empty imageFit preserves standard Markdown layout.
func RenderMarkdownHTMLWithThemeAndImageFit(markdownPath, theme, imageFit string) ([]byte, error) {
	return RenderMarkdownHTMLWithThemeAndImageFitAndMargin(markdownPath, theme, imageFit, -1)
}

// RenderMarkdownHTMLWithThemeAndImageFitAndMargin renders one standalone Markdown document.
// A negative margin value means that no margin override is applied.
func RenderMarkdownHTMLWithThemeAndImageFitAndMargin(markdownPath, theme, imageFit string, marginMM float64) ([]byte, error) {
	if math.IsNaN(marginMM) || math.IsInf(marginMM, 0) {
		return nil, fmt.Errorf("margin must be a finite number of millimeters")
	}
	if marginMM < 0 && marginMM != -1 {
		return nil, fmt.Errorf("margin must be non-negative")
	}
	if marginMM >= 0 && marginMM > 100 {
		return nil, fmt.Errorf("margin %.6g mm is too large (maximum 100 mm)", marginMM)
	}
	imageFit = strings.ToLower(strings.TrimSpace(imageFit))
	if imageFit != "" && imageFit != "cover" && imageFit != "contain" {
		return nil, fmt.Errorf("unsupported image fit %q (choose cover or contain)", imageFit)
	}
	absPath, err := filepath.Abs(markdownPath)
	if err != nil {
		return nil, fmt.Errorf("resolve Markdown path: %w", err)
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("access Markdown file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("markdown path is not a regular file: %s", absPath)
	}
	if !strings.EqualFold(filepath.Ext(absPath), ".md") {
		return nil, fmt.Errorf("markdown input must end with .md: %s", absPath)
	}
	source, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("read Markdown file: %w", err)
	}
	var highlightCSS bytes.Buffer
	markdown := goldmark.New(
		goldmark.WithExtensions(extension.GFM, extension.Footnote, highlighting.NewHighlighting(
			highlighting.WithStyle("github"),
			highlighting.WithGuessLanguage(false),
			highlighting.WithFormatOptions(chromahtml.WithClasses(true)),
			highlighting.WithCSSWriter(&highlightCSS),
		)),
		goldmark.WithParserOptions(parser.WithAttribute()),
	)
	document := markdown.Parser().Parse(text.NewReader(source))
	if err := ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		image, ok := node.(*ast.Image)
		if !ok {
			return ast.WalkContinue, nil
		}
		resolved, resolveErr := embedStandaloneImage(absPath, string(image.Destination))
		if resolveErr != nil {
			return ast.WalkStop, resolveErr
		}
		image.Destination = []byte(resolved)
		return ast.WalkContinue, nil
	}); err != nil {
		return nil, fmt.Errorf("process standalone Markdown: %w", err)
	}
	var body bytes.Buffer
	if err := markdown.Renderer().Render(&body, source, document); err != nil {
		return nil, fmt.Errorf("render standalone Markdown: %w", err)
	}
	title := strings.TrimSuffix(filepath.Base(absPath), filepath.Ext(absPath))
	themeCSS, err := standaloneThemeCSS(filepath.Dir(absPath), theme)
	if err != nil {
		return nil, err
	}
	css := highlightCSS.String() + "\n" + baseProfileCSSTemplate + "\n" + "@page { size: A4 portrait; margin: 20mm; }\n@media print { html, body { background: #fff; } body { max-width: none; margin: 0; padding: 0; } }\n" + themeCSS
	switch imageFit {
	case "":
		css += `
@media print {
  img { max-width: 100% !important; max-height: 257mm !important; width: auto !important; height: auto !important; object-fit: contain; margin: 1em auto !important; break-inside: avoid-page !important; page-break-inside: avoid !important; }
  figure { break-inside: avoid-page !important; page-break-inside: avoid !important; }
}
`
	case "cover":
		css += `
@page { size: A4 portrait; margin: 0 !important; }
@media print {
  html, body, main { width: 210mm !important; height: 297mm !important; max-width: none !important; max-height: none !important; margin: 0 !important; padding: 0 !important; overflow: hidden !important; background: #fff !important; }
  body > main > p { width: 210mm !important; height: 297mm !important; margin: 0 !important; padding: 0 !important; overflow: hidden !important; break-after: page; page-break-after: always; }
  body > main > p:last-child { break-after: auto; page-break-after: auto; }
  body > main > p > img { width: 210mm !important; height: 297mm !important; max-width: none !important; max-height: none !important; margin: 0 !important; padding: 0 !important; display: block !important; object-fit: cover !important; object-position: center !important; break-inside: avoid !important; page-break-inside: avoid !important; }
}
`
	case "contain":
		pageMarginMM := float64(0)
		if marginMM >= 0 {
			pageMarginMM = marginMM
		}
		contentWidthMM := 210 - 2*pageMarginMM
		contentHeightMM := 297 - 2*pageMarginMM
		css += fmt.Sprintf(`
@page { size: A4 portrait; margin: %gmm !important; }
@media print {
  html, body, main { width: %gmm !important; height: %gmm !important; max-width: none !important; max-height: none !important; margin: 0 !important; padding: 0 !important; overflow: hidden !important; background: #fff !important; }
  body > main > p { width: %gmm !important; height: %gmm !important; margin: 0 !important; padding: 0 !important; display: flex !important; align-items: center !important; justify-content: center !important; overflow: hidden !important; break-after: page; page-break-after: always; }
  body > main > p:last-child { break-after: auto; page-break-after: auto; }
  body > main > p > img { width: %gmm !important; height: %gmm !important; max-width: %gmm !important; max-height: %gmm !important; margin: 0 !important; padding: 0 !important; display: block !important; object-fit: contain !important; object-position: center !important; break-inside: avoid !important; page-break-inside: avoid !important; }
}
`, pageMarginMM, contentWidthMM, contentHeightMM, contentWidthMM, contentHeightMM, contentWidthMM, contentHeightMM, contentWidthMM, contentHeightMM)
	}
	if imageFit == "" && marginMM >= 0 {
		css += fmt.Sprintf("\n@page { size: A4 portrait; margin: %gmm !important; }\n", marginMM)
	}
	if err := validateEmbeddedCSS([]byte(css)); err != nil {
		return nil, fmt.Errorf("standalone HTML CSS: %w", err)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "<!doctype html><html lang=\"pl-PL\"><head><meta charset=\"utf-8\"><title>%s</title><style>%s</style></head><body><main>", html.EscapeString(title), css)
	out.Write(body.Bytes())
	out.WriteString("</main></body></html>")
	return []byte(out.String()), nil
}

func standaloneThemeCSS(documentDir, theme string) (string, error) {
	theme = strings.TrimSpace(theme)
	if theme == "" {
		theme = "quick"
	}
	if strings.EqualFold(theme, "quick") {
		_, cssPath, ensureErr := globalconfig.EnsureQuickDefaults(quickProfileCSSTemplate)
		if ensureErr != nil {
			return quickProfileCSSTemplate, nil
		}
		content, readErr := os.ReadFile(cssPath)
		if readErr != nil {
			return quickProfileCSSTemplate, nil
		}
		content, embedErr := embedCSSResources(documentDir, filepath.Dir(cssPath), content)
		if embedErr != nil {
			return quickProfileCSSTemplate, nil
		}
		return string(content), nil
	}
	if profile := normalizePublicationProfile(theme); profile != "" {
		return publicationProfileCSS(profile), nil
	}
	if filepath.Ext(theme) == "" {
		return "", fmt.Errorf("unknown PDF theme %q (choose quick, technical, academic, history, classic, modern, or a CSS file)", theme)
	}
	cssPath := theme
	if !filepath.IsAbs(cssPath) {
		cssPath = filepath.Join(documentDir, cssPath)
	}
	relative, err := filepath.Rel(documentDir, cssPath)
	if err != nil {
		return "", fmt.Errorf("resolve PDF theme stylesheet: %w", err)
	}
	cssPath, err = projectPath(documentDir, filepath.ToSlash(relative))
	if err != nil {
		return "", fmt.Errorf("PDF theme stylesheet: %w", err)
	}
	content, err := os.ReadFile(cssPath)
	if err != nil {
		return "", fmt.Errorf("read PDF theme stylesheet %s: %w", theme, err)
	}
	content, err = embedCSSResources(documentDir, filepath.Dir(cssPath), content)
	if err != nil {
		return "", fmt.Errorf("PDF theme stylesheet %s: %w", theme, err)
	}
	return string(content), nil
}

func embedStandaloneImage(markdownPath, destination string) (string, error) {
	parsed, err := url.Parse(destination)
	if err != nil {
		return "", fmt.Errorf("invalid image reference %q: %w", destination, err)
	}
	if parsed.Scheme != "" || strings.HasPrefix(destination, "//") {
		return "", fmt.Errorf("external image references are not allowed: %s", destination)
	}
	name, err := url.PathUnescape(parsed.Path)
	if err != nil {
		return "", fmt.Errorf("invalid image path %q: %w", destination, err)
	}
	path := filepath.Clean(filepath.Join(filepath.Dir(markdownPath), filepath.FromSlash(strings.ReplaceAll(name, `\\`, "/"))))
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read image %q: %w", destination, err)
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png":
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data), nil
	case ".jpg", ".jpeg":
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data), nil
	case ".svg":
		return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(data), nil
	case ".webp":
		return "data:image/webp;base64," + base64.StdEncoding.EncodeToString(data), nil
	default:
		return "", fmt.Errorf("unsupported image format %q", ext)
	}
}

func resolveImage(root, markdownPath, destination string) (string, error) {
	parsed, err := url.Parse(destination)
	if err != nil {
		return "", fmt.Errorf("invalid image reference %q: %w", destination, err)
	}
	if parsed.Scheme != "" || strings.HasPrefix(destination, "//") {
		return "", fmt.Errorf("external image references are not allowed: %s", destination)
	}
	name, err := url.PathUnescape(parsed.Path)
	if err != nil {
		return "", fmt.Errorf("invalid image path %q: %w", destination, err)
	}
	path := filepath.Clean(filepath.Join(filepath.Dir(markdownPath), filepath.FromSlash(strings.ReplaceAll(name, `\`, "/"))))
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return "", fmt.Errorf("resolve image path %q: %w", destination, err)
	}
	path, err = projectPath(root, filepath.ToSlash(relative))
	if err != nil {
		return "", fmt.Errorf("image path %q: %w", destination, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("image %q referenced by %s: %w", destination, relativePath(root, markdownPath), err)
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".png" && ext != ".jpg" && ext != ".jpeg" && ext != ".svg" && ext != ".webp" {
		return "", fmt.Errorf("unsupported image format %q in %s", ext, relativePath(root, markdownPath))
	}
	contentType := mime.TypeByExtension(ext)
	if ext == ".svg" {
		contentType = "image/svg+xml"
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

func loadStyles(project *Project, themeOverride string) (string, int, error) {
	var result strings.Builder
	basePath := filepath.Join(project.Root, "styles", "base.css")
	baseLoaded := false
	if data, err := os.ReadFile(basePath); err == nil {
		if err := validateEmbeddedCSS(data); err != nil {
			return "", 0, fmt.Errorf("stylesheet styles/base.css: %w", err)
		}
		fmt.Fprintf(&result, "\n/* styles/base.css */\n")
		result.Write(data)
		result.WriteByte('\n')
		baseLoaded = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", 0, fmt.Errorf("read stylesheet styles/base.css: %w", err)
	}
	if !baseLoaded {
		result.WriteString(baseProfileCSSTemplate)
	}

	styles := make([]string, 0, len(project.Manifest.Styles)+1)
	theme := strings.TrimSpace(themeOverride)
	if theme == "" {
		theme = strings.TrimSpace(project.Manifest.Theme)
	}
	if theme == "" {
		theme = "technical"
	}
	profileLoaded := false
	if filepath.Ext(theme) == "" && isPublicationProfile(theme) {
		profileName := normalizePublicationProfile(theme)
		profilePathName := strings.ToLower(strings.TrimSpace(theme))
		profilePath := filepath.Join("styles", profilePathName+".css")
		fullProfilePath := filepath.Join(project.Root, profilePath)
		if _, err := os.Stat(fullProfilePath); err == nil {
			styles = append(styles, profilePath)
			profileLoaded = true
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", 0, fmt.Errorf("read publication profile %s: %w", theme, err)
		} else {
			fmt.Fprintf(&result, "\n/* built-in profile: %s */\n", profileName)
			result.WriteString(publicationProfileCSS(profileName))
			result.WriteByte('\n')
			profileLoaded = true
		}
	} else if filepath.Ext(theme) != "" {
		styles = append(styles, theme)
	} else {
		profilePath := filepath.Join("styles", theme+".css")
		if _, err := os.Stat(filepath.Join(project.Root, profilePath)); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return "", 0, fmt.Errorf("unknown publication profile or stylesheet %q", theme)
			}
			return "", 0, fmt.Errorf("check publication profile %q: %w", theme, err)
		}
		styles = append(styles, profilePath)
		profileLoaded = true
	}
	if !profileLoaded {
		profileCSS := publicationProfileCSS("technical")
		result.WriteString(profileCSS)
	}
	styles = append(styles, project.Manifest.Styles...)
	for _, name := range styles {
		path, err := projectPath(project.Root, name)
		if err != nil {
			return "", 0, fmt.Errorf("stylesheet: %w", err)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return "", 0, fmt.Errorf("read stylesheet %s: %w", name, err)
		}
		if err := validateEmbeddedCSS(content); err != nil {
			return "", 0, fmt.Errorf("stylesheet %s: %w", name, err)
		}
		content, err = embedCSSResources(project.Root, filepath.Dir(path), content)
		if err != nil {
			return "", 0, fmt.Errorf("stylesheet %s: %w", name, err)
		}
		fmt.Fprintf(&result, "\n/* %s */\n", filepath.ToSlash(name))
		result.Write(content)
		result.WriteByte('\n')
	}
	return result.String(), len(styles), nil
}

func validateEmbeddedCSS(css []byte) error {
	lower := strings.ToLower(string(css))
	if strings.Contains(lower, "</style") {
		return fmt.Errorf("CSS must not contain a closing style element")
	}
	for i := 0; i < len(css); {
		if css[i] == '/' && i+1 < len(css) && css[i+1] == '*' {
			if end := cssCommentEnd(css, i+2); end >= 0 {
				i = end
				continue
			}
			return fmt.Errorf("unterminated CSS comment")
		}
		if css[i] == '\'' || css[i] == '"' {
			end, ok := cssStringEnd(css, i)
			if !ok {
				return fmt.Errorf("unterminated CSS string")
			}
			i = end
			continue
		}
		if hasCSSIdentifier(css, i, "@import") {
			return fmt.Errorf("@import is not allowed; combine stylesheets into project-local CSS")
		}
		if hasCSSIdentifier(css, i, "url(") {
			end, value, ok := cssURLAt(css, i)
			if !ok {
				return fmt.Errorf("malformed CSS url() resource")
			}
			if err := validateCSSResource(value); err != nil {
				return err
			}
			i = end
			continue
		}
		i++
	}
	return nil
}

func cssCommentEnd(css []byte, start int) int {
	for i := start; i+1 < len(css); i++ {
		if css[i] == '*' && css[i+1] == '/' {
			return i + 2
		}
	}
	return -1
}

func cssStringEnd(css []byte, start int) (int, bool) {
	quote := css[start]
	escaped := false
	for i := start + 1; i < len(css); i++ {
		if escaped {
			escaped = false
			continue
		}
		if css[i] == '\\' {
			escaped = true
			continue
		}
		if css[i] == quote {
			return i + 1, true
		}
	}
	return start, false
}

func hasCSSIdentifier(css []byte, start int, ident string) bool {
	if start+len(ident) > len(css) {
		return false
	}
	if !strings.EqualFold(string(css[start:start+len(ident)]), ident) {
		return false
	}
	if start > 0 {
		previous := css[start-1]
		if (previous >= 'a' && previous <= 'z') || (previous >= 'A' && previous <= 'Z') || (previous >= '0' && previous <= '9') || previous == '-' || previous == '_' {
			return false
		}
	}
	return true
}

func cssURLAt(css []byte, start int) (int, string, bool) {
	i := start + len("url(")
	for i < len(css) {
		if css[i] == '\'' || css[i] == '"' {
			end, ok := cssStringEnd(css, i)
			if !ok {
				return start, "", false
			}
			i = end
			continue
		}
		if css[i] == ')' {
			value := strings.TrimSpace(string(css[start+len("url(") : i]))
			if len(value) >= 2 && ((value[0] == '\'' && value[len(value)-1] == '\'') || (value[0] == '"' && value[len(value)-1] == '"')) {
				value = value[1 : len(value)-1]
			}
			return i + 1, strings.TrimSpace(value), true
		}
		i++
	}
	return start, "", false
}

func validateCSSResource(value string) error {
	if value == "" {
		return fmt.Errorf("CSS url() resource must not be empty")
	}
	if strings.HasPrefix(value, "#") {
		return nil
	}
	if strings.HasPrefix(value, "data:font/ttf;base64,") || strings.HasPrefix(value, "data:font/otf;base64,") {
		return nil
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return fmt.Errorf("invalid CSS resource %q: %w", value, err)
	}
	if parsed.Scheme != "" || strings.HasPrefix(value, "//") {
		return fmt.Errorf("external CSS resource is not allowed: %s", value)
	}
	return nil
}

func embedCSSResources(root, base string, css []byte) ([]byte, error) {
	if err := validateEmbeddedCSS(css); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	last := 0
	for i := 0; i < len(css); {
		if css[i] == '/' && i+1 < len(css) && css[i+1] == '*' {
			end := cssCommentEnd(css, i+2)
			if end < 0 {
				return nil, fmt.Errorf("unterminated CSS comment")
			}
			i = end
			continue
		}
		if css[i] == '\'' || css[i] == '"' {
			end, ok := cssStringEnd(css, i)
			if !ok {
				return nil, fmt.Errorf("unterminated CSS string")
			}
			i = end
			continue
		}
		if !hasCSSIdentifier(css, i, "url(") {
			i++
			continue
		}
		end, value, ok := cssURLAt(css, i)
		if !ok {
			return nil, fmt.Errorf("malformed CSS url() resource")
		}
		if strings.HasPrefix(value, "#") {
			i = end
			continue
		}
		if strings.HasPrefix(value, "data:font/ttf;base64,") || strings.HasPrefix(value, "data:font/otf;base64,") {
			i = end
			continue
		}
		parsed, err := url.Parse(value)
		if err != nil {
			return nil, fmt.Errorf("invalid CSS resource %q: %w", value, err)
		}
		name, err := url.PathUnescape(parsed.Path)
		if err != nil {
			return nil, fmt.Errorf("invalid CSS resource path %q: %w", value, err)
		}
		path := filepath.Clean(filepath.Join(base, filepath.FromSlash(strings.ReplaceAll(name, `\`, "/"))))
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return nil, err
		}
		path, err = projectPath(root, filepath.ToSlash(relative))
		if err != nil {
			return nil, fmt.Errorf("CSS resource %q: %w", value, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("missing CSS resource %q: %w", value, err)
		}
		mediaType := mime.TypeByExtension(filepath.Ext(path))
		if mediaType == "" {
			mediaType = "application/octet-stream"
		}
		out.Write(css[last:i])
		fmt.Fprintf(&out, "url(data:%s;base64,%s)", mediaType, base64.StdEncoding.EncodeToString(data))
		last = end
		i = end
	}
	out.Write(css[last:])
	return out.Bytes(), nil
}

func pageRules(format PageFormat) (string, error) {
	pageSize := strings.ToUpper(format.PageSize)
	switch pageSize {
	case "LETTER":
		pageSize = "Letter"
	case "LEGAL":
		pageSize = "Legal"
	}
	validMeasure := regexp.MustCompile(`^[0-9]+(?:\\.[0-9]+)?(?:mm|cm|in|px|pt)$`)
	get := func(value, fallback string) (string, error) {
		if value == "" {
			value = fallback
		}
		if !validMeasure.MatchString(value) {
			return "", fmt.Errorf("invalid page margin %q (use a CSS length such as 22mm)", value)
		}
		return value, nil
	}
	top, err := get(format.Margins.Top, "22mm")
	if err != nil {
		return "", err
	}
	bottom, err := get(format.Margins.Bottom, "22mm")
	if err != nil {
		return "", err
	}
	orientation := strings.ToLower(format.Orientation)
	if format.MirrorMargins {
		inside, err := get(format.Margins.Inside, "25mm")
		if err != nil {
			return "", err
		}
		outside, err := get(format.Margins.Outside, "18mm")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("@page { size: %s %s; margin: %s %s %s %s; }\\n@page :left { margin-left: %s; margin-right: %s; }\\n@page :right { margin-left: %s; margin-right: %s; }\\n", pageSize, orientation, top, outside, bottom, inside, outside, inside, inside, outside), nil
	}
	left, err := get(format.Margins.Left, "25mm")
	if err != nil {
		return "", err
	}
	right, err := get(format.Margins.Right, "18mm")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("@page { size: %s %s; margin: %s %s %s %s; }\\n", pageSize, orientation, top, right, bottom, left), nil
}

func inlineText(node ast.Node, source []byte) string {
	var value strings.Builder
	_ = ast.Walk(node, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if textNode, ok := child.(*ast.Text); ok {
			value.Write(textNode.Segment.Value(source))
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(value.String())
}

func slug(value string) string {
	var result strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(value) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			result.WriteRune(r)
			lastDash = false
		} else if !lastDash && result.Len() > 0 {
			result.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(result.String(), "-")
}

func uniqueHeadingID(value string, used map[string]int) string {
	if value == "" {
		value = "section"
	}
	used[value]++
	if used[value] == 1 {
		return value
	}
	return fmt.Sprintf("%s-%d", value, used[value])
}

func relativePath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(path)
}

func boolValue(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

func buildPublicationTOC(project *Project, chapterHeadings map[int][]Heading, chapterIDs map[int]string, usedIDs map[string]int) ([]*TOCNode, map[int]*TOCNode, map[int]*TOCNode) {
	partByChapter := make(map[int]*TOCNode)
	chapterNodes := make(map[int]*TOCNode)
	depth := project.Manifest.TOC.Depth
	if depth < 1 {
		depth = 3
	}

	recursive := len(project.Manifest.Source.Parts) > 0 || len(project.Manifest.Source.Items) > 0 || len(project.Manifest.Source.Nodes) > 0 || len(project.Manifest.Source.Root) > 0 || len(project.Manifest.Source.Tree) > 0
	if !recursive {
		roots := make([]*TOCNode, 0, len(project.Manifest.Source.Chapters))
		for chapterIndex, chapter := range project.Manifest.Source.Chapters {
			chapterID := chapterIDs[chapterIndex]
			if chapterID == "" {
				chapterID = uniqueHeadingID(slug(chapter.Title), usedIDs)
				chapterIDs[chapterIndex] = chapterID
			}
			node := &TOCNode{Kind: "chapter", Title: chapter.Title, ID: chapterID, ChapterIndex: chapterIndex}
			node.Children = nestedHeadingNodes(chapterHeadings[chapterIndex], depth)
			chapterNodes[chapterIndex] = node
			roots = append(roots, node)
		}
		return roots, partByChapter, chapterNodes
	}

	var sourceRoots []SourceNode
	switch {
	case len(project.Manifest.Source.Parts) > 0:
		sourceRoots = append(sourceRoots, project.Manifest.Source.Parts...)
	case len(project.Manifest.Source.Items) > 0:
		sourceRoots = append(sourceRoots, project.Manifest.Source.Items...)
	case len(project.Manifest.Source.Nodes) > 0:
		sourceRoots = append(sourceRoots, project.Manifest.Source.Nodes...)
	case len(project.Manifest.Source.Root) > 0:
		sourceRoots = append(sourceRoots, project.Manifest.Source.Root...)
	case len(project.Manifest.Source.Tree) > 0:
		sourceRoots = append(sourceRoots, project.Manifest.Source.Tree...)
	}

	roots := make([]*TOCNode, 0, len(sourceRoots))
	chapterIndex := 0
	for _, root := range sourceRoots {
		appendPublicationNode(root, &roots, &chapterIndex, project, chapterHeadings, chapterIDs, usedIDs, depth, partByChapter, chapterNodes, nil)
	}
	return roots, partByChapter, chapterNodes
}

func appendPublicationNode(node SourceNode, roots *[]*TOCNode, chapterIndex *int, project *Project, chapterHeadings map[int][]Heading, chapterIDs map[int]string, usedIDs map[string]int, depth int, partByChapter map[int]*TOCNode, chapterNodes map[int]*TOCNode, partParent *TOCNode) {
	kind := nodeType(node)
	if kind == "part" {
		id := uniqueHeadingID(slug(node.Title), usedIDs)
		part := &TOCNode{Kind: "part", Title: node.Title, ID: id, Number: strings.TrimSpace(node.Number), StartPage: boolValue(node.StartPage, false)}
		*roots = append(*roots, part)
		project.PartIDs = append(project.PartIDs, id)
		children, _ := sourceNodeChildren(node)
		for _, child := range children {
			appendPublicationNode(child, &part.Children, chapterIndex, project, chapterHeadings, chapterIDs, usedIDs, depth, partByChapter, chapterNodes, part)
		}
		return
	}

	if kind == "file" || kind == "markdown" {
		name := node.File
		if name == "" {
			name = node.Path
		}
		title := strings.TrimSpace(node.Title)
		if title == "" && len(chapterHeadings[*chapterIndex]) > 0 {
			title = chapterHeadings[*chapterIndex][0].Title
		}
		if title == "" {
			title = filepath.Base(name)
		}
		id := uniqueHeadingID(slug(title), usedIDs)
		chapterIDs[*chapterIndex] = id
		fileNode := &TOCNode{Kind: "file", Title: title, ID: id, ChapterIndex: *chapterIndex}
		fileNode.Children = nestedHeadingNodes(chapterHeadings[*chapterIndex], depth)
		*roots = append(*roots, fileNode)
		chapterNodes[*chapterIndex] = fileNode
		if partParent != nil {
			partByChapter[*chapterIndex] = partParent
		}
		(*chapterIndex)++
		return
	}

	chapter := project.Manifest.Source.Chapters[*chapterIndex]
	title := strings.TrimSpace(node.Title)
	if title == "" {
		title = chapter.Title
	}
	id := chapterIDs[*chapterIndex]
	if id == "" {
		id = uniqueHeadingID(slug(title), usedIDs)
		chapterIDs[*chapterIndex] = id
	}
	chapterNode := &TOCNode{Kind: "chapter", Title: title, ID: id, ChapterIndex: *chapterIndex}
	chapterNode.Children = nestedHeadingNodes(chapterHeadings[*chapterIndex], depth)
	*roots = append(*roots, chapterNode)
	chapterNodes[*chapterIndex] = chapterNode
	if partParent != nil {
		partByChapter[*chapterIndex] = partParent
	}
	(*chapterIndex)++
}

func nestedHeadingNodes(headings []Heading, depth int) []*TOCNode {
	roots := make([]*TOCNode, 0)
	stack := make([]*TOCNode, 0)
	for _, heading := range headings {
		if heading.Level > depth {
			continue
		}
		node := &TOCNode{Kind: "heading", Title: heading.Title, ID: heading.ID, Level: heading.Level}
		for len(stack) > 0 && stack[len(stack)-1].Level >= heading.Level {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			roots = append(roots, node)
		} else {
			stack[len(stack)-1].Children = append(stack[len(stack)-1].Children, node)
		}
		stack = append(stack, node)
	}
	return roots
}

func insertHeadingMarkers(rendered []byte, headings []Heading) []byte {
	out := append([]byte(nil), rendered...)
	for _, heading := range headings {
		pattern := regexp.MustCompile(`<h([1-6])([^>]*\bid="` + regexp.QuoteMeta(heading.ID) + `"[^>]*)>`)
		markerKey := hex.EncodeToString([]byte(heading.ID))
		marker := []byte(`<span class="cmdr-page-marker">CMDRHEADING:` + markerKey + `</span><h$1$2>`)
		out = pattern.ReplaceAll(out, marker)
	}
	return out
}

func writeHierarchicalTOC(out *strings.Builder, nodes []*TOCNode, tocConfig TOCConfig) {
	for _, node := range nodes {
		className := "toc-node toc-kind-" + node.Kind
		if node.Kind == "heading" {
			className += fmt.Sprintf(" toc-level-%d", node.Level)
		}
		fmt.Fprintf(out, `<li class="%s"><div class="toc-entry"><a href="#%s">%s</a>`, className, html.EscapeString(node.ID), html.EscapeString(node.Title))
		if boolValue(tocConfig.PageNumbers, true) {
			fmt.Fprintf(out, `<span class="toc-page-number" data-target="#%s"></span>`, html.EscapeString(node.ID))
		}
		out.WriteString("</div>")
		if len(node.Children) > 0 {
			out.WriteString("<ul>\n")
			writeHierarchicalTOC(out, node.Children, tocConfig)
			out.WriteString("</ul>")
		}
		out.WriteString("</li>\n")
	}
}

type renderedFile struct {
	MarkdownFile MarkdownFile
	Rendered     []byte
	Headings     []Heading
}
