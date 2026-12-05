package bootstrap

import (
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// resetCommandFlags restores flag values and Changed markers after RunE.
func resetCommandFlags(cmd *cobra.Command) {
	cmd.Flags().VisitAll(func(flag *pflag.Flag) {
		_ = flag.Value.Set(flag.DefValue)
		flag.Changed = false
	})
}
