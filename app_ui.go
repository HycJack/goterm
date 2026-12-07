package main

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"goterm/internal/agent"
	"goterm/internal/pane"
	"goterm/internal/theme"
	"goterm/internal/view"
)

// render builds the shell: tab bar, panes, status bar.
func (s *Shell) render(cx *core.Scope) core.Node {
	return core.View{
		Style: core.Style{FlexGrow: 1, Direction: core.Column},
		Children: []core.Node{
			// The prefix's command keys, bound only while it is on.
			core.Show{When: func() bool { return s.prefixOn.Get() }, Then: func(cx *core.Scope) core.Node {
				s.bindPrefix(cx)
				return nil
			}},
			core.Scroll{Horizontal: true, HideIndicator: true, StyleFunc: func() core.Style {
				t := s.theme()
				return core.Style{Background: t.Accent.Faded(0.06).Over(t.Background)}
			}, Children: []core.Node{core.View{Style: core.Style{Direction: core.Row, Gap: 4, Padding: core.Symmetric(2, 8), AlignItems: core.AlignCenter},
				// One row per tab, rebuilt as tabs come and go; then the
				// pane controls, the tmux-like actions' visible entry.
				Children: append(append(s.tabRows(), s.newTabButton()), s.paneControls()...)}}},
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0),
				Padding: core.Edges{Left: 1, Right: 1, Top: 1}},
				// The panes rebuild as tabs, sessions and titles change.
				Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
					return s.paneArea()
				})}},
			core.Scroll{Horizontal: true, HideIndicator: true, StyleFunc: func() core.Style {
				t := s.theme()
				return core.Style{Background: t.Accent.Faded(0.06).Over(t.Background)}
			}, Children: []core.Node{core.View{Style: core.Style{Direction: core.Row, Gap: 4, Padding: core.Symmetric(2, 8)},
				Children: s.statusBar()}}},
		},
	}
}

// tabRows is one button per tab, kept and moved by Each as tabs change.
func (s *Shell) tabRows() []core.Node {
	return []core.Node{core.Each(
		func() []*tab {
			s.tabsRev.Get()
			return s.tabs
		},
		func(t *tab) *tab { return t },
		func(cx *core.Scope, item func() *tab, index func() int) core.Node {
			return s.tabButton(item(), index())
		},
	)}
}

func (s *Shell) tabButton(t *tab, i int) core.Node {
	return core.View{
		TestID: fmt.Sprintf("tab-%d", i+1),
		StyleFunc: func() core.Style {
			st := core.Style{Padding: core.Symmetric(1, 10), CornerRadius: 4}
			if s.active.Get() == i {
				th := s.theme()
				st.Background = th.Accent
			}
			return st
		},
		OnPress: func(core.PressEvent) { s.active.Set(i); s.bumpTabs(); s.bumpFocus() },
		Children: []core.Node{core.Text{StyleFunc: func() core.Style {
			st := core.Style{}
			if s.active.Get() == i {
				st.Color = s.theme().AccentText
			}
			return st
		}, ContentFunc: func() string {
			s.uiRev.Get()
			title := t.title
			if t.chat != nil {
				title = t.chat.Agent().Name
			}
			if title == "" {
				title = s.T("app-name")
			}
			return fmt.Sprintf("%d %s", i+1, title)
		}}},
	}
}

func (s *Shell) newTabButton() core.Node {
	th := s.theme()
	return core.View{
		TestID:   "new-tab",
		Style:    core.Style{Padding: core.Symmetric(1, 8), CornerRadius: 4, Background: th.Accent.Faded(0.15)},
		OnPress:  func(core.PressEvent) { s.newTab(nil, "") },
		Children: []core.Node{core.Text{Content: "+", Style: core.Style{Color: th.Accent}}},
	}
}

// paneArea shows the active tab: its pane tree, or the chat.
func (s *Shell) paneArea() core.Node {
	s.tabsRev.Get()
	s.uiRev.Get()
	t := s.activeTab()
	if t == nil {
		return core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
			core.Text{Content: s.T("status-no-pane")},
		}}
	}
	if t.chat != nil {
		return s.chatView(t)
	}
	return s.treeView(t.tree)
}

// treeView lays the pane tree out with flex, ratios as grows. It reads
// no focus signal: the focus draws through a style, and a structural
// rebuild here would remount the sinks, whose focus callbacks would
// rebuild it again, forever.
func (s *Shell) treeView(tr *pane.Tree) core.Node {
	if l := tr.Zoomed(); l != nil {
		return s.leafView(l)
	}
	layout := tr.Snapshot()
	if layout == nil {
		return core.View{Style: core.Style{FlexGrow: 1}}
	}
	return s.layoutView(layout)
}

