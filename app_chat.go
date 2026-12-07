package main

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"
)

// chatView is a chat tab: the transcript, then the input. Events of a
// turn in flight bump uiRev from a goroutine, which redraws the
// transcript.
func (s *Shell) chatView(t *tab) core.Node {
	th := s.theme()
	input := core.NewSignal(s.cx, "")
	send := func() {
		prompt := input.GetUntracked()
		if prompt == "" {
			return
		}
		input.Set("")
		evs := t.chat.Send(context.Background(), prompt)
		go func() {
			for range evs {
				s.cx.Post(s.bumpUI)
			}
			s.cx.Post(s.bumpUI)
		}()
	}
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), Direction: core.Column, Gap: 4, Padding: core.All(8)},
		Children: []core.Node{
			core.Scroll{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}, Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: s.chatTranscript(t)},
			}},
			core.View{Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
				core.Input{
					TestID:      "chat-input",
					Value:       input.Get,
					OnChange:    input.Set,
					Placeholder: s.T("chat-placeholder", "name", t.chat.Agent().Name),
					Style:       core.Style{FlexGrow: 1, Background: th.Accent.Faded(0.08), CornerRadius: 4, Padding: core.Symmetric(3, 8)},
					OnSubmit:    func(string) { send() },
				},
				core.View{
					TestID:  "chat-send",
					Style:   core.Style{Padding: core.Symmetric(3, 12), CornerRadius: 4, Background: th.Accent},
					OnPress: func(core.PressEvent) { send() },
					Children: []core.Node{core.Text{Content: s.T("chat-send"),
						Style: core.Style{Color: th.AccentText}}},
				},
			}},
		}}
}

// chatTranscript is one bubble row per turn.
func (s *Shell) chatTranscript(t *tab) []core.Node {
	th := s.theme()
	turns := t.chat.Turns()
	if len(turns) == 0 {
		return []core.Node{core.Text{Content: s.T("chat-empty", "name", t.chat.Agent().Name),
			Style: core.Style{Color: th.Foreground.Faded(0.5)}}}
	}
	nodes := []core.Node{}
	for _, turn := range turns {
		// The user's prompt, right-aligned tint.
		nodes = append(nodes, core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd},
			Children: []core.Node{core.View{Style: core.Style{MaxWidth: core.Pct(70), Background: th.Accent.Faded(0.14), CornerRadius: 4, Padding: core.Symmetric(3, 8)},
				Children: []core.Node{core.Text{Content: turn.Prompt}}}}})
		// The agent's answer, with its status and errors.
		body := turn.Answer
		if turn.Busy && body == "" {
			body = s.T("chat-running")
		}
		if turn.Err != "" {
			body += "\n" + s.T("chat-error", "msg", turn.Err)
		}
		if turn.Status != "" && turn.Busy {
			body += "\n" + turn.Status
		}
		if body == "" {
			body = "…"
		}
		nodes = append(nodes, core.View{Style: core.Style{Direction: core.Row},
			Children: []core.Node{core.View{Style: core.Style{MaxWidth: core.Pct(85), Background: th.Foreground.Faded(0.06), CornerRadius: 4, Padding: core.Symmetric(3, 8)},
				Children: []core.Node{core.Text{Content: body}}}}})
	}
	return nodes
}
