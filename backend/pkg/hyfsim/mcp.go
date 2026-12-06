package hyfsim

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// This file is ticket 03: the MCP server that exposes a running world
// to the Claude overseer (or the user interactively) over stdio. The
// tools are thin wrappers over the World's read paths and the driver's
// control surface — nothing here bypasses engine.Handle or invents a
// parallel read path; every feed/labels read goes through a persona's
// own engine exactly as the persona's own code would.

// OverseerDeps is what the server needs from a live run.
type OverseerDeps struct {
	World  *World
	Driver *Driver
	Config *Config
	RunDir string
}

// OverseerToolNames is the full tool set, in registration order — the
// single list the tool-count test and the oversight-doc drift guard
// both read, so they can never disagree with each other about what
// the server exposes.
var OverseerToolNames = []string{
	"status", "feed", "trust", "labels", "narrative",
	"inject_scenario", "steer_persona", "pause", "resume_run",
	"connections", "notices",
}

// NewOverseerServer builds the MCP server with all nine tools
// registered. Connect it to a transport (stdio in the CLI, in-memory
// in tests) and Run/Wait on the returned session.
func NewOverseerServer(deps OverseerDeps) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "hyfsim-overseer", Version: "0.1.0"}, nil)

	registerTool(s, "status",
		"Run status: turn counter, wall-clock phase, pause state, and per-persona "+
			"last-action summary. Call this first and whenever unsure what state the run is in.",
		statusHandler(deps))
	registerTool(s, "feed",
		"One persona's feed exactly as the engine returns it to them (post.feed). "+
			"Use to see what a persona actually sees.",
		feedHandler(deps))
	registerTool(s, "trust",
		"A persona's strongest trust entries (their own self-vector, the materialized "+
			"result of every rating they gave). Use to check echo-chamber formation.",
		trustHandler(deps))
	registerTool(s, "labels",
		"Label state for one target: a post ID (moderation.postLabels — who labeled, "+
			"what value, trusted/untrusted per the viewer's own trust) or a persona name / "+
			"pubkey (moderation.personFlags on that person). The trusted/untrusted split "+
			"depends on the viewer; pass viewer to choose whose eyes, default the first persona.",
		labelsHandler(deps))
	registerTool(s, "narrative",
		"The event log since a turn, compacted: counts by kind and by module.op, "+
			"every error, the beats fired, steers applied, and LLM token totals. "+
			"Use for the between-checks pulse.",
		narrativeHandler(deps))
	registerTool(s, "inject_scenario",
		"Append a scenario beat to fire on the next tick — same shape and validation "+
			"as a config beat (a post as some persona, optionally carrying a contested "+
			"topic/stance or claim id, or activating a dormant persona).",
		injectHandler(deps))
	registerTool(s, "steer_persona",
		"Adjust a persona: activityRate (0..3) and/or a memoryNote that lands in "+
			"their prompt memory on the next turn (e.g. \"you've been arguing a lot; ease off\").",
		steerHandler(deps))
	registerTool(s, "pause",
		"Stop turn advancement (the current sweep finishes; no new turns start) "+
			"until resume_run. Use before deep inspection or a fix.",
		pauseHandler(deps))
	registerTool(s, "resume_run",
		"Continue paused run.",
		resumeHandler(deps))
	registerTool(s, "connections",
		"Per-persona standing-connection plan: the relays the control and posts "+
			"subscriptions are live on. Pass a persona name for one, or nobody for "+
			"every persona. This is the number the forwarding comparison reads — "+
			"coverage cost before and after notice subscriptions trim it.",
		connectionsHandler(deps))
	registerTool(s, "notices",
		"Per-persona delivered post-notice count plus total notification-center "+
			"size. Pass a persona name for one, or nobody for every persona. The "+
			"notice figure is the forwarding comparison's delivery-ratio input and "+
			"the churn phases' coverage evidence.",
		noticesHandler(deps))
	return s
}

