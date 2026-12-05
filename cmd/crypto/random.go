// cmd/crypto/random.go
package crypto

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/crypto"
)

type randomOptions struct {
	length   int
	typeName string
}

// newRandomCmd returns the random subcommand
func newRandomCmd() *cobra.Command {
	options := randomOptions{}
	cmd := &cobra.Command{
		Use:     "random",
		Aliases: []string{"rand", "r"},
		Short:   "Generate random data: strings, passwords, AES keys, numbers",
		RunE: func(cmd *cobra.Command, args []string) error {
			defer resetCommandFlags(cmd)

			switch options.typeName {
			case "string", "s":
				result, err := crypto.GenerateRandomString(options.length)
				if err != nil {
					return err
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Random string:", result); err != nil {
					return fmt.Errorf("write random string: %w", err)
				}

			case "password", "pass", "p":
				result, err := crypto.GenerateRandomPassword(options.length)
				if err != nil {
					return err
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Random password:", result); err != nil {
					return fmt.Errorf("write random password: %w", err)
				}

			case "aes", "a":
				key, err := crypto.GenerateRandomAESKey(options.length)
				if err != nil {
					return err
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Random AES key (HEX):   ", hex.EncodeToString(key)); err != nil {
					return fmt.Errorf("write random AES key: %w", err)
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Random AES key (Base64):", base64.StdEncoding.EncodeToString(key)); err != nil {
					return fmt.Errorf("write random AES key: %w", err)
				}

			case "number", "num", "n":
				num, err := crypto.GenerateRandomNumber(options.length)
				if err != nil {
					return err
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Random number:", num); err != nil {
					return fmt.Errorf("write random number: %w", err)
				}

			default:
				return fmt.Errorf("unsupported random type: %s (supported: string/s, password/p, aes/a, number/n)", options.typeName)
			}
			return nil
		},
	}

	cmd.Flags().IntVarP(&options.length, "length", "l", 16, "Length of the random value")
	cmd.Flags().StringVarP(&options.typeName, "type", "t", "string", "Type of random value (string, password, aes, number)")

	return cmd
}
