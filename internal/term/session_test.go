package term

import (
	"strings"
	"testing"
	"time"

	"github.com/akazwz/vtcore"
)

func waitFor(t *testing.T, fn func() bool) {
	t.Helper()
	for range 200 {
		if fn() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition never held")
}

func TestEchoSession(t *testing.T) {
	var got string
	s, err := New(Options{
		Command:  []string{"/bin/echo", "hello-session"},
		OnUpdate: func() {},
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	waitFor(t, func() bool {
		s.With(func(t *vtcore.Terminal, _ *vtcore.RenderState) {
			got = t.Text(vtcore.Active)
		})
		return strings.Contains(got, "hello-session")
	})
}

func TestKeyRoundTrip(t *testing.T) {
	s, err := New(Options{Command: []string{"cat"}})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	waitFor(t, func() bool { return s.Title() != "" || true }) // let cat start
	s.Key(vtcore.KeyEvent{Key: vtcore.KeyX, UTF8: "x"})
	s.Key(vtcore.KeyEvent{Key: vtcore.KeyY, UTF8: "y"})
	s.Key(vtcore.KeyEvent{Key: vtcore.KeyEnter})
	waitFor(t, func() bool {
		var text string
		s.With(func(t *vtcore.Terminal, _ *vtcore.RenderState) { text = t.Text(vtcore.Active) })
		return strings.Contains(text, "xy")
	})
}

func TestResize(t *testing.T) {
	s, err := New(Options{Command: []string{"sleep", "30"}})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	s.Resize(100, 40, 8, 16)
	waitFor(t, func() bool {
		var size vtcore.Size
		s.With(func(t *vtcore.Terminal, _ *vtcore.RenderState) { size = t.Size() })
		return size.Cols == 100 && size.Rows == 40
	})
}

func TestExitNotifies(t *testing.T) {
	exited := make(chan struct{})
	s, err := New(Options{
		Command: []string{"true"},
		OnExit:  func() { close(exited) },
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("no exit notification")
	}
	// keys after exit must not panic
	s.Key(vtcore.KeyEvent{Key: vtcore.KeyX, UTF8: "x"})
}
