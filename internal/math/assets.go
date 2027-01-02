package math

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"

	"github.com/zerodayz7/cmdr/internal/pdfstyle"
)

// KaTeX v0.19.8 assets are from the official release archive. The archive SHA-256
// was verified before extracting the minified runtime, stylesheet, and WOFF2 fonts.
// The upstream MIT license is included alongside these files.
//
//go:embed katex/LICENSE katex/katex.min.css katex/katex.min.js katex/fonts/*.woff2
var bundled embed.FS

const Version = "0.19.8"
const BootstrapScriptID = "cmdr-katex-bootstrap"
const assetDigest = "b106969b5f2c1226fbf220ee93c7c3a33e7ce8c945fef980b6e0a062e4a2f63b"
const assetCount = 23

var fontSources = regexp.MustCompile(`src:url\(fonts/([^)]*\.woff2)\) format\("woff2"\),url\(fonts/[^)]*\.woff\) format\("woff"\),url\(fonts/[^)]*\.ttf\) format\("truetype"\)`)

// HTMLAssets returns self-contained KaTeX CSS and trusted static JavaScript.
// All font references become embedded WOFF2 data URIs; no local paths or CDN URLs remain.
func HTMLAssets() (string, string, error) {
	files, err := readAssetBundle()
	if err != nil {
		return "", "", err
	}
	if err := verifyAssetBundle(files); err != nil {
		return "", "", err
	}
	css := string(files["katex/katex.min.css"])
	fontCount := 0
	var fontErr error
	css = fontSources.ReplaceAllStringFunc(css, func(source string) string {
		if fontErr != nil {
			return source
		}
		match := fontSources.FindStringSubmatch(source)
		font, ok := files["katex/fonts/"+match[1]]
		if !ok {
			fontErr = fmt.Errorf("missing bundled KaTeX font %s", match[1])
			return source
		}
		fontCount++
		return fmt.Sprintf("src:url(data:font/woff2;base64,%s) format(\"woff2\")", base64.StdEncoding.EncodeToString(font))
	})
	if fontErr != nil {
		return "", "", fontErr
	}
	if fontCount != 20 || strings.Contains(css, "url(fonts/") {
		return "", "", fmt.Errorf("bundled KaTeX stylesheet has unexpected font references (%d processed, want 20)", fontCount)
	}
	css += `
.cmdr-math-inline { white-space: normal; }
.cmdr-math-block { max-width: 100%; overflow: visible; break-inside: avoid-page; page-break-inside: avoid; }
.cmdr-math-block .katex-display { overflow: visible; }
.cmdr-math-error { display: inline-block; color: #9b1c1c; background: #fff0f0; border: 1px solid #c92a2a; padding: 0.25em 0.4em; white-space: pre-wrap; overflow-wrap: anywhere; font-family: monospace; }
.cmdr-math-inline.cmdr-math-error { display: inline; padding: 0.1em 0.25em; -webkit-box-decoration-break: clone; box-decoration-break: clone; }
@media print { .cmdr-math-block { max-width: 100%; overflow: visible; } .cmdr-math-block .katex-display { overflow: visible; } }
`
	if err := pdfstyle.ValidateEmbeddedCSS([]byte(css)); err != nil {
		return "", "", fmt.Errorf("validate bundled KaTeX stylesheet: %w", err)
	}
	js := string(files["katex/katex.min.js"])
	if strings.Contains(strings.ToLower(js), "</script") {
		return "", "", fmt.Errorf("bundled KaTeX runtime contains an HTML script terminator")
	}
	return css, js + "\n" + bootstrapScript, nil
}

func readAssetBundle() (map[string][]byte, error) {
	files := make(map[string][]byte, assetCount)
	err := fs.WalkDir(bundled, "katex", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := bundled.ReadFile(name)
		if err != nil {
			return err
		}
		files[name] = data
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read embedded KaTeX assets: %w", err)
	}
	return files, nil
}

func verifyAssetBundle(files map[string][]byte) error {
	if len(files) != assetCount {
		return fmt.Errorf("KaTeX asset bundle is incomplete: found %d files, want %d", len(files), assetCount)
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	hash := sha256.New()
	for _, name := range names {
		_, _ = hash.Write([]byte(name))
		_, _ = hash.Write([]byte{0})
		_, _ = hash.Write(files[name])
		_, _ = hash.Write([]byte{0})
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != assetDigest {
		return fmt.Errorf("KaTeX asset integrity check failed: got SHA-256 %s", got)
	}
	return nil
}

const bootstrapScript = `window.__cmdrMathReady = (async function () {
  const diagnostics = [];
  const items = Array.from(document.querySelectorAll("[data-cmdr-math]"));
  const fail = (node, message) => {
    const line = Number(node.getAttribute("data-line") || 1);
		const source = node.getAttribute("data-source") || "Markdown";
    const kind = node.getAttribute("data-cmdr-math");
    const tex = node.getAttribute("data-tex") || "";
    const open = kind === "block" ? "\\[" : "\\(";
    const close = kind === "block" ? "\\]" : "\\)";
    node.classList.add("cmdr-math-error");
    node.setAttribute("role", "alert");
    node.title = message;
	node.textContent = "KaTeX error at " + source + ":" + line + ": " + open + tex + close + " — " + message;
	diagnostics.push({line: line, source: source, message: message});
  };

  try {
    if (items.length && !window.katex) throw new Error("KaTeX runtime is unavailable");
    for (const node of items) {
      const line = Number(node.getAttribute("data-line") || 1);
      const kind = node.getAttribute("data-cmdr-math");
      const tex = node.getAttribute("data-tex") || "";
      if (node.getAttribute("data-unclosed") === "true") {
				fail(node, kind === "block" ? "missing closing \\]" : "missing closing \\)");
        continue;
      }
      try {
        katex.render(tex, node, {
          displayMode: kind === "block",
          throwOnError: true,
          strict: "error",
          trust: false,
          output: "htmlAndMathml"
        });
        node.setAttribute("aria-label", tex);
      } catch (error) {
        fail(node, String(error && error.message ? error.message : error));
      }
      if (!Number.isFinite(line)) fail(node, "invalid source line metadata");
    }
		await Promise.all(Array.from(document.fonts, face => face.load()));
		await document.fonts.ready;
		if (items.length && !document.fonts.check("16px KaTeX_Main")) {
			throw new Error("KaTeX_Main font did not load");
		}
		await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
		for (const node of items) {
			if (node.getAttribute("data-cmdr-math") !== "block") continue;
			const math = node.querySelector(".katex");
			if (!math) continue;
			const available = node.clientWidth;
			const measured = math.getBoundingClientRect().width;
			if (available > 0 && measured > available) {
				math.style.fontSize = (100 * available / measured * 0.98) + "%";
				node.setAttribute("data-cmdr-scaled", "overflow-fit");
			}
		}
		await new Promise(resolve => requestAnimationFrame(resolve));
		for (const node of items) {
			if (node.getAttribute("data-cmdr-math") !== "block") continue;
			const math = node.querySelector(".katex");
			if (math && node.clientWidth > 0 && math.getBoundingClientRect().width > node.clientWidth + 1) {
				fail(node, "display equation still exceeds the available page width after fitting");
			}
		}
    document.documentElement.setAttribute("data-cmdr-math-ready", "true");
    return diagnostics;
  } catch (error) {
    document.documentElement.setAttribute("data-cmdr-math-fatal", String(error));
    throw error;
  }
})()`
