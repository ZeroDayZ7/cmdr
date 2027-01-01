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
	file  string
	dir   string
	key   string
	out   string
	force bool
}

func newDecryptCmd() *cobra.Command {
	options := decryptOptions{}
	cmd := &cobra.Command{
		Use:     "decrypt",
		Aliases: []string{"dec"},
		Short:   "Decrypt a file or folder (AES)",
		RunE: func(cmd *cobra.Command, args []string) error {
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
			var key []byte
			var err error
			if options.key != "" {
				key, err = hex.DecodeString(options.key)
				if err != nil {
					return fmt.Errorf("failed to decode AES key: %w", err)
				}
			} else {
				ciphertextPath := options.file
				if ciphertextPath == "" {
					ciphertextPath = options.dir
				}
				key, err = crypto.ReadCipherKey(ciphertextPath)
				if err != nil {
					return fmt.Errorf("please provide AES key with --key or use an existing key sidecar/key.txt")
				}
			}

			if options.file != "" {
				outPath := filepath.Join(outFolder, filepath.Base(options.file))
				if len(outPath) > 4 && outPath[len(outPath)-4:] == ".enc" {
					outPath = outPath[:len(outPath)-4]
				}
				if err := crypto.DecryptFileAESWithOverwrite(options.file, key, outPath, options.force); err != nil {
					return err
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Decrypted file:", outPath); err != nil {
					return fmt.Errorf("write decryption status: %w", err)
				}
			} else if options.dir != "" {
				if err := crypto.DecryptFolderAESWithOverwrite(options.dir, key, outFolder, options.force); err != nil {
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
	cmd.Flags().BoolVar(&options.force, "force", false, "Replace existing decrypted files (ZIP extraction rolls back published files on failure)")
	return cmd
}
