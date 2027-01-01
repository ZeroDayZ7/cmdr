// cmd/crypto/pass_encrypt.go
package crypto

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/crypto"
)

type passEncryptOptions struct {
	file  string
	pass  string
	out   string
	force bool
}

func newPassEncryptCmd() *cobra.Command {
	options := passEncryptOptions{}
	cmd := &cobra.Command{
		Use:     "pass-encrypt",
		Aliases: []string{"pe"},
		Short:   "Encrypt a file using a password (Argon2id + AES-GCM)",
		Long: `
Encrypts a single file using a user-provided password.
Derives a 256-bit key using Argon2id and seals the file with AES-GCM.
`,
		RunE: func(cmd *cobra.Command, args []string) error {

			if options.file == "" {
				return fmt.Errorf("please provide a file to encrypt (--file / -f)")
			}
			password, err := resolvePassphrase(cmd, options.pass)
			if err != nil {
				return err
			}

			outFolder := options.out
			if outFolder == "" {
				outFolder = "encrypted"
			}
			if err := os.MkdirAll(outFolder, 0700); err != nil {
				return fmt.Errorf("failed to create output folder: %w", err)
			}

			encPath, err := crypto.EncryptFileArgon2WithOverwrite(options.file, password, outFolder, options.force)
			if err != nil {
				return fmt.Errorf("encryption failed: %w", err)
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), "File encrypted successfully using Argon2id:"); err != nil {
				return fmt.Errorf("write encryption status: %w", err)
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), "  Output file:", encPath); err != nil {
				return fmt.Errorf("write encryption status: %w", err)
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&options.file, "file", "f", "", "File to encrypt (required)")
	cmd.Flags().StringVarP(&options.pass, "pass", "p", "", "Password for automation (visible in process arguments; omit for hidden terminal prompt)")
	cmd.Flags().StringVarP(&options.out, "out", "o", "", "Output folder (default: encrypted)")
	cmd.Flags().BoolVar(&options.force, "force", false, "Replace an existing encrypted output")
	return cmd
}
