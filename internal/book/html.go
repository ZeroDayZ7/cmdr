package book

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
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
)

type Heading struct {
	Level int
	Title string
	ID    string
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

var cssURLPattern = regexp.MustCompile(`(?i)url\(\s*['"]?([^)'"\s]+)['"]?\s*\)`)
var cssImportPattern = regexp.MustCompile(`(?i)@import\s+`)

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
	var body strings.Builder
	var toc []Heading
	var previousChapter = -1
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
				heading := Heading{Level: typed.Level, Title: title, ID: id}
				fileHeadings = append(fileHeadings, heading)
			}
			return ast.WalkContinue, nil
		}); err != nil {
			return nil, result, fmt.Errorf("process %s: %w", relativePath(project.Root, file.Path), err)
		}
		if previousChapter != file.ChapterIndex {
			if previousChapter >= 0 {
				body.WriteString("</section>\n")
			}
			chapter := project.Manifest.Source.Chapters[file.ChapterIndex]
			chapterID := uniqueHeadingID(slug(chapter.Title), usedIDs)
			toc = append(toc, Heading{Level: 1, Title: chapter.Title, ID: chapterID})
			fmt.Fprintf(&body, `<section class="chapter" aria-label="%s">`+"\n", html.EscapeString(chapter.Title))
			fmt.Fprintf(&body, `<h1 id="%s" class="chapter-title">%s</h1>`+"\n", html.EscapeString(chapterID), html.EscapeString(chapter.Title))
			previousChapter = file.ChapterIndex
		}
		toc = append(toc, fileHeadings...)
		var rendered bytes.Buffer
		if err := markdown.Renderer().Render(&rendered, source, document); err != nil {
			return nil, result, fmt.Errorf("render %s: %w", relativePath(project.Root, file.Path), err)
		}
		body.Write(rendered.Bytes())
	}
	if previousChapter >= 0 {
		body.WriteString("</section>\n")
	}

	styles, count, err := loadStyles(project, options.Theme)
	if err != nil {
		return nil, result, err
	}
	result.Stylesheets = count
	pageCSS, err := pageRules(project.Manifest.Format)
	if err != nil {
		return nil, result, err
	}
	var out strings.Builder
	out.WriteString("<!doctype html>\n<html lang=\"")
	out.WriteString(html.EscapeString(project.Manifest.Language))
	out.WriteString("\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	fmt.Fprintf(&out, "<title>%s</title>\n", html.EscapeString(project.Manifest.Title))
	out.WriteString("<style>")
	out.WriteString(pageCSS)
	out.WriteByte('\n')
	out.WriteString(highlightCSS.String())
	out.WriteByte('\n')
	out.WriteString(styles)
	out.WriteString("</style>\n</head>\n<body>\n")
	fmt.Fprintf(&out, `<header class="title-page"><p class="eyebrow">%s</p><h1>%s</h1>`, html.EscapeString(strings.ToUpper(project.Manifest.Language)), html.EscapeString(project.Manifest.Title))
	if project.Manifest.Subtitle != "" {
		fmt.Fprintf(&out, `<p class="subtitle">%s</p>`, html.EscapeString(project.Manifest.Subtitle))
	}
	if project.Manifest.Author != "" {
		fmt.Fprintf(&out, `<p class="author">%s</p>`, html.EscapeString(project.Manifest.Author))
	}
	out.WriteString("</header>\n<nav class=\"toc\" aria-label=\"Table of contents\"><h1>Spis treści</h1><ul>\n")
	for _, heading := range toc {
		fmt.Fprintf(&out, `<li class="toc-level-%d"><a href="#%s">%s</a></li>`+"\n", heading.Level, html.EscapeString(heading.ID), html.EscapeString(heading.Title))
	}
	out.WriteString("</ul><p class=\"toc-pagination-note\">Spis treści zawiera odnośniki do nagłówków. Numery stron nie są wyliczane w tej wersji.</p></nav>\n<main>\n")
	out.WriteString(body.String())
	out.WriteString("</main>\n</body>\n</html>\n")
	return []byte(out.String()), result, nil
}

