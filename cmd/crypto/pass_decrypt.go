package crypto

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/crypto"
)

type passDecryptOptions struct {
	file  string
	pass  string
	out   string
	force bool
}

func newPassDecryptCmd() *cobra.Command {
	options := passDecryptOptions{}
	cmd := &cobra.Command{
		Use:     "pass-decrypt",
		Aliases: []string{"pd"},
		Short:   "Decrypt a file encrypted with Argon2id",
		RunE: func(cmd *cobra.Command, args []string) error {

			if options.file == "" {
				return fmt.Errorf("please provide a file to decrypt (--file / -f)")
			}
			password, err := resolvePassphrase(cmd, options.pass)
			if err != nil {
				return err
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
			if err := crypto.DecryptFileArgon2WithOverwrite(options.file, password, outPath, options.force); err != nil {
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
	cmd.Flags().StringVarP(&options.pass, "pass", "p", "", "Password for automation (visible in process arguments; omit for hidden terminal prompt)")
	cmd.Flags().StringVarP(&options.out, "out", "o", "", "Output folder (default: decrypted)")
	cmd.Flags().BoolVar(&options.force, "force", false, "Replace an existing decrypted output")
	return cmd
}
