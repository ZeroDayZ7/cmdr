package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/globalconfig"
)

func NewConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Read and update module configuration values",
		Long:  "Route dotted configuration keys to the configuration file owned by their CMDR module.",
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newConfigGetCmd(), newConfigSetCmd(), newConfigPathCmd())
	return cmd
}

func newConfigGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "get <key>",
		Short:   "Read a module configuration value",
		Args:    cobra.ExactArgs(1),
		Example: `  cmdr config get book.browser`,
		RunE: func(cmd *cobra.Command, args []string) error {
			value, err := globalconfig.Get(args[0])
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), value)
			return err
		},
	}
}

func newConfigSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "set <key> <value>",
		Short:   "Set a module configuration value",
		Args:    cobra.ExactArgs(2),
		Example: `  cmdr config set book.browser "C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(args[1]) == "" {
				return fmt.Errorf("configuration value must not be empty")
			}
			path, err := globalconfig.Set(args[0], args[1])
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Set %s\nConfiguration file: %s\n", args[0], path)
			return err
		},
	}
}

func newConfigPathCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "path",
		Short: "Show CMDR's main configuration directory",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path, err := globalconfig.Path()
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), path)
			return err
		},
	}
}