// registerTool adapts a typed handler into mcp.AddTool. The indirection
// exists so the tool registrations above read uniformly.
func registerTool[In any](s *mcp.Server, name, description string, h ToolHandler[In]) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: description},
		func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
			return h(ctx, req, in)
		})
}

// ToolHandler is one tool's business logic behind the MCP plumbing.
type ToolHandler[In any] func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error)

// textResult wraps any JSON-encodable value as the tool's text output.
func textResult(v any) (*mcp.CallToolResult, any, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("hyfsim: encode tool output: %w", err)
	}
	return &mcp.CallToolResult{Content: []mcp.Content{
		&mcp.TextContent{Text: string(b)},
	}}, nil, nil
}

// errResult turns a tool-level error into a failed CallToolResult the
// model can read and correct.
func errResult(err error) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
	}, nil, nil
}

// ---- status ----

func statusHandler(deps OverseerDeps) ToolHandler[struct{}] {
	return func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		return textResult(deps.Driver.StatusSnapshot())
	}
}

// ---- feed ----

type FeedInput struct {
	User  string `json:"user" jsonschema:"persona name whose feed to read"`
	Limit int    `json:"limit,omitempty" jsonschema:"max posts (default 10)"`
}

func feedHandler(deps OverseerDeps) ToolHandler[FeedInput] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in FeedInput) (*mcp.CallToolResult, any, error) {
		p := deps.World.Persona(in.User)
		if p == nil {
			return errResult(fmt.Errorf("hyfsim: unknown persona %q", in.User))
		}
		limit := in.Limit
		if limit <= 0 || limit > 50 {
			limit = 10
		}
		var feed json.RawMessage
		// The overseer reads the same composed feed the persona's
		// viewport reads (ADR 0033) — a bare limit-only request is a
		// caller error now (the unscoped all-tags read is gone), and
		// the overseer is not a special caller.
		feedReq, _ := p.composedFeedRequest(ctx, limit)
		if err := p.ActJSON(ctx, "post", "feed", feedReq, &feed); err != nil {
			return errResult(fmt.Errorf("hyfsim: feed read: %w", err))
		}
		// The read lands in the log like any other observation, marked
		// as the overseer's — the morning report's audit trail includes
		// what the overseer looked at.
		_ = deps.Driver.log.Append(Event{Kind: EventObserve, Persona: in.User,
			Module: "post", Op: "feed", Turn: deps.Driver.turns.load(),
			Detail: mustJSON(map[string]any{"mcp": true, "limit": limit})})
		return textResult(json.RawMessage(feed))
	}
}

// ---- trust ----

type TrustInput struct {
	User string `json:"user" jsonschema:"persona name whose trust vector to read"`
}

func trustHandler(deps OverseerDeps) ToolHandler[TrustInput] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in TrustInput) (*mcp.CallToolResult, any, error) {
		p := deps.World.Persona(in.User)
		if p == nil {
			return errResult(fmt.Errorf("hyfsim: unknown persona %q", in.User))
		}
		// Two views, and the distinction is the point: "self" is the
		// persona's own ratings materialized; "peerTrust" is what
		// arrived through ingested trust shares (ADR 0028). Self full
		// with peerTrust empty means the gossip never flowed.
		top := p.trustTop(20)
		named := map[string]float64{}
		for k, v := range top {
			if name := deps.World.personaName(k); name != "" {
				k = name
			}
			named[k] = v
		}
		out := struct {
			Self      map[string]float64 `json:"self"`
			PeerTrust *peerSummary       `json:"peerTrust,omitempty"`
		}{Self: named}
		if sum := p.peerTrustSummary(20); sum.Senders > 0 {
			namedTop := map[string]float64{}
			for k, v := range sum.Top {
				if name := deps.World.personaName(k); name != "" {
					k = name
				}
				namedTop[k] = v
			}
			sum.Top = namedTop
			out.PeerTrust = &sum
		}
		return textResult(out)
	}
}

