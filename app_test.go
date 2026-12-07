package main

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/nsgotest"
	"goterm/internal/agent"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

// testAgent is a fake agent whose TUI and chat mode both work: echo is
// on every PATH, and its output comes back as the chat's answer.
func testAgent() {
	agent.Register(agent.Agent{
		ID: "testagent", Name: "TestAgent",
		TUI:      []string{"echo", "tui"},
		Headless: []string{"echo", "{prompt}"},
	})
}

func TestShellBoots(t *testing.T) {
	testAgent()
	app := nsgotest.Start(t, Root)
	app.Settle()
	// The first tab is there.
	app.Find(`id:tab-1`)
	// The status bar's settings, agents and chat buttons.
	app.Find(`id:theme-btn`)
	app.Find(`id:lang-btn`)
	app.Find(`id:agent-testagent`)
	app.Find(`id:chat-testagent`)
}

func TestThemeCycle(t *testing.T) {
	testAgent()
	app := nsgotest.Start(t, Root)
	app.Settle()
	// auto → follow-system → the first theme's name.
	app.Press(`id:theme-btn`)
	app.Press(`id:theme-btn`)
	app.Settle()
	app.Find(`text:/Theme: [a-z].*/`)
}

func TestLanguageSwitch(t *testing.T) {
	testAgent()
	app := nsgotest.Start(t, Root)
	app.Settle()
	app.Press(`id:lang-btn`)
	app.Settle()
	// The button now shows the Chinese label of itself.
	app.Find(`text:"语言: zh"`)
}

func TestAgentPaneAndChat(t *testing.T) {
	testAgent()
	app := nsgotest.Start(t, Root)
	app.Settle()
	// The agent button opens a terminal pane running its TUI.
	app.Press(`id:agent-testagent`)
	app.Settle()
	// The chat button opens a chat tab.
	app.Press(`id:chat-testagent`)
	app.Settle()
	// Type a prompt and send it; echo answers with it.
	app.Type(`text:/Ask TestAgent/`, "hello chat")
	app.Press(`id:chat-send`)
	app.Settle()
	found := false
	for range 50 {
		if app.Exists(`text:hello chat`) {
			found = true
			break
		}
		app.Advance(100000000)
	}
	if !found {
		t.Fatal("chat answer never appeared")
	}
}

// TestTypingAtBoot types right after the app opens, clicking nothing:
// the first pane must already hold the keyboard.
func TestTypingAtBoot(t *testing.T) {
	app := nsgotest.Start(t, Root)
	app.Settle()
	app.Type(`role:textbox`, "pwd")
	app.Settle()
	if !strings.Contains(app.Dump(), "pwd") {
		t.Fatal("typed text never reached the sink: no pane holds the keyboard at boot")
	}
}

// TestPaneControls drives the toolbar entries of the tmux-like actions:
// split, then close the new pane.
func TestPaneControls(t *testing.T) {
	app := nsgotest.Start(t, Root)
	app.Settle()
	app.Find(`id:term-1`)
	app.Press(`id:split-right-btn`)
	app.Settle()
	app.Find(`id:term-2`)
	app.Find(`id:term-1`)
	// The new pane takes the keyboard: typing lands in its sink (the
	// second textbox in tree order).
	app.Type(`role:textbox >> nth=1`, "ls")
	app.Settle()
	if !strings.Contains(app.Dump(), "ls") {
		t.Fatal("split pane did not take the keyboard")
	}
	app.Press(`id:zoom-btn`)
	app.Settle()
	app.Press(`id:zoom-btn`)
	app.Settle()
	app.Press(`id:close-pane-btn`)
	app.Settle()
	if app.Exists(`id:term-2`) {
		t.Fatal("closed pane is still mounted")
	}
	app.Find(`id:term-1`)
}

// TestTabSwitchKeepsTyping: two tabs, switch back with a click, and the
// first tab's pane holds the keyboard again.
func TestTabSwitchKeepsTyping(t *testing.T) {
	testAgent()
	app := nsgotest.Start(t, Root)
	app.Settle()
	app.Press(`id:new-tab`)
	app.Settle()
	app.Find(`id:tab-2`)
	app.Press(`id:tab-1`)
	app.Settle()
	app.Type(`role:textbox >> nth=0`, "tab1")
	app.Settle()
	if !strings.Contains(app.Dump(), "tab1") {
		t.Fatal("typing did not reach tab 1 after switching back")
	}
}

// TestPrefixChip is the always-visible prefix hint.
func TestPrefixChip(t *testing.T) {
	app := nsgotest.Start(t, Root)
	app.Settle()
	app.Find(`id:prefix-chip`)
	// Its label names the configured key.
	app.Find(`text:/ctrl\+b/`)
}

// TestClosePaneKeepsKeyboard: after the second pane closes, the first
// pane's sink takes the keyboard without a click.
func TestClosePaneKeepsKeyboard(t *testing.T) {
	app := nsgotest.Start(t, Root)
	app.Settle()
	app.Press(`id:split-right-btn`)
	app.Settle()
	app.Press(`id:close-pane-btn`)
	app.Settle()
	if app.Exists(`id:term-2`) {
		t.Fatal("pane did not close")
	}
	app.Type(`role:textbox >> nth=0`, "back1")
	app.Settle()
	if !strings.Contains(app.Dump(), "back1") {
		t.Fatal("first pane did not hold the keyboard after closing the second")
	}
}
