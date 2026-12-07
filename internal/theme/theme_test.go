package theme

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestBuiltinsRegistered(t *testing.T) {
	names := Names()
	if len(names) < 6 {
		t.Fatalf("want at least 6 builtins, got %v", names)
	}
	for _, want := range []string{"one-dark", "tokyonight", "github-light"} {
		if _, ok := Get(want); !ok {
			t.Errorf("builtin %q missing", want)
		}
	}
}

func TestParseYAML(t *testing.T) {
	tk, err := Parse([]byte(`name: test
dark: true
foreground: "#abb2bf"
background: c0caf5
palette:
  - 111111
  - 222222
  - 333333
  - 444444
  - 555555
  - 666666
  - 777777
  - 888888
  - 999999
  - "aaaaaa"
  - "bbbbbb"
  - "cccccc"
  - "dddddd"
  - "eeeeee"
  - "ffffff"
  - "f0f0f0"
`))
	if err != nil {
		t.Fatal(err)
	}
	if tk.Foreground != core.RGB(0xabb2bf) {
		t.Errorf("foreground %#x", uint32(tk.Foreground))
	}
	if tk.Background != core.RGB(0xc0caf5) {
		t.Errorf("background %#x", uint32(tk.Background))
	}
	if tk.Palette[1] != core.RGB(0x222222) {
		t.Errorf("palette[1] %#x", uint32(tk.Palette[1]))
	}
}

func TestPalette256(t *testing.T) {
	th, _ := Get("one-dark")
	p := th.Palette256()
	if p[16] != core.RGB(0x000000) {
		t.Errorf("cube start %#x, want black", uint32(p[16]))
	}
	if p[231] != core.RGB(0xffffff) {
		t.Errorf("cube end %#x, want white", uint32(p[231]))
	}
	if p[244] != core.RGB(0x808080) {
		t.Errorf("gray 244 %#x, want 808080", uint32(p[244]))
	}
}

func TestVTColors(t *testing.T) {
	th, _ := Get("one-dark")
	vc := th.VTColors(true)
	if vc.Foreground == nil || vc.Background == nil || vc.Cursor == nil {
		t.Fatal("defaults unset")
	}
	if vc.Palette[1].R != 0xe0 || vc.Palette[1].G != 0x6c || vc.Palette[1].B != 0x75 {
		t.Errorf("palette[1] %+v", vc.Palette[1])
	}
}

func TestPickFallback(t *testing.T) {
	light := Pick("no-such-theme", false)
	if light.Dark {
		t.Error("wanted a light theme")
	}
	dark := Pick("no-such-theme", true)
	if !dark.Dark {
		t.Error("wanted a dark theme")
	}
}