// ---- labels ----

type LabelsInput struct {
	// Target is a post ID (post labels) or a persona name / raw
	// pubkey (person flags).
	Target string `json:"target" jsonschema:"post ID, persona name, or pubkey"`
	// Viewer names the persona whose trust evaluation splits
	// trusted/untrusted; empty means the first persona.
	Viewer string `json:"viewer,omitempty" jsonschema:"persona whose trust view to evaluate (default: first persona)"`
}

func labelsHandler(deps OverseerDeps) ToolHandler[LabelsInput] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in LabelsInput) (*mcp.CallToolResult, any, error) {
		// An explicit viewer must name a real persona — silently
		// substituting the first persona would mask the caller's
		// typo; only an omitted viewer falls back.
		var viewer *Persona
		if in.Viewer == "" {
			viewer = deps.firstPersona()
		} else {
			viewer = deps.World.Persona(in.Viewer)
		}
		if viewer == nil {
			return errResult(fmt.Errorf("hyfsim: unknown viewer persona %q", in.Viewer))
		}
		// A persona name resolves to that person's person-flags view.
		if p := deps.World.Persona(in.Target); p != nil {
			var out json.RawMessage
			if err := viewer.ActJSON(ctx, "moderation", "personFlags",
				map[string]any{"pubkey": p.Pubkey()}, &out); err != nil {
				return errResult(fmt.Errorf("hyfsim: personFlags: %w", err))
			}
			return textResult(map[string]any{"kind": "person", "viewer": viewer.Name, "result": out})
		}
		var out json.RawMessage
		if err := viewer.ActJSON(ctx, "moderation", "postLabels",
			map[string]any{"postId": in.Target}, &out); err != nil {
			return errResult(fmt.Errorf("hyfsim: postLabels: %w", err))
		}
		return textResult(map[string]any{"kind": "post", "viewer": viewer.Name, "result": out})
	}
}

func (d OverseerDeps) firstPersona() *Persona {
	for _, p := range d.World.Personas() {
		return p
	}
	return nil
}

// ---- narrative ----

type NarrativeInput struct {
	SinceTurn int64 `json:"sinceTurn" jsonschema:"only events after this turn (0 = whole log)"`
}

// narrativeSummary is the narrative tool's compacted view of the event
// log: counts and errors, not the raw stream (the full log stays in
// events.jsonl for the report).
type narrativeSummary struct {
	FromTurn         int64          `json:"fromTurn"`
	LastTurn         int64          `json:"lastTurn"`
	Kinds            map[string]int `json:"kinds"`
	Acts             map[string]int `json:"acts"`
	Beats            []string       `json:"beats"`
	Steers           []string       `json:"steers"`
	Errors           []string       `json:"errors"`
	LLMCalls         int            `json:"llmCalls"`
	PromptTokens     int            `json:"promptTokens"`
	CompletionTokens int            `json:"completionTokens"`
}

