// Package term is a terminal session: one program on a pseudo-terminal
// (package pty) whose output vtcore interprets. A session serializes all
// access behind its lock, because a vtcore.Terminal is not safe for
// concurrent use; the view draws under the same lock.
package term

import (
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/akazwz/vtcore"
	"goterm/internal/pty"
)

// Options are the options of a session.
type Options struct {
	// Command is the argv to run. Empty uses the user's shell.
	Command []string
	// Dir is the working directory of the program.
	Dir string
	// Env is the program's environment. Empty is this process's with TERM set.
	Env []string
	// ScrollbackLines bounds the scrollback. 0 is vtcore's default.
	ScrollbackLines int

	// OnUpdate runs after output was taken in. It runs on the reader
	// goroutine; post to the engine's scope to redraw.
	OnUpdate func()
	// OnTitle and OnPwd run when the program changed them. They run under
	// the session's lock during Write: post, do not touch the session.
	OnTitle func(string)
	OnPwd   func(string)
	// OnBell runs for BEL.
	OnBell func()
	// OnNotification runs for a program's notification.
	OnNotification func(title, body string)
	// OnExit runs when the program ended.
	OnExit func()
}

// Session is one terminal session. Its methods are safe for concurrent
// use; each locks the session, so a method that calls another deadlocks.
type Session struct {
	mu   sync.Mutex
	t    *vtcore.Terminal
	rs   *vtcore.RenderState
	pty  *pty.PTY
	keys chan []byte

	once    sync.Once
	ended   bool
	exited  chan struct{}
	drawFn  atomic.Pointer[func()]
	onExit  func()
	onTitle func(string)
	onPwd   func(string)
	onBell  func()
	onNote  func(title, body string)
	onUpd   func()
}

// New starts a session: the program on a pty, a reader goroutine feeding
// vtcore, and a writer goroutine so a program that reads nothing never
// blocks the reader answering its queries.
func New(opts Options) (*Session, error) {
	if opts.Command == nil {
		opts.Command = pty.Shell()
	}
	p, err := pty.Open(pty.Options{
		Command: opts.Command,
		Dir:     opts.Dir,
		Env:     opts.Env,
		Cols:    80,
		Rows:    24,
	})
	if err != nil {
		return nil, err
	}
	o := vtcore.DefaultOptions(80, 24)
	if opts.ScrollbackLines != 0 {
		o.ScrollbackLines = opts.ScrollbackLines
	}
	s := &Session{
		rs:     vtcore.NewRenderState(),
		pty:    p,
		keys:   make(chan []byte, 256),
		exited: make(chan struct{}),
		onExit: opts.OnExit, onTitle: opts.OnTitle, onPwd: opts.OnPwd,
		onBell: opts.OnBell, onNote: opts.OnNotification, onUpd: opts.OnUpdate,
	}
	o.Events = vtcore.Events{
		Reply: func(b []byte) { s.send(b) },
		Bell: func() {
			if s.onBell != nil {
				s.onBell()
			}
		},
		Title: func(t string) {
			if s.onTitle != nil {
				s.onTitle(t)
			}
		},
		Pwd: func(d string) {
			if s.onPwd != nil {
				s.onPwd(d)
			}
		},
		Notification: func(title, body string) {
			if s.onNote != nil {
				s.onNote(title, body)
			}
		},
	}
	s.t, err = vtcore.New(o)
	if err != nil {
		p.Close()
		return nil, err
	}

	go func() { // the program's output into the emulator
		buf := make([]byte, 64*1024)
		for {
			n, err := p.Read(buf)
			if n > 0 {
				s.mu.Lock()
				_, _ = s.t.Write(buf[:n])
				s.mu.Unlock()
				s.Redraw()
				if s.onUpd != nil {
					s.onUpd()
				}
			}
			if err != nil {
				break
			}
		}
	}()
	go func() { // the user's keys out
		for b := range s.keys {
			if _, err := p.Write(b); err != nil {
				return
			}
		}
	}()
	go func() {
		<-p.Done()
		s.mu.Lock()
		s.ended = true
		close(s.keys)
		s.mu.Unlock()
		close(s.exited)
		if s.onExit != nil {
			s.onExit()
		}
	}()
	return s, nil
}

// send queues bytes for the program, from the emulator's answers or the
// user's keys. It runs under the lock, so the writer's close is safe.
// A full queue drops: a program wedged must not wedge the reader.
func (s *Session) send(b []byte) {
	if len(b) == 0 || s.ended {
		return
	}
	select {
	case s.keys <- b:
	default:
	}
}

// Keyboard is the keyboard this process runs on, for the encoders.
func Keyboard() vtcore.Keyboard {
	return vtcore.Keyboard{MacOS: runtime.GOOS == "darwin"}
}

// SetDraw sets the draw hook the reader calls after taking output in,
// so the view can redraw. The returned clear unsets it, for cleanup.
func (s *Session) SetDraw(fn func()) (clear func()) {
	p := &fn
	s.drawFn.Store(p)
	return func() { s.drawFn.CompareAndSwap(p, nil) }
}

