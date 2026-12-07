// Package pane is the pane tree of one tab: leaves hold sessions, inner
// nodes split in half horizontally or vertically with a ratio, one leaf
// has the keyboard, and one may be zoomed to fill the tab. The tree
// knows nothing about drawing; the shell renders it and calls back per
// leaf.
package pane

import (
	"goterm/internal/term"
)

// Axis is how a split cuts its area.
type Axis uint8

const (
	// Across cuts side by side: A left, B right.
	Across Axis = iota
	// Down cuts stacked: A above, B below.
	Down
)

// Dir is a direction to move the focus in.
type Dir uint8

const (
	Left Dir = iota
	Right
	Up
	DownDir
)

// Leaf is one pane: its session and nothing else.
type Leaf struct {
	Session *term.Session
}

// split is an inner node.
type split struct {
	axis  Axis
	ratio float32 // A's share, 0.05 to 0.95
	a, b  *node
}

type node struct {
	parent *node
	leaf   *Leaf
	split  *split
}

// Tree is one tab's pane tree.
type Tree struct {
	root    *node
	focused *Leaf
	zoomed  *Leaf
}

// New starts a tree of one pane.
func New(session *term.Session) *Tree {
	l := &Leaf{Session: session}
	return &Tree{root: &node{leaf: l}, focused: l}
}

// Focused is the pane with the keyboard, nil when the tree is empty.
func (t *Tree) Focused() *Leaf { return t.focused }

// Zoomed is the pane filling the tab, nil for none.
func (t *Tree) Zoomed() *Leaf { return t.zoomed }

// ToggleZoom fills the tab with the focused pane, or returns to the
// layout.
func (t *Tree) ToggleZoom() {
	if t.zoomed == t.focused && t.zoomed != nil {
		t.zoomed = nil
		return
	}
	t.zoomed = t.focused
}

// Split cuts the focused pane with a new one beside it: across puts the
// new pane to its right, down below it. The new pane takes the focus.
func (t *Tree) Split(axis Axis, session *term.Session) *Leaf {
	nl := &Leaf{Session: session}
	old := t.root.leafNodeOf(t.focused)
	fresh := &node{parent: old.parent, split: &split{
		axis:  axis,
		ratio: 0.5,
		a:     old,
		b:     &node{leaf: nl},
	}}
	markParents(fresh.split.a, fresh)
	markParents(fresh.split.b, fresh)
	if p := fresh.parent; p != nil {
		if p.split.a == old {
			p.split.a = fresh
		} else {
			p.split.b = fresh
		}
	} else {
		t.root = fresh
	}
	t.focused = nl
	t.zoomed = nil
	return nl
}

// HasSession reports whether any leaf of the tree holds a session.
func (t *Tree) HasSession(s *term.Session) bool {
	found := false
	t.Each(func(l *Leaf) {
		if l.Session == s {
			found = true
		}
	})
	return found
}

// CloseSession shuts the pane holding a session, the shell calls it
// when the program exited, and reports whether the tree is now empty.
func (t *Tree) CloseSession(s *term.Session) bool {
	if t.root == nil {
		return true
	}
	found := false
	t.Each(func(lf *Leaf) {
		if lf.Session == s {
			t.focused = lf
			found = true
		}
	})
	if !found {
		return t.root == nil
	}
	_, empty := t.Close()
	return empty
}

// Close shuts the focused pane and returns its session, to Close. It
// reports whether the tree is now empty.
func (t *Tree) Close() (*term.Session, bool) {
	l := t.focused
	if l == nil || t.root == nil {
		return nil, true
	}
	n := t.root.leafNodeOf(l)
	t.zoomed = nil
	if p := n.parent; p != nil {
		var other *node
		if p.split.a == n {
			other = p.split.b
		} else {
			other = p.split.a
		}
		// The sibling takes the parent's place. Its own parent field
		// names p (Split marks it there), so keep p's before the copy.
		pp := p.parent
		sibling := *other
		*p = sibling
		p.parent = pp
		markParents(p, pp)
		t.focused = firstLeaf(p)
		return l.Session, false
	}
	// The root was the leaf.
	t.root, t.focused = nil, nil
	return l.Session, true
}

