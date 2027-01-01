package globalconfig

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const defaultQuickConfig = "theme: quick\ncss:\n  path: quick/quick.css\n"

// QuickConfig is the validated, resolved configuration for standalone Markdown-to-PDF exports.
type QuickConfig struct {
	Theme   string
	CSSPath string
	CSS     []byte
}

type quickConfigFile struct {
	Theme   string `yaml:"theme"`
	Browser string `yaml:"browser"`
	CSS     struct {
		Path string `yaml:"path"`
	} `yaml:"css"`
}

// LoadQuickConfig creates defaults only when absent, then parses and validates quick-config.yaml.
// A missing default stylesheet is recreated without replacing any existing user file; a missing
// custom stylesheet is returned as an actionable error.
func LoadQuickConfig(defaultCSS string) (QuickConfig, error) {
	configPath, err := QuickPath()
	if err != nil {
		return QuickConfig{}, err
	}
	configDir := filepath.Dir(configPath)
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return QuickConfig{}, fmt.Errorf("create Quick PDF configuration directory: %w", err)
	}
	if _, err := createIfMissing(configPath, []byte(defaultQuickConfig), 0o600); err != nil {
		return QuickConfig{}, fmt.Errorf("create default Quick PDF config: %w", err)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return QuickConfig{}, fmt.Errorf("read Quick PDF config %s: %w", configPath, err)
	}
	var file quickConfigFile
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&file); err != nil {
		return QuickConfig{}, fmt.Errorf("invalid Quick PDF config %s: %w", configPath, err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return QuickConfig{}, fmt.Errorf("invalid Quick PDF config %s: multiple YAML documents are not supported", configPath)
		}
		return QuickConfig{}, fmt.Errorf("invalid Quick PDF config %s: %w", configPath, err)
	}

	file.Theme = strings.ToLower(strings.TrimSpace(file.Theme))
	if !validQuickTheme(file.Theme) {
		return QuickConfig{}, fmt.Errorf("invalid Quick PDF config %s: theme must be one of quick, technical, academic, history, classic, modern, or minimal", configPath)
	}
	configuredCSS := strings.TrimSpace(file.CSS.Path)
	if configuredCSS == "" {
		return QuickConfig{}, fmt.Errorf("invalid Quick PDF config %s: css.path is required", configPath)
	}
	cssPath := configuredCSS
	if !filepath.IsAbs(cssPath) {
		cssPath = filepath.Join(configDir, filepath.FromSlash(cssPath))
	}
	cssPath, err = filepath.Abs(filepath.Clean(cssPath))
	if err != nil {
		return QuickConfig{}, fmt.Errorf("resolve Quick PDF CSS path %q: %w", configuredCSS, err)
	}

	defaultCSSPath, err := filepath.Abs(filepath.Join(configDir, "quick", "quick.css"))
	if err != nil {
		return QuickConfig{}, fmt.Errorf("resolve default Quick PDF CSS path: %w", err)
	}
	if filepath.Clean(cssPath) == filepath.Clean(defaultCSSPath) {
		if err := os.MkdirAll(filepath.Dir(defaultCSSPath), 0o755); err != nil {
			return QuickConfig{}, fmt.Errorf("create default Quick PDF CSS directory: %w", err)
		}
		if _, err := createIfMissing(defaultCSSPath, []byte(defaultCSS), 0o644); err != nil {
			return QuickConfig{}, fmt.Errorf("create default Quick PDF CSS: %w", err)
		}
	}
	info, err := os.Stat(cssPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return QuickConfig{}, fmt.Errorf("configured Quick PDF CSS does not exist: %s (edit quick-config.yaml or restore the stylesheet)", cssPath)
		}
		return QuickConfig{}, fmt.Errorf("access configured Quick PDF CSS %s: %w", cssPath, err)
	}
	if !info.Mode().IsRegular() {
		return QuickConfig{}, fmt.Errorf("configured Quick PDF CSS is not a regular file: %s", cssPath)
	}
	result := QuickConfig{Theme: file.Theme, CSSPath: cssPath}
	result.CSS, err = os.ReadFile(cssPath)
	if err != nil {
		return QuickConfig{}, fmt.Errorf("read configured Quick PDF CSS %s: %w", cssPath, err)
	}
	return result, nil
}

func validQuickTheme(theme string) bool {
	switch theme {
	case "quick", "technical", "academic", "history", "classic", "modern", "minimal":
		return true
	default:
		return false
	}
}

func createIfMissing(path string, data []byte, mode os.FileMode) (bool, error) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if errors.Is(err, os.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return false, err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return false, err
	}
	return true, nil
}
