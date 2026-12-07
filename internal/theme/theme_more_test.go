package theme

import (
	"os"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestParseGhosttyPaletteInline(t *testing.T) {
	tk, err := Parse([]byte(`name: inline
dark: true
palette-ghostty: "0=#000000,1=#ff0000,7=#ffffff,15=#eeeeee"
`))
	if err != nil {
		t.Fatal(err)
	}
	if tk.Palette[1] != core.RGB(0xff0000) {
		t.Errorf("palette[1] %#x", uint32(tk.Palette[1]))
	}
	if tk.Palette[15] != core.RGB(0xeeeeee) {
		t.Errorf("palette[15] %#x", uint32(tk.Palette[15]))
	}
}

func TestParseErrors(t *testing.T) {
	if _, err := Parse([]byte(`dark: true`)); err == nil {
		t.Error("missing name should error")
	}
	if _, err := Parse([]byte(`: : bad yaml [`)); err == nil {
		t.Error("bad yaml should error")
	}
}

func TestColorHexForms(t *testing.T) {
	want := core.RGB(0xabcdef)
	for _, form := range []string{"abcdef", "#abcdef", "0xABCDEF", " abcdef "} {
		if got := color(form); got != want {
			t.Errorf("color(%q) %#x", form, uint32(got))
		}
	}
	for _, bad := range []string{"", "12345", "#zzzzzz", "abc"} {
		if got := color(bad); got != 0 {
			t.Errorf("color(%q) should be unset, got %#x", bad, uint32(got))
		}
	}
}

func TestRegisterReplaces(t *testing.T) {
	Register(Theme{Name: "replace-me", Dark: true})
	Register(Theme{Name: "replace-me", Dark: false})
	got, _ := Get("replace-me")
	if got.Dark {
		t.Error("register did not replace")
	}
}

func TestBuiltinsWellFormed(t *testing.T) {
	// The fixed builtin list: other tests register incomplete themes in
	// the shared registry, so scan names, not the whole registry.
	for _, name := range []string{"one-dark", "tokyonight", "catppuccin-mocha", "gruvbox-dark", "github-light", "solarized-light"} {
		th, ok := Get(name)
		if !ok {
			t.Fatalf("name %q vanished", name)
		}
		if th.Foreground == 0 || th.Background == 0 {
			t.Errorf("%s: fg/bg unset", name)
		}
		dark := 0
		for _, c := range th.Palette {
			if c != 0 {
				dark++
			}
		}
		if dark < 16 {
			t.Errorf("%s: only %d palette colors", name, dark)
		}
	}
}

func TestPickExplicitWins(t *testing.T) {
	light, _ := Get("github-light")
	darkSys := Pick("github-light", true)
	if darkSys.Name != light.Name {
		t.Errorf("explicit light theme overridden by system dark: %s", darkSys.Name)
	}
}

func TestLoadUsers(t *testing.T) {
	dir := t.TempDir()
	good := dir + "/my-theme.yaml"
	if err := writeFile(good, "name: my-theme\ndark: true\n"); err != nil {
		t.Fatal(err)
	}
	bad := dir + "/broken.yaml"
	if err := writeFile(bad, "no name here\n"); err != nil {
		t.Fatal(err)
	}
	var errs []string
	n := LoadUsers(dir, func(file string, err error) { errs = append(errs, file) })
	if n != 1 {
		t.Fatalf("loaded %d", n)
	}
	if len(errs) != 1 || errs[0] != "broken.yaml" {
		t.Errorf("errors %v", errs)
	}
	if got, _ := Get("my-theme"); got.Name != "my-theme" {
		t.Error("user theme not registered")
	}
}

func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o600)
}
