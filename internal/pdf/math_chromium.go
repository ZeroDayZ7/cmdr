package pdf

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	cmdrmath "github.com/zerodayz7/cmdr/internal/math"
)

// PrintHTMLWithMath prints HTML and, when math markers are present, waits for
// KaTeX, local fonts, and layout through Chromium DevTools before printing.
// It returns recoverable formula diagnostics; they are also rendered visibly
// in the resulting document.
func PrintHTMLWithMath(ctx context.Context, htmlPath, outputCandidate, executable string) ([]cmdrmath.Diagnostic, error) {
	htmlData, err := os.ReadFile(htmlPath)
	if err != nil {
		return nil, fmt.Errorf("read preview HTML: %w", err)
	}
	if !strings.Contains(string(htmlData), `<script id="`+cmdrmath.BootstrapScriptID+`">`) {
		if err := printHTMLCLI(ctx, htmlPath, outputCandidate, executable, ""); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	inputURL, err := LocalFileURL(htmlPath)
	if err != nil {
		return nil, fmt.Errorf("construct preview HTML URL: %w", err)
	}
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts, chromedp.ExecPath(executable))
	allocatorCtx, cancelAllocator := chromedp.NewExecAllocator(ctx, opts...)
	defer cancelAllocator()
	browserCtx, cancelBrowser := chromedp.NewContext(allocatorCtx)
	defer cancelBrowser()

	if err := chromedp.Do(browserCtx, chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
		if _, err := cdp.Call(ctx, target, network.Enable, network.EnableParams{}); err != nil {
			return err
		}
		_, err := cdp.Call(ctx, target, network.SetBlockedURLs, network.SetBlockedURLsParams{
			URLPatterns: []*network.BlockPattern{
				{URLPattern: "http://*/*", Block: true},
				{URLPattern: "https://*/*", Block: true},
				{URLPattern: "ws://*/*", Block: true},
				{URLPattern: "wss://*/*", Block: true},
			},
		})
		return err
	})); err != nil {
		return nil, fmt.Errorf("configure offline Chromium rendering: %w", err)
	}
	if err := chromedp.Do(browserCtx, chromedp.Navigate(inputURL)); err != nil {
		return nil, fmt.Errorf("open math HTML in Chromium: %w", err)
	}
	var diagnosticJSON string
	readyExpression := `(async () => {
  if (!window.__cmdrMathReady) throw new Error("KaTeX initialization did not start");
  return JSON.stringify(await window.__cmdrMathReady);
})()`
	if diagnosticJSON, err = chromedp.Run(browserCtx, chromedp.Evaluate[string](readyExpression, chromedp.EvalAwaitPromise, chromedp.EvalAsValue)); err != nil {
		return nil, fmt.Errorf("wait for KaTeX and fonts: %w", err)
	}
	var diagnostics []cmdrmath.Diagnostic
	if err := json.Unmarshal([]byte(diagnosticJSON), &diagnostics); err != nil {
		return nil, fmt.Errorf("decode KaTeX diagnostics: %w", err)
	}

	var pdfData []byte
	if err := chromedp.Do(browserCtx, chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
		result, err := cdp.Call(ctx, target, page.PrintToPDF, page.PrintToPDFParams{
			DisplayHeaderFooter: new(false),
			PrintBackground:     new(false),
			PreferCSSPageSize:   new(true),
		})
		pdfData = result.Data
		return err
	})); err != nil {
		return diagnostics, fmt.Errorf("print math HTML to PDF: %w", err)
	}
	if err := os.WriteFile(outputCandidate, pdfData, 0o600); err != nil {
		return diagnostics, fmt.Errorf("write Chromium PDF: %w", err)
	}
	if err := ValidateFile(outputCandidate); err != nil {
		return diagnostics, err
	}
	return diagnostics, nil
}