func (s *Shell) layoutView(l *pane.Layout) core.Node {
	if l.Leaf != nil {
		return s.leafView(l.Leaf)
	}
	st := core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), MinWidth: core.Pt(0)}
	if l.Axis == pane.Across {
		st.Direction = core.Row
	} else {
		st.Direction = core.Column
	}
	return core.View{Style: st, Children: []core.Node{
		core.View{Style: core.Style{FlexGrow: l.Ratio, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), MinWidth: core.Pt(0)},
			Children: []core.Node{s.layoutView(l.A)}},
		core.View{Style: core.Style{FlexGrow: 1 - l.Ratio, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), MinWidth: core.Pt(0)},
			Children: []core.Node{s.layoutView(l.B)}},
	}}
}

func (s *Shell) leafView(l *pane.Leaf) core.Node {
	base := core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), MinWidth: core.Pt(0),
		CornerRadius: 4,
		Margin:       core.Edges{Right: 1, Bottom: 1}, Overflow: core.Hidden}
	// The focus border is a style, never a rebuild: the sink's focus
	// callback fires while the pane is on screen, and a rebuild here
	// would remount the sink and fire it again, forever.
	return core.View{
		StyleFunc: func() core.Style {
			st := base
			s.focusRev.Get()
			if s.focusLeaf == l {
				st.BorderWidth = 1
				st.BorderColor = s.theme().Accent
			}
			return st
		},
		Children: []core.Node{view.Props{
			Session:    l.Session,
			AutoFocus:  s.focusLeaf == l,
			Style:      core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), MinWidth: core.Pt(0)},
			Theme:      s.theme,
			FontSize:   func() float32 { return s.cfg.FontSizes },
			FontFamily: func() string { return s.cfg.FontFamily },
			Label:      "terminal",
			Ref:        s.refFor(l),
			TestID:     s.paneID(l),
			OnFocus:    func() { s.focusLeaf = l; s.bumpFocus() },
		}},
	}
}

// paneControls is the tmux-like actions' visible entry: the buttons the
// prefix key also drives, for users who have not met Ctrl+B yet.
func (s *Shell) paneControls() []core.Node {
	t := s.theme()
	sep := core.View{Style: core.Style{Width: core.Pt(1), Height: core.Pt(14), Background: t.Foreground.Faded(0.2)}}
	buttons := []core.Node{sep}
	add := func(testID, glyph string, on func(core.PressEvent)) {
		buttons = append(buttons, core.View{
			TestID:  testID,
			Style:   core.Style{Padding: core.Symmetric(1, 6), CornerRadius: 4, Background: t.Accent.Faded(0.12)},
			OnPress: on,
			Children: []core.Node{core.Text{Content: glyph,
				Style: core.Style{Color: t.Foreground.Faded(0.75)}}},
		})
	}
	add("split-right-btn", "├", func(core.PressEvent) { s.splitFocused(pane.Across) })
	add("split-down-btn", "┬", func(core.PressEvent) { s.splitFocused(pane.Down) })
	add("zoom-btn", "⛶", func(core.PressEvent) {
		s.withTree(func(tr *pane.Tree) { tr.ToggleZoom(); s.refocus(); s.bumpTabs() })
	})
	add("focus-left-btn", "←", func(core.PressEvent) { s.focusDir(pane.Left) })
	add("focus-right-btn", "→", func(core.PressEvent) { s.focusDir(pane.Right) })
	add("focus-up-btn", "↑", func(core.PressEvent) { s.focusDir(pane.Up) })
	add("focus-down-btn", "↓", func(core.PressEvent) { s.focusDir(pane.DownDir) })
	add("close-pane-btn", "✕", func(core.PressEvent) { s.closePane() })
	return buttons
}

