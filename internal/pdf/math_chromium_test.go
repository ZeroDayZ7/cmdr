package pdf

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrintHTMLWithoutMathMarkerKeepsLegacyCLIPath(t *testing.T) {
	htmlPath := filepath.Join(t.TempDir(), "code.html")
	content := `<html><body><pre>data-cmdr-math="inline"</pre></body></html>`
	if err := os.WriteFile(htmlPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := PrintHTMLWithMath(context.Background(), htmlPath, filepath.Join(t.TempDir(), "out.pdf"), filepath.Join(t.TempDir(), "missing-browser.exe"))
	if err == nil || !strings.Contains(err.Error(), "invalid browser") || strings.Contains(err.Error(), "wait for KaTeX") {
		t.Fatalf("HTML code sample without the bootstrap script did not use the legacy path: %v", err)
	}
}
