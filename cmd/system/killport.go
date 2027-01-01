package system

import (
	"bufio"
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/utils"
)

func NewKillPortCmd() *cobra.Command {
	var port int
	var force bool

	cmd := &cobra.Command{
		Use:     "killport",
		Aliases: []string{"kport"},
		Short:   "Find and optionally kill the process using a port",
		Long: `Example usage:
  cmdr killport -p 3000
  Will display the process using port 3000 and allow you to kill it.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if port == 0 {
				if _, err := fmt.Fprint(cmd.OutOrStdout(), "Enter port: "); err != nil {
					return fmt.Errorf("write port prompt: %w", err)
				}
				if _, err := fmt.Fscanln(cmd.InOrStdin(), &port); err != nil {
					return fmt.Errorf("invalid port input: %w", err)
				}
			}

			pids, err := utils.GetPIDsByPort(port)
			if err != nil {
				return fmt.Errorf("find listeners for port %d: %w", port, err)
			}
			if len(pids) == 0 {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "No process is using port %d\n", port); err != nil {
					return fmt.Errorf("write killport status: %w", err)
				}
				return nil
			}

			for _, pid := range pids {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Process listening on port %d: PID=%s\n", port, pid); err != nil {
					return fmt.Errorf("write killport status: %w", err)
				}
				if err := utils.ShowProcessInfoWithStreams(pid, runtime.GOOS, cmd.OutOrStdout()); err != nil {
					return fmt.Errorf("show process information for PID %s: %w", pid, err)
				}
			}
			confirmationReader := bufio.NewReader(cmd.InOrStdin())
			if force || utils.AskConfirmationWithStreams("Do you want to terminate these processes?", confirmationReader, cmd.OutOrStdout()) {
				for _, pid := range pids {
					if err := utils.TerminateProcessWithStreams(pid, runtime.GOOS, cmd.OutOrStdout()); err != nil {
						return err
					}
				}
			} else {
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Process left running."); err != nil {
					return fmt.Errorf("write killport status: %w", err)
				}
			}
			return nil
		},
	}

	cmd.Flags().IntVarP(&port, "port", "p", 0, "Port number to check")
	cmd.Flags().BoolVarP(&force, "force", "f", false, "Kill process without confirmation")

	return cmd
}
