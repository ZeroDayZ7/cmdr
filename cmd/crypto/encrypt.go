package crypto

import (
	"encoding/hex"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/crypto"
)

type encryptOptions struct {
	file string
	dir  string
	key  string
	out  string
}

func newEncryptCmd() *cobra.Command {
	options := encryptOptions{}
	cmd := &cobra.Command{
		Use:     "encrypt",
		Aliases: []string{"enc"},
		Short:   "Encrypt a file or folder (AES)",
		Long: `
Encrypt a single file or a folder. 
Encrypted file and AES key are saved in the output folder.
If no key is provided, a random AES key is generated.
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			defer resetCommandFlags(cmd)

			if options.file == "" && options.dir == "" {
				return fmt.Errorf("please provide --file or --dir")
			}
			outFolder := options.out
			if outFolder == "" {
				outFolder = "encrypted"
			}
			if err := os.MkdirAll(outFolder, 0700); err != nil {
				return fmt.Errorf("failed to create output folder: %w", err)
			}
			var key []byte
			var err error
			if options.key == "" {
				key, err = crypto.GenerateRandomAESKey(32)
				if err != nil {
					return err
				}
			} else {
				key, err = hex.DecodeString(options.key)
				if err != nil {
					return fmt.Errorf("failed to decode AES key: %w", err)
				}
			}
			if options.file != "" {
				encPath, keyPath, err := crypto.EncryptFileAES(options.file, key, outFolder)
				if err != nil {
					return err
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Encrypted file:", encPath); err != nil {
					return fmt.Errorf("write encryption status: %w", err)
				}
				if options.key == "" {
					if _, err := fmt.Fprintln(cmd.OutOrStdout(), "AES key generated and saved to:", keyPath); err != nil {
						return fmt.Errorf("write encryption status: %w", err)
					}
				} else {
					if _, err := fmt.Fprintln(cmd.OutOrStdout(), "AES key saved:", keyPath); err != nil {
						return fmt.Errorf("write encryption status: %w", err)
					}
				}
			} else if options.dir != "" {
				encPath, keyPath, err := crypto.EncryptFolderAES(options.dir, key, outFolder)
				if err != nil {
					return err
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Encrypted folder:", encPath); err != nil {
					return fmt.Errorf("write encryption status: %w", err)
				}
				if options.key == "" {
					if _, err := fmt.Fprintln(cmd.OutOrStdout(), "AES key generated and saved to:", keyPath); err != nil {
						return fmt.Errorf("write encryption status: %w", err)
					}
				} else {
					if _, err := fmt.Fprintln(cmd.OutOrStdout(), "AES key saved:", keyPath); err != nil {
						return fmt.Errorf("write encryption status: %w", err)
					}
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&options.file, "file", "f", "", "File to encrypt")
	cmd.Flags().StringVarP(&options.dir, "dir", "d", "", "Folder to encrypt")
	cmd.Flags().StringVarP(&options.key, "key", "k", "", "AES key in hex (optional)")
	cmd.Flags().StringVarP(&options.out, "out", "o", "", "Output folder (default: encrypted)")
	return cmd
}
