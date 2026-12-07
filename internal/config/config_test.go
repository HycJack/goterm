package config

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestDefaultClamps(t *testing.T) {
	cfg := Default()
	if cfg.Theme != "auto" || cfg.Language != "auto" {
		t.Errorf("defaults %q %q", cfg.Theme, cfg.Language)
	}
	if cfg.FontSizes <= 0 || cfg.Scrollback <= 0 || cfg.Prefix == "" {
		t.Errorf("bad defaults: %+v", cfg)
	}
}

// TestYAMLRoundtrip keeps the file's field names in sync with the
// struct: every field the README documents parses back.
func TestYAMLRoundtrip(t *testing.T) {
	src := `
theme: tokyonight
language: zh
font_size: 15
scrollback: 1000
shell: /bin/bash
prefix: ctrl+a
agents:
  - id: mine
    name: Mine
    tui: [mine, --tui]
    headless: [mine, run, --json]
    protocol: stream-json
`
	var cfg Config
	if err := yaml.Unmarshal([]byte(src), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != "tokyonight" || cfg.Language != "zh" || cfg.FontSizes != 15 {
		t.Errorf("scalars: %+v", cfg)
	}
	if cfg.Shell != "/bin/bash" || cfg.Prefix != "ctrl+a" || cfg.Scrollback != 1000 {
		t.Errorf("scalars2: %+v", cfg)
	}
	if len(cfg.Agents) != 1 || cfg.Agents[0].ID != "mine" || len(cfg.Agents[0].TUI) != 2 {
		t.Errorf("agents: %+v", cfg.Agents)
	}
}

func TestLoadMissingFile(t *testing.T) {
	// Path() points at the user's home; the file may not exist. Load
	// must not fail either way — it returns defaults or the real file.
	cfg := Load()
	if cfg.FontSizes <= 0 {
		t.Errorf("load produced %+v", cfg)
	}
	if Path() == "" || !strings.Contains(Path(), "goterm") {
		t.Errorf("path %q", Path())
	}
}
