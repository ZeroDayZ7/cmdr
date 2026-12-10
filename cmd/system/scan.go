package system

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/profiles"
	internalsystem "github.com/zerodayz7/cmdr/internal/system"
)

func NewSystemScanCmd() *cobra.Command {
	var format string
	var output string
	var ignoreFile string
	var exclude []string

	cmd := &cobra.Command{
		Use:   "scan <directory>",
		Short: "Scan a directory and collect read-only metadata",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			normalizedFormat := strings.ToLower(strings.TrimSpace(format))
			if normalizedFormat != "text" && normalizedFormat != "json" {
				return fmt.Errorf("unsupported format %q: use text or json", format)
			}
			if output != "" && normalizedFormat != "json" {
				return fmt.Errorf("--output can only be used with --format json")
			}

			root, err := filepath.Abs(filepath.Clean(args[0]))
			if err != nil {
				return fmt.Errorf("resolve scan location %q: %w", args[0], err)
			}

			exclusions := internalsystem.NewExclusions(root)
			globalMissing := false
			globalPath := ""
			if configDir, err := profiles.GetConfigDir(); err == nil {
				globalPath = filepath.Join(configDir, internalsystem.IgnoreFileName)
				if err := exclusions.LoadFile(globalPath); err != nil {
					if os.IsNotExist(err) {
						globalMissing = true
					} else {
						return fmt.Errorf("load ignore file %q: %w", globalPath, err)
					}
				}
			} else {
				return fmt.Errorf("resolve cmdr config directory: %w", err)
			}

			if ignoreFile != "" {
				path, err := filepath.Abs(filepath.Clean(ignoreFile))
				if err != nil {
					return fmt.Errorf("resolve ignore file %q: %w", ignoreFile, err)
				}
				if err := exclusions.LoadFile(path); err != nil {
					return fmt.Errorf("load ignore file %q: %w", path, err)
				}
			}
			for _, pattern := range exclude {
				exclusions.AddPattern(pattern)
			}

			if globalMissing {
				if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "Ignore file not found: %s (using built-in rules)\n", globalPath); err != nil {
					return fmt.Errorf("write ignore warning: %w", err)
				}
			}

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()

			if normalizedFormat == "json" {
				if output != "" {
					_, scanErr := internalsystem.WriteJSONFile(ctx, root, output, exclusions)
					if scanErr != nil {
						return scanErr
					}
					if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "JSON report written: %s\n", output); err != nil {
						return fmt.Errorf("write report status: %w", err)
					}
					return nil
				}

				_, scanErr := internalsystem.WriteJSON(ctx, cmd.OutOrStdout(), root, exclusions)
				return scanErr
			}

			started := time.Now().UTC()
			warningCount := 0
			result, scanErr := internalsystem.Scan(ctx, internalsystem.Options{
				Root:       root,
				Exclusions: exclusions,
				OnError: func(scanErr internalsystem.ScanError) error {
					warningCount++
					if warningCount <= 20 {
						if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "[%s] %s: %s\n", scanErr.Type, scanErr.Path, scanErr.Message); err != nil {
							return err
						}
					}
					return nil
				},
			})
			finished := time.Now().UTC()
			if warningCount > 20 {
				if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "Additional scan errors omitted: %d\n", warningCount-20); err != nil {
					return fmt.Errorf("write omitted scan errors warning: %w", err)
				}
			}
			if err := internalsystem.WriteText(cmd.OutOrStdout(), root, result, started, finished); err != nil {
				return err
			}
			return scanErr
		},
	}

	cmd.Flags().StringVar(&format, "format", "text", "Output format: text|json")
	cmd.Flags().StringVarP(&output, "output", "o", "", "Write JSON report to a file")
	cmd.Flags().StringVar(&ignoreFile, "ignore-file", "", "Use an explicit ignore file")
	cmd.Flags().StringArrayVar(&exclude, "exclude", nil, "Add a scan exclusion pattern")
	return cmd
}
