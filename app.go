package main

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"goterm/internal/agent"
	"goterm/internal/chat"
	"goterm/internal/config"
	"goterm/internal/i18nkit"
	"goterm/internal/pane"
	"goterm/internal/term"
	"goterm/internal/theme"
)

// tab is one entry of the tab bar: a tree of terminal panes, or one
// chat pane.
type tab struct {
	tree  *pane.Tree
	chat  *chat.State
	title string
}

// Shell is the app's chrome: the tab bar, the panes, the status bar
// with the prefix key and the agents, and the settings they switch. It
// is one component; its signals drive everything it shows.
type Shell struct {
	cx  *core.Scope
	cfg config.Config

	tabs    []*tab
	tabsRev *core.Signal[int]
	active  *core.Signal[int]

	prefixOn  *core.Signal[bool]
	focusLeaf *pane.Leaf
	focusRev  *core.Signal[int]

	// leafRefs binds one input-sink ref per pane, so the shell can move
	// the keyboard when a command or a tab switch moves the focus.
	leafRefs map[*pane.Leaf]*core.Ref
	// paneIDs name panes for tests, stable per leaf.
	paneIDs map[*pane.Leaf]string
	paneSeq int

	themeName *core.Signal[string] // "" is auto: follow the system
	lang      *core.Signal[string]
	uiRev     *core.Signal[int] // titles and transcript redraws
}

// command is one entry of the command table, which the prefix key and
// the config's keybindings resolve into. Registering here is how the
// shell grows new actions.
var commands = map[string]func(*Shell){
	"new-tab":     func(s *Shell) { s.newTab(nil, "") },
	"close-tab":   func(s *Shell) { s.closeActive() },
	"close-pane":  func(s *Shell) { s.closePane() },
	"split-right": func(s *Shell) { s.splitFocused(pane.Across) },
	"split-down":  func(s *Shell) { s.splitFocused(pane.Down) },
	"zoom":        func(s *Shell) { s.withTree(func(t *pane.Tree) { t.ToggleZoom(); s.refocus(); s.bumpTabs() }) },
	"focus-left":  func(s *Shell) { s.focusDir(pane.Left) },
	"focus-right": func(s *Shell) { s.focusDir(pane.Right) },
	"focus-up":    func(s *Shell) { s.focusDir(pane.Up) },
	"focus-down":  func(s *Shell) { s.focusDir(pane.DownDir) },
}

// prefixKeys maps the key after the prefix to a command, as tmux maps
// the key after C-b.
var prefixKeys = map[string]string{
	"c": "new-tab", "x": "close-pane", "&": "close-tab",
	"%": "split-right", "\"": "split-down",
	"z":    "zoom",
	"left": "focus-left", "right": "focus-right", "up": "focus-up", "down": "focus-down",
}

// Root is the app's root view.
func Root(cx *core.Scope) core.Node {
	cfg := config.Load()
	sh := &Shell{cx: cx, cfg: cfg,
		tabsRev: core.NewSignal(cx, 0), active: core.NewSignal(cx, 0),
		prefixOn: core.NewSignal(cx, false), focusRev: core.NewSignal(cx, 0),
		leafRefs: map[*pane.Leaf]*core.Ref{}, paneIDs: map[*pane.Leaf]string{},
		themeName: core.NewSignal(cx, cfg.Theme), lang: core.NewSignal(cx, "en"),
		uiRev: core.NewSignal(cx, 0)}
	if sh.cfg.Language != "" && sh.cfg.Language != "auto" {
		sh.lang.Set(sh.cfg.Language)
	} else if len(i18nkit.Languages()) > 0 {
		sh.lang.Set("en")
	}
	// config.yaml agents extend the builtins.
	for _, a := range sh.cfg.Agents {
		agent.Register(agent.Agent{ID: a.ID, Name: a.Name, TUI: a.TUI, Headless: a.Headless})
	}
	// The user's themes join the builtins.
	theme.LoadUsers(config.ThemesDir(), nil)

	if cfg := sh.cfg.Prefix; cfg != "" {
		prefix := cfg
		cx.OnKeyWith(prefix, core.KeyOptions{When: core.KeyAlways}, func() {
			if sh.prefixOn.GetUntracked() {
				return
			}
			sh.prefixOn.Set(true)
			time.AfterFunc(time.Second, func() { sh.cx.Post(func() { sh.prefixOn.Set(false) }) })
		})
	}
	sh.newTab(nil, "")
	return sh.render(cx)
}

func (s *Shell) T(key string, args ...any) string {
	return i18nkit.T(s.lang.GetUntracked(), key, args...)
}

func (s *Shell) bumpTabs()  { s.tabsRev.Update(func(n int) int { return n + 1 }) }
func (s *Shell) bumpUI()    { s.uiRev.Update(func(n int) int { return n + 1 }) }
func (s *Shell) bumpFocus() { s.focusRev.Update(func(n int) int { return n + 1 }) }

// activeTab is the tab the shell shows.
func (s *Shell) activeTab() *tab {
	if i := s.active.GetUntracked(); i >= 0 && i < len(s.tabs) {
		return s.tabs[i]
	}
	return nil
}

// currentSession is the focused pane's session, nil for a chat tab.
func (s *Shell) currentSession() *term.Session {
	t := s.activeTab()
	if t == nil || t.tree == nil {
		return nil
	}
	if l := t.tree.Focused(); l != nil {
		return l.Session
	}
	return nil
}

