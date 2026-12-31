package book

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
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
	previousChapter := -1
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
			markerKey := hex.EncodeToString([]byte(chapterID))
			fmt.Fprintf(&body, `<span class="cmdr-page-marker">CMDRHEADING:%s</span><h1 id="%s" class="chapter-title">%s</h1>`+"\n", markerKey, html.EscapeString(chapterID), html.EscapeString(chapter.Title))
			fmt.Fprintf(&body, `<section class="chapter chapter-%s" aria-label="%s">`+"\n", html.EscapeString(chapterID), html.EscapeString(chapter.Title))
			previousChapter = file.ChapterIndex
		}
		toc = append(toc, fileHeadings...)
		var rendered bytes.Buffer
		if err := markdown.Renderer().Render(&rendered, source, document); err != nil {
			return nil, result, fmt.Errorf("render %s: %w", relativePath(project.Root, file.Path), err)
		}
		body.Write(insertHeadingMarkers(rendered.Bytes(), fileHeadings))
	}
	if previousChapter >= 0 {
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
		for _, heading := range toc {
			if heading.Level > project.Manifest.TOC.Depth {
				continue
			}
			if boolValue(project.Manifest.TOC.PageNumbers, true) {
				fmt.Fprintf(&out, `<li class="toc-level-%d"><a href="#%s">%s</a><span class="toc-page-number" data-target="#%s"></span></li>`+"\n", heading.Level, html.EscapeString(heading.ID), html.EscapeString(heading.Title), html.EscapeString(heading.ID))
			} else {
				fmt.Fprintf(&out, `<li class="toc-level-%d"><a href="#%s">%s</a></li>`+"\n", heading.Level, html.EscapeString(heading.ID), html.EscapeString(heading.Title))
			}
		}
		out.WriteString("</ul></nav>\n")
	}
	out.WriteString("<main>\n")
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
