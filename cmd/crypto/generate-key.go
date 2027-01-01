package crypto

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/crypto"
)

type generateKeyOptions struct {
	keyType string
	keySize int
	outDir  string
	force   bool
}

// newGenerateKeyCmd returns the generate-key subcommand
func newGenerateKeyCmd() *cobra.Command {
	options := generateKeyOptions{}
	cmd := &cobra.Command{
		Use:     "generate-key",
		Aliases: []string{"gen-key", "gkey", "gk"},
		Short:   "Generate an RSA key pair",
		Long: `
Generate an RSA private/public key pair and save it in a folder.
Defaults to creating a 'keys' folder in the current directory.
Supported types: rsa (2048, 3072, or 4096 bits).
Existing key files are never replaced unless --force is specified.`,
		RunE: func(cmd *cobra.Command, args []string) error {

			outDir := options.outDir
			if outDir == "" {
				outDir = "keys"
			}
			if err := os.MkdirAll(outDir, 0700); err != nil {
				return fmt.Errorf("failed to create folder: %w", err)
			}

			privPath := filepath.Join(outDir, "private.pem")
			pubPath := filepath.Join(outDir, "public.pem")
			switch options.keyType {
			case "rsa":
				if options.keySize != 2048 && options.keySize != 3072 && options.keySize != 4096 {
					return fmt.Errorf("invalid RSA key size: %d (use 2048, 3072, 4096)", options.keySize)
				}
				err := crypto.GenerateRSAKeyWithOverwrite(options.keySize, privPath, pubPath, options.force)
				if err == nil {
					if _, writeErr := fmt.Fprintf(cmd.OutOrStdout(), "RSA key pair generated successfully in folder: %s\n", outDir); writeErr != nil {
						return fmt.Errorf("write key generation status: %w", writeErr)
					}
				}
				return err
			default:
				return fmt.Errorf("unsupported key type: %s", options.keyType)
			}
		},
	}

	cmd.Flags().StringVarP(&options.keyType, "type", "t", "rsa", "Key type (currently supported: rsa)")
	cmd.Flags().IntVarP(&options.keySize, "size", "s", 4096, "Key size in bits (RSA only: 2048, 3072, 4096)")
	cmd.Flags().StringVarP(&options.outDir, "dir", "d", "", "Output folder for key pair (default: keys)")
	cmd.Flags().BoolVar(&options.force, "force", false, "Replace existing RSA keys transactionally")
	return cmd
}
