package profiles

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

func LoadConfig() (*Config, error) {
	return loadConfig(os.Stdout)
}

func LoadConfigWithOutput(out io.Writer) (*Config, error) {
	return loadConfig(out)
}

func loadConfig(output io.Writer) (*Config, error) {
	configPath, err := GetConfigPath()
	if err != nil {
		return nil, err
	}

	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return initDefaultConfig(output)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("could not read config from %s: %w", configPath, err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("invalid json in %s: %w", configPath, err)
	}

	sort.Slice(cfg.Profiles, func(i, j int) bool {
		return cfg.Profiles[i].Priority > cfg.Profiles[j].Priority
	})

	return &cfg, nil
}

func initDefaultConfig(output io.Writer) (*Config, error) {
	configPath, err := GetConfigPath()
	if err != nil {
		return nil, err
	}

	configDir := filepath.Dir(configPath)
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create config directory %s: %w", configDir, err)
	}

	if err := os.WriteFile(configPath, []byte(DefaultProfilesConfig), 0644); err != nil {
		return nil, fmt.Errorf("failed to create default config at %s: %w", configPath, err)
	}

	if output != nil {
		if _, err := fmt.Fprintf(output, "⚙️  Initialized default profiles at: %s\n", configPath); err != nil {
			return nil, fmt.Errorf("write profile initialization status: %w", err)
		}
	}

	var cfg Config
	if err := json.Unmarshal([]byte(DefaultProfilesConfig), &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
