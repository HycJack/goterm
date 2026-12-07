// Package config is the app's configuration: the file the user edits,
// with everything the shell and the sessions read at start. Changes need
// a restart; runtime state (the theme in use, the language) lives in the
// shell's signals instead.
package config

import (
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"
)

// Agent is one agent entry of the config, extending the builtins.
type Agent struct {
	ID       string   `yaml:"id"`
	Name     string   `yaml:"name"`
	TUI      []string `yaml:"tui"`
	Headless []string `yaml:"headless"`
	Protocol string   `yaml:"protocol"`
}

// Config is the whole file.
type Config struct {
	Theme      string  `yaml:"theme"` // a theme name, or "auto"
	Language   string  `yaml:"language"`
	FontSizes  float32 `yaml:"font_size"`
	FontFamily string  `yaml:"font_family"`
	Scrollback int     `yaml:"scrollback"`
	Shell      string  `yaml:"shell"`
	Prefix     string  `yaml:"prefix"`
	Agents     []Agent `yaml:"agents"`
}

// Default is the config with nothing set.
func Default() Config {
	return Config{
		Theme:      "auto",
		Language:   "auto",
		FontSizes:  13,
		Scrollback: 10000,
		Prefix:     "ctrl+b",
	}
}

// Path is where the user's config lives.
func Path() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "goterm", "config.yaml")
}

// ThemesDir is where the user's theme files live.
func ThemesDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "goterm", "themes")
}

// Load reads the user's config, falling back to the defaults for what
// it does not say. A missing file is the defaults.
func Load() Config {
	cfg := Default()
	data, err := os.ReadFile(Path())
	if err != nil {
		return cfg
	}
	_ = yaml.Unmarshal(data, &cfg) // a bad file keeps the defaults it parsed
	if cfg.FontSizes <= 0 {
		cfg.FontSizes = 13
	}
	if cfg.Scrollback == 0 {
		cfg.Scrollback = 10000
	}
	if cfg.Prefix == "" {
		cfg.Prefix = "ctrl+b"
	}
	return cfg
}
