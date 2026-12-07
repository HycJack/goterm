// Package agent is the registry of coding agents the shell can launch:
// in a terminal pane as their full-screen TUI, or in a chat pane through
// their headless protocol. Builtins ship in code; config.yaml adds more
// without recompiling.
package agent

import (
	"os/exec"
	"strings"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
)

// Agent is one launchable coding agent.
type Agent struct {
	ID   string
	Name string
	// TUI is the argv of its interactive mode, run in a terminal pane.
	TUI []string
	// Headless is the argv template of its chat mode, with {prompt}
	// standing where the user's message goes. Empty: no chat.
	Headless []string
	// Color tints its badge in the launch bar.
	Color core.Color
}

// Detect reports whether the agent's program is installed.
func (a Agent) Detect() bool {
	if len(a.TUI) == 0 {
		return false
	}
	_, err := exec.LookPath(a.TUI[0])
	return err == nil
}

var (
	mu       sync.RWMutex
	registry = []Agent{
		{ID: "claude", Name: "Claude Code", TUI: []string{"claude"},
			Headless: []string{"claude", "-p", "{prompt}", "--output-format", "stream-json", "--verbose"},
			Color:    core.RGB(0xd97757)},
		{ID: "codex", Name: "Codex", TUI: []string{"codex"},
			Headless: []string{"codex", "exec", "--json", "{prompt}"},
			Color:    core.RGB(0x10a37f)},
		{ID: "gemini", Name: "Gemini CLI", TUI: []string{"gemini"},
			Headless: []string{"gemini", "-p", "{prompt}"},
			Color:    core.RGB(0x4285f4)},
		{ID: "aider", Name: "Aider", TUI: []string{"aider"},
			Color: core.RGB(0xff6b35)},
		{ID: "cursor-agent", Name: "Cursor Agent", TUI: []string{"cursor-agent"},
			Color: core.RGB(0x6b7280)},
	}
)

// List returns every registered agent.
func List() []Agent {
	mu.RLock()
	defer mu.RUnlock()
	return append([]Agent(nil), registry...)
}

// Get returns one agent by id.
func Get(id string) (Agent, bool) {
	mu.RLock()
	defer mu.RUnlock()
	for _, a := range registry {
		if a.ID == id {
			return a, true
		}
	}
	return Agent{}, false
}

// Register adds or replaces an agent, for config.yaml entries and for
// code that extends the shell.
func Register(a Agent) {
	mu.Lock()
	defer mu.Unlock()
	for i, e := range registry {
		if e.ID == a.ID {
			registry[i] = a
			return
		}
	}
	registry = append(registry, a)
}

// RenderHeadless fills the headless argv template with the prompt.
func (a Agent) RenderHeadless(prompt string) []string {
	out := make([]string, len(a.Headless))
	for i, s := range a.Headless {
		out[i] = strings.ReplaceAll(s, "{prompt}", prompt)
	}
	return out
}
