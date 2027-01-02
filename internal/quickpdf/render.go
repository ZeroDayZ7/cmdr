package quickpdf

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/zerodayz7/cmdr/internal/globalconfig"
	cmdrmath "github.com/zerodayz7/cmdr/internal/math"
	"github.com/zerodayz7/cmdr/internal/pdfstyle"
)

// RenderMarkdownHTML renders one Markdown document using the default technical profile.
func RenderMarkdownHTML(markdownPath string) ([]byte, error) {
	return RenderMarkdownHTMLWithThemeAndImageFitAndMargin(markdownPath, "technical", "", -1)
}

// RenderMarkdownHTMLWithTheme renders one Markdown document with a built-in profile,
// the Quick CSS profile, or a CSS file relative to the Markdown document.
func RenderMarkdownHTMLWithTheme(markdownPath, theme string) ([]byte, error) {
	return RenderMarkdownHTMLWithThemeAndImageFitAndMargin(markdownPath, theme, "", -1)
}

// RenderMarkdownHTMLWithThemeAndImageFit renders a standalone Markdown document and may
// apply an explicit full-page image layout. Empty imageFit preserves standard Markdown layout.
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
		goldmark.WithExtensions(extension.GFM, extension.Footnote, cmdrmath.Extension(), highlighting.NewHighlighting(
			highlighting.WithStyle("github"),
			highlighting.WithGuessLanguage(false),
			highlighting.WithFormatOptions(chromahtml.WithClasses(true)),
			highlighting.WithCSSWriter(&highlightCSS),
		)),
		goldmark.WithParserOptions(parser.WithAttribute()),
	)
	document := markdown.Parser().Parse(text.NewReader(source))
	hasMath := false
	if err := ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		image, ok := node.(*ast.Image)
		if ok {
			resolved, resolveErr := embedStandaloneImage(absPath, string(image.Destination))
			if resolveErr != nil {
				return ast.WalkStop, resolveErr
			}
			image.Destination = []byte(resolved)
			return ast.WalkContinue, nil
		}
		switch typed := node.(type) {
		case *cmdrmath.InlineNode:
			typed.Source = filepath.Base(absPath)
			hasMath = true
		case *cmdrmath.BlockNode:
			typed.Source = filepath.Base(absPath)
			hasMath = true
		}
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
	css := highlightCSS.String() + "\n" + pdfstyle.BaseProfileCSS + "\n" + "@page { size: A4 portrait; margin: 20mm; }\n@media print { html, body { background: #fff; } body { max-width: none; margin: 0; padding: 0; } }\n" + themeCSS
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
	mathJS := ""
	if hasMath {
		mathCSS, script, err := cmdrmath.HTMLAssets()
		if err != nil {
			return nil, err
		}
		css += "\n" + mathCSS
		mathJS = script
	}
	if err := pdfstyle.ValidateEmbeddedCSS([]byte(css)); err != nil {
		return nil, fmt.Errorf("standalone HTML CSS: %w", err)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "<!doctype html><html lang=\"pl-PL\"><head><meta charset=\"utf-8\"><title>%s</title><style>%s</style></head><body><main>", html.EscapeString(title), css)
	out.Write(body.Bytes())
	out.WriteString("</main>")
	if mathJS != "" {
		out.WriteString(`<script id="` + cmdrmath.BootstrapScriptID + `">`)
		out.WriteString(mathJS)
		out.WriteString("</script>")
	}
	out.WriteString("</body></html>")
	return []byte(out.String()), nil
}

func standaloneThemeCSS(documentDir, theme string) (string, error) {
	theme = strings.TrimSpace(theme)
	if theme == "" || strings.EqualFold(theme, "quick") {
		config, err := globalconfig.LoadQuickConfig(DefaultQuickCSS)
		if err != nil {
			return "", err
		}
		if theme == "" {
			theme = config.Theme
		}
		if strings.EqualFold(theme, "quick") {
			content, err := pdfstyle.EmbedCSSResources(documentDir, filepath.Dir(config.CSSPath), config.CSS)
			if err != nil {
				return "", fmt.Errorf("quick PDF CSS %s: %w", config.CSSPath, err)
			}
			return string(content), nil
		}
	}
	if profile := quickPublicationProfile(theme); profile != "" {
		return pdfstyle.PublicationProfileCSS(profile), nil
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
	cssPath, err = pdfstyle.ResolveWithinRoot(documentDir, filepath.ToSlash(relative))
	if err != nil {
		return "", fmt.Errorf("PDF theme stylesheet: %w", err)
	}
	content, err := os.ReadFile(cssPath)
	if err != nil {
		return "", fmt.Errorf("read PDF theme stylesheet %s: %w", theme, err)
	}
	content, err = pdfstyle.EmbedCSSResources(documentDir, filepath.Dir(cssPath), content)
	if err != nil {
		return "", fmt.Errorf("PDF theme stylesheet %s: %w", theme, err)
	}
	return string(content), nil
}

func quickPublicationProfile(theme string) string {
	switch strings.ToLower(strings.TrimSpace(theme)) {
	case "technical", "academic", "history", "classic":
		return strings.ToLower(strings.TrimSpace(theme))
	case "modern", "minimal":
		return "modern"
	default:
		return ""
	}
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
