package cmd

import (
	"errors"
	"os"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/cmd/assets"
	bookcmd "github.com/zerodayz7/cmdr/cmd/book"
	"github.com/zerodayz7/cmdr/cmd/bootstrap"
	"github.com/zerodayz7/cmdr/cmd/crypto"
	"github.com/zerodayz7/cmdr/cmd/general"
	"github.com/zerodayz7/cmdr/cmd/info"
	"github.com/zerodayz7/cmdr/cmd/system"
	"github.com/zerodayz7/cmdr/cmd/tools"
	"github.com/zerodayz7/cmdr/internal/branding"
	"github.com/zerodayz7/cmdr/internal/customcommands"
	"github.com/zerodayz7/cmdr/internal/logger"
)

var l = &logger.ConsoleLogger{
	IsVerbose: false,
}

var rootCmd = &cobra.Command{
	Use:   "cmdr",
	Short: "cmdr is a developer helper tool",
	Long:  `cmdr helps you run tasks like migrate, dev server, etc.`,
	Run: func(cmd *cobra.Command, args []string) {
		_ = cmd.Help()
	},
}

// #region Execute
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		if processErr, ok := errors.AsType[*customcommands.ProcessError](err); ok {
			if processErr.Code >= 0 {
				os.Exit(processErr.Code)
			}
			os.Exit(1)
		}
		l.Error("Critical failure: %v", err)
		os.Exit(1)
	}
}

// #region init
func init() {
	rootHelp := rootCmd.HelpFunc()
	rootCmd.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		if cmd == rootCmd {
			if err := branding.Write(cmd.OutOrStdout()); err != nil {
				cmd.PrintErrln(err)
			}
		}
		rootHelp(cmd, args)
	})

	rootCmd.AddCommand(
		NewConfigCmd(),
		NewDoctorCmd(),
		NewUpdateCmd(),
		NewUpdateHelperCmd(),
		NewPDFCmd(),
		bookcmd.NewBuildCmd(),
		bookcmd.NewBookCmd(),
		assets.NewAssetsCmd(),
		bootstrap.NewBootstrapCmd(),
		crypto.NewCmd(),               // crypto
		general.NewHelloCmd(l),        // hello
		info.NewInfoCmd(),             // info
		general.NewVersionCmd(l),      // version
		general.NewTreeCmd(),          // tree
		general.NewAskCmd(),           // ask
		tools.NewFilesCombineCmd(),    // files-combine
		tools.NewCleanCmd(),           // clean
		tools.NewCreateServiceCmd(),   // create-service
		tools.NewRemoveCommentsCmd(),  // remove-comments
		tools.NewAnnotateRegionsCmd(), // annotate-regions / reg
		tools.NewAnnotateCmd(),        // adnotacje
		system.NewChecksumCmd(l),      // checksum
		system.NewKillPortCmd(),       // killport
		system.NewKillProcessCmd(),    // killprocess
		system.NewSystemCmd(),         // system
		newCustomCmd(),
	)
	registerCustomCommands(rootCmd)
}
