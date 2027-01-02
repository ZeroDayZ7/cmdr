package book

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestBookRendererSharesMathExtensionAndLocalAssets(t *testing.T) {
	root, err := Create(CreateOptions{Name: "math-book", Directory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	chapterPath := filepath.Join(root, "chapters", "01-introduction", "01-getting-started.md")
	writeFile(t, chapterPath, "# Introduction\n\nOrdinary text.\n")
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	plain, _, err := RenderHTML(project, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), "data-cmdr-math=") || strings.Contains(string(plain), "data:font/woff2") {
		t.Fatal("Book document without math unexpectedly includes KaTeX assets")
	}

	writeFile(t, chapterPath, "# Introduction\n\nInline \\(a^2+b^2=c^2\\).\n\n\\[\\begin{aligned}x&=1\\\\y&=2\\end{aligned}\\]\n")
	project, err = LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	withMath, _, err := RenderHTML(project, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{`data-cmdr-math="inline"`, `data-cmdr-math="block"`, "data:font/woff2;base64,", "katex.render", "document.fonts.ready", `href="#introduction"`} {
		if !strings.Contains(string(withMath), expected) {
			t.Errorf("Book math HTML missing %q", expected)
		}
	}
}
