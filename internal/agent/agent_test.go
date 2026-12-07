package agent

import "testing"

func TestBuiltinsRegistered(t *testing.T) {
	want := []string{"claude", "codex", "gemini", "aider", "cursor-agent"}
	for _, id := range want {
		a, ok := Get(id)
		if !ok {
			t.Errorf("builtin %q missing", id)
			continue
		}
		if len(a.TUI) == 0 {
			t.Errorf("builtin %q has no TUI argv", id)
		}
	}
	if got := List(); len(got) < len(want) {
		t.Errorf("list %d < builtins", len(got))
	}
	// IDs are unique.
	seen := map[string]bool{}
	for _, a := range List() {
		if seen[a.ID] {
			t.Errorf("duplicate id %q", a.ID)
		}
		seen[a.ID] = true
	}
}

func TestDetect(t *testing.T) {
	if !(Agent{ID: "x", TUI: []string{"echo"}}).Detect() {
		t.Error("echo should be found")
	}
	if (Agent{ID: "x", TUI: []string{"no-such-binary-goterm"}}).Detect() {
		t.Error("missing binary found")
	}
	if (Agent{ID: "x"}).Detect() {
		t.Error("empty TUI found")
	}
}

func TestGetMissing(t *testing.T) {
	if _, ok := Get("nope"); ok {
		t.Error("unknown id found")
	}
}