func narrativeHandler(deps OverseerDeps) ToolHandler[NarrativeInput] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in NarrativeInput) (*mcp.CallToolResult, any, error) {
		events, err := ReadEvents(deps.RunDir)
		if err != nil {
			return errResult(err)
		}
		n := narrativeSummary{
			FromTurn: in.SinceTurn,
			Kinds:    map[string]int{},
			Acts:     map[string]int{},
		}
		for _, e := range events {
			// sinceTurn 0 (or below) means the whole log — beats,
			// seeds and resume markers all live at turn 0 and must
			// not be filtered out by the "since" comparison.
			if in.SinceTurn > 0 && e.Turn <= in.SinceTurn {
				continue
			}
			n.Kinds[e.Kind]++
			if e.Turn > n.LastTurn {
				n.LastTurn = e.Turn
			}
			switch e.Kind {
			case EventAct, EventThink, EventObserve:
				n.Acts[e.Module+"."+e.Op]++
			case EventBeat:
				var d struct {
					Beat string `json:"beat"`
				}
				if json.Unmarshal(e.Detail, &d) == nil && d.Beat != "" {
					n.Beats = append(n.Beats, d.Beat)
				}
			case EventSteer:
				n.Steers = append(n.Steers, e.Persona)
			case EventLLM:
				n.LLMCalls++
				var d struct {
					PromptTokens     int `json:"promptTokens"`
					CompletionTokens int `json:"completionTokens"`
				}
				if json.Unmarshal(e.Detail, &d) == nil {
					n.PromptTokens += d.PromptTokens
					n.CompletionTokens += d.CompletionTokens
				}
			}
			if e.Err != "" {
				n.Errors = append(n.Errors, fmt.Sprintf("turn %d %s %s.%s: %s",
					e.Turn, e.Persona, e.Module, e.Op, e.Err))
			}
		}
		return textResult(n)
	}
}

// ---- inject_scenario ----

// InjectInput is the model-friendly wire shape of a beat: the config
// Beat's At is a time.Duration that would JSON-encode as
// nanoseconds, so the tool takes no delay at all — injections always
// fire on the next scheduling tick (the spec's contract; a delayed
// injection would be a config beat, not an overseer action).
type InjectInput struct {
	ID              string   `json:"id" jsonschema:"unique beat id"`
	Author          string   `json:"author,omitempty" jsonschema:"posting persona (for a post beat)"`
	Body            string   `json:"body,omitempty" jsonschema:"post content"`
	Tags            []string `json:"tags,omitempty" jsonschema:"post tags"`
	ContestedTopic  string   `json:"contestedTopic,omitempty" jsonschema:"topic id the post takes a stance on"`
	Stance          string   `json:"stance,omitempty" jsonschema:"the stance taken"`
	ClaimID         string   `json:"claimId,omitempty" jsonschema:"disinfo claim id the post seeds"`
	ActivatePersona string   `json:"activatePersona,omitempty" jsonschema:"dormant persona to activate (instead of posting)"`
}

func injectHandler(deps OverseerDeps) ToolHandler[InjectInput] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in InjectInput) (*mcp.CallToolResult, any, error) {
		b := Beat{
			ID: in.ID,
			// Stamp with the current elapsed so the next fireBeats
			// drain fires it immediately.
			At: time.Since(deps.Driver.Started()),
		}
		if in.ActivatePersona != "" {
			b.ActivatePersona = in.ActivatePersona
		} else {
			b.Post = &BeatPost{
				Author: in.Author, Body: in.Body, Tags: in.Tags,
				ContestedTopic: in.ContestedTopic, Stance: in.Stance, ClaimID: in.ClaimID,
			}
		}
		if err := deps.Driver.InjectBeat(b); err != nil {
			return errResult(err)
		}
		return textResult(map[string]any{"queued": b.ID, "fires": "next tick"})
	}
}

// ---- steer_persona ----

type SteerInput struct {
	User         string            `json:"user" jsonschema:"persona to steer"`
	ActivityRate *float64          `json:"activityRate,omitempty" jsonschema:"new activity rate, 0..3"`
	Stances      map[string]string `json:"stances,omitempty" jsonschema:"stance overrides (topic id -> stance)"`
	MemoryNote   string            `json:"memoryNote,omitempty" jsonschema:"note appended to the persona's prompt memory on their next turn"`
}

func steerHandler(deps OverseerDeps) ToolHandler[SteerInput] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in SteerInput) (*mcp.CallToolResult, any, error) {
		if err := deps.Driver.Steer(Steer{
			Persona: in.User, ActivityRate: in.ActivityRate,
			Stances: in.Stances, MemoryNote: in.MemoryNote,
		}); err != nil {
			return errResult(err)
		}
		return textResult(map[string]any{"queued": in.User,
			"note": "applies on the persona's next scheduled turn"})
	}
}

