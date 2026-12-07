// Package theme is the terminal's and the shell's theming: a Theme is a
// name, the screen's colors and the 16 program colors, and the accent the
// shell's chrome uses. Themes come from the embedded builtins, the user's
// config directory, and code that registers its own; the registry hands
// them out by name, and a Theme converts to what vtcore answers queries
// with.
package theme

import (
	"sort"
	"sync"

	"github.com/akazwz/vtcore"
	"github.com/nsgo-dev/nsgo/core"
)

// Theme is one theme. The zero values are unset: the view falls back to
// the program's colors, vtcore to its own.
type Theme struct {
	Name string
	Dark bool

	Foreground, Background   core.Color
	Cursor, CursorText       core.Color
	Selection, SelectionText core.Color

	// Palette holds the 16 program colors: black through white, then
	// their bright kinds.
	Palette [16]core.Color

	// Accent and AccentText color the shell's chrome: the tab bar, the
	// status bar, buttons.
	Accent, AccentText core.Color
}

var (
	mu  sync.RWMutex
	reg = map[string]Theme{}
)

// Register adds or replaces a theme.
func Register(t Theme) {
	mu.Lock()
	defer mu.Unlock()
	reg[t.Name] = t
}

// Get returns the named theme.
func Get(name string) (Theme, bool) {
	mu.RLock()
	defer mu.RUnlock()
	t, ok := reg[name]
	return t, ok
}

// Names returns the themes' names, sorted.
func Names() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(reg))
	for n := range reg {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Pick returns the named theme, or the first dark (or light, when !dark)
// one registered. It never fails while a builtin is registered.
func Pick(name string, dark bool) Theme {
	// An explicit name wins over the dark preference, so a user's pick
	// survives a system dark/light flip; empty or unknown names fall
	// back to the first theme of the asked kind.
	if name != "" {
		if t, ok := Get(name); ok {
			return t
		}
	}
	for _, n := range Names() {
		if t, _ := Get(n); t.Dark == dark {
			return t
		}
	}
	return Theme{Dark: dark}
}

// Palette256 builds the full 256-color palette from the 16: the system
// colors, then the 6×6×6 cube, then the 24 grays, as xterm's is.
func (th Theme) Palette256() [256]core.Color {
	var out [256]core.Color
	copy(out[:16], th.Palette[:])
	steps := [6]uint32{0, 0x5f, 0x87, 0xaf, 0xd7, 0xff}
	i := 16
	for r := range 6 {
		for g := range 6 {
			for b := range 6 {
				out[i] = core.RGB(steps[r]<<16 | steps[g]<<8 | steps[b])
				i++
			}
		}
	}
	for g := range 24 {
		v := uint32(8 + 10*g)
		out[i] = core.RGB(v<<16 | v<<8 | v)
		i++
	}
	return out
}

// VTColors is the theme as vtcore's defaults: what programs asking for
// the foreground, the background or the palette get before they override.
func (th Theme) VTColors(dark bool) vtcore.Colors {
	pal := &[256]vtcore.RGB{}
	for i, c := range th.Palette256() {
		pal[i] = *vtRGB(c)
	}
	out := vtcore.Colors{Palette: pal}
	if th.Foreground != 0 {
		out.Foreground = vtRGB(th.Foreground)
	}
	if th.Background != 0 {
		out.Background = vtRGB(th.Background)
	}
	if th.Cursor != 0 {
		out.Cursor = vtRGB(th.Cursor)
	}
	return out
}

func vtRGB(c core.Color) *vtcore.RGB {
	return &vtcore.RGB{
		R: uint8(c >> 24 & 0xff),
		G: uint8(c >> 16 & 0xff),
		B: uint8(c >> 8 & 0xff),
	}
}
