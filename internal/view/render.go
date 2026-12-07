package view

import (
	"unicode/utf8"

	"github.com/akazwz/vtcore"
	"github.com/nsgo-dev/nsgo/core"
	"goterm/internal/theme"
)

// frame paints one frame of the screen.
type frame struct {
	v         *view
	d         *core.Drawing
	th        theme.Theme
	focused   bool
	composing string
}

// run is text of one style in consecutive cells.
type run struct {
	x            int
	text         []rune
	fg           core.Color
	bold, italic bool
}

func (f *frame) paint(size core.Size, rs *vtcore.RenderState) {
	v, d := f.v, f.d
	cw, ch := v.cellW, v.cellH
	ox, oy := v.padX, v.padY
	m := d.TextMetrics("M", v.font(false, false))
	base := (ch-(m.Ascent+m.Descent))/2 + m.Ascent

	// The theme's defaults already live in the terminal (SetColors), so
	// the render state's colors ARE the theme unless the program overrode
	// them (OSC 10/11/4). Stamping the theme over them here would trample
	// a program's own colorscheme.
	colors := rs.Colors()
	bg, fg := color(colors.Background), color(colors.Foreground)
	d.SetFillColor(bg).FillRect(0, 0, float32(size.Width), float32(size.Height))

	selection := f.th.Selection
	if selection == 0 {
		selection = fg.Faded(0.3)
	}
	cur := rs.Cursor()
	cursorColor := fg
	switch {
	case colors.Cursor != nil:
		cursorColor = color(*colors.Cursor)
	case f.th.Cursor != 0:
		cursorColor = f.th.Cursor
	}
	cursorText := bg
	if f.th.CursorText != 0 {
		cursorText = f.th.CursorText
	}
	def := resolved{fg: fg, bg: bg}

	for y, row := 0, 0; y < rs.Rows(); y, row = y+1, row+1 {
		r := rs.Row(y)
		ry := oy + float32(row)*ch
		selA, selB, sel := r.Selection()
		runs := []run{}
		var decos []deco
		var cur0 *run
		spanX, spanEnd := 0, 0
		spanC := core.Color(0)
		flushSpan := func() {
			if spanEnd > spanX {
				d.SetFillColor(spanC).FillRect(ox+float32(spanX)*cw, ry, float32(spanEnd-spanX)*cw, ch)
			}
			spanEnd = spanX
		}
		cols := rs.Cols()
		for x := 0; x < cols; x++ {
			c := r.Cell(x)
			w := max(c.Width, 1)
			st := f.resolve(c.Style, &def, &colors)
			if st.bg != bg && st.hasBg {
				if spanEnd == x && spanC == st.bg {
					spanEnd = x + w
				} else {
					flushSpan()
					spanX, spanEnd, spanC = x, x+w, st.bg
				}
			}
			if sel && x >= selA && x <= selB {
				if f.th.SelectionText != 0 {
					st.fg = f.th.SelectionText
				}
			}
			switch {
			case st.invisible:
			case c.Text == "" || c.Text == " ":
			default:
				if st.underline != 0 {
					ul := st.fg
					if st.hasUl {
						ul = st.ul
					}
					addDeco(&decos, x, x+w, int(st.underline), ul)
				}
				if st.strike {
					addDeco(&decos, x, x+w, decoStrike, st.fg)
				}
				if st.overline {
					addDeco(&decos, x, x+w, decoOverline, st.fg)
				}
				ascii := utf8.RuneCountInString(c.Text) == 1 && isASCII(c.Text) && w == 1
				if ascii && cur0 != nil && cur0.fg == st.fg && cur0.bold == st.bold && cur0.italic == st.italic {
					for len(cur0.text) < x-cur0.x {
						cur0.text = append(cur0.text, ' ')
					}
					cur0.text = append(cur0.text, rune(c.Text[0]))
					continue
				}
				runs = append(runs, run{x: x, text: []rune(c.Text), fg: st.fg, bold: st.bold, italic: st.italic})
				if ascii {
					cur0 = &runs[len(runs)-1]
				} else {
					cur0 = nil
				}
			}
		}
		flushSpan()
		if sel {
			d.SetFillColor(selection).FillRect(ox+float32(selA)*cw, ry, float32(selB-selA+1)*cw, ch)
		}
		for _, r := range runs {
			d.SetFillColor(r.fg).FillText(string(r.text), ox+float32(r.x)*cw, ry+base, v.font(r.bold, r.italic))
		}
		for _, dc := range decos {
			x0, x1 := ox+float32(dc.x0)*cw, ox+float32(dc.x1)*cw
			d.SetFillColor(dc.c)
			switch dc.kind {
			case decoStrike:
				d.FillRect(x0, ry+base-m.Ascent*0.3, x1-x0, 1)
			case decoOverline:
				d.FillRect(x0, ry, x1-x0, 1)
			case int(vtcore.UnderlineDouble):
				d.FillRect(x0, ry+base+1, x1-x0, 1).FillRect(x0, ry+base+3, x1-x0, 1)
			default:
				d.FillRect(x0, ry+base+1, x1-x0, 1)
			}
		}
	}

	if cur.Visible && cur.InViewport {
		x, y := ox+float32(cur.ViewportX)*cw, oy+float32(cur.ViewportY)*ch
		switch {
		case !f.focused:
			d.SetStrokeColor(cursorColor).SetLineWidth(1).StrokeRect(x+0.5, y+0.5, cw-1, ch-1)
		case cur.Shape == vtcore.CursorBar:
			d.SetFillColor(cursorColor).FillRect(x, y, max(1, cw/8), ch)
		case cur.Shape == vtcore.CursorUnderline:
			d.SetFillColor(cursorColor).FillRect(x, y+ch-2, cw, 2)
		default:
			d.SetFillColor(cursorColor).FillRect(x, y, cw, ch)
			// The text under the block cursor, over it.
			if c := rs.Row(cur.ViewportY).Cell(cur.ViewportX); c.Text != "" && c.Text != " " {
				st := f.resolve(c.Style, &resolved{fg: fg, bg: bg}, &colors)
				d.SetFillColor(cursorText).FillText(c.Text, x, y+base, v.font(st.bold, st.italic))
			}
		}
		// What an input method composes shows at the cursor.
		if text := f.composing; text != "" {
			font := v.font(false, false)
			w := d.MeasureText(text, font)
			d.SetFillColor(bg).FillRect(x, y, w, ch)
			d.SetFillColor(cursorColor).FillText(text, x, y+base, font)
			d.FillRect(x, y+ch-1, w, 1)
		}
		// The sink follows the caret for its input position. The cell
		// coordinates gate the post: pixel positions drift with the
		// frame's text measurements, and a moving caret would redraw
		// forever.
		if v.caretCell != [2]int{cur.ViewportX, cur.ViewportY} {
			v.caretCell = [2]int{cur.ViewportX, cur.ViewportY}
			pt := core.Point{X: core.Points(x), Y: core.Points(y)}
			v.cx.Post(func() { v.caret.Set(pt) })
		}
	}
}

