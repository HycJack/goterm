package view

import (
	"math"
	"strings"

	"github.com/akazwz/vtcore"
	"github.com/nsgo-dev/nsgo/core"
)

// layout sizes the grid for the canvas's size.
func (v *view) layout(d *core.Drawing, size core.Size) {
	f := v.font(false, false)
	m := d.TextMetrics("M", f)
	v.cellW = max(d.MeasureText(strings.Repeat("M", 16), f)/16, 1)
	v.cellH = max(float32(math.Ceil(float64(max(m.LineHeight, m.Ascent+m.Descent)))), 1)
	v.padX, v.padY = 6, 4
	if v.p.Padding.X != 0 || v.p.Padding.Y != 0 {
		v.padX, v.padY = max(float32(v.p.Padding.X), 0), max(float32(v.p.Padding.Y), 0)
	}
	v.cols = max(int((float32(size.Width)-2*v.padX)/v.cellW), 1)
	v.rows = max(int((float32(size.Height)-2*v.padY)/v.cellH), 1)
}

// draw draws the terminal's screen as the render state has it. It runs on
// the engine: a signal read here (rev, theme, focus) re-runs it.
func (v *view) draw(d *core.Drawing, size core.Size) {
	v.rev.Get()
	v.ratio = max(v.cx.Env().PixelRatio(), 1)
	th := v.themer()
	focused := v.focused.Get()
	composing := v.composing.Get()
	v.layout(d, size)
	s := v.session()
	if s == nil {
		d.SetFillColor(th.Background).FillRect(0, 0, float32(size.Width), float32(size.Height))
		return
	}
	if v.reported != [2]int{v.cols, v.rows} {
		v.reported = [2]int{v.cols, v.rows}
		s.Resize(v.cols, v.rows, int(v.cellW*v.ratio), int(v.cellH*v.ratio))
		if on := v.p.OnSizeChange; on != nil {
			cols, rows := v.cols, v.rows
			v.cx.Post(func() { on(cols, rows) })
		}
	}
	if got := (themeKey{name: th.Name, dark: th.Dark}); got != v.applied {
		v.applied = got
		scheme := vtcore.ColorSchemeLight
		if th.Dark {
			scheme = vtcore.ColorSchemeDark
		}
		s.SetColors(th.VTColors(th.Dark), scheme)
	}
	fr := frame{v: v, d: d, th: th, focused: focused, composing: composing}
	s.With(func(t *vtcore.Terminal, rs *vtcore.RenderState) {
		rs.Update(t)
		fr.paint(size, rs)
	})
	v.follow(size)
}

// themeKey is what changed a theme applies by.
type themeKey struct {
	name string
	dark bool
}

// follow sizes the scroll layer for the scrollback and keeps it on the
// viewport's row while it rides the output. It reads the terminal after
// the commit that drew, as output may have come since.
func (v *view) follow(size core.Size) {
	v.cx.Post(func() {
		s := v.session()
		if s == nil {
			return
		}
		var sb vtcore.Scrollbar
		s.With(func(t *vtcore.Terminal, _ *vtcore.RenderState) { sb = t.Scrollbar() })
		back := float32(max(sb.Total-sb.Len, 0))
		v.content.Set(core.Points(float32(size.Height) + back*v.cellH))
		// A layer that sat on the viewport's row follows it; one the user
		// took elsewhere stays.
		if int(math.Round(v.scrollY/float64(v.cellH))) == sb.Offset {
			y := float64(sb.Offset) * float64(v.cellH)
			v.setY = y
			v.scrollRef.ScrollTo(core.Point{Y: core.Points(y)}, false)
		}
	})
}

// scrolled moves the terminal's viewport with the scroll layer. A report
// of a scroll follow asked for is the old row: setY marks it. Only a
// scroll that really moved the viewport redraws, or the follow's own
// clamped reports would redraw forever.
func (v *view) scrolled(e core.ScrollEvent) {
	if e.Stale {
		return
	}
	y := float64(e.Offset.Y)
	v.scrollY = y
	s := v.session()
	if s == nil {
		return
	}
	if math.Abs(y-v.setY) < 0.5 {
		return
	}
	v.setY = math.NaN()
	row := int(math.Round(y / float64(v.cellH)))
	atEnd := y >= float64(e.ContentSize.Height-e.Size.Height)-0.5
	moved := false
	s.With(func(t *vtcore.Terminal, _ *vtcore.RenderState) {
		sb := t.Scrollbar()
		switch {
		case atEnd:
			if sb.Offset+sb.Len < sb.Total {
				t.ScrollBottom()
				moved = true
			}
		default:
			last := max(sb.Total-sb.Len, 0)
			row = max(0, min(row, last))
			if row != sb.Offset {
				t.ScrollRow(row)
				moved = true
			}
		}
	})
	if moved {
		v.bumpPosted()
	}
}
