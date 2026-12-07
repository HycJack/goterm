package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"go.yaml.in/yaml/v3"
)

// yamlTheme is the file form of a theme, field names as Ghostty's theme
// files name them, so community themes port over.
type yamlTheme struct {
	Name           string   `yaml:"name"`
	Dark           bool     `yaml:"dark"`
	Foreground     string   `yaml:"foreground"`
	Background     string   `yaml:"background"`
	Cursor         string   `yaml:"cursor"`
	CursorText     string   `yaml:"cursor-text"`
	Selection      string   `yaml:"selection-background"`
	SelectionText  string   `yaml:"selection-foreground"`
	Accent         string   `yaml:"accent"`
	AccentText     string   `yaml:"accent-text"`
	Palette        []string `yaml:"palette"`
	PaletteGhostty string   `yaml:"palette-ghostty"`
}

// Parse reads one theme from YAML.
func Parse(data []byte) (Theme, error) {
	var y yamlTheme
	if err := yaml.Unmarshal(data, &y); err != nil {
		return Theme{}, err
	}
	if y.Name == "" {
		return Theme{}, fmt.Errorf("theme: no name")
	}
	t := Theme{
		Name:          y.Name,
		Dark:          y.Dark,
		Foreground:    color(y.Foreground),
		Background:    color(y.Background),
		Cursor:        color(y.Cursor),
		CursorText:    color(y.CursorText),
		Selection:     color(y.Selection),
		SelectionText: color(y.SelectionText),
		Accent:        color(y.Accent),
		AccentText:    color(y.AccentText),
	}
	for i, s := range y.Palette {
		if i >= 16 {
			break
		}
		t.Palette[i] = color(s)
	}
	for _, kv := range strings.Split(y.PaletteGhostty, ",") {
		i, hex, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(i))
		if err != nil || n < 0 || n >= 16 {
			continue
		}
		t.Palette[n] = color(hex)
	}
	return t, nil
}

// LoadUsers registers the themes of a directory, naming a file that
// fails after its base name. It returns how many it took.
func LoadUsers(dir string, onErr func(file string, err error)) int {
	taken := 0
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") && !strings.HasSuffix(e.Name(), ".yml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			if onErr != nil {
				onErr(e.Name(), err)
			}
			continue
		}
		t, err := Parse(data)
		if err != nil {
			if onErr != nil {
				onErr(e.Name(), err)
			}
			continue
		}
		Register(t)
		taken++
	}
	return taken
}

// color reads a hex color: "c0caf5", "#c0caf5" or "0xc0caf5". 0 is unset.
func color(s string) core.Color {
	s = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(s), "#"), "0x")
	if len(s) != 6 {
		return 0
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0
	}
	return core.RGB(uint32(v))
}
