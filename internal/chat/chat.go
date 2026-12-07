// Package chat is the chat pane's model: a conversation with one agent
// through its headless protocol. The adapter spawns the agent CLI, reads
// its NDJSON event stream, and feeds the transcript; the shell renders
// the transcript and the input box.
package chat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"sync"

	"goterm/internal/agent"
)

// Kind is what an event carries.
type Kind uint8

const (
	// TextDelta appends to the agent's current message.
	TextDelta Kind = iota
	// Status is a line about what the agent is doing.
	Status
	// Error ends the turn badly.
	Error
	// Done ends the turn.
	Done
)

// Event is one piece of the agent's answer.
type Event struct {
	Kind Kind
	Text string
}

// Turn is one exchange: the user's prompt and the agent's answer so far.
type Turn struct {
	Prompt string
	Answer string
	Status string
	Err    string
	Busy   bool
}

// State is one chat pane's transcript and its turn in flight.
type State struct {
	mu     sync.Mutex
	a      agent.Agent
	turns  []Turn
	cancel context.CancelFunc // the turn in flight, if any
}

// New starts a chat with an agent.
func New(a agent.Agent) *State { return &State{a: a} }

// Agent is the agent this chat talks to.
func (s *State) Agent() agent.Agent { return s.a }

// Turns is a copy of the transcript.
func (s *State) Turns() []Turn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Turn(nil), s.turns...)
}

// Send starts a turn: the prompt goes in the transcript at once, the
// agent's events arrive on the channel, ending with Done or Error. A
// turn already in flight is cancelled. The caller updates the view from
// the events and from Turns().
func (s *State) Send(ctx context.Context, prompt string) <-chan Event {
	out := make(chan Event, 64)
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	ctx, s.cancel = context.WithCancel(ctx)
	s.turns = append(s.turns, Turn{Prompt: prompt, Busy: true})
	idx := len(s.turns) - 1
	s.mu.Unlock()
	go s.run(ctx, idx, prompt, out)
	return out
}

// Close cancels the turn in flight, ending its agent process. The shell
// calls it when the chat's tab closes.
func (s *State) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *State) run(ctx context.Context, idx int, prompt string, out chan<- Event) {
	defer close(out)
	argv := s.a.RenderHeadless(prompt)
	if len(argv) == 0 {
		s.fail(idx, out, "agent has no headless mode")
		return
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir, _ = os.Getwd()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		s.fail(idx, out, err.Error())
		return
	}
	if err := cmd.Start(); err != nil {
		s.fail(idx, out, err.Error())
		return
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 256*1024), 4*1024*1024)
	answered := false
	for sc.Scan() {
		for _, ev := range parseLine(sc.Text()) {
			if ev.Kind == TextDelta {
				answered = true
			}
			s.apply(ev)
			out <- ev
		}
	}
	waitErr := cmd.Wait()
	if waitErr != nil && !answered {
		msg := waitErr.Error()
		if tail := strings.TrimSpace(stderr.String()); tail != "" {
			if len(tail) > 300 {
				tail = tail[len(tail)-300:]
			}
			msg += ": " + tail
		}
		s.fail(idx, out, msg)
		return
	}
	s.finish(idx, Event{Kind: Done})
	out <- Event{Kind: Done}
}

func (s *State) fail(idx int, out chan<- Event, msg string) {
	s.finish(idx, Event{Kind: Error, Text: msg})
	out <- Event{Kind: Error, Text: msg}
}

// apply folds one event into the transcript.
func (s *State) apply(ev Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.turns) == 0 {
		return
	}
	t := &s.turns[len(s.turns)-1]
	switch ev.Kind {
	case TextDelta:
		t.Answer += ev.Text
	case Status:
		t.Status = ev.Text
	}
}

func (s *State) finish(i int, ev Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i < 0 || i >= len(s.turns) {
		return
	}
	t := &s.turns[i]
	t.Busy = false
	t.Status = ""
	if ev.Kind == Error {
		t.Err = ev.Text
	}
}

// parseLine reads one NDJSON line of a headless agent into events. It
// understands Claude Code's stream-json shapes and falls back to plain
// text lines, so agents without a protocol still chat.
func parseLine(line string) []Event {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		return []Event{{Kind: TextDelta, Text: line + "\n"}}
	}
	var out []Event
	switch m["type"] {
	case "assistant":
		if msg, ok := m["message"].(map[string]any); ok {
			if content, ok := msg["content"].([]any); ok {
				for _, c := range content {
					if cm, ok := c.(map[string]any); ok && cm["type"] == "text" {
						if text, ok := cm["text"].(string); ok {
							out = append(out, Event{Kind: TextDelta, Text: text})
						}
					}
				}
			}
		}
	case "result":
		if text, ok := m["result"].(string); ok && text != "" {
			out = append(out, Event{Kind: TextDelta, Text: text})
		}
	case "system", "user", "stream_event":
		// Control frames the transcript does not show.
	default:
		// A delta shape: {"type":"...","delta":"..."} or a text field.
		if d, ok := m["delta"].(string); ok {
			out = append(out, Event{Kind: TextDelta, Text: d})
		} else if sub, ok := m["subtype"].(string); ok {
			out = append(out, Event{Kind: Status, Text: sub})
		}
	}
	return out
}
