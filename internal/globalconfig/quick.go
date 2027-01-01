package globalconfig

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// EnsureQuickDefaults creates Quick PDF defaults only when they are absent.
// Existing configuration and CSS files are never overwritten.
func EnsureQuickDefaults(defaultCSS string) (configPath, cssPath string, err error) {
	configPath, err = QuickPath()
	if err != nil {
		return "", "", err
	}
	configDir := filepath.Dir(configPath)
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return "", "", fmt.Errorf("create Quick PDF configuration directory: %w", err)
	}

	config, err := read(configPath)
	if err != nil {
		return "", "", err
	}
	if _, ok := lookup(config, "css.path"); !ok {
		config["theme"] = "quick"
		css, _ := config["css"].(map[string]any)
		if css == nil {
			css = make(map[string]any)
			config["css"] = css
		}
		css["path"] = "quick/quick.css"
		data, marshalErr := yaml.Marshal(config)
		if marshalErr != nil {
			return "", "", fmt.Errorf("encode Quick PDF configuration: %w", marshalErr)
		}
		if err := writeAtomic(configPath, data); err != nil {
			return "", "", err
		}
	}

	cssSetting, ok := lookup(config, "css.path")
	if !ok {
		cssSetting = "quick/quick.css"
	}
	configuredPath, ok := cssSetting.(string)
	if !ok || strings.TrimSpace(configuredPath) == "" {
		configuredPath = "quick/quick.css"
	}
	if filepath.IsAbs(configuredPath) {
		cssPath = filepath.Clean(configuredPath)
	} else {
		cssPath = filepath.Join(configDir, filepath.FromSlash(configuredPath))
	}

	defaultCSSPath := filepath.Join(configDir, "quick", "quick.css")
	if _, err := os.Lstat(defaultCSSPath); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(defaultCSSPath), 0o755); err != nil {
			return "", "", fmt.Errorf("create default Quick PDF CSS directory: %w", err)
		}
		if err := writeAtomic(defaultCSSPath, []byte(defaultCSS)); err != nil {
			return "", "", err
		}
	}
	return configPath, cssPath, nil
}
