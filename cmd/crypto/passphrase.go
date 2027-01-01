package crypto

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var passwordTerminalCheck = term.IsTerminal
var passwordTerminalRead = term.ReadPassword

func resolvePassphrase(cmd *cobra.Command, supplied string) (string, error) {
	if supplied != "" {
		return supplied, nil
	}
	input, ok := cmd.InOrStdin().(*os.File)
	if !ok || !passwordTerminalCheck(int(input.Fd())) {
		return "", fmt.Errorf("password required: provide --pass for non-interactive use or run from a terminal")
	}
	if _, err := fmt.Fprint(cmd.ErrOrStderr(), "Password: "); err != nil {
		return "", fmt.Errorf("write password prompt: %w", err)
	}
	password, readErr := passwordTerminalRead(int(input.Fd()))
	_, newlineErr := fmt.Fprintln(cmd.ErrOrStderr())
	if readErr != nil {
		return "", fmt.Errorf("read password: %w", readErr)
	}
	if newlineErr != nil {
		return "", fmt.Errorf("finish password prompt: %w", newlineErr)
	}
	if len(password) == 0 {
		return "", errors.New("password must not be empty")
	}
	return string(password), nil
}
