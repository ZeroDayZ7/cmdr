package book

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"
	bookengine "github.com/zerodayz7/cmdr/internal/book"
)

func NewBookCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "book",
		Short: "Create and publish Markdown books",
		Long: `Create and publish Markdown books from book.yaml.

Publication profiles:
  technical - technical documentation and programming books
  academic  - scientific publications and formal typography
  history   - historical books and source materials
  classic   - traditional book layout
  modern    - modern, minimalist publications
  minimal   - compatibility alias for modern

All settings are configured in book.yaml. Add project-local stylesheets with styles:
for example styles/code.css. PDF builds use headless Chromium.

Recommended workflow:
  cmdr book check <project>
  cmdr book preview <project> --open
  cmdr book build <project>`,
		Example: `  cmdr book create my-book --title "My Book" --template technical
  cmdr book init . --title "Existing Markdown"
  cmdr book check ./my-book
  cmdr book preview ./my-book --open
  cmdr book build ./my-book`,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newCreateCmd(), newInitCmd(), newCheckCmd(), newPreviewCmd(), NewBuildCmd(), newInfoCmd())
	return cmd
}

func newCreateCmd() *cobra.Command {
	var title, subtitle, author, language, directory, template string
	cmd := &cobra.Command{
		Use:   "create [project-name]",
		Short: "Create a ready-to-write book project",
		Args:  cobra.MaximumNArgs(1),
		Example: `  cmdr book create c-embedded --title "C Embedded" --author "ZeroDayZ7" --language pl-PL
  cmdr book create handbook --dir ./books`,
		RunE: func(cmd *cobra.Command, args []string) error {
			name := "my-book"
			if len(args) == 1 {
				name = args[0]
			}
			path, err := bookengine.Create(bookengine.CreateOptions{
				Name: name, Title: title, Subtitle: subtitle, Author: author, Language: language, Template: template, Directory: directory,
			})
			if err != nil {
				return err
			}
			cmd.Printf("Book project created: %s\nNext: cmdr book check %s\n", path, path)
			return nil
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "book title (defaults to the project name)")
	cmd.Flags().StringVar(&subtitle, "subtitle", "", "book subtitle")
	cmd.Flags().StringVar(&author, "author", "", "book author")
	cmd.Flags().StringVar(&language, "language", "en-US", "book language tag, for example pl-PL")
	cmd.Flags().StringVar(&template, "template", "technical", "publication profile: technical, academic, history, classic, modern (minimal is accepted as alias)")
	cmd.Flags().StringVar(&directory, "dir", ".", "parent directory for the new project")
	return cmd
}

func newInitCmd() *cobra.Command {
	var title string
	cmd := &cobra.Command{
		Use:   "init [project-directory]",
		Short: "Add a manifest to an existing Markdown project",
		Args:  cobra.MaximumNArgs(1),
		Example: `  cmdr book init . --title "C Embedded"
  cmdr book init ../C`,
		RunE: func(cmd *cobra.Command, args []string) error {
			root := "."
			if len(args) == 1 {
				root = args[0]
			}
			path, err := bookengine.InitExisting(root, title)
			if err != nil {
				return err
			}
			cmd.Printf("Book manifest created: %s\nReview chapter order in book.yaml, then run `cmdr book check %s`.\n", path, root)
			return nil
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "book title (defaults to the project directory name)")
	return cmd
}

func newCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check <project-directory>",
		Short: "Validate a book manifest, Markdown, images, and CSS",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			result, err := bookengine.Check(args[0])
			if err != nil {
				return err
			}
			cmd.Printf("Book project is valid.\nChapters: %d\nMarkdown files: %d\nImages: %d\nStylesheets: %d\n", result.Chapters, result.MarkdownFiles, result.Images, result.Stylesheets)
			for _, warning := range result.Warnings {
				cmd.Printf("[WARNING] %s\n", warning)
			}
			return nil
		},
	}
}