// statusBar holds the prefix chip, the settings, the agents and chat.
func (s *Shell) statusBar() []core.Node {
	nodes := []core.Node{}
	// The prefix key, always visible so the tmux-like commands are
	// discoverable; it lights up while the prefix is waiting for a key.
	nodes = append(nodes, core.View{
		TestID: "prefix-chip",
		StyleFunc: func() core.Style {
			st := core.Style{Padding: core.Symmetric(1, 6), CornerRadius: 4}
			t := s.theme()
			if s.prefixOn.Get() {
				st.Background, st.Color = t.Accent, t.AccentText
			} else {
				st.Background, st.Color = t.Foreground.Faded(0.08), t.Foreground.Faded(0.6)
			}
			return st
		},
		Children: []core.Node{core.Text{ContentFunc: func() string {
			s.prefixOn.Get()
			key := s.cfg.Prefix
			if s.prefixOn.GetUntracked() {
				return s.T("prefix-hint")
			}
			return s.T("prefix-key", "key", key)
		}}},
	})
	// The focused pane's title.
	nodes = append(nodes, core.Text{StyleFunc: func() core.Style {
		return core.Style{Color: s.theme().Foreground.Faded(0.6)}
	}, ContentFunc: func() string {
		s.uiRev.Get()
		sess := s.currentSession()
		if sess == nil {
			return s.T("status-no-pane")
		}
		title := sess.Title()
		if title == "" {
			return "shell"
		}
		return title
	}})
	// Theme cycling and language cycling.
	s.barButtonInto(&nodes, "theme-btn", func() string {
		name := s.themeName.Get()
		if name == "" {
			return s.T("theme") + ": " + s.T("follow-system")
		}
		return s.T("theme") + ": " + name
	}, func(core.PressEvent) { s.cycleTheme() })
	s.barButtonInto(&nodes, "lang-btn", func() string {
		return s.T("language") + ": " + s.lang.Get()
	}, func(core.PressEvent) { s.cycleLanguage() })
	// Agents that are installed, then chat for those with a protocol.
	for _, a := range agent.List() {
		a := a
		if !a.Detect() {
			continue
		}
		s.barButtonAccentInto(&nodes, "agent-"+a.ID, func() string { return a.Name },
			func(core.PressEvent) { s.newTab(a.TUI, "") }, a.Color)
		if len(a.Headless) > 0 {
			id := a.ID
			s.barButtonAccentInto(&nodes, "chat-"+id, func() string { return s.T("chat") },
				func(core.PressEvent) { s.newTab(nil, id) }, a.Color)
		}
	}
	return nodes
}

func (s *Shell) barButtonInto(out *[]core.Node, testID string, label func() string, on func(core.PressEvent)) {
	th := s.theme()
	*out = append(*out, core.View{
		TestID:  testID,
		Style:   core.Style{Padding: core.Symmetric(1, 6), CornerRadius: 4, Background: th.Accent.Faded(0.12)},
		OnPress: on,
		Children: []core.Node{core.Text{Style: core.Style{Color: th.Foreground},
			ContentFunc: label}},
	})
}

func (s *Shell) barButtonAccentInto(out *[]core.Node, testID string, label func() string, on func(core.PressEvent), accent core.Color) {
	*out = append(*out, core.View{
		TestID:  testID,
		Style:   core.Style{Padding: core.Symmetric(1, 6), CornerRadius: 4, Background: accent.Faded(0.18)},
		OnPress: on,
		Children: []core.Node{core.Text{Style: core.Style{Color: accent},
			ContentFunc: label}},
	})
}

// cycleTheme walks the registered themes, ending at auto.
func (s *Shell) cycleTheme() {
	names := theme.Names()
	cur := s.themeName.GetUntracked()
	if cur == "" {
		if len(names) > 0 {
			s.themeName.Set(names[0])
		}
		return
	}
	for i, n := range names {
		if n == cur {
			if i+1 < len(names) {
				s.themeName.Set(names[i+1])
			} else {
				s.themeName.Set("")
			}
			return
		}
	}
	s.themeName.Set("")
}

// cycleLanguage walks the languages with a catalog.
func (s *Shell) cycleLanguage() {
	if s.lang.GetUntracked() == "en" {
		s.lang.Set("zh")
	} else {
		s.lang.Set("en")
	}
	// The labels of the chrome read the language through T, which does
	// not subscribe: rebuild the bars so the switch shows at once.
	s.bumpTabs()
	s.bumpUI()
}

// bindPrefix binds the keys that follow the prefix. They live only
// while the prefix is on, so they take nothing otherwise.
func (s *Shell) bindPrefix(cx *core.Scope) {
	end := func() { s.prefixOn.Set(false) }
	bind := func(name string, fn func()) {
		cx.OnKeyWith(name, core.KeyOptions{When: core.KeyAlways}, func() { fn(); end() })
	}
	for key, id := range prefixKeys {
		bind(key, func() {
			if cmd, ok := commands[id]; ok {
				cmd(s)
			}
		})
	}
	// Numbered tab switches.
	for i := range 9 {
		i := i
		bind(fmt.Sprintf("%d", i+1), func() {
			if i < len(s.tabs) {
				s.active.Set(i)
				s.bumpTabs()
			}
		})
	}
	bind("escape", func() {})
}
