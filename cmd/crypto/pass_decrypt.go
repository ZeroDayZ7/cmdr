package crypto

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/crypto"
)

type passDecryptOptions struct {
	file string
	pass string
	out  string
}

func newPassDecryptCmd() *cobra.Command {
	options := passDecryptOptions{}
	cmd := &cobra.Command{
		Use:     "pass-decrypt",
		Aliases: []string{"pd"},
		Short:   "Decrypt a file encrypted with Argon2id",
		RunE: func(cmd *cobra.Command, args []string) error {
			defer resetCommandFlags(cmd)

			if options.file == "" {
				return fmt.Errorf("please provide a file to decrypt (--file / -f)")
			}
			if options.pass == "" {
				return fmt.Errorf("please provide a password (--pass / -p)")
			}

			outFolder := options.out
			if outFolder == "" {
				outFolder = "decrypted"
			}
			if err := os.MkdirAll(outFolder, 0700); err != nil {
				return fmt.Errorf("failed to create output folder: %w", err)
			}

			outPath := filepath.Join(outFolder, filepath.Base(options.file))
			if len(outPath) > 4 && outPath[len(outPath)-4:] == ".enc" {
				outPath = outPath[:len(outPath)-4]
			}
			if err := crypto.DecryptFileArgon2(options.file, options.pass, outPath); err != nil {
				return fmt.Errorf("decryption failed: %w", err)
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), "File decrypted successfully:"); err != nil {
				return fmt.Errorf("write decryption status: %w", err)
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), "  Output file:", outPath); err != nil {
				return fmt.Errorf("write decryption status: %w", err)
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&options.file, "file", "f", "", "File to decrypt (required)")
	cmd.Flags().StringVarP(&options.pass, "pass", "p", "", "Password for Argon2id decryption (required)")
	cmd.Flags().StringVarP(&options.out, "out", "o", "", "Output folder (default: decrypted)")
	return cmd
}
