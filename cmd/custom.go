package cmd

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	custom "github.com/zerodayz7/cmdr/internal/customcommands"
)

const customCommandAnnotation = "cmdr.custom-command"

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
	issues := customCommandIssues(root, cfg)
	names := make([]string, 0, len(cfg.Commands)+len(cfg.InvalidCommands))
	for name := range cfg.Commands {
		names = append(names, name)
	}
	for name := range cfg.InvalidCommands {
		if _, ok := cfg.Commands[name]; !ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		if commandIssues := issues[name]; len(commandIssues) > 0 {
			root.PrintErrf("[WARNING] Custom command %q was skipped: %s\n", name, strings.Join(commandIssues, "; "))
			continue
		}
		definition := cfg.Commands[name]
		description := strings.TrimSpace(definition.Description)
		if description == "" {
			description = "Run custom command: " + definition.Executable
		}
		root.AddCommand(&cobra.Command{
			Use:                name + " [args...]",
			Short:              description,
			Hidden:             true,
			Annotations:        map[string]string{customCommandAnnotation: "true"},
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
			issues := customCommandIssues(cmd.Root(), cfg)
			names := make([]string, 0, len(cfg.Commands)+len(cfg.InvalidCommands))
			for name := range cfg.Commands {
				names = append(names, name)
			}
			for name := range cfg.InvalidCommands {
				if _, ok := cfg.Commands[name]; !ok {
					names = append(names, name)
				}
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
				if commandIssues := issues[name]; len(commandIssues) > 0 {
					cmd.Printf("%s\t[NOT REGISTERED: %s]\t%s\n", name, strings.Join(commandIssues, "; "), description)
					continue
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
			issues := customCommandIssues(cmd.Root(), cfg)
			if len(issues) > 0 {
				names := make([]string, 0, len(issues))
				for name := range issues {
					names = append(names, name)
				}
				sort.Strings(names)
				messages := make([]string, 0, len(names))
				for _, name := range names {
					for _, issue := range issues[name] {
						messages = append(messages, fmt.Sprintf("%s: %s", name, issue))
					}
				}
				return errors.New(strings.Join(messages, "\n"))
			}
			cmd.Printf("[OK] Custom commands config is valid: %s\n", path)
			cmd.Printf("Commands: %d\n", len(cfg.Commands)+len(cfg.InvalidCommands))
			return nil
		},
	}
}

func customCommandIssues(root *cobra.Command, cfg custom.Config) map[string][]string {
	issues := make(map[string][]string, len(cfg.InvalidCommands))
	for name, issue := range cfg.InvalidCommands {
		issues[name] = append(issues[name], "invalid definition: "+issue)
		if conflict := customCommandConflict(root, name); conflict != "" {
			issues[name] = append(issues[name], conflict)
		}
	}
	for name, definition := range cfg.Commands {
		if issue := custom.ValidateCommand(name, definition); issue != nil {
			issues[name] = append(issues[name], issue.Error())
		}
		if conflict := customCommandConflict(root, name); conflict != "" {
			issues[name] = append(issues[name], conflict)
		}
	}
	return issues
}

func customCommandConflict(root *cobra.Command, name string) string {
	// Cobra creates these root commands during ExecuteC, after custom registration.
	if name == "help" || name == "completion" {
		return fmt.Sprintf("name is reserved by Cobra's %s command", name)
	}
	for _, command := range root.Commands() {
		if command.Annotations[customCommandAnnotation] == "true" {
			continue
		}
		if command.Name() == name {
			return fmt.Sprintf("conflicts with system command %q", command.Name())
		}
		for _, alias := range command.Aliases {
			if alias == name {
				return fmt.Sprintf("conflicts with alias %q of system command %q", alias, command.Name())
			}
		}
	}
	return ""
}

func workingDirectory() (string, error) {
	workingDir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolve working directory: %w", err)
	}
	return workingDir, nil
}
