package system

import (
	"bufio"
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/utils"
)

func NewKillProcessCmd() *cobra.Command {
	var name string
	var force bool

	cmd := &cobra.Command{
		Use:     "killprocess",
		Aliases: []string{"kproc"},
		Short:   "Find and optionally kill processes by name",
		Long: `Example usage:
  cmdr killprocess -n chrome
  Will display all processes matching 'chrome' and allow you to kill them.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if name == "" {
				if _, err := fmt.Fprint(cmd.OutOrStdout(), "Enter process name: "); err != nil {
					return fmt.Errorf("write process prompt: %w", err)
				}
				if _, err := fmt.Fscanln(cmd.InOrStdin(), &name); err != nil {
					return fmt.Errorf("failed to read input: %w", err)
				}
			}

			processes, err := utils.GetProcessesByName(name)
			if err != nil {
				return fmt.Errorf("failed to get processes: %w", err)
			}

			if len(processes) == 0 {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "No process found matching '%s'\n", name); err != nil {
					return fmt.Errorf("write killprocess status: %w", err)
				}
				return nil
			}

			confirmationReader := bufio.NewReader(cmd.InOrStdin())
			for _, p := range processes {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Found process: %s (PID=%s)\n", p.Name, p.PID); err != nil {
					return fmt.Errorf("write killprocess status: %w", err)
				}
				if force || utils.AskConfirmationWithStreams("Do you want to terminate this process?", confirmationReader, cmd.OutOrStdout()) {
					if err := utils.TerminateProcessWithStreams(p.PID, runtime.GOOS, cmd.OutOrStdout()); err != nil {
						return err
					}
				} else {
					if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Process left running."); err != nil {
						return fmt.Errorf("write killprocess status: %w", err)
					}
				}
			}

			return nil
		},
	}

	cmd.Flags().StringVarP(&name, "name", "n", "", "Process name to find")
	cmd.Flags().BoolVarP(&force, "force", "f", false, "Kill process without confirmation")

	return cmd
}
