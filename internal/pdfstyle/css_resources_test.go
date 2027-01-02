package pdfstyle

import (
	"strings"
	"testing"
)

func TestKaTeXFontDataURIsAreExplicitlyAllowed(t *testing.T) {
	css := `@font-face { src: url(data:font/woff2;base64,d09GMg==); }`
	if err := ValidateEmbeddedCSS([]byte(css)); err != nil {
		t.Fatalf("required KaTeX WOFF2 data URI was rejected: %v", err)
	}
	if err := ValidateEmbeddedCSS([]byte(`@font-face { src: url(data:font/woff;base64,d09GRg==); }`)); err == nil {
		t.Fatal("unsupported WOFF data URI was accepted")
	}
	if err := ValidateEmbeddedCSS([]byte(`@font-face { src: url(https://example.invalid/font.woff2); }`)); err == nil || !strings.Contains(err.Error(), "external") {
		t.Fatalf("external font resource was not rejected: %v", err)
	}
	preserved, err := EmbedCSSResources(t.TempDir(), t.TempDir(), []byte(css))
	if err != nil {
		t.Fatalf("embedded WOFF2 URI was not preserved: %v", err)
	}
	if !strings.Contains(string(preserved), "data:font/woff2;base64,") {
		t.Fatalf("WOFF2 data URI was changed: %s", preserved)
	}
}
