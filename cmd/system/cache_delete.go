package system

import (
	"bufio"
	"fmt"
	"io"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/system/cleanup"
)

func NewSystemCacheDeleteCmd() *cobra.Command {
	return newSystemCacheDeleteCmd(func() *cleanup.Engine {
		return cleanup.NewEngine(cleanup.NewWindowsRegistry())
	})
}

func newSystemCacheDeleteCmd(engineFactory func() *cleanup.Engine) *cobra.Command {
	var windowsFlag bool
	var dryRun bool
	var yes bool
	cmd := &cobra.Command{
		Use:     "sd",
		Aliases: []string{"delete"},
		Short:   "Review and clean eligible Windows temporary files",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !windowsFlag {
				return fmt.Errorf("-w/--windows is required")
			}
			if runtime.GOOS != "windows" {
				return cleanup.ErrWindowsOnly
			}
			ctx, cancel := commandSignalContext(cmd.Context())
			defer cancel()
			engine := engineFactory()
			reviewed, err := engine.Scan(ctx)
			if writeErr := writeCacheReport(cmd.OutOrStdout(), reviewed); writeErr != nil {
				return writeErr
			}
			if err != nil {
				return err
			}
			if eligibleFiles(reviewed) == 0 {
				_, writeErr := fmt.Fprintln(cmd.OutOrStdout(), "No files currently qualify under the cleanup policies.")
				return writeErr
			}
			if _, writeErr := fmt.Fprintln(cmd.OutOrStdout(), "\nLOCATIONS TO CLEAN"); writeErr != nil {
				return writeErr
			}
			for _, target := range reviewed.Targets {
				if target.EligibleFiles == 0 {
					continue
				}
				if _, writeErr := fmt.Fprintf(cmd.OutOrStdout(), "%s  %s  %d files  %s\n", target.Target.ID, target.Target.Path, target.EligibleFiles, humanSize(target.EligibleBytes)); writeErr != nil {
					return writeErr
				}
			}
			if dryRun {
				_, writeErr := fmt.Fprintln(cmd.OutOrStdout(), "DRY RUN: no files were deleted. A real cleanup will rescan and verify this reviewed plan.")
				return writeErr
			}
			if !yes {
				confirmed, promptErr := confirmCleanup(cmd.OutOrStdout(), cmd.InOrStdin())
				if promptErr != nil {
					return promptErr
				}
				if !confirmed {
					_, writeErr := fmt.Fprintln(cmd.OutOrStdout(), "Cleanup canceled; no files were deleted.")
					return writeErr
				}
			}
			cleanReport, cleanErr := engine.Clean(ctx, reviewed)
			if writeErr := writeCleanReport(cmd.OutOrStdout(), cleanReport); writeErr != nil {
				return writeErr
			}
			return cleanErr
		},
	}
	cmd.Flags().BoolVarP(&windowsFlag, "windows", "w", false, "Clean eligible Windows cache files")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Show eligible files without deleting anything")
	cmd.Flags().BoolVar(&yes, "yes", false, "Skip the confirmation prompt; safety policies still apply")
	_ = cmd.MarkFlagRequired("windows")
	return cmd
}

func confirmCleanup(writer io.Writer, input io.Reader) (bool, error) {
	if _, err := fmt.Fprint(writer, "Delete only the listed eligible files? [y/N]: "); err != nil {
		return false, err
	}
	line, err := bufio.NewReader(input).ReadString('\n')
	if err != nil && err != io.EOF {
		return false, fmt.Errorf("read cleanup confirmation: %w", err)
	}
	return strings.EqualFold(strings.TrimSpace(line), "y") || strings.EqualFold(strings.TrimSpace(line), "yes"), nil
}
