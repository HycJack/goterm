package view

import (
	"strings"
	"testing"

	"github.com/akazwz/vtcore"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"goterm/internal/term"
	"goterm/internal/theme"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestKeyOfRune(t *testing.T) {
	k, unshifted, shift := keyOfRune('a')
	if k != vtcore.KeyA || unshifted != 'a' || shift {
		t.Errorf("a: %v %v %v", k, unshifted, shift)
	}
	k, unshifted, shift = keyOfRune('A')
	if k != vtcore.KeyA || unshifted != 'a' || !shift {
		t.Errorf("A: %v %v %v", k, unshifted, shift)
	}
	k, _, _ = keyOfRune('5')
	if k != vtcore.KeyDigit5 {
		t.Errorf("5: %v", k)
	}
	k, _, _ = keyOfRune('中')
	if k != vtcore.KeyUnidentified {
		t.Errorf("中 should have no key, got %v", k)
	}
}

func TestParseKey(t *testing.T) {
	k, r, mods := parseKey("ctrl+c")
	if k != vtcore.KeyC || r != 'c' || mods != vtcore.Ctrl {
		t.Errorf("ctrl+c: %v %q %v", k, r, mods)
	}
	k, _, mods = parseKey("shift+enter")
	if k != vtcore.KeyEnter || mods != vtcore.Shift {
		t.Errorf("shift+enter: %v %v", k, mods)
	}
	k, _, mods = parseKey("ctrl+shift+left")
	if k != vtcore.KeyArrowLeft || mods != vtcore.Ctrl|vtcore.Shift {
		t.Errorf("ctrl+shift+left: %v %v", k, mods)
	}
	k, _, _ = parseKey("f12")
	if k != vtcore.KeyF12 {
		t.Errorf("f12: %v", k)
	}
}

// TestTerminalE2E types into the sink and reads the program's echo: the
// whole path a user's typing takes, headless.
func TestTerminalE2E(t *testing.T) {
	s, err := term.New(term.Options{Command: []string{"cat"}})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	sized := make(chan [2]int, 1)
	root := func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{FlexGrow: 1, Padding: core.All(0)}, Children: []core.Node{
			Props{
				Session:   s,
				Label:     "term",
				AutoFocus: true,
				Style:     core.Style{FlexGrow: 1},
				Theme:     func() theme.Theme { return theme.Pick("one-dark", true) },
				OnSizeChange: func(cols, rows int) {
					select {
					case sized <- [2]int{cols, rows}:
					default:
					}
				},
			},
		}}
	}
	app := nsgotest.Start(t, root)

	select {
	case size := <-sized:
		if size[0] < 10 || size[1] < 4 {
			t.Fatalf("grid too small: %v", size)
		}
	case <-timeoutAfter(5):
		t.Fatal("no size change")
	}

	app.Type("label:term", "hello")
	app.KeyPress("label:term", "enter")
	waitText(t, s, "hello")

	// Clearing the sink sends backspaces; the tty erases what it echoed,
	// so the line leaves the screen.
	app.Clear("label:term")
	app.KeyPress("label:term", "Backspace")
	waitGone(t, s, "hello")
}

func waitGone(t *testing.T, s *term.Session, want string) {
	t.Helper()
	for range 100 {
		var text string
		s.With(func(tm *vtcore.Terminal, _ *vtcore.RenderState) { text = tm.Text(vtcore.Active) })
		if !strings.Contains(text, want) {
			return
		}
		sleepMs(20)
	}
	t.Fatalf("screen still shows %q", want)
}

func waitText(t *testing.T, s *term.Session, want string) {
	t.Helper()
	for range 100 {
		var text string
		s.With(func(tm *vtcore.Terminal, _ *vtcore.RenderState) { text = tm.Text(vtcore.Active) })
		if strings.Contains(text, want) {
			return
		}
		sleepMs(20)
	}
	t.Fatalf("screen never showed %q", want)
}
