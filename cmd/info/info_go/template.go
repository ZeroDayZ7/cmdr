package info_go

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

func runTemplate(cmd *cobra.Command, projectName, targetDir string) error {
	if projectName == "" {
		if _, err := fmt.Fprint(cmd.OutOrStdout(), "Enter project name: "); err != nil {
			return fmt.Errorf("write project name prompt: %w", err)
		}
		if _, err := fmt.Fscanln(cmd.InOrStdin(), &projectName); err != nil {
			return fmt.Errorf("❌ Error reading project name: %w", err)
		}
		if projectName == "" {
			return fmt.Errorf("❌ Project name cannot be empty")
		}
	}

	if targetDir == "" {
		targetDir = "."
	}

	projectPath := filepath.Join(targetDir, projectName)
	if _, err := os.Stat(projectPath); !os.IsNotExist(err) {
		_, writeErr := fmt.Fprintf(cmd.OutOrStdout(), "⚠️ Directory already exists: %s\n", projectPath)
		if writeErr != nil {
			return fmt.Errorf("write existing-directory status: %w", writeErr)
		}
		return nil
	}

	folders := []string{
		"cmd/api", "cmd/worker", "internal/service", "internal/repository",
		"internal/config", "pkg", "api", "configs", "deployments", "scripts", "test",
		"migrations", "web", "bin", "docs", "tools", "assets", "vendor",
	}
	for _, f := range folders {
		path := filepath.Join(projectPath, f)
		if err := os.MkdirAll(path, 0o755); err != nil {
			return fmt.Errorf("❌ Failed to create folder %s: %w", path, err)
		}
	}

	mainFiles := map[string]string{
		"cmd/api/main.go":    "package main\n\nfunc main() {\n\tprintln(\"API service starting...\")\n}\n",
		"cmd/worker/main.go": "package main\n\nfunc main() {\n\tprintln(\"Worker service starting...\")\n}\n",
	}
	for file, content := range mainFiles {
		fullPath := filepath.Join(projectPath, file)
		if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
			return fmt.Errorf("❌ Failed to create file %s: %w", fullPath, err)
		}
	}

	if _, err := fmt.Fprintf(cmd.OutOrStdout(), "🚀 Go project template created successfully at: %s\n", projectPath); err != nil {
		return fmt.Errorf("write project template status: %w", err)
	}
	return nil
}
