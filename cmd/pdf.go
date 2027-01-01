package cmd

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	bookengine "github.com/zerodayz7/cmdr/internal/book"
	"github.com/zerodayz7/cmdr/internal/globalconfig"
	pdfengine "github.com/zerodayz7/cmdr/internal/pdf"
)

func NewPDFCmd() *cobra.Command {
	var output, browser, theme, imageFit string
	var force bool
	var margin float64
	cmd := &cobra.Command{
		Use:   "pdf <markdown-file>",
		Short: "Generate a PDF from a single Markdown file",
		Long: "Generate a PDF from one Markdown file using the independent Quick PDF style system. " +
			"Quick configuration is stored in <CMDR config>/quick-config.yaml and the default CSS in <CMDR config>/quick/quick.css. " +
			"Edit the CSS directly; changes apply on the next PDF generation.",
		Args: cobra.ExactArgs(1),
		Example: `  cmdr pdf rozdzial.md
	  cmdr pdf docs/rozdzial-01.md -o rozdzial-01.pdf
	  cmdr pdf dokument.md --theme academic
	  cmdr pdf cover.md --image-fit cover
	  cmdr pdf dokument.md --image-fit contain --force
	  cmdr pdf dokument.md -m 10
	  cmdr pdf cover.md --margin 0 --image-fit cover`,
		RunE: func(cmd *cobra.Command, args []string) error {
			input, err := filepath.Abs(args[0])
			if err != nil {
				return fmt.Errorf("resolve Markdown path: %w", err)
			}
			if !strings.EqualFold(filepath.Ext(input), ".md") {
				return fmt.Errorf("markdown input must end with .md: %s", input)
			}
			imageFit = strings.ToLower(strings.TrimSpace(imageFit))
			if imageFit != "" && imageFit != "cover" && imageFit != "contain" {
				return fmt.Errorf("unsupported --image-fit %q (choose cover or contain)", imageFit)
			}
			selectedTheme := strings.TrimSpace(theme)
			if selectedTheme == "" {
				selectedTheme, err = globalconfig.Get("pdf.theme")
				if errors.Is(err, globalconfig.ErrKeyNotFound) {
					selectedTheme, err = globalconfig.Get("quick.theme")
					if errors.Is(err, globalconfig.ErrKeyNotFound) {
						selectedTheme = "quick"
					} else if err != nil {
						return fmt.Errorf("load Quick PDF theme configuration: %w", err)
					}
				} else if err != nil {
					return fmt.Errorf("load PDF theme configuration: %w", err)
				}
			}
			marginOverride := float64(-1)
			if cmd.Flags().Changed("margin") {
				if math.IsNaN(margin) || math.IsInf(margin, 0) {
					return fmt.Errorf("margin must be a finite number of millimeters")
				}
				if margin < 0 {
					return fmt.Errorf("margin must be non-negative")
				}
				if margin > 100 {
					return fmt.Errorf("margin %.6g mm is too large (maximum 100 mm)", margin)
				}
				marginOverride = margin
			}
			htmlData, err := bookengine.RenderMarkdownHTMLWithThemeAndImageFitAndMargin(input, selectedTheme, imageFit, marginOverride)
			if err != nil {
				return err
			}
			outputPath := output
			if outputPath == "" {
				outputPath = filepath.Join(filepath.Dir(input), strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))+".pdf")
			} else if !filepath.IsAbs(outputPath) {
				cwd, cwdErr := os.Getwd()
				if cwdErr != nil {
					return fmt.Errorf("resolve current directory: %w", cwdErr)
				}
				outputPath = filepath.Join(cwd, outputPath)
			}
			outputPath = filepath.Clean(outputPath)
			if !strings.EqualFold(filepath.Ext(outputPath), ".pdf") {
				return fmt.Errorf("PDF output path must end with .pdf: %s", outputPath)
			}
			temp, err := os.CreateTemp(filepath.Dir(input), ".cmdr-markdown-*.html")
			if err != nil {
				return fmt.Errorf("create temporary standalone HTML: %w", err)
			}
			tempPath := temp.Name()
			if _, err := temp.Write(htmlData); err != nil {
				_ = temp.Close()
				_ = os.Remove(tempPath)
				return fmt.Errorf("write temporary standalone HTML: %w", err)
			}
			if err := temp.Close(); err != nil {
				_ = os.Remove(tempPath)
				return fmt.Errorf("close temporary standalone HTML: %w", err)
			}
			defer func() { _ = os.Remove(tempPath) }()
			if err := pdfengine.BuildHTMLContext(cmd.Context(), tempPath, outputPath, browser, force); err != nil {
				return err
			}
			cmd.Printf("PDF generated: %s\n", outputPath)
			return nil
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "", "output PDF path")
	cmd.Flags().StringVar(&browser, "browser", "", "override the browser from global config or CHROME_BIN")
	cmd.Flags().StringVar(&theme, "theme", "", "PDF theme: quick (default), technical, academic, history, classic, modern, or a CSS file path")
	cmd.Flags().BoolVar(&force, "force", false, "replace an existing PDF")
	cmd.Flags().StringVar(&imageFit, "image-fit", "", "image fit: cover (crop to fill A4) or contain (show the whole image)")
	cmd.Flags().Float64VarP(&margin, "margin", "m", 0, "set equal page margins in millimeters")
	cmd.AddCommand(NewPDFConnectionCmd())
	return cmd
}
