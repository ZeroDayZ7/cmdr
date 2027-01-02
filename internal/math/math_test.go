package math

import (
	"bytes"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

func renderMarkdown(t *testing.T, source string) string {
	t.Helper()
	markdown := goldmark.New(goldmark.WithExtensions(extension.GFM, Extension()))
	var output bytes.Buffer
	if err := markdown.Convert([]byte(source), &output); err != nil {
		t.Fatal(err)
	}
	return output.String()
}

func TestInlineMathAndMarkdownBoundaries(t *testing.T) {
	source := "Text \\(\\frac{a_1}{b^2} + \\sqrt{x}\\) and `\\(code\\)`.\n\n" +
		"```tex\n\\(fenced\\)\n\\[not display\\]\n```\n\n" +
		"| Formula | Value |\n| --- | --- |\n| \\(\\alpha + \\beta\\) | 3 |\n"
	got := renderMarkdown(t, source)
	if count := strings.Count(got, `data-cmdr-math=`); count != 2 {
		t.Fatalf("math marker count=%d, want 2; HTML: %s", count, got)
	}
	for _, expected := range []string{`data-cmdr-math="inline"`, `data-tex="\frac{a_1}{b^2} + \sqrt{x}"`, `<code>\(code\)</code>`, `\(fenced\)`, `<table>`, `\alpha + \beta`} {
		if !strings.Contains(got, expected) {
			t.Errorf("HTML missing %q: %s", expected, got)
		}
	}
}

func TestDisplayMathBlockAndUnclosedDelimiter(t *testing.T) {
	got := renderMarkdown(t, "Before.\n\n\\[\n\\begin{aligned}\nx^2 + y^2 &= z^2 \\\\\n\\sum_{i=1}^{n} i &= \\frac{n(n+1)}{2}\n\\end{aligned}\n\\]\n\nAfter.\n")
	if !strings.Contains(got, `data-cmdr-math="block"`) || !strings.Contains(got, `begin{aligned}`) || !strings.Contains(got, `sum_{i=1}^{n}`) {
		t.Fatalf("display math was not preserved: %s", got)
	}
	if strings.Contains(got, `data-unclosed="true"`) {
		t.Fatalf("closed display math was marked unclosed: %s", got)
	}

	got = renderMarkdown(t, "\\[\\int_0^1 x^2 dx\n")
	if !strings.Contains(got, `data-unclosed="true"`) || !strings.Contains(got, `data-tex="\int_0^1 x^2 dx`) {
		t.Fatalf("unclosed display delimiter did not remain visible/diagnosable: %s", got)
	}
}

func TestUnclosedInlineMathRemainsVisibleAndDiagnosable(t *testing.T) {
	got := renderMarkdown(t, `Literal \( is not a complete formula.`)
	if !strings.Contains(got, `data-cmdr-math="inline"`) || !strings.Contains(got, `data-unclosed="true"`) {
		t.Fatalf("unclosed inline math was not marked as an error: %s", got)
	}
	if !strings.Contains(got, "is not a complete formula.") {
		t.Fatalf("text after unclosed inline delimiter was lost: %s", got)
	}
}

func TestEscapedBackslashIsNotMathOpener(t *testing.T) {
	got := renderMarkdown(t, `Literal \\(x+1\\) remains text.`)
	if strings.Contains(got, `data-cmdr-math=`) {
		t.Fatalf("escaped backslash was treated as a math opener: %s", got)
	}
	if !strings.Contains(got, `\(x+1\)`) {
		t.Fatalf("escaped backslash text was not preserved: %s", got)
	}
}

func TestBundledKaTeXAssetsAreSelfContained(t *testing.T) {
	css, js, err := HTMLAssets()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(css, "data:font/woff2;base64,") || strings.Contains(css, "url(fonts/") || strings.Contains(css, "url(https:") {
		t.Fatal("KaTeX CSS was not converted to embedded WOFF2 resources")
	}
	if !strings.Contains(js, "document.fonts.ready") || !strings.Contains(js, "face.load()") || !strings.Contains(js, "throwOnError: true") || !strings.Contains(js, "trust: false") || !strings.Contains(js, "exceeds the available page width") {
		t.Fatal("math bootstrap is missing readiness or safe error handling")
	}
	if strings.Contains(strings.ToLower(js), "<script") || strings.Contains(strings.ToLower(js), "</script") {
		t.Fatal("bundled runtime contains an HTML script tag")
	}
}

func TestMathSyntaxCoverage(t *testing.T) {
	cases := []struct {
		name   string
		source string
		want   string
	}{
		{name: "powers and subscripts", source: `\(x_i^2\)`, want: `x_i^2`},
		{name: "roots and fractions", source: `\(\sqrt{\frac{a}{b}}\)`, want: `\sqrt{\frac{a}{b}}`},
		{name: "integral", source: `\[\int_0^1 x^2\,dx\]`, want: `\int_0^1 x^2`},
		{name: "matrix", source: `\[\begin{matrix}a&b\\c&d\end{matrix}\]`, want: `\begin{matrix}`},
		{name: "gathered", source: `\[\begin{gathered}x=1\\y=2\end{gathered}\]`, want: `\begin{gathered}`},
		{name: "split", source: `\[\begin{split}a&=b+c\\&=d\end{split}\]`, want: `\begin{split}`},
		{name: "special operators", source: `\(\alpha \leq \beta \times \infty\)`, want: `\alpha \leq \beta \times \infty`},
		{name: "long aligned equation", source: "\\[\\begin{aligned}\n" + strings.Repeat("a_i + ", 40) + "b &= c \\\\\n" + strings.Repeat("x_i + ", 40) + "y &= z\n\\end{aligned}\\]", want: `\begin{aligned}`},
		{name: "invalid KaTeX syntax preserved", source: `\(\frac{1}{\)`, want: `\frac{1}`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got := renderMarkdown(t, test.source)
			if !strings.Contains(got, `data-cmdr-math=`) || !strings.Contains(got, test.want) {
				t.Fatalf("math source was not preserved: %s", got)
			}
		})
	}
}

