package chat

import (
	"reflect"
	"testing"

	"goterm/internal/agent"
)

func TestParseClaudeStream(t *testing.T) {
	evs := parseLine(`{"type":"assistant","message":{"content":[{"type":"text","text":"Hello"},{"type":"tool_use","name":"Bash"}]}}`)
	if len(evs) != 1 || evs[0].Kind != TextDelta || evs[0].Text != "Hello" {
		t.Errorf("assistant: %+v", evs)
	}
	evs = parseLine(`{"type":"result","result":"Done!"}`)
	if len(evs) != 1 || evs[0].Text != "Done!" {
		t.Errorf("result: %+v", evs)
	}
	evs = parseLine(`{"type":"system","subtype":"init"}`)
	if len(evs) != 0 {
		t.Errorf("system frame should be silent: %+v", evs)
	}
	evs = parseLine("plain text line")
	if len(evs) != 1 || evs[0].Kind != TextDelta {
		t.Errorf("plain line: %+v", evs)
	}
	if parseLine("") != nil {
		t.Error("empty line should give nothing")
	}
}

func TestRenderHeadless(t *testing.T) {
	a, _ := agent.Get("claude")
	argv := a.RenderHeadless("hi there")
	want := []string{"claude", "-p", "hi there", "--output-format", "stream-json", "--verbose"}
	if !reflect.DeepEqual(argv, want) {
		t.Errorf("argv %+v", argv)
	}
}

func TestRegisterAndConfigAgents(t *testing.T) {
	agent.Register(agent.Agent{ID: "custom", Name: "Custom", TUI: []string{"echo"}})
	a, ok := agent.Get("custom")
	if !ok || a.Name != "Custom" {
		t.Fatal("custom agent missing")
	}
	if !a.Detect() { // echo is on every PATH
		t.Error("detect failed for echo")
	}
}
