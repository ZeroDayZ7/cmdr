package cmd

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/pdfconnection"
)

func NewPDFConnectionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "conn",
		Short: "Merge existing PDF files",
		Long:  "Merge existing PDF documents according to connection.yaml. This is independent of Markdown PDF generation and Book publishing.",
	}
	cmd.AddCommand(newPDFConnectionConnectionCmd())
	return cmd
}

func newPDFConnectionConnectionCmd() *cobra.Command {
	var configPath string
	var force bool
	cmd := &cobra.Command{
		Use:   "connection [build]",
		Short: "Merge PDFs from connection.yaml",
		Args:  cobra.MaximumNArgs(1),
		Example: `  cmdr pdf conn connection
  cmdr pdf conn connection build
  cmdr pdf conn connection --config ./chap/connection.yaml --force`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 && args[0] != "build" {
				return fmt.Errorf("unknown connection subcommand %q (use build)", args[0])
			}
			if configPath == "" {
				configPath = filepath.Join(".", "connection.yaml")
			}
			cmd.Println("CMDR PDF Connection")
			cmd.Printf("Loading: %s\n", configPath)
			result, err := pdfconnection.Build(configPath, force)
			if err != nil {
				return err
			}
			for i, path := range result.InputPaths {
				cmd.Printf("[%d/%d] %s\n", i+1, len(result.InputPaths), filepath.Base(path))
			}
			cmd.Println()
			cmd.Println("Merging PDF documents...")
			cmd.Printf("Output: %s\n", result.OutputPath)
			cmd.Println("Status: Success")
			return nil
		},
	}
	cmd.Flags().StringVar(&configPath, "config", "", "connection YAML path (default: ./connection.yaml)")
	cmd.Flags().BoolVar(&force, "force", false, "replace an existing output PDF")
	cmd.AddCommand(newPDFConnectionBuildCmd(), newPDFConnectionInitCmd())
	return cmd
}

func newPDFConnectionBuildCmd() *cobra.Command {
	var configPath string
	var force bool
	cmd := &cobra.Command{
		Use:   "build",
		Short: "Merge PDFs from connection.yaml",
		Args:  cobra.NoArgs,
		Example: `  cmdr pdf conn connection build
  cmdr pdf conn connection build --config ./chap/connection.yaml --force`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if configPath == "" {
				configPath = filepath.Join(".", "connection.yaml")
			}
			cmd.Println("CMDR PDF Connection")
			cmd.Printf("Loading: %s\n", configPath)
			result, err := pdfconnection.Build(configPath, force)
			if err != nil {
				return err
			}
			for i, path := range result.InputPaths {
				cmd.Printf("[%d/%d] %s\n", i+1, len(result.InputPaths), filepath.Base(path))
			}
			cmd.Println()
			cmd.Println("Merging PDF documents...")
			cmd.Printf("Output: %s\n", result.OutputPath)
			cmd.Println("Status: Success")
			return nil
		},
	}
	cmd.Flags().StringVar(&configPath, "config", "", "connection YAML path (default: ./connection.yaml)")
	cmd.Flags().BoolVar(&force, "force", false, "replace an existing output PDF")
	return cmd
}

func newPDFConnectionInitCmd() *cobra.Command {
	var force bool
	var configPath string
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create a connection.yaml template",
		Args:  cobra.NoArgs,
		Example: `  cmdr pdf conn connection init
  cmdr pdf conn connection init --force`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if configPath == "" {
				configPath = filepath.Join(".", "connection.yaml")
			}
			path, err := pdfconnection.Init(configPath, force)
			if err != nil {
				return err
			}
			cmd.Printf("Created: %s\n", path)
			return nil
		},
	}
	cmd.Flags().StringVar(&configPath, "config", "", "connection YAML path (default: ./connection.yaml)")
	cmd.Flags().BoolVar(&force, "force", false, "replace an existing connection.yaml")
	return cmd
}
