package system

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/system/cleanup"
)

func NewSystemCacheScanCmd() *cobra.Command {
	var windowsFlag bool
	var format string
	cmd := &cobra.Command{
		Use:     "sc",
		Aliases: []string{"cache-scan"},
		Short:   "Scan registered Windows temporary and cache locations",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !windowsFlag {
				return fmt.Errorf("-w/--windows is required")
			}
			if runtime.GOOS != "windows" {
				return cleanup.ErrWindowsOnly
			}
			normalizedFormat := strings.ToLower(strings.TrimSpace(format))
			if normalizedFormat != "text" && normalizedFormat != "json" {
				return fmt.Errorf("unsupported format %q: use text or json", format)
			}
			ctx, cancel := commandSignalContext(cmd.Context())
			defer cancel()
			report, err := cleanup.NewEngine(cleanup.NewWindowsRegistry()).Scan(ctx)
			if normalizedFormat == "json" {
				if writeErr := cleanup.WriteJSON(cmd.OutOrStdout(), report); writeErr != nil {
					return writeErr
				}
			} else if writeErr := writeCacheReport(cmd.OutOrStdout(), report); writeErr != nil {
				return writeErr
			}
			return err
		},
	}
	cmd.Flags().BoolVarP(&windowsFlag, "windows", "w", false, "Scan Windows cache locations")
	cmd.Flags().StringVar(&format, "format", "text", "Output format: text|json")
	_ = cmd.MarkFlagRequired("windows")
	return cmd
}

func commandSignalContext(parent context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, os.Interrupt)
}
