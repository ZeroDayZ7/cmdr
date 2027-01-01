package system

import "github.com/spf13/cobra"

func NewSystemCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "system",
		Short: "Inspect Windows filesystem locations",
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(NewSystemScanCmd(), NewSystemIgnoreCmd(), NewSystemCacheScanCmd(), NewSystemCacheDeleteCmd())
	return cmd
}
