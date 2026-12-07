package pane

import (
	"testing"

	"goterm/internal/term"
)

// newSession is a nil session; the tree never calls into it.
func newSession() *term.Session { return &term.Session{} }

func TestSinglePane(t *testing.T) {
	s := newSession()
	tr := New(s)
	if tr.Focused() == nil || tr.Focused().Session != s {
		t.Fatal("focus not on the first pane")
	}
	got, empty := tr.Close()
	if !empty || got != s {
		t.Fatalf("close: %v %v", got, empty)
	}
	if tr.Focused() != nil {
		t.Fatal("tree not empty")
	}
}

func TestSplitFocusClose(t *testing.T) {
	tr := New(newSession())
	first := tr.Focused()
	second := tr.Split(Across, newSession())
	if tr.Focused() != second {
		t.Fatal("split did not focus the new pane")
	}
	third := tr.Split(Down, newSession())
	if tr.Focused() != third {
		t.Fatal("second split did not focus")
	}
	if tr.Zoomed() != nil {
		t.Fatal("split left a zoom")
	}

	// Focus back to the first pane, left and up.
	if !tr.FocusDir(Left) {
		t.Fatal("no pane to the left")
	}
	if tr.Focused() != first {
		t.Fatal("left went elsewhere")
	}
	if tr.FocusDir(Up) {
		t.Fatal("first pane has nothing above it")
	}

	// Close the first; focus lands on a survivor.
	got, empty := tr.Close()
	if empty {
		t.Fatal("tree emptied early")
	}
	if tr.Focused() == nil {
		t.Fatal("no focus after close")
	}
	_ = got

	// Close the rest.
	for range 2 {
		if _, empty := tr.Close(); empty {
			break
		}
	}
	if tr.Focused() != nil {
		t.Fatal("tree did not empty")
	}
}

func TestZoom(t *testing.T) {
	tr := New(newSession())
	tr.Split(Across, newSession())
	tr.ToggleZoom()
	if tr.Zoomed() != tr.Focused() {
		t.Fatal("zoom missed the focused pane")
	}
	tr.ToggleZoom()
	if tr.Zoomed() != nil {
		t.Fatal("zoom did not clear")
	}
}

func TestLayoutGeometry(t *testing.T) {
	tr := New(newSession())
	right := tr.Split(Across, newSession())
	below := tr.Split(Down, newSession())
	geometry := map[*Leaf]rect{}
	tr.root.layout(rect{0, 0, 100, 100}, geometry)
	if g := geometry[right]; g.x != 50 || g.w != 50 {
		t.Errorf("right pane %v", g)
	}
	// The second split cut the right pane: below is its lower half.
	if g := geometry[below]; g.x != 50 || g.y != 50 || g.w != 50 || g.h != 50 {
		t.Errorf("below pane %v", g)
	}
}