type deco struct {
	x0, x1, kind int
	c            core.Color
}

func addDeco(decos *[]deco, x0, x1, kind int, c core.Color) {
	if n := len(*decos); n > 0 && (*decos)[n-1].x1 == x0 && (*decos)[n-1].kind == kind && (*decos)[n-1].c == c {
		(*decos)[n-1].x1 = x1
		return
	}
	*decos = append(*decos, deco{x0: x0, x1: x1, kind: kind, c: c})
}

const (
	decoStrike   = 10
	decoOverline = 11
)

// resolved is a cell's colors and decorations as the frame draws them.
type resolved struct {
	fg, bg                                    core.Color
	hasBg                                     bool
	ul                                        core.Color
	hasUl                                     bool
	underline                                 vtcore.Underline
	bold, italic, invisible, strike, overline bool
}

// resolve reads a cell's style against the frame's resolved defaults.
// The palette comes straight from the render state: the theme seeded it
// (SetColors), and the program's own overrides (OSC 4) must win.
func (f *frame) resolve(st vtcore.Style, def *resolved, colors *vtcore.RenderColors) resolved {
	out := resolved{
		fg: def.fg, bg: def.bg, hasBg: false,
		underline: st.Underline,
		bold:      st.Bold,
		italic:    st.Italic,
		invisible: st.Invisible,
		strike:    st.Strikethrough,
		overline:  st.Overline,
	}
	switch st.Fg.Kind {
	case vtcore.ColorPalette:
		out.fg = color(colors.Palette[st.Fg.Index])
	case vtcore.ColorRGB:
		out.fg = color(st.Fg.RGB)
	}
	if st.Inverse {
		out.fg, out.bg, out.hasBg = out.bg, out.fg, true
	} else if st.Bg.Kind != vtcore.ColorDefault {
		switch st.Bg.Kind {
		case vtcore.ColorPalette:
			out.bg, out.hasBg = color(colors.Palette[st.Bg.Index]), true
		case vtcore.ColorRGB:
			out.bg, out.hasBg = color(st.Bg.RGB), true
		}
	}
	if st.Faint {
		out.fg = out.fg.Faded(0.5)
	}
	if st.Underline != 0 {
		out.ul = out.fg
		if st.UnderlineColor.Kind == vtcore.ColorRGB {
			out.ul, out.hasUl = color(st.UnderlineColor.RGB), true
		}
	}
	return out
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func color(c vtcore.RGB) core.Color {
	return core.RGB(uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B))
}
