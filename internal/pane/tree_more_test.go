package pane

import (
	"testing"

	"goterm/internal/term"
)

func ns() *term.Session { return &term.Session{} }

func TestHasSession(t *testing.T) {
	s1, s2 := ns(), ns()
	tr := New(s1)
	if !tr.HasSession(s1) || tr.HasSession(s2) {
		t.Fatal("HasSession wrong")
	}
	tr.Split(Across, s2)
	if !tr.HasSession(s2) {
		t.Fatal("second pane session missing")
	}
}

func TestCloseSessionRemovesRightPane(t *testing.T) {
	tr := New(ns())
	first := tr.Focused()
	second := tr.Split(Across, ns())
	if empty := tr.CloseSession(second.Session); empty {
		t.Fatal("tree emptied by one close")
	}
	if tr.HasSession(second.Session) {
		t.Fatal("closed pane still in tree")
	}
	if got, _ := tr.Close(); got != first.Session {
		t.Fatal("remaining pane lost")
	}
}

func TestCloseSessionMissingLeavesTree(t *testing.T) {
	tr := New(ns())
	other := ns()
	if tr.CloseSession(other) {
		t.Fatal("missing session emptied the tree")
	}
	if tr.Focused() == nil {
		t.Fatal("tree damaged")
	}
}

func TestFocusDirectionGrid(t *testing.T) {
	// A 2×2 grid: each split cuts the focused pane, so build a/b on top
	// and c/d below, ending with the focus on c.
	tr := New(ns())        // a
	tr.Split(Across, ns()) // b (right of a)
	tr.Split(Down, ns())   // d (below b)
	tr.FocusDir(Left)      // focus a
	tr.Split(Down, ns())   // c (below a), focused

	locate := func() string {
		if tr.Focused() == nil {
			return "none"
		}
		geometry := map[*Leaf]rect{}
		tr.root.layout(rect{0, 0, 100, 100}, geometry)
		r := geometry[tr.Focused()]
		switch {
		case r.x < 50 && r.y < 50:
			return "a"
		case r.x >= 50 && r.y < 50:
			return "b"
		case r.x < 50:
			return "c"
		default:
			return "d"
		}
	}
	if got := locate(); got != "c" {
		t.Fatalf("after left: %s", got)
	}
	if tr.FocusDir(Right); locate() != "d" {
		t.Fatalf("after right: %s", locate())
	}
	if tr.FocusDir(Up); locate() != "b" {
		t.Fatalf("after up: %s", locate())
	}
	if tr.FocusDir(Left); locate() != "a" {
		t.Fatalf("after left2: %s", locate())
	}
	if tr.FocusDir(DownDir); locate() != "c" {
		t.Fatalf("after down: %s", locate())
	}
	// c sits below a, so up from c is a, and up from a is nothing.
	if tr.FocusDir(Up); locate() != "a" {
		t.Fatalf("after up2: %s", locate())
	}
	if tr.FocusDir(Up) {
		t.Fatal("moved up past the top")
	}
}

func TestZoomClearedOnSplit(t *testing.T) {
	tr := New(ns())
	tr.ToggleZoom()
	tr.Split(Across, ns())
	if tr.Zoomed() != nil {
		t.Fatal("split kept a zoom")
	}
}

func TestSnapshotStableAfterMutation(t *testing.T) {
	tr := New(ns())
	first := tr.Focused()
	snap := tr.Snapshot()
	if snap.Leaf != first {
		t.Fatal("snapshot leaf wrong")
	}
	tr.Split(Across, ns())
	if snap.Leaf != first || snap.A != nil {
		t.Fatal("snapshot mutated with the tree")
	}
}

func TestEachVisitsAll(t *testing.T) {
	tr := New(ns())
	tr.Split(Across, ns())
	tr.Split(Down, ns())
	n := 0
	tr.Each(func(*Leaf) { n++ })
	if n != 3 {
		t.Fatalf("each visited %d", n)
	}
	if tr.Snapshot() == nil {
		t.Fatal("snapshot nil with panes")
	}
	_, empty := tr.Close()
	if empty {
		t.Fatal("closed first of three")
	}
	_, _ = tr.Close()
	_, empty = tr.Close()
	if !empty || tr.Snapshot() != nil {
		t.Fatal("tree not empty after closing all")
	}
}