// Layout is a snapshot of the tree for rendering: a pane's leaf, or a
// split's axis, ratio and two halves.
type Layout struct {
	Leaf  *Leaf
	Axis  Axis
	Ratio float32
	A, B  *Layout
}

// Snapshot copies the tree into a Layout, which rendering walks while
// the tree goes on changing.
func (t *Tree) Snapshot() *Layout {
	if t.root == nil {
		return nil
	}
	return snapshot(t.root)
}

func snapshot(n *node) *Layout {
	if n.leaf != nil {
		return &Layout{Leaf: n.leaf}
	}
	return &Layout{
		Axis:  n.split.axis,
		Ratio: n.split.ratio,
		A:     snapshot(n.split.a),
		B:     snapshot(n.split.b),
	}
}

// Each walks every leaf.
func (t *Tree) Each(fn func(l *Leaf)) {
	if t.root != nil {
		each(t.root, fn)
	}
}

func each(n *node, fn func(l *Leaf)) {
	if n.leaf != nil {
		fn(n.leaf)
		return
	}
	each(n.split.a, fn)
	each(n.split.b, fn)
}

// FocusDir moves the focus one pane over, by the leaves' layout, and
// reports whether it moved.
func (t *Tree) FocusDir(d Dir) bool {
	if t.root == nil || t.focused == nil {
		return false
	}
	geometry := map[*Leaf]rect{}
	t.root.layout(rect{x: 0, y: 0, w: 100, h: 100}, geometry)
	from, ok := geometry[t.focused]
	if !ok {
		return false
	}
	cx, cy := from.x+from.w/2, from.y+from.h/2
	best, bestDist := (*Leaf)(nil), float32(1e9)
	for l, r := range geometry {
		if l == t.focused {
			continue
		}
		lx, ly := r.x+r.w/2, r.y+r.h/2
		var dist float32
		switch d {
		case Left:
			if r.x+r.w > from.x+0.01 {
				continue // not fully to the left
			}
			dist = (from.x - (r.x + r.w)) + abs(lx-cx)/10 + abs(ly-cy)
		case Right:
			if r.x < from.x+from.w-0.01 {
				continue
			}
			dist = (r.x - (from.x + from.w)) + abs(lx-cx)/10 + abs(ly-cy)
		case Up:
			if r.y+r.h > from.y+0.01 {
				continue
			}
			dist = (from.y - (r.y + r.h)) + abs(ly-cy)/10 + abs(lx-cx)
		case DownDir:
			if r.y < from.y+from.h-0.01 {
				continue
			}
			dist = (r.y - (from.y + from.h)) + abs(ly-cy)/10 + abs(lx-cx)
		}
		if dist < bestDist {
			best, bestDist = l, dist
		}
	}
	if best == nil {
		return false
	}
	t.focused = best
	return true
}

func abs(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// rect is a leaf's area in abstract units.
type rect struct{ x, y, w, h float32 }

func (n *node) layout(r rect, out map[*Leaf]rect) {
	if n.leaf != nil {
		out[n.leaf] = r
		return
	}
	s := n.split
	if s.axis == Across {
		aw := r.w * s.ratio
		s.a.layout(rect{r.x, r.y, aw, r.h}, out)
		s.b.layout(rect{r.x + aw, r.y, r.w - aw, r.h}, out)
		return
	}
	ah := r.h * s.ratio
	s.a.layout(rect{r.x, r.y, r.w, ah}, out)
	s.b.layout(rect{r.x, r.y + ah, r.w, r.h - ah}, out)
}

func markParents(n *node, p *node) {
	if n == nil || n.leaf != nil {
		if n != nil {
			n.parent = p
		}
		return
	}
	n.parent = p
	markParents(n.split.a, n)
	markParents(n.split.b, n)
}

func (n *node) leafNodeOf(l *Leaf) *node {
	if n == nil || n.leaf != nil {
		if n != nil && n.leaf == l {
			return n
		}
		return nil
	}
	if out := n.split.a.leafNodeOf(l); out != nil {
		return out
	}
	return n.split.b.leafNodeOf(l)
}

func firstLeaf(n *node) *Leaf {
	if n == nil {
		return nil
	}
	if n.leaf != nil {
		return n.leaf
	}
	if l := firstLeaf(n.split.a); l != nil {
		return l
	}
	return firstLeaf(n.split.b)
}