func (s *Shell) withTree(fn func(*pane.Tree)) {
	if t := s.activeTab(); t != nil && t.tree != nil {
		fn(t.tree)
	}
}

// theme returns the theme the shell draws with: the picked name, or the
// first of its kind when auto, following the surface's darkness.
func (s *Shell) theme() theme.Theme {
	dark := s.cx.Env().Dark()
	return theme.Pick(s.themeName.GetUntracked(), dark)
}

// newSession starts one terminal session with the shell's callbacks.
func (s *Shell) newSession(command []string) *term.Session {
	if len(command) == 0 {
		if s.cfg.Shell != "" {
			command = []string{s.cfg.Shell}
		} else {
			command = nil // the session uses the user's shell
		}
	}
	var sess *term.Session
	sess, err := term.New(term.Options{
		Command:         command,
		ScrollbackLines: s.cfg.Scrollback,
		OnTitle: func(title string) {
			s.cx.Post(func() {
				if t := s.tabOfSession(sess); t != nil {
					t.title = title
				}
				s.bumpUI()
			})
		},
		OnExit: func() { s.cx.Post(func() { s.sessionExited(sess) }) },
		OnBell: func() {},
	})
	if err != nil {
		return nil
	}
	return sess
}

func (s *Shell) tabOfSession(sess *term.Session) *tab {
	for _, t := range s.tabs {
		if t.tree == nil {
			continue
		}
		found := false
		t.tree.Each(func(l *pane.Leaf) {
			if l.Session == sess {
				found = true
			}
		})
		if found {
			return t
		}
	}
	return nil
}

// refFor is the sink ref of a pane, created on first use.
func (s *Shell) refFor(l *pane.Leaf) *core.Ref {
	if r := s.leafRefs[l]; r != nil {
		return r
	}
	r := &core.Ref{}
	s.leafRefs[l] = r
	return r
}

// paneID is a stable test id for a pane: term-1, term-2, …
func (s *Shell) paneID(l *pane.Leaf) string {
	if id := s.paneIDs[l]; id != "" {
		return id
	}
	s.paneSeq++
	id := fmt.Sprintf("term-%d", s.paneSeq)
	s.paneIDs[l] = id
	return id
}

// refocus points the shell's focus at the active tree's focused pane
// and moves the keyboard there, so commands that change the focus
// actually deliver it.
func (s *Shell) refocus() {
	t := s.activeTab()
	if t == nil || t.tree == nil {
		s.focusLeaf = nil
		s.bumpFocus()
		return
	}
	s.focusLeaf = t.tree.Focused()
	if s.focusLeaf != nil {
		s.refFor(s.focusLeaf).Focus()
	}
	s.bumpFocus()
}

// newTab adds a tab: a terminal tree of one pane, or, with an agent, a
// chat with it.
func (s *Shell) newTab(command []string, chatAgent string) {
	t := &tab{}
	if chatAgent != "" {
		if a, ok := agent.Get(chatAgent); ok {
			t.chat = chat.New(a)
			t.title = a.Name
		}
	}
	if t.chat == nil {
		sess := s.newSession(command)
		if sess == nil {
			return
		}
		t.tree = pane.New(sess)
	}
	s.tabs = append(s.tabs, t)
	s.active.Set(len(s.tabs) - 1)
	s.refocus()
	s.bumpTabs()
}

func (s *Shell) closeActive() {
	i := s.active.GetUntracked()
	if i < 0 || i >= len(s.tabs) {
		return
	}
	t := s.tabs[i]
	if t.tree != nil {
		t.tree.Each(func(l *pane.Leaf) { l.Session.Close() })
	}
	if t.chat != nil {
		t.chat.Close()
	}
	s.tabs = append(s.tabs[:i], s.tabs[i+1:]...)
	if len(s.tabs) == 0 {
		s.newTab(nil, "")
		return
	}
	if s.active.GetUntracked() >= len(s.tabs) {
		s.active.Set(len(s.tabs) - 1)
	}
	s.refocus()
	s.bumpTabs()
}

// closePane shuts the focused pane of the active tab, and the tab when
// its last pane went.
func (s *Shell) closePane() {
	s.withTree(func(tr *pane.Tree) {
		sess, empty := tr.Close()
		if sess != nil {
			sess.Close()
		}
		if empty {
			s.closeActive()
			return
		}
		s.refocus()
		s.bumpTabs()
	})
}

func (s *Shell) splitFocused(axis pane.Axis) {
	s.withTree(func(tr *pane.Tree) {
		sess := s.newSession(nil)
		if sess == nil {
			return
		}
		tr.Split(axis, sess)
		s.refocus()
		s.bumpTabs()
	})
}

func (s *Shell) focusDir(d pane.Dir) {
	s.withTree(func(tr *pane.Tree) {
		if tr.FocusDir(d) {
			s.refocus()
		}
	})
}

// sessionExited removes the pane whose program ended, and the tab when
// its tree went empty.
func (s *Shell) sessionExited(sess *term.Session) {
	for i, t := range s.tabs {
		if t.tree == nil || !t.tree.HasSession(sess) {
			continue
		}
		if t.tree.CloseSession(sess) {
			s.tabs = append(s.tabs[:i], s.tabs[i+1:]...)
			if len(s.tabs) == 0 {
				s.newTab(nil, "")
				return
			}
			if s.active.GetUntracked() >= len(s.tabs) {
				s.active.Set(len(s.tabs) - 1)
			}
		}
		s.refocus()
		s.bumpTabs()
		return
	}
}
