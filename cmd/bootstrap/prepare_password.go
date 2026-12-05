package bootstrap

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/crypto"
)

type preparePasswordOptions struct {
	jsonFilePath string
	passLength   int
}

func NewPreparePasswordCmd() *cobra.Command {
	options := preparePasswordOptions{}
	cmd := &cobra.Command{
		Use:     "prepare-password",
		Aliases: []string{"prep-pass", "pp"},
		Short:   "Skanuje plik JSON i zastępuje pola 'password' wygenerowanymi hasłami",
		RunE: func(cmd *cobra.Command, args []string) error {

			if options.jsonFilePath == "" {
				return fmt.Errorf("podaj ścieżkę do pliku JSON za pomocą flagi -f / --file")
			}

			// 1. Odczyt pliku
			data, err := os.ReadFile(options.jsonFilePath)
			if err != nil {
				return fmt.Errorf("błąd odczytu pliku: %w", err)
			}

			// 2. Parsowanie do ogólnej structures
			var content any
			if err := json.Unmarshal(data, &content); err != nil {
				return fmt.Errorf("błąd parsowania JSON: %w", err)
			}

			// 3. Rekursywne zastępowanie wartości w JSON
			modified, err := processJSONNode(content, options.passLength)
			if err != nil {
				return fmt.Errorf("błąd podczas przetwarzania pól: %w", err)
			}

			// 4. Bezpieczny format JSON z wyłączonym eskapowaniem HTML
			var buf bytes.Buffer
			encoder := json.NewEncoder(&buf)
			encoder.SetEscapeHTML(false)
			encoder.SetIndent("", "  ")

			if err := encoder.Encode(modified); err != nil {
				return fmt.Errorf("błąd formatowania JSON: %w", err)
			}

			// 5. Zapis zmodyfikowanego pliku
			if err := writePreparedPasswordJSON(options.jsonFilePath, buf.Bytes()); err != nil {
				return err
			}

			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "✅ Pomyślnie przetworzono plik: %s\n", options.jsonFilePath); err != nil {
				return fmt.Errorf("write password preparation status: %w", err)
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&options.jsonFilePath, "file", "f", "", "Ścieżka do pliku JSON (wymagane)")
	cmd.Flags().IntVarP(&options.passLength, "length", "l", 16, "Długość generowanego hasła")

	return cmd
}

// processJSONNode przeszukuje strukturę JSON i zamienia pole "password"
func processJSONNode(node any, length int) (any, error) {
	switch v := node.(type) {
	case map[string]any:
		for key, val := range v {
			if key == "password" {
				newPass, err := crypto.GenerateRandomPassword(length)
				if err != nil {
					return nil, err
				}
				v[key] = newPass
			} else {
				var err error
				v[key], err = processJSONNode(val, length)
				if err != nil {
					return nil, err
				}
			}
		}
		return v, nil

	case []any:
		for i, val := range v {
			var err error
			v[i], err = processJSONNode(val, length)
			if err != nil {
				return nil, err
			}
		}
		return v, nil

	default:
		return node, nil
	}
}

// writePreparedPasswordJSON writes the prepared JSON data to the specified file path.
func writePreparedPasswordJSON(path string, data []byte) error {
	mode := os.FileMode(0600)
	if info, err := os.Stat(path); err == nil {
		perm := info.Mode().Perm()
		if perm&0o077 == 0 && perm != 0 {
			mode = perm
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat password JSON: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".cmdr-password-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary password JSON: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	if err := tmp.Chmod(mode); err != nil {
		cleanup()
		return fmt.Errorf("set password JSON permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temporary password JSON: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temporary password JSON: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close temporary password JSON: %w", err)
	}

	if err := replacePreparedPasswordJSON(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("publish password JSON: %w", err)
	}
	return nil
}
