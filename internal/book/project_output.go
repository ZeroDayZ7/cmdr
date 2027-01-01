package book

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type ProjectOutputOptions struct {
	Output string
	Theme  string
}

type ProjectBuildOptions struct {
	Output  string
	Browser string
	Theme   string
	Force   bool
	Mode    BuildMode
}

type ProjectOutputResult struct {
	OutputPath string
	Render     CheckResult
}

// GenerateProjectPreview renders a book and writes its standalone HTML preview.
func GenerateProjectPreview(projectDirectory string, options ProjectOutputOptions) (ProjectOutputResult, error) {
	project, err := LoadProject(projectDirectory)
	if err != nil {
		return ProjectOutputResult{}, err
	}
	htmlData, renderResult, err := RenderHTML(project, RenderOptions{Theme: options.Theme})
	if err != nil {
		return ProjectOutputResult{}, err
	}
	outputPath, err := resolveProjectOutput(project, options.Output, filepath.Join(project.Manifest.Output.Directory, "preview.html"))
	if err != nil {
		return ProjectOutputResult{}, err
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return ProjectOutputResult{}, fmt.Errorf("create preview directory: %w", err)
	}
	if err := os.WriteFile(outputPath, htmlData, 0o644); err != nil {
		return ProjectOutputResult{}, fmt.Errorf("write HTML preview %s: %w", outputPath, err)
	}
	return ProjectOutputResult{OutputPath: outputPath, Render: renderResult}, nil
}

// BuildProjectPDF renders a book and sends the temporary HTML to the shared Chromium PDF engine.
func BuildProjectPDF(ctx context.Context, projectDirectory string, options ProjectBuildOptions) (ProjectOutputResult, error) {
	mode := options.Mode
	if mode == "" {
		mode = BuildModeFull
	}
	if mode != BuildModeFull && mode != BuildModeFast {
		return ProjectOutputResult{}, fmt.Errorf("unsupported build mode %q", mode)
	}
	project, err := LoadProject(projectDirectory)
	if err != nil {
		return ProjectOutputResult{}, err
	}
	htmlData, renderResult, err := RenderHTML(project, RenderOptions{Theme: options.Theme})
	if err != nil {
		return ProjectOutputResult{}, err
	}
	outputPath, err := resolveProjectOutput(project, options.Output, filepath.Join(project.Manifest.Output.Directory, project.Manifest.Output.Filename))
	if err != nil {
		return ProjectOutputResult{}, err
	}
	if filepath.Ext(outputPath) == "" {
		outputPath += ".pdf"
	}
	if !strings.EqualFold(filepath.Ext(outputPath), ".pdf") {
		return ProjectOutputResult{}, fmt.Errorf("PDF output path must end with .pdf: %s", outputPath)
	}

	temp, err := os.CreateTemp(project.Root, ".cmdr-book-*.html")
	if err != nil {
		return ProjectOutputResult{}, fmt.Errorf("create temporary HTML document: %w", err)
	}
	tempPath := temp.Name()
	if _, err := temp.Write(htmlData); err != nil {
		_ = temp.Close()
		_ = os.Remove(tempPath)
		return ProjectOutputResult{}, fmt.Errorf("write temporary HTML document: %w", err)
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempPath)
		return ProjectOutputResult{}, fmt.Errorf("close temporary HTML document: %w", err)
	}
	defer func() { _ = os.Remove(tempPath) }()

	if err := BuildPDFModeContext(ctx, project, tempPath, outputPath, options.Browser, options.Force, mode); err != nil {
		return ProjectOutputResult{}, err
	}
	return ProjectOutputResult{OutputPath: outputPath, Render: renderResult}, nil
}

func resolveProjectOutput(project *Project, output, fallback string) (string, error) {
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
	resolved, err := ValidateProjectPath(project.Root, filepath.ToSlash(output))
	if err != nil {
		return "", fmt.Errorf("invalid project output path: %w", err)
	}
	return resolved, nil
}
