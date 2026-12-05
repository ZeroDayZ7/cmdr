package tools

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

// NewCreateServiceCmd generates a new microservice folder from a predefined template.
func NewCreateServiceCmd() *cobra.Command {
	var serviceName string
	cmd := &cobra.Command{
		Use:     "create-service",
		Aliases: []string{"cs"},
		Short:   "Create a new microservice from template",
		Long:    "Generates a new microservice folder based on a predefined template",
		RunE: func(cmd *cobra.Command, args []string) error {
			defer resetCommandFlags(cmd)

			if serviceName == "" {
				if _, err := fmt.Fprint(cmd.OutOrStdout(), "Enter the name of the microservice: "); err != nil {
					return fmt.Errorf("write create-service prompt: %w", err)
				}
				if _, err := fmt.Scanln(&serviceName); err != nil {
					return fmt.Errorf("failed to read service name: %w", err)
				}
			}

			templateDir := filepath.Join(".", "templates", "microservice-template")
			targetDir := filepath.Join(".", serviceName)

			if _, err := os.Stat(templateDir); os.IsNotExist(err) {
				return fmt.Errorf("template folder not found: %s", templateDir)
			}

			if _, err := os.Stat(targetDir); err == nil {
				return fmt.Errorf("folder already exists: %s", targetDir)
			}

			if err := copyDir(templateDir, targetDir); err != nil {
				return fmt.Errorf("error copying template: %w", err)
			}

			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Microservice created successfully at: %s\n", targetDir); err != nil {
				return fmt.Errorf("write create-service status: %w", err)
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&serviceName, "name", "n", "", "Name of the microservice")
	return cmd
}

// resetCommandFlags resets the flags of the command to their default values.
// copyDir recursively copies a directory from src to dest.
func copyDir(src string, dest string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return fmt.Errorf("failed to get relative path: %w", err)
		}

		targetPath := filepath.Join(dest, relPath)

		if info.IsDir() {
			return os.MkdirAll(targetPath, info.Mode())
		}

		return copyFile(path, targetPath, info.Mode())
	})
}

// copyFile handles the low-level file copying logic.
func copyFile(src, dest string, mode os.FileMode) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("failed to open source file: %w", err)
	}

	destFile, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return fmt.Errorf("failed to create destination file: %w", err)
	}
	if destFile == nil {
		return fmt.Errorf("destination file is nil")
	}

	if _, err = io.Copy(destFile, srcFile); err != nil {
		_ = destFile.Close()
		_ = srcFile.Close()
		return fmt.Errorf("failed to copy data: %w", err)
	}
	if err := destFile.Close(); err != nil {
		_ = srcFile.Close()
		return fmt.Errorf("close destination file: %w", err)
	}
	if err := srcFile.Close(); err != nil {
		return fmt.Errorf("close source file: %w", err)
	}

	return nil
}
