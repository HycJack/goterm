package view

import (
	"github.com/akazwz/vtcore"
	"github.com/nsgo-dev/nsgo/core"
)

// cell is the grid point under a position in the view.
func (v *view) cell(x, y core.Points) [2]int {
	col := max(0, min(int((float32(x)-v.padX)/v.cellW), v.cols-1))
	row := max(0, min(int((float32(y)-v.padY)/v.cellH), v.rows-1))
	return [2]int{col, row}
}

// pressDown starts a selection, or selects a word on a double click. The
// sink takes the keyboard. A program that reports the mouse has it: the
// event goes to it alone.
func (v *view) pressDown(e core.PressEvent) {
	v.sinkRef.Focus()
	s := v.session()
	if s == nil {
		return
	}
	mouse := [2]float32{float32(e.Position.X) * v.ratio, float32(e.Position.Y) * v.ratio}
	s.SetMouseSurface(int(float32(v.rootSize().Width)*v.ratio), int(float32(v.rootSize().Height)*v.ratio), v.mouse)
	if n := s.Mouse(vtcore.MouseEvent{
		Action: vtcore.MousePress, Button: vtcore.ButtonLeft,
		X: mouse[0], Y: mouse[1],
	}, v.mouse); n > 0 {
		v.pressing = false
		return
	}
	cell := v.cell(e.Position.X, e.Position.Y)
	v.pressing, v.selecting = true, true
	v.pressStart, v.lastMouse = cell, cell
	switch {
	case e.Clicks >= 3:
		s.SelectLine(cell[0], cell[1])
	case e.Clicks == 2:
		s.SelectWord(cell[0], cell[1])
	default:
		s.ClearSelection()
	}
	v.reportSelection()
	v.bumpPosted()
}

// mouseMove drags the selection, or hands motion to the program.
func (v *view) mouseMove(e core.MouseEvent) {
	s := v.session()
	if s == nil {
		return
	}
	size := v.rootSize()
	v.mouse.Width = int(float32(size.Width) * v.ratio)
	v.mouse.Height = int(float32(size.Height) * v.ratio)
	x, y := float32(e.Position.X)*v.ratio, float32(e.Position.Y)*v.ratio
	if v.pressing {
		cell := v.cell(e.Position.X, e.Position.Y)
		v.lastMouse = cell
		s.Select(v.pressStart[0], v.pressStart[1], cell[0], cell[1])
		v.reportSelection()
		v.bumpPosted()
	}
	if n := s.Mouse(vtcore.MouseEvent{
		Action: vtcore.MouseMotion, Button: vtcore.ButtonNone,
		X: x, Y: y,
	}, v.mouse); n > 0 {
		v.bumpPosted()
	}
}

// pressUp ends a press.
func (v *view) pressUp(e core.PressEvent) {
	s := v.session()
	if s == nil {
		return
	}
	s.Mouse(vtcore.MouseEvent{
		Action: vtcore.MouseRelease, Button: vtcore.ButtonLeft,
		X: float32(e.Position.X) * v.ratio, Y: float32(e.Position.Y) * v.ratio,
	}, v.mouse)
	v.pressing = false
}

// rootSize is the size of the canvas, which draws the whole view.
func (v *view) rootSize() core.Size {
	if b, ok := v.rootRef.Bounds(); ok {
		return b.Size
	}
	return core.Size{}
}

func (v *view) reportSelection() {
	if v.p.OnSelection == nil || v.session() == nil {
		return
	}
	has := false
	v.session().With(func(t *vtcore.Terminal, _ *vtcore.RenderState) { has = t.HasSelection() })
	if has != v.selected.GetUntracked() {
		v.selected.Set(has)
		sel := has
		v.cx.Post(func() { v.p.OnSelection(sel) })
	}
}

// copy puts the selection on the clipboard.
func (v *view) copy() {
	s := v.session()
	if s == nil {
		return
	}
	s.CopyText(func(text string) { v.cx.SetClipboard(text) })
}

// selectAll selects the screen.
func (v *view) selectAll() {
	s := v.session()
	if s == nil {
		return
	}
	s.SelectAll()
	v.reportSelection()
	v.bumpPosted()
}

// paste sends the clipboard as a paste.
func (v *view) paste() {
	v.cx.ReadClipboard(func(text string) {
		s := v.session()
		if s == nil || text == "" {
			return
		}
		_ = s.Paste(text, false)
		v.cx.Post(func() { v.bumpPosted() })
	})
}
