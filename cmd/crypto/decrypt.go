package crypto

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/crypto"
)

type decryptOptions struct {
	file string
	dir  string
	key  string
	out  string
}

func newDecryptCmd() *cobra.Command {
	options := decryptOptions{}
	cmd := &cobra.Command{
		Use:     "decrypt",
		Aliases: []string{"dec"},
		Short:   "Decrypt a file or folder (AES)",
		RunE: func(cmd *cobra.Command, args []string) error {
			defer resetCommandFlags(cmd)

			if options.file == "" && options.dir == "" {
				return fmt.Errorf("please provide --file or --dir")
			}
			outFolder := options.out
			if outFolder == "" {
				outFolder = "decrypted"
			}
			if err := os.MkdirAll(outFolder, 0700); err != nil {
				return fmt.Errorf("failed to create output folder: %w", err)
			}
			if options.key == "" {
				return fmt.Errorf("please provide AES key with --key")
			}

			key, err := hex.DecodeString(options.key)
			if err != nil {
				return fmt.Errorf("failed to decode AES key: %w", err)
			}

			if options.file != "" {
				outPath := filepath.Join(outFolder, filepath.Base(options.file))
				if len(outPath) > 4 && outPath[len(outPath)-4:] == ".enc" {
					outPath = outPath[:len(outPath)-4]
				}
				if err := crypto.DecryptFileAES(options.file, key, outPath); err != nil {
					return err
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Decrypted file:", outPath); err != nil {
					return fmt.Errorf("write decryption status: %w", err)
				}
			} else if options.dir != "" {
				if err := crypto.DecryptFolderAES(options.dir, key, outFolder); err != nil {
					return err
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Folder decrypted successfully to:", outFolder); err != nil {
					return fmt.Errorf("write decryption status: %w", err)
				}
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&options.file, "file", "f", "", "File to decrypt")
	cmd.Flags().StringVarP(&options.dir, "dir", "d", "", "Folder to decrypt (.zip.enc)")
	cmd.Flags().StringVarP(&options.key, "key", "k", "", "AES key in hex")
	cmd.Flags().StringVarP(&options.out, "out", "o", "", "Output folder (default: decrypted)")
	return cmd
}
