package system

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/profiles"
	internalsystem "github.com/zerodayz7/cmdr/internal/system"
)

func NewSystemIgnoreCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ignore",
		Short: "Manage cmdr system ignore rules",
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "init",
		Short: "Create the default .cmdr-system.ignore file",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			configDir, err := profiles.EnsureConfigDir()
			if err != nil {
				return err
			}
			path := filepath.Join(configDir, internalsystem.IgnoreFileName)
			if _, err := os.Lstat(path); err == nil {
				if _, writeErr := fmt.Fprintf(cmd.OutOrStdout(), "Ignore file already exists:\n%s\n", path); writeErr != nil {
					return fmt.Errorf("write ignore status: %w", writeErr)
				}
				return nil
			} else if !os.IsNotExist(err) {
				return fmt.Errorf("inspect ignore file %q: %w", path, err)
			}

			if err := os.WriteFile(path, []byte(internalsystem.DefaultIgnoreContent()), 0o600); err != nil {
				return fmt.Errorf("create ignore file %q: %w", path, err)
			}
			if _, writeErr := fmt.Fprintf(cmd.OutOrStdout(), "Created ignore file:\n%s\n", path); writeErr != nil {
				return fmt.Errorf("write ignore status: %w", writeErr)
			}
			return nil
		},
	})
	return cmd
}
