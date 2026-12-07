package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	"goterm/internal/agent"
)

// fakeAgent is a real agent whose chat mode is an echo of the prompt.
func fakeAgent() agent.Agent {
	return agent.Agent{ID: "fake", Name: "Fake", TUI: []string{"echo"},
		Headless: []string{"echo", "{prompt}"}}
}

// slowAgent is a chat mode that runs long, for cancellation tests.
func slowAgent() agent.Agent {
	return agent.Agent{ID: "slow", Name: "Slow", Headless: []string{"sleep", "30"}}
}

func collect(evs <-chan Event, timeout time.Duration) []Event {
	var out []Event
	deadline := time.After(timeout)
	for {
		select {
		case ev, ok := <-evs:
			if !ok {
				return out
			}
			out = append(out, ev)
		case <-deadline:
			return out
		}
	}
}

func TestEchoTurn(t *testing.T) {
	st := New(fakeAgent())
	evs := st.Send(context.Background(), "hello robot")
	events := collect(evs, 5*time.Second)
	var last Event
	for _, ev := range events {
		last = ev
	}
	if len(events) == 0 || last.Kind != Done {
		t.Fatalf("turn never finished: %+v", events)
	}
	turns := st.Turns()
	if len(turns) != 1 {
		t.Fatalf("turns %d", len(turns))
	}
	if turns[0].Prompt != "hello robot" {
		t.Errorf("prompt %q", turns[0].Prompt)
	}
	if !strings.Contains(turns[0].Answer, "hello robot") {
		t.Errorf("answer %q", turns[0].Answer)
	}
	if turns[0].Busy || turns[0].Err != "" {
		t.Errorf("final turn busy=%v err=%q", turns[0].Busy, turns[0].Err)
	}
}

func TestCloseCancelsRun(t *testing.T) {
	st := New(slowAgent())
	evs := st.Send(context.Background(), "take your time")
	st.Close()
	start := time.Now()
	events := collect(evs, 5*time.Second)
	if time.Since(start) > 3*time.Second {
		t.Fatal("Close did not cancel the run: it took", time.Since(start))
	}
	finished := len(events) > 0 && (events[len(events)-1].Kind == Done || events[len(events)-1].Kind == Error)
	if !finished {
		t.Fatalf("no terminal event: %+v", events)
	}
}

func TestSecondSendCancelsFirst(t *testing.T) {
	st := New(slowAgent())
	first := st.Send(context.Background(), "one")
	time.Sleep(100 * time.Millisecond)
	second := st.Send(context.Background(), "two")
	st2 := New(fakeAgent())
	_ = st2
	events := collect(first, 5*time.Second)
	if len(events) == 0 {
		t.Fatal("first turn produced nothing")
	}
	// The cancelled turn ends in an error, and the transcript says so.
	turns := st.Turns()
	if len(turns) < 2 {
		t.Fatalf("turns %d", len(turns))
	}
	if turns[0].Err == "" {
		t.Errorf("first turn not marked cancelled: %+v", turns[0])
	}
	_ = second
}

func TestApplyFoldsEvents(t *testing.T) {
	st := New(fakeAgent())
	st.mu.Lock()
	st.turns = append(st.turns, Turn{Prompt: "p", Busy: true})
	st.mu.Unlock()
	st.apply(Event{Kind: TextDelta, Text: "hel"})
	st.apply(Event{Kind: TextDelta, Text: "lo"})
	st.apply(Event{Kind: Status, Text: "working"})
	turns := st.Turns()
	if turns[0].Answer != "hello" || turns[0].Status != "working" {
		t.Errorf("apply: %+v", turns[0])
	}
	// Turns returns a copy: mutating it must not touch the state.
	turns[0].Answer = "tampered"
	if st.Turns()[0].Answer != "hello" {
		t.Error("Turns leaked the internal slice")
	}
}

func TestParseMalformedLine(t *testing.T) {
	evs := parseLine(`{"type":`)
	if len(evs) != 1 || evs[0].Kind != TextDelta {
		t.Errorf("malformed JSON should fall back to text: %+v", evs)
	}
}