func resolveImage(root, markdownPath, destination string) (string, error) {
	parsed, err := url.Parse(destination)
	if err != nil {
		return "", fmt.Errorf("invalid image reference %q: %w", destination, err)
	}
	if parsed.Scheme != "" || strings.HasPrefix(destination, "//") {
		return destination, nil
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
	styles := make([]string, 0, len(project.Manifest.Styles)+1)
	theme := strings.TrimSpace(themeOverride)
	if theme == "" {
		theme = strings.TrimSpace(project.Manifest.Theme)
	}
	if theme != "" {
		if filepath.Ext(theme) == "" {
			theme = filepath.Join("styles", theme+".css")
		}
		styles = append(styles, theme)
	} else if len(project.Manifest.Styles) == 0 {
		styles = append(styles, filepath.Join("styles", "book.css"))
	}
	styles = append(styles, project.Manifest.Styles...)
	var result strings.Builder
	for _, name := range styles {
		path, err := projectPath(project.Root, name)
		if err != nil {
			return "", 0, fmt.Errorf("stylesheet: %w", err)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return "", 0, fmt.Errorf("read stylesheet %s: %w", name, err)
		}
		if cssImportPattern.Match(content) {
			return "", 0, fmt.Errorf("stylesheet %s uses @import; combine the imported rules into a project stylesheet", name)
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

func embedCSSResources(root, base string, css []byte) ([]byte, error) {
	var firstErr error
	out := cssURLPattern.ReplaceAllFunc(css, func(match []byte) []byte {
		if firstErr != nil {
			return match
		}
		parts := cssURLPattern.FindSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		value := string(parts[1])
		parsed, err := url.Parse(value)
		if err != nil {
			firstErr = err
			return match
		}
		if parsed.Scheme != "" || strings.HasPrefix(value, "//") || strings.HasPrefix(value, "#") {
			return match
		}
		name, err := url.PathUnescape(parsed.Path)
		if err != nil {
			firstErr = err
			return match
		}
		path := filepath.Clean(filepath.Join(base, filepath.FromSlash(strings.ReplaceAll(name, `\`, "/"))))
		relative, err := filepath.Rel(root, path)
		if err != nil {
			firstErr = err
			return match
		}
		path, err = projectPath(root, filepath.ToSlash(relative))
		if err != nil {
			firstErr = fmt.Errorf("CSS resource %q: %w", value, err)
			return match
		}
		data, err := os.ReadFile(path)
		if err != nil {
			firstErr = fmt.Errorf("missing CSS resource %q: %w", value, err)
			return match
		}
		mediaType := mime.TypeByExtension(filepath.Ext(path))
		if mediaType == "" {
			mediaType = "application/octet-stream"
		}
		return []byte("url(data:" + mediaType + ";base64," + base64.StdEncoding.EncodeToString(data) + ")")
	})
	return out, firstErr
}

func pageRules(format PageFormat) (string, error) {
	pageSize := strings.ToUpper(format.PageSize)
	switch pageSize {
	case "LETTER":
		pageSize = "Letter"
	case "LEGAL":
		pageSize = "Legal"
	}
	validMeasure := regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?(?:mm|cm|in|px|pt)$`)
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
		return fmt.Sprintf("@page { size: %s %s; margin: %s %s %s %s; }\n@page :left { margin-left: %s; margin-right: %s; }\n@page :right { margin-left: %s; margin-right: %s; }\n", pageSize, orientation, top, outside, bottom, inside, outside, inside, inside, outside), nil
	}
	left, err := get(format.Margins.Left, "25mm")
	if err != nil {
		return "", err
	}
	right, err := get(format.Margins.Right, "18mm")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("@page { size: %s %s; margin: %s %s %s %s; }\n", pageSize, orientation, top, right, bottom, left), nil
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

func pathWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func relativePath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}
