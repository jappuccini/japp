// Package config reads and writes japp's configuration file.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// DefaultRepoURL is the exercise repository students work with.
const DefaultRepoURL = "https://github.com/jappuccini/java-exercises"

// Config is stored in config.json below the user's config directory.
type Config struct {
	RepoURL   string `json:"repo_url"`
	ClonePath string `json:"clone_path,omitempty"`
}

// Default returns a configuration with the standard repository and clone path.
func Default() *Config {
	return &Config{
		RepoURL:   DefaultRepoURL,
		ClonePath: DefaultClonePath(),
	}
}

// Dir returns the japp configuration directory. JAPP_CONFIG_DIR overrides the
// platform default, which makes the CLI and the tests easy to isolate.
func Dir() (string, error) {
	if dir := os.Getenv("JAPP_CONFIG_DIR"); dir != "" {
		return dir, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find user config directory: %w", err)
	}
	return filepath.Join(base, "japp"), nil
}

// Path returns the absolute path of config.json.
func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// DefaultClonePath returns ~/japp.
func DefaultClonePath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "japp"
	}
	return filepath.Join(home, "japp")
}

// Load reads config.json. A missing file yields the defaults; if an older file
// lacks fields they are filled in.
func Load() (*Config, error) {
	path, err := Path()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Default(), nil
		}
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	cfg := Default()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.RepoURL == "" {
		cfg.RepoURL = DefaultRepoURL
	}
	if cfg.ClonePath == "" {
		cfg.ClonePath = DefaultClonePath()
	}
	return cfg, nil
}

// Save writes config.json, creating the directory when needed.
func (c *Config) Save() error {
	path, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write config %s: %w", path, err)
	}
	return nil
}
