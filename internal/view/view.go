// Package view is the terminal view: a Canvas over a session's render
// state, an input sink for typing and input methods, a scroll layer over
// the scrollback, and the keys a terminal takes. It follows the drawing
// and input patterns of nsgo's base/terminal, with vtcore underneath.
package view

import (
	"sync/atomic"

	"github.com/akazwz/vtcore"
	"github.com/nsgo-dev/nsgo/core"
	"goterm/internal/term"
	"goterm/internal/theme"
)

// FontSize is the default size of the grid's font, in points.
const FontSize = 13

// Props are the view's props. A view shows one session; a nil Session
// draws the theme's background until one is set.
type Props struct {
	Session *term.Session
	// Theme returns the theme to draw with.
	Theme func() theme.Theme
	// FontSize is the grid's font size in points. 0 is 13.
	FontSize func() float32
	// FontFamily names a custom fixed-pitch family. Empty is the
	// platform's monospace.
	FontFamily func() string
	// AutoFocus takes the keyboard as the view mounts.
	AutoFocus bool
	// Ref, when set, is bound to the input sink, so the shell can move
	// the keyboard into this pane by hand (a focus command, a tab
	// switch). Clicking the grid focuses it anyway.
	Ref *core.Ref

	Label         string
	TestID        string
	Class         string
	Style         core.Style
	HideIndicator bool
	// Padding is the room around the grid, in points. 0, 0 is 6, 4.
	Padding struct{ X, Y core.Points }

	OnFocus func()
	OnBlur  func()
	// OnSizeChange reports the grid's size in cells as the view sets it.
	OnSizeChange func(cols, rows int)
	// OnSelection reports whether the session now has a selection.
	OnSelection func(bool)
}

// Render implements core.Node.
func (p Props) Render(cx *core.Scope) core.Node {
	v := &view{p: p, cx: cx,
		rev:       core.NewSignal(cx, 0),
		sink:      core.NewSignal(cx, ""),
		composing: core.NewSignal(cx, ""),
		focused:   core.NewSignal(cx, false),
		content:   core.NewSignal(cx, core.Points(0)),
		caret:     core.NewSignal(cx, core.Point{}),
		selected:  core.NewSignal(cx, false),
		sinkRef:   &core.Ref{}, scrollRef: &core.Ref{}, rootRef: &core.Ref{},
		mouse: &vtcore.Mouse{},
	}
	v.cellW, v.cellH, v.ratio = 8, 16, 1
	if s := p.Session; s != nil {
		clear := s.SetDraw(func() {
			if !v.pending.Swap(true) {
				cx.Post(func() {
					v.pending.Store(false)
					v.rev.Update(func(n int) int { return n + 1 })
				})
			}
		})
		cx.Cleanup(clear)
	}
	style := p.Style
	if style.Position == 0 {
		style.Position = core.Relative
	}
	style.Overflow = core.Hidden
	fill := core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)}
	return core.View{
		Class: p.Class, Style: style, TestID: p.TestID, Ref: v.rootRef,
		Children: []core.Node{
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), Position: core.Relative, Overflow: core.Hidden}, Children: []core.Node{
				core.Canvas{Style: fill, Draw: v.draw},
				core.Scroll{
					Ref: v.scrollRef, Style: fill, TestID: v.testID("scroll"), OnScroll: v.scrolled,
					HideIndicator: p.HideIndicator,
					Children: []core.Node{core.View{
						StyleFunc: func() core.Style {
							return core.Style{Height: core.Pt(v.content.Get())}
						},
						NoFocus:     true,
						TestID:      v.testID("screen"),
						OnPressDown: v.pressDown,
						OnPressUp:   v.pressUp,
						OnMouseMove: v.mouseMove,
					}},
				},
				v.sinkView(),
				// Keys go to an input method while it composes.
				core.Show{When: func() bool { return v.focused.Get() && v.composing.Get() == "" }, Then: func(cx *core.Scope) core.Node {
					v.bindKeys(cx)
					return nil
				}},
			}},
		},
	}
}

type view struct {
	p  Props
	cx *core.Scope

	rev       *core.Signal[int]
	sink      *core.Signal[string]
	composing *core.Signal[string]
	focused   *core.Signal[bool]
	content   *core.Signal[core.Points]
	caret     *core.Signal[core.Point]
	selected  *core.Signal[bool]

	sinkRef, scrollRef, rootRef *core.Ref

	pending atomic.Bool

	cellW, cellH, ratio float32
	padX, padY          float32
	cols, rows          int
	scrollY             float64
	setY                float64

	selecting  bool
	pressing   bool
	pressStart [2]int
	lastMouse  [2]int

	mouse *vtcore.Mouse

	reported  [2]int
	caretCell [2]int
	applied   themeKey
	sent      string
}

func (v *view) testID(name string) string {
	if v.p.TestID == "" {
		return ""
	}
	return v.p.TestID + "-" + name
}

func (v *view) session() *term.Session { return v.p.Session }

func (v *view) font(bold, italic bool) core.Font {
	size := float32(FontSize)
	if v.p.FontSize != nil && v.p.FontSize() > 0 {
		size = v.p.FontSize()
	}
	family := core.FontMonospace
	if v.p.FontFamily != nil && v.p.FontFamily() != "" {
		family = v.p.FontFamily()
	}
	return core.Font{Family: family, Size: core.Points(size), Italic: italic,
		Weight: func() core.FontWeight {
			if bold {
				return core.FontWeightBold
			}
			return 0
		}()}
}

func (v *view) themer() theme.Theme {
	if v.p.Theme != nil {
		return v.p.Theme()
	}
	return theme.Theme{}
}

// bump redraws: output, scrolling, a selection, a resize.
func (v *view) bump() { v.rev.Update(func(n int) int { return n + 1 }) }

func (v *view) bumpPosted() {
	if !v.pending.Swap(true) {
		v.cx.Post(func() {
			v.pending.Store(false)
			v.bump()
		})
	}
}