// ---- pause / resume_run ----

func pauseHandler(deps OverseerDeps) ToolHandler[struct{}] {
	return func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		deps.Driver.Pause()
		return textResult(map[string]any{"paused": true})
	}
}

func resumeHandler(deps OverseerDeps) ToolHandler[struct{}] {
	return func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		deps.Driver.ResumeRun()
		return textResult(map[string]any{"paused": false})
	}
}

// ---- connections ----

// ConnectionsInput names one persona, or nobody for every persona.
type ConnectionsInput struct {
	User string `json:"user,omitempty" jsonschema:"persona name; empty = every persona"`
}

// connectionsHandler reads each persona's standing-connection plan — the
// relays its control and posts subscriptions are live on. This is the
// number the post-notice forwarding comparison reads: coverage cost before
// and after notice subscriptions trim it, and the churn/adversary phases'
// plan-reaction evidence.
func connectionsHandler(deps OverseerDeps) ToolHandler[ConnectionsInput] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in ConnectionsInput) (*mcp.CallToolResult, any, error) {
		personas := deps.World.Personas()
		if in.User != "" {
			p := deps.World.Persona(in.User)
			if p == nil {
				return errResult(fmt.Errorf("hyfsim: unknown persona %q", in.User))
			}
			personas = []*Persona{p}
		}
		out := make([]map[string]any, 0, len(personas))
		for _, p := range personas {
			if p.stack == nil {
				continue // a persona with no relay fabric has no plan to read
			}
			control, posts := p.stack.plan()
			out = append(out, map[string]any{
				"persona": p.Name,
				"control": control,
				"posts":   posts,
				"total":   len(control) + len(posts),
			})
		}
		payload, err := json.Marshal(out)
		if err != nil {
			return errResult(err)
		}
		return textResult(json.RawMessage(payload))
	}
}

// ---- notices ----

// NoticesInput names one persona, or nobody for every persona.
type NoticesInput struct {
	User string `json:"user,omitempty" jsonschema:"persona name; empty = every persona"`
}

// noticesHandler counts the delivered post notices per persona — the
// notice-center rows the forwarding comparison reads for the delivery
// ratio and the churn phases read for coverage reaction. The filter is
// exact (module "noticetrust", type "notice.post"): everything else in
// the notification center is a different story.
func noticesHandler(deps OverseerDeps) ToolHandler[NoticesInput] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in NoticesInput) (*mcp.CallToolResult, any, error) {
		personas := deps.World.Personas()
		if in.User != "" {
			p := deps.World.Persona(in.User)
			if p == nil {
				return errResult(fmt.Errorf("hyfsim: unknown persona %q", in.User))
			}
			personas = []*Persona{p}
		}
		type noticeCount struct {
			Persona string `json:"persona"`
			Total   int    `json:"total"`
			Notice  int    `json:"notice"`
		}
		out := make([]noticeCount, 0, len(personas))
		for _, p := range personas {
			var resp struct {
				Items []struct {
					Module string          `json:"module"`
					Type   string          `json:"type"`
					Read   bool            `json:"read"`
					Raw    json.RawMessage `json:"payload"`
				} `json:"items"`
			}
			if err := p.ActJSON(ctx, "notification", "list", map[string]any{"limit": 500}, &resp); err != nil {
				return errResult(fmt.Errorf("hyfsim: notification read for %s: %w", p.Name, err))
			}
			c := noticeCount{Persona: p.Name, Total: len(resp.Items)}
			for _, item := range resp.Items {
				if item.Module == "noticetrust" && item.Type == "notice.post" {
					c.Notice++
				}
			}
			out = append(out, c)
		}
		payload, err := json.Marshal(out)
		if err != nil {
			return errResult(err)
		}
		return textResult(json.RawMessage(payload))
	}
}
