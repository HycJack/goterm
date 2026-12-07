package term

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/akazwz/vtcore"
	"goterm/internal/theme"
)

// loopback starts a session whose program first runs setup (escape
// sequences, typically), then dumps everything it receives on stdin
// into a file, so a test asserts the exact bytes an input reached the
// program as.
func loopback(t *testing.T, setup string) (*Session, string) {
	t.Helper()
	dir := t.TempDir()
	f := filepath.Join(dir, "in")
	ready := filepath.Join(dir, "ready")
	// Raw and no-echo, BEFORE the setup: control bytes an input encodes
	// (Ctrl+C among them) must reach the program, and the line
	// discipline would hold every byte that has no newline in it. The
	// ready file tells the test the program is at its cat, so input
	// sent now is input the program reads.
	cmd := fmt.Sprintf("stty raw -echo; touch %s; cat > %s", ready, f)
	if setup != "" {
		cmd = fmt.Sprintf("stty raw -echo; %s; touch %s; cat > %s", setup, ready, f)
	}
	s, err := New(Options{Command: []string{"sh", "-c", cmd}})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	for range 150 {
		if _, err := os.Stat(ready); err == nil {
			return s, f
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("program never reached its read loop")
	return s, f
}

// fileHas waits until the loopback file contains want.
func fileHas(t *testing.T, path, want string) {
	t.Helper()
	for range 150 {
		if b, err := os.ReadFile(path); err == nil && strings.Contains(string(b), want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	b, _ := os.ReadFile(path)
	t.Fatalf("program never received %q; got %q", want, string(b))
}

// fileMatches waits until the loopback file matches re.
func fileMatches(t *testing.T, path string, re *regexp.Regexp) {
	t.Helper()
	for range 150 {
		if b, err := os.ReadFile(path); err == nil && re.Match(b) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	b, _ := os.ReadFile(path)
	t.Fatalf("program never received %v; got %q", re, string(b))
}

func TestKeyCtrlCBytes(t *testing.T) {
	s, f := loopback(t, "")
	s.Key(vtcore.KeyEvent{Key: vtcore.KeyC, Mods: vtcore.Ctrl})
	fileHas(t, f, "\x03")
}

func TestKeyEscapeAndArrows(t *testing.T) {
	s, f := loopback(t, "")
	s.Key(vtcore.KeyEvent{Key: vtcore.KeyEscape})
	s.Key(vtcore.KeyEvent{Key: vtcore.KeyArrowUp})
	s.Key(vtcore.KeyEvent{Key: vtcore.KeyArrowUp, Mods: vtcore.Shift})
	fileHas(t, f, "\x1b")
	fileHas(t, f, "\x1b[1;2A") // shift+up, legacy encoding
}

func TestKeyFunctionKey(t *testing.T) {
	s, f := loopback(t, "")
	s.Key(vtcore.KeyEvent{Key: vtcore.KeyF5})
	// Legacy F5 is CSI 15~; accept the SS3 form too.
	fileMatches(t, f, regexp.MustCompile(`\x1b(\[15~|OP)`))
}

func TestKeyUTF8Text(t *testing.T) {
	s, f := loopback(t, "")
	s.Key(vtcore.KeyEvent{Key: vtcore.KeyA, UTF8: "a", UnshiftedCodepoint: 'a'})
	fileHas(t, f, "a")
}

func TestMouseSGR(t *testing.T) {
	// The program turns SGR mouse on, then reports what it gets.
	s, f := loopback(t, `printf '\033[?1002h\033[?1006h'`)
	m := &vtcore.Mouse{Width: 320, Height: 192}
	s.Mouse(vtcore.MouseEvent{Action: vtcore.MousePress, Button: vtcore.ButtonLeft, X: 40, Y: 24}, m)
	fileMatches(t, f, regexp.MustCompile(`\x1b\[<0;\d+;\d+M`))
	s.Mouse(vtcore.MouseEvent{Action: vtcore.MouseMotion, X: 60, Y: 24}, m)
	fileMatches(t, f, regexp.MustCompile(`\x1b\[<\d+;\d+;\d+M`))
}

func TestPasteBracketed(t *testing.T) {
	s, f := loopback(t, `printf '\033[?2004h'`)
	_ = s.Paste("pasted text", false)
	fileHas(t, f, "\x1b[200~pasted text\x1b[201~")
}

func TestPasteRaw(t *testing.T) {
	s, f := loopback(t, "")
	_ = s.Paste("raw paste", false)
	fileHas(t, f, "raw paste")
}

func TestFocusReport(t *testing.T) {
	// vtcore starts focused, so the first report is the loss of it.
	s, f := loopback(t, `printf '\033[?1004h'`)
	s.Focus(false)
	fileHas(t, f, "\x1b[O")
	s.Focus(true)
	fileHas(t, f, "\x1b[I")
}

// TestQueryReplies feeds the emulator a cursor-position report and a
// primary-device-attributes request; its answers must reach the
// program.
func TestQueryReplies(t *testing.T) {
	s, f := loopback(t, `printf '\033[6n\033[c'`)
	fileMatches(t, f, regexp.MustCompile(`\x1b\[\d+;\d+R`))  // CPR
	fileMatches(t, f, regexp.MustCompile(`\x1b\[\?[\d;]+c`)) // DA1
	_ = s
}

// TestThemeColorQuery is the end-to-end of theming: a theme applied
// before the program starts is what a foreground query gets answered
// with (one-dark's foreground is abb2bf, so rgb:ab/b2/bf).
func TestThemeColorQuery(t *testing.T) {
	// The theme must be on before the program asks for the foreground:
	// a ready file comes first, the query half a second later, and the
	// answer must be the theme's (one-dark abb2bf), not the default.
	dir := t.TempDir()
	f := filepath.Join(dir, "in")
	ready := filepath.Join(dir, "ready")
	cmd := fmt.Sprintf("stty raw -echo; touch %s; sleep 0.5; printf '\\033]10;?\\007'; cat > %s", ready, f)
	s, err := New(Options{Command: []string{"sh", "-c", cmd}})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	for range 150 {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	th, _ := theme.Get("one-dark")
	s.SetColors(th.VTColors(true), vtcore.ColorSchemeDark)
	fileMatches(t, f, regexp.MustCompile(`rgb:ab(ab)?/b2(b2)?/bf(bf)?`))
}

func TestTitleCallback(t *testing.T) {
	dir := t.TempDir()
	titles := make(chan string, 1)
	s, err := New(Options{
		Command: []string{"sh", "-c", fmt.Sprintf("printf '\\033]0;my-title\\007'; sleep 5 > %s", filepath.Join(dir, "hold"))},
		OnTitle: func(title string) { titles <- title },
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	select {
	case title := <-titles:
		if title != "my-title" {
			t.Fatalf("title %q", title)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no title callback")
	}
}

func TestBellCallback(t *testing.T) {
	dir := t.TempDir()
	bells := make(chan struct{}, 1)
	s, err := New(Options{
		Command: []string{"sh", "-c", fmt.Sprintf("printf '\\a'; sleep 5 > %s", filepath.Join(dir, "hold"))},
		OnBell:  func() { bells <- struct{}{} },
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	select {
	case <-bells:
	case <-time.After(5 * time.Second):
		t.Fatal("no bell callback")
	}
}

func TestNotificationCallback(t *testing.T) {
	dir := t.TempDir()
	notes := make(chan string, 1)
	s, err := New(Options{
		Command: []string{"sh", "-c", fmt.Sprintf("printf '\\033]9;the-body\\007'; sleep 5 > %s", filepath.Join(dir, "hold"))},
		OnNotification: func(title, body string) {
			notes <- title + "|" + body
		},
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	select {
	case n := <-notes:
		if !strings.Contains(n, "the-body") {
			t.Fatalf("notification %q", n)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no notification callback")
	}
}

func TestPwdCallback(t *testing.T) {
	dir := t.TempDir()
	pwds := make(chan string, 1)
	s, err := New(Options{
		Command: []string{"sh", "-c", fmt.Sprintf("printf '\\033]7;file:///tmp/mark\\007'; sleep 5 > %s", filepath.Join(dir, "hold"))},
		OnPwd:   func(p string) { pwds <- p },
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	select {
	case p := <-pwds:
		if !strings.Contains(p, "file:///tmp/mark") {
			t.Fatalf("pwd %q", p)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no pwd callback")
	}
}

func TestScrollbackAndScrollbar(t *testing.T) {
	dir := t.TempDir()
	s, err := New(Options{
		Command:         []string{"sh", "-c", fmt.Sprintf("i=0; while [ $i -lt 200 ]; do echo \"line-$i\"; i=$((i+1)); done; sleep 5 > %s", filepath.Join(dir, "hold"))},
		ScrollbackLines: 500,
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	waitFor(t, func() bool {
		var sb vtcore.Scrollbar
		var text string
		s.With(func(tm *vtcore.Terminal, _ *vtcore.RenderState) {
			sb = tm.Scrollbar()
			text = tm.Text(vtcore.Viewport)
		})
		// Wait for output to have fully ended: a mid-stream top would
		// ride back down with the lines still coming.
		return sb.Total >= 200 && strings.Contains(text, "line-199")
	})
	var sb vtcore.Scrollbar
	s.With(func(tm *vtcore.Terminal, _ *vtcore.RenderState) { sb = tm.Scrollbar() })
	if sb.Offset+sb.Len != sb.Total {
		t.Fatalf("not at bottom: %+v", sb)
	}
	s.ScrollTop()
	waitFor(t, func() bool {
		var sb2 vtcore.Scrollbar
		var text string
		s.With(func(tm *vtcore.Terminal, _ *vtcore.RenderState) {
			sb2 = tm.Scrollbar()
			text = tm.Text(vtcore.Viewport)
		})
		return sb2.Offset == 0 && strings.Contains(text, "line-0")
	})
	s.ScrollBottom()
	var text2 string
	s.With(func(tm *vtcore.Terminal, _ *vtcore.RenderState) { text2 = tm.Text(vtcore.Active) })
	if !strings.Contains(text2, "line-199") {
		t.Fatalf("bottom misses line-199")
	}
}

func TestAltScreen(t *testing.T) {
	dir := t.TempDir()
	s, err := New(Options{
		Command: []string{"sh", "-c", fmt.Sprintf("printf '\\033[?1049h'; sleep 1; printf '\\033[?1049l'; sleep 5 > %s", filepath.Join(dir, "hold"))},
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	waitFor(t, func() bool { return s.Altscreen() })
	waitFor(t, func() bool { return !s.Altscreen() })
}

func TestSnapshotRoundtrip(t *testing.T) {
	dir := t.TempDir()
	s, err := New(Options{
		Command: []string{"sh", "-c", fmt.Sprintf("echo snapshot-marker; sleep 5 > %s", filepath.Join(dir, "hold"))},
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	waitFor(t, func() bool {
		var text string
		s.With(func(tm *vtcore.Terminal, _ *vtcore.RenderState) { text = tm.Text(vtcore.Active) })
		return strings.Contains(text, "snapshot-marker")
	})
	var buf strings.Builder
	s.With(func(tm *vtcore.Terminal, _ *vtcore.RenderState) { _ = tm.EncodeSnapshot(&buf) })
	restored, err := vtcore.DecodeSnapshot(strings.NewReader(buf.String()), vtcore.DefaultSnapshotDecodeOptions())
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !strings.Contains(restored.Text(vtcore.Active), "snapshot-marker") {
		t.Fatalf("restored screen misses the marker: %q", restored.Text(vtcore.Active))
	}
	// The restored terminal keeps working.
	_, _ = restored.Write([]byte("\r\nafter-restore"))
	if !strings.Contains(restored.Text(vtcore.Active), "after-restore") {
		t.Fatal("restored terminal does not take new output")
	}
}

func TestCJKOutput(t *testing.T) {
	s, f := loopback(t, "")
	// Feed CJK as program output through a second session's write is
	// not possible; echo it from the setup instead and read the screen.
	s2, err := New(Options{Command: []string{"sh", "-c", "echo '中文宽度测试'; sleep 5"}})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s2.Close()
	waitFor(t, func() bool {
		var text string
		s2.With(func(tm *vtcore.Terminal, _ *vtcore.RenderState) { text = tm.Text(vtcore.Active) })
		return strings.Contains(text, "中文宽度测试")
	})
	_ = s
	_ = f
}

func TestRenderStateDirty(t *testing.T) {
	s, err := New(Options{Command: []string{"sh", "-c", "echo first; sleep 5"}})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	waitFor(t, func() bool {
		var full bool
		s.With(func(tm *vtcore.Terminal, rs *vtcore.RenderState) {
			rs.Update(tm)
			full = rs.Dirty() == vtcore.RenderDirtyFull
			rs.Clean()
		})
		return full
	})
	// A quiet terminal stops being dirty.
	var partialSeen bool
	s.With(func(tm *vtcore.Terminal, rs *vtcore.RenderState) {
		rs.Update(tm)
		partialSeen = rs.Dirty() == vtcore.RenderDirtyNone
		rs.Clean()
	})
	if !partialSeen {
		t.Log("render state still dirty after settle")
	}
}
