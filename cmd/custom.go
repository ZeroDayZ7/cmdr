package cmd

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	custom "github.com/zerodayz7/cmdr/internal/customcommands"
)

func registerCustomCommands(root *cobra.Command) {
	path, err := custom.ConfigPath()
	if err != nil {
		root.PrintErrf("[WARNING] Could not resolve custom commands config: %v\n", err)
		return
	}
	cfg, err := custom.Load(path)
	if err != nil {
		root.PrintErrf("[WARNING] Custom commands not loaded: %v\n", err)
		return
	}
	if err := custom.Validate(cfg); err != nil {
		root.PrintErrf("[WARNING] Invalid custom commands config %s: %v\n", path, err)
		return
	}

	builtins := make(map[string]bool)
	for _, command := range root.Commands() {
		builtins[command.Name()] = true
		for _, alias := range command.Aliases {
			builtins[alias] = true
		}
	}

	names := make([]string, 0, len(cfg.Commands))
	for name := range cfg.Commands {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		definition := cfg.Commands[name]
		if builtins[name] {
			root.PrintErrf("[WARNING] Custom command %q conflicts with built-in command and was skipped\n", name)
			continue
		}
		description := strings.TrimSpace(definition.Description)
		if description == "" {
			description = "Run custom command: " + definition.Executable
		}
		root.AddCommand(&cobra.Command{
			Use:                name + " [args...]",
			Short:              description,
			DisableFlagParsing: true,
			Args:               cobra.ArbitraryArgs,
			SilenceErrors:      true,
			SilenceUsage:       true,
			RunE: func(cmd *cobra.Command, args []string) error {
				workingDir, err := workingDirectory()
				if err != nil {
					return err
				}
				return custom.ExecuteWithStdin(definition, args, cmd.OutOrStdout(), cmd.ErrOrStderr(), workingDir, cmd.InOrStdin())
			},
		})
	}
}

func newCustomCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "custom",
		Short: "Manage user-defined commands",
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newCustomInitCmd(), newCustomListCmd(), newCustomValidateCmd())
	return cmd
}

func newCustomInitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Generate the default custom commands configuration",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := custom.ConfigPath()
			if err != nil {
				return err
			}

			cmd.Println("Initializing custom commands...")
			created, err := custom.Initialize(path)
			if err != nil {
				return err
			}
			if !created {
				cmd.Printf("A custom commands configuration already exists:\n%s\n", path)
				cmd.Println("Existing configuration was left unchanged. Edit it manually if needed.")
				return nil
			}

			cmd.Printf("\nConfiguration created:\n%s\n", path)
			cmd.Println("\nAvailable example commands:")
			cfg := custom.DefaultConfig()
			names := make([]string, 0, len(cfg.Commands))
			for name := range cfg.Commands {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				cmd.Printf("  %-10s %s\n", name, cfg.Commands[name].Description)
			}
			cmd.Println("\nRun any command using:")
			cmd.Println("  cmdr <command>")
			cmd.Println("\nManage or validate the configuration:")
			cmd.Println("  cmdr custom list")
			cmd.Println("  cmdr custom validate")
			return nil
		},
	}
}

func newCustomListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List configured custom commands",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := custom.ConfigPath()
			if err != nil {
				return err
			}
			cfg, err := custom.Load(path)
			if err != nil {
				return err
			}
			if err := custom.Validate(cfg); err != nil {
				return err
			}
			names := make([]string, 0, len(cfg.Commands))
			for name := range cfg.Commands {
				names = append(names, name)
			}
			sort.Strings(names)
			if len(names) == 0 {
				cmd.Printf("No custom commands configured in %s\n", path)
				return nil
			}
			for _, name := range names {
				definition := cfg.Commands[name]
				description := strings.TrimSpace(definition.Description)
				if description == "" {
					description = "-"
				}
				cmd.Printf("%s\t%s\n", name, description)
			}
			return nil
		},
	}
}

func newCustomValidateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Validate the custom commands configuration",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := custom.ConfigPath()
			if err != nil {
				return err
			}
			cfg, err := custom.Load(path)
			if err != nil {
				return err
			}
			if err := custom.Validate(cfg); err != nil {
				return err
			}
			cmd.Printf("[OK] Custom commands config is valid: %s\n", path)
			cmd.Printf("Commands: %d\n", len(cfg.Commands))
			return nil
		},
	}
}

func workingDirectory() (string, error) {
	workingDir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolve working directory: %w", err)
	}
	return workingDir, nil
}