func TestEmbeddedAssetIntegrityRejectsMissingAndCorruptFiles(t *testing.T) {
	files, err := readAssetBundle()
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyAssetBundle(files); err != nil {
		t.Fatalf("official embedded asset set failed integrity check: %v", err)
	}
	corrupt := make(map[string][]byte, len(files))
	for name, data := range files {
		corrupt[name] = append([]byte(nil), data...)
	}
	corrupt["katex/katex.min.js"][0] ^= 0xff
	if err := verifyAssetBundle(corrupt); err == nil {
		t.Fatal("corrupted KaTeX runtime passed integrity verification")
	}
	delete(files, "katex/fonts/KaTeX_Main-Regular.woff2")
	if err := verifyAssetBundle(files); err == nil {
		t.Fatal("missing KaTeX font passed integrity verification")
	}
}

func TestMathNodesCarrySourceLine(t *testing.T) {
	got := renderMarkdown(t, "First line.\nSecond line \\(x+1\\).\n\n\\[ y^2 \\]\n")
	if !strings.Contains(got, `data-line="2"`) || !strings.Contains(got, `data-line="4"`) {
		t.Fatalf("math nodes have incorrect source line metadata: %s", got)
	}
}

func TestInlineParserConsumesRemainingTextOnceWhenDelimiterIsMissing(t *testing.T) {
	// This regression guards against consuming the text after a candidate opener.
	got := renderMarkdown(t, "\\(unfinished and following text")
	if count := strings.Count(got, `>unfinished and following text</span>`); count != 1 {
		t.Fatalf("visible text after unmatched opener was lost or duplicated (%d occurrences): %s", count, got)
	}
}