func newPreviewCmd() *cobra.Command {
	var output, theme string
	var open bool
	cmd := &cobra.Command{
		Use:   "preview <project-directory>",
		Short: "Generate a complete HTML preview of a book",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			project, err := bookengine.LoadProject(args[0])
			if err != nil {
				return err
			}
			htmlData, result, err := bookengine.RenderHTML(project, bookengine.RenderOptions{Theme: theme})
			if err != nil {
				return err
			}
			path, err := resolveProjectOutput(project, output, filepath.Join(project.Manifest.Output.Directory, "preview.html"))
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return fmt.Errorf("create preview directory: %w", err)
			}
			if err := os.WriteFile(path, htmlData, 0o644); err != nil {
				return fmt.Errorf("write HTML preview %s: %w", path, err)
			}
			cmd.Printf("HTML preview generated: %s\nChapters: %d | Markdown files: %d | Images: %d\n", path, result.Chapters, result.MarkdownFiles, result.Images)
			if open {
				if err := openFileContext(cmd.Context(), path); err != nil {
					return fmt.Errorf("preview generated, but the external preview launcher failed: %w", err)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "", "HTML output path (relative paths are relative to the project)")
	cmd.Flags().StringVar(&theme, "theme", "", "theme name or CSS file path, relative to the project")
	cmd.Flags().BoolVar(&open, "open", false, "open the generated preview in the default browser")
	return cmd
}

func NewBuildCmd() *cobra.Command {
	var output, browser, theme, modeValue string
	var force bool
	cmd := &cobra.Command{
		Use:   "build <project-directory>",
		Short: "Build a book PDF using headless Chromium",
		Args:  cobra.ExactArgs(1),
		Example: `  cmdr book build ./c-embedded
  cmdr book build ./c-embedded --browser "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe" --force`,
		RunE: func(cmd *cobra.Command, args []string) error {
			mode, err := bookengine.ParseBuildMode(modeValue)
			if err != nil {
				return err
			}
			project, err := bookengine.LoadProject(args[0])
			if err != nil {
				return err
			}
			htmlData, result, err := bookengine.RenderHTML(project, bookengine.RenderOptions{Theme: theme})
			if err != nil {
				return err
			}
			outputPath, err := resolveProjectOutput(project, output, filepath.Join(project.Manifest.Output.Directory, project.Manifest.Output.Filename))
			if err != nil {
				return err
			}
			if filepath.Ext(outputPath) == "" {
				outputPath += ".pdf"
			}
			if !strings.EqualFold(filepath.Ext(outputPath), ".pdf") {
				return fmt.Errorf("PDF output path must end with .pdf: %s", outputPath)
			}
			temp, err := os.CreateTemp(project.Root, ".cmdr-book-*.html")
			if err != nil {
				return fmt.Errorf("create temporary HTML document: %w", err)
			}
			tempPath := temp.Name()
			if _, err := temp.Write(htmlData); err != nil {
				_ = temp.Close()
				_ = os.Remove(tempPath)
				return fmt.Errorf("write temporary HTML document: %w", err)
			}
			if err := temp.Close(); err != nil {
				_ = os.Remove(tempPath)
				return fmt.Errorf("close temporary HTML document: %w", err)
			}
			defer func() { _ = os.Remove(tempPath) }()
			if err := bookengine.BuildPDFModeContext(cmd.Context(), project, tempPath, outputPath, browser, force, mode); err != nil {
				return err
			}
			cmd.Printf("Book PDF generated: %s\nChapters: %d\nMarkdown files: %d\n", outputPath, result.Chapters, result.MarkdownFiles)
			if len(result.Warnings) > 0 {
				for _, warning := range result.Warnings {
					cmd.Printf("[WARNING] %s\n", warning)
				}
			} else {
				cmd.Println("Warnings: none")
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "", "PDF output path (relative paths are relative to the project)")
	cmd.Flags().BoolVar(&force, "force", false, "replace an existing PDF")
	cmd.Flags().StringVar(&browser, "browser", "", "override the browser from global config or CHROME_BIN")
	cmd.Flags().StringVar(&theme, "theme", "", "theme name or CSS file path, relative to the project")
	cmd.Flags().StringVar(&modeValue, "mode", "full", "build mode: full or fast")
	return cmd
}

func newInfoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "info <project-directory>",
		Short: "Show book metadata and source counts",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			project, err := bookengine.LoadProject(args[0])
			if err != nil {
				return err
			}
			cmd.Printf("Title: %s\n", project.Manifest.Title)
			if project.Manifest.Subtitle != "" {
				cmd.Printf("Subtitle: %s\n", project.Manifest.Subtitle)
			}
			if project.Manifest.Author != "" {
				cmd.Printf("Author: %s\n", project.Manifest.Author)
			}
			cmd.Printf("Language: %s\nTheme: %s\nChapters: %d\nMarkdown files: %d\nPDF: %s\n", project.Manifest.Language, defaultTheme(project.Manifest.Theme), len(project.Manifest.Source.Chapters), len(project.Files), filepath.Join(project.Manifest.Output.Directory, project.Manifest.Output.Filename))
			return nil
		},
	}
}

func resolveProjectOutput(project *bookengine.Project, output, fallback string) (string, error) {
	if output == "" {
		output = fallback
	}
	if filepath.IsAbs(output) {
		clean := filepath.Clean(output)
		rel, err := filepath.Rel(project.Root, clean)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("output path is outside the book directory: %s", clean)
		}
		output = rel
	}
	resolved, err := bookengine.ValidateProjectPath(project.Root, filepath.ToSlash(output))
	if err != nil {
		return "", fmt.Errorf("invalid project output path: %w", err)
	}
	return resolved, nil
}

func defaultTheme(theme string) string {
	if theme == "" {
		return "styles/book.css"
	}
	if filepath.Ext(theme) == "" {
		return filepath.ToSlash(filepath.Join("styles", theme+".css"))
	}
	return theme
}

func openFileContext(parent context.Context, path string) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", filepath.Clean(path))
	case "darwin":
		command = exec.CommandContext(ctx, "open", path)
	default:
		command = exec.CommandContext(ctx, "xdg-open", path)
	}
	if err := command.Start(); err != nil {
		return err
	}
	if err := command.Process.Release(); err != nil {
		return err
	}
	return nil
}
