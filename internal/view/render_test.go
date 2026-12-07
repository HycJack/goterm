package view

import (
	"strings"
	"testing"
	"time"

	"github.com/akazwz/vtcore"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"goterm/internal/term"
	"goterm/internal/theme"
)

// palette returns the 256-color state one-dark resolves palette cells
// against.
func palette() vtcore.RenderColors {
	th, _ := theme.Get("one-dark")
	vc := th.VTColors(true)
	out := vtcore.RenderColors{Background: *vc.Background, Foreground: *vc.Foreground, Palette: *vc.Palette}
	return out
}

func TestResolvePaletteAndRGB(t *testing.T) {
	f := &frame{}
	colors := palette()
	def := resolved{fg: core.RGB(0xffffff), bg: core.RGB(0x000000)}
	// A palette cell resolves through the render state's palette.
	got := f.resolve(vtcore.Style{Fg: vtcore.Color{Kind: vtcore.ColorPalette, Index: 1}}, &def, &colors)
	if want := color(colors.Palette[1]); got.fg != want {
		t.Errorf("palette fg %#x, want %#x", uint32(got.fg), uint32(want))
	}
	// A truecolor cell resolves to itself.
	got = f.resolve(vtcore.Style{Fg: vtcore.Color{Kind: vtcore.ColorRGB, RGB: vtcore.RGB{R: 0x12, G: 0x34, B: 0x56}}}, &def, &colors)
	if got.fg != core.RGB(0x123456) {
		t.Errorf("rgb fg %#x", uint32(got.fg))
	}
	// Default falls to the frame's default.
	got = f.resolve(vtcore.Style{}, &def, &colors)
	if got.fg != def.fg {
		t.Errorf("default fg %#x", uint32(got.fg))
	}
}

func TestResolveInverseBackgroundAttrs(t *testing.T) {
	f := &frame{}
	colors := palette()
	def := resolved{fg: core.RGB(0xffffff), bg: core.RGB(0x000000)}
	// Inverse swaps fg/bg and paints a background.
	got := f.resolve(vtcore.Style{Inverse: true}, &def, &colors)
	if got.fg != def.bg || got.bg != def.fg || !got.hasBg {
		t.Errorf("inverse: fg %#x bg %#x hasBg %v", uint32(got.fg), uint32(got.bg), got.hasBg)
	}
	// An explicit background sets hasBg without swapping.
	got = f.resolve(vtcore.Style{Bg: vtcore.Color{Kind: vtcore.ColorRGB, RGB: vtcore.RGB{R: 1, G: 2, B: 3}}}, &def, &colors)
	if !got.hasBg || got.bg != core.RGB(0x010203) {
		t.Errorf("bg: %#x %v", uint32(got.bg), got.hasBg)
	}
	// Attributes carry over.
	got = f.resolve(vtcore.Style{Bold: true, Italic: true, Invisible: true, Strikethrough: true, Overline: true, Underline: vtcore.UnderlineSingle,
		UnderlineColor: vtcore.Color{Kind: vtcore.ColorRGB, RGB: vtcore.RGB{R: 9, G: 8, B: 7}}}, &def, &colors)
	if !got.bold || !got.italic || !got.invisible || !got.strike || !got.overline {
		t.Error("attributes lost")
	}
	if got.underline != vtcore.UnderlineSingle || !got.hasUl || got.ul != core.RGB(0x090807) {
		t.Errorf("underline %+v ul %#x", got.underline, uint32(got.ul))
	}
	// Faint fades the foreground.
	full := f.resolve(vtcore.Style{}, &def, &colors)
	faint := f.resolve(vtcore.Style{Faint: true}, &def, &colors)
	if faint.fg == full.fg {
		t.Error("faint did not fade")
	}
}

func TestColorConversion(t *testing.T) {
	if got := color(vtcore.RGB{R: 0xab, G: 0xcd, B: 0xef}); got != core.RGB(0xabcdef) {
		t.Errorf("color %#x", uint32(got))
	}
}

func TestRuneKeysComplete(t *testing.T) {
	// Every keyTable entry that types a character has a reverse lookup.
	for name, e := range keyTable {
		if e.r > 0 && runeKeys[e.r] != e.key {
			t.Errorf("runeKeys missing %q (%c)", name, e.r)
		}
	}
	// Spot checks of the characters typing produces.
	for _, r := range []rune{'a', 'z', '0', '9', '-', '=', '/', ';'} {
		if _, ok := runeKeys[r]; !ok {
			t.Errorf("runeKeys missing %q", r)
		}
	}
}

// TestIMEComposition drives an input method: composition holds, the
// commit sends the text, and the screen shows it.
func TestIMEComposition(t *testing.T) {
	s, err := term.New(term.Options{Command: []string{"cat"}})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	root := func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
			Props{Session: s, Label: "term", AutoFocus: true, Style: core.Style{FlexGrow: 1},
				Theme: func() theme.Theme { return theme.Pick("one-dark", true) }},
		}}
	}
	app := nsgotest.Start(t, root)
	app.Compose("label:term", "nihongo")
	app.Settle()
	app.Commit("label:term", "你好")
	waitText(t, s, "你好")
}

// TestSelectionSession drives the selection data path the pointer
// handlers feed: select, select a word, select all, read, clear. The
// pointer gesture itself needs a live window, where the scroll layer
// hands presses it does not take to the screen view.
func TestSelectionSession(t *testing.T) {
	s, err := term.New(term.Options{Command: []string{"sh", "-c", "echo 'alpha beta gamma'; sleep 30"}})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	for range 100 {
		var text string
		s.With(func(tm *vtcore.Terminal, _ *vtcore.RenderState) { text = tm.Text(vtcore.Viewport) })
		if strings.Contains(text, "gamma") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !s.Select(0, 0, 4, 0) {
		t.Fatal("select failed")
	}
	if got := s.SelectedText(); got != "alpha" {
		t.Errorf("select: %q", got)
	}
	s.ClearSelection()
	if s.SelectedText() != "" {
		t.Error("clear failed")
	}
	if !s.SelectWord(6, 0) {
		t.Fatal("select word failed")
	}
	if got := s.SelectedText(); got != "beta" {
		t.Errorf("select word: %q", got)
	}
	if !s.SelectAll() {
		t.Fatal("select all failed")
	}
	if got := s.SelectedText(); !strings.Contains(got, "gamma") {
		t.Errorf("select all: %q", got)
	}
}
