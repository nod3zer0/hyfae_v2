package main

import "time"

// foregroundNormalAging bounds how long an ordinary query can wait behind
// newer intent-scoped reads. Commands still go first; aging prevents a
// continuous visible feed from starving every other read indefinitely.
const foregroundNormalAging = 250 * time.Millisecond

// requestScheduler orders the existing request pump without another queue
// or wire contract. Each lane stays FIFO; only lane selection changes.
// Order: commands, interactive queries, intent-scoped visible feed reads,
// ordinary queries.
type requestScheduler struct {
	commands    []*requestState
	interactive []*requestState
	visible     []*requestState
	normal      []*requestState
}

func (s *requestScheduler) add(state *requestState) {
	switch {
	case state.request.Type == "command":
		s.commands = append(s.commands, state)
	case state.interactive:
		s.interactive = append(s.interactive, state)
	case state.intentKey != "":
		s.visible = append(s.visible, state)
	default:
		s.normal = append(s.normal, state)
	}
}

func (s *requestScheduler) next(now time.Time) *requestState {
	if len(s.commands) > 0 {
		return popRequest(&s.commands)
	}
	if len(s.interactive) > 0 {
		return popRequest(&s.interactive)
	}
	if len(s.normal) > 0 && now.Sub(s.normal[0].enqueuedAt) >= foregroundNormalAging {
		return popRequest(&s.normal)
	}
	if len(s.visible) > 0 {
		return popRequest(&s.visible)
	}
	if len(s.normal) > 0 {
		return popRequest(&s.normal)
	}
	return nil
}

func popRequest(queue *[]*requestState) *requestState {
	state := (*queue)[0]
	*queue = (*queue)[1:]
	return state
}