// Redraw runs the draw hook, if one is set.
func (s *Session) Redraw() {
	if f := s.drawFn.Load(); f != nil {
		(*f)()
	}
}

// Key encodes a key event as the program asked and sends it. A key that
// reached the program ends a scrollback view and a selection, as a
// terminal does.
func (s *Session) Key(e vtcore.KeyEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.t.AppendKey(nil, e, Keyboard())
	if len(b) > 0 {
		s.t.ScrollBottom()
		s.t.ClearSelection()
	}
	s.send(b)
}

// Mouse encodes a mouse event as the program asked and sends it. It
// returns how many bytes the program's mouse modes asked for: 0 means it
// is not reporting, and the view owns the mouse.
func (s *Session) Mouse(e vtcore.MouseEvent, m *vtcore.Mouse) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.t.AppendMouse(nil, e, m)
	s.send(b)
	return len(b)
}

// SetMouseSurface tells the mouse tracker the surface's size in pixels.
func (s *Session) SetMouseSurface(width, height int, m *vtcore.Mouse) {
	m.Width, m.Height = width, height
}

// Paste sends text as a paste, bracketed as the program asks.
func (s *Session) Paste(text string, allowUnsafe bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.t.Paste(text, allowUnsafe)
}

// Focus tells the program whether the terminal has the keyboard.
func (s *Session) Focus(focused bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.t.Focus(focused)
}

// Write sends the bytes as typed input, no encoding.
func (s *Session) Write(b []byte) { s.send(append([]byte(nil), b...)) }

// Scroll scrolls the viewport by rows, positive down.
func (s *Session) Scroll(rows int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.t.Scroll(rows)
}

// ScrollTop shows the oldest row.
func (s *Session) ScrollTop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.t.ScrollTop()
}

// ScrollBottom returns to the live screen.
func (s *Session) ScrollBottom() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.t.ScrollBottom()
}

// Resize resizes the grid and the pty together.
func (s *Session) Resize(cols, rows, cellW, cellH int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.t.Resize(vtcore.Size{Cols: cols, Rows: rows, CellWidth: cellW, CellHeight: cellH}); err != nil {
		return
	}
	_ = s.pty.Resize(cols, rows, cellW, cellH)
}

// With runs fn over the terminal and the render state under the lock.
// The view draws this way; fn must not call the session's other methods.
func (s *Session) With(fn func(t *vtcore.Terminal, rs *vtcore.RenderState)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.t, s.rs)
}

// Title is the title the program set.
func (s *Session) Title() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.t.Title()
}

// Pwd is the working directory the program reported.
func (s *Session) Pwd() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.t.Pwd()
}

// Altscreen says whether the program took the alternate screen.
func (s *Session) Altscreen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.t.AltScreen()
}

// SetColors applies a theme's defaults; programs' overrides survive.
func (s *Session) SetColors(c vtcore.Colors, scheme vtcore.ColorScheme) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.t.SetColors(c)
	s.t.SetColorScheme(scheme)
}

// Close ends the program: the pty hangs its session up and escalates.
// Done reports the end.
func (s *Session) Close() {
	s.once.Do(func() {
		s.pty.Close()
	})
}

// Select selects the cells from one grid point to another and reports
// whether it set one.
func (s *Session) Select(x0, y0, x1, y1 int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.t.Select(vtcore.Point{Area: vtcore.Active, X: x0, Y: y0},
		vtcore.Point{Area: vtcore.Active, X: x1, Y: y1}, false)
}

// SelectWord selects the word under a grid point.
func (s *Session) SelectWord(x, y int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Whitespace bounds a word: without boundaries, vtcore treats the
	// whole run of any characters as one word and double-click would
	// take the line.
	return s.t.SelectWord(vtcore.Point{Area: vtcore.Active, X: x, Y: y}, []rune(" \t"))
}

// SelectLine selects the whole line a grid point is on.
func (s *Session) SelectLine(x, y int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.t.SelectLine(vtcore.Point{Area: vtcore.Active, X: x, Y: y}, vtcore.SelectLineOptions{})
}

// SelectAll selects the screen.
func (s *Session) SelectAll() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.t.SelectAll()
}

// ClearSelection drops the selection.
func (s *Session) ClearSelection() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.t.ClearSelection()
}

// SelectedText is the selection's text, whitespace trimmed at the ends.
func (s *Session) SelectedText() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.t.SelectedText(true)
}

// CopyText puts the selection, or the word under a grid point, on the
// clipboard, and reports whether there was anything.
func (s *Session) CopyText(set func(string)) bool {
	s.mu.Lock()
	text := s.t.SelectedText(true)
	if text == "" {
		s.mu.Unlock()
		return false
	}
	s.mu.Unlock()
	set(text)
	return true
}

// Done is closed once the program exited.
func (s *Session) Done() <-chan struct{} { return s.exited }
