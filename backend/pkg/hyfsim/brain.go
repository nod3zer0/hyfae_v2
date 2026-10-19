package hyfsim

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// LLMBrain is ticket 02's decision half: it implements Brain, building
// each turn's prompt from the persona's card, memory, and current feed
// observation, asking the LLM for one action, and enforcing the
// advisory-output contract (retry-then-idle). The driver still owns
// dispatch — nothing the model says bypasses engine.Handle.
type LLMBrain struct {
	client *LLMClient
	space  *ActionSpace
}

// NewLLMBrain wires the brain over a client and the run's action space.
func NewLLMBrain(client *LLMClient, space *ActionSpace) *LLMBrain {
	return &LLMBrain{client: client, space: space}
}

// Decide runs one persona turn's decision. Contract: the model's reply
// must be a single JSON object naming a known module/op (or idle). A
// reply that fails to parse, names an unknown op, or errors in the
// engine gets exactly one retry with the failure explained; a second
// failure idles the turn. Every LLM call and its token usage lands in
// the event log.
func (b *LLMBrain) Decide(ctx context.Context, p *Persona, d *Driver) ScriptedAction {
	obs := b.observe(ctx, p, d)
	notable := b.notableEvents(ctx, p)

	msgs := []Message{
		{Role: "system", Content: personaSystemPrompt(p)},
		{Role: "user", Content: b.turnPrompt(p, obs, notable)},
	}
	if d.mustPost(p) {
		// Force-post directive (Config.ForcePostEvery): the prompt asks,
		// the driver's reshaping collects if the model still refuses.
		msgs[1].Content += "\nThis turn you MUST make a new top-level post of your own — " +
			"not a comment, not a rating, and it must carry at least one tag. Reply with " +
			`{"module":"post","op":"create","request":{"content":"...","tags":["..."]}}.`
	}
	var action ScriptedAction
	for attempt := 1; attempt <= 2; attempt++ {
		reply, usage, err := b.client.Complete(ctx, msgs)
		b.logCall(p, d, attempt, len(msgs), reply, usage, err)
		if ctx.Err() != nil {
			return ScriptedAction{Op: "idle"}
		}
		if err != nil {
			// Transport-level failure: retry once, then idle. No
			// assistant message this time — Complete returns no reply
			// text on error, and an empty assistant turn is noise.
			msgs = append(msgs,
				Message{Role: "user", Content: fmt.Sprintf(
					"Your previous call failed (%v). Reply again with a single JSON object, or {\"op\":\"idle\"}.", err)})
			continue
		}

		action, err = parseAction(reply)
		if err == nil && action.Op != "idle" {
			if !b.space.Has(action.Module, action.Op) {
				err = fmt.Errorf("unknown op %s.%s", action.Module, action.Op)
			}
		}
		// Comments rate what they comment on: a comment arriving
		// without either score gets exactly one prompt reminder (the
		// lapse a model corrects when asked, not the one the harness
		// should silently fill); on the second attempt the comment is
		// accepted as-is and the driver's neutral defaults collect.
		if err == nil && attempt == 1 && commentWithoutRating(action) {
			err = fmt.Errorf("a comment must also rate the post it comments on: add \"agreement\" (-1..1) and \"quality\" (0..1) to the request")
		}
		// Same contract for tags (ADR 0029): ask once, then let the
		// driver's fallback label collect.
		if err == nil && attempt == 1 && postWithoutTags(action) {
			err = fmt.Errorf("a post must carry at least one topic tag: add \"tags\":[\"...\"] to the request")
		}
		if err == nil {
			return action
		}
		// Malformed or unknown: one corrective retry with the failure
		// in the conversation, then idle.
		msgs = append(msgs,
			Message{Role: "assistant", Content: reply},
			Message{Role: "user", Content: fmt.Sprintf(
				"That reply was invalid (%v). Reply again with exactly one JSON object naming a listed action, or {\"op\":\"idle\"}.", err)})
	}
	return ScriptedAction{Op: "idle"}
}

// parseAction decodes the model's reply into one action. "idle" (with
// or without a module) skips the turn.
func parseAction(reply string) (ScriptedAction, error) {
	var a ScriptedAction
	if err := json.Unmarshal([]byte(reply), &a); err != nil {
		return a, fmt.Errorf("not valid JSON: %w", err)
	}
	if a.Op == "" {
		return a, fmt.Errorf("no op field")
	}
	if a.Op == "idle" {
		return ScriptedAction{Op: "idle"}, nil
	}
	if a.Module == "" {
		return a, fmt.Errorf("no module field")
	}
	return a, nil
}

// logCall records one LLM round trip — the token audit trail the
// cost note promised, and the retry trail the contract promised.
func (b *LLMBrain) logCall(p *Persona, d *Driver, attempt, nMsgs int, reply string, usage Usage, err error) {
	detail := map[string]any{
		"model":             b.client.Model(),
		"attempt":           attempt,
		"promptTokens":      usage.PromptTokens,
		"completionTokens":  usage.CompletionTokens,
		"conversationTurns": nMsgs,
	}
	if err != nil {
		detail["error"] = err.Error()
	}
	_ = d.log.Append(Event{Kind: EventLLM, Persona: p.Name, Turn: d.turns.load(),
		Detail: mustJSON(detail), Response: json.RawMessage(mustJSON(reply))})
}

// notableEvents renders the persona's newest notifications — the
// "your flag was adopted", "you were mentioned" input the ticket's
// memory contract calls notable events. A direct store read (the same
// store the notification module writes), not an engine call: nothing
// here is an action, and reading must not mark anything read.
func (b *LLMBrain) notableEvents(ctx context.Context, p *Persona) string {
	nots, err := p.Store().Notifications().List(ctx, p.Pubkey(), false, 5)
	if err != nil || len(nots) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, n := range nots {
		fmt.Fprintf(&sb, "  - [%s/%s] %s\n", n.Module, n.Type, clip(n.Payload, 100))
	}
	return sb.String()
}

// observe reads the persona's current feed page through their own
// engine — a real read of real state, logged as an observation so it
// is distinguishable from actions in the log. Posts the persona has
// already rated carry their own rating next to the compass.
func (b *LLMBrain) observe(ctx context.Context, p *Persona, d *Driver) string {
	var feed struct {
		Posts []struct {
			Note struct {
				ID      string   `json:"id"`
				Content string   `json:"content"`
				Tags    []string `json:"tags"`
				Author  struct {
					Node struct {
						Pubkey string `json:"pubkey"`
					} `json:"node"`
				} `json:"author"`
			} `json:"note"`
			NumRaters    int     `json:"numRaters"`
			AvgQuality   float64 `json:"avgQuality"`
			AvgAgreement float64 `json:"avgAgreement"`
		} `json:"posts"`
	}
	req := map[string]any{"limit": 10}
	if err := p.ActJSON(ctx, "post", "feed", req, &feed); err != nil {
		_ = d.log.Append(Event{Kind: EventObserve, Persona: p.Name, Turn: d.turns.load(),
			Module: "post", Op: "feed", Err: err.Error()})
		return "(your feed could not be read this turn)"
	}
	_ = d.log.Append(Event{Kind: EventObserve, Persona: p.Name, Turn: d.turns.load(),
		Module: "post", Op: "feed",
		Detail: mustJSON(map[string]any{"brain": true, "posts": len(feed.Posts)})})

	// The persona's own past ratings, keyed by post — rendered next to
	// each rated post so the model knows what it already judged.
	own := map[string][2]float64{} // postID → {quality, agreement}
	if rated, err := p.Store().Ratings().ListByRater(ctx, p.Pubkey(), "", 1000); err == nil {
		for _, r := range rated {
			own[r.PostID] = [2]float64{r.Quality, r.Agreement}
		}
	}

	var sb strings.Builder
	for i, post := range feed.Posts {
		who := post.Note.Author.Node.Pubkey
		if name := d.world.personaName(who); name != "" {
			who = name
		}
		compass := ""
		if post.NumRaters > 0 {
			compass = fmt.Sprintf(" [compass: %d raters, quality %.1f, agreement %.1f]",
				post.NumRaters, post.AvgQuality, post.AvgAgreement)
		}
		if q, ok := own[post.Note.ID]; ok {
			compass += fmt.Sprintf(" [you rated: quality %.1f, agreement %+.1f]", q[0], q[1])
		}
		fmt.Fprintf(&sb, "%d. [%s] %s (tags: %s)%s\n    %q\n",
			i+1, post.Note.ID, who, strings.Join(post.Note.Tags, ", "), compass, clip(post.Note.Content, 140))
	}
	if sb.Len() == 0 {
		return "(your feed is empty)"
	}
	return sb.String()
}

// personaSystemPrompt is the persona's standing identity.
func personaSystemPrompt(p *Persona) string {
	return fmt.Sprintf("You are %s.\n\n%s\n\nYou are a user of a small decentralized social app. "+
		"Each turn you see your feed and take ONE action. Stay in character; be brief; "+
		"act like a real person, not an assistant.", p.Name, p.Card())
}

// turnPrompt renders one turn's decision input: memory, notable
// events, observation, and the action menu.
func (b *LLMBrain) turnPrompt(p *Persona, observation, notable string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Your recent history (oldest first):\n")
	if mem := p.Memory(); len(mem) == 0 {
		sb.WriteString("  (nothing yet — this is your first turn)\n")
	} else {
		for _, m := range mem {
			fmt.Fprintf(&sb, "  - %s\n", m)
		}
	}
	if notable != "" {
		fmt.Fprintf(&sb, "\nRecent events for you (notifications, newest first):\n%s", notable)
	}
	fmt.Fprintf(&sb, "\nYour feed right now:\n%s\n", observation)
	fmt.Fprintf(&sb, "\nChoose ONE action. Reply with a single JSON object, nothing else:\n")
	sb.WriteString(b.actionMenu())
	sb.WriteString("\nExamples: {\"module\":\"post\",\"op\":\"create\",\"request\":{\"content\":\"...\",\"tags\":[\"...\"]}} — every post needs at least one tag.\n")
	sb.WriteString("          {\"module\":\"rating\",\"op\":\"rate\",\"request\":{\"postId\":\"<id from feed>\",\"agreement\":-1..1,\"quality\":0..1}} (-1 = strongly disagree, +1 = strongly agree)\n")
	sb.WriteString("          {\"module\":\"comment\",\"op\":\"create\",\"request\":{\"rootId\":\"<id from feed>\",\"content\":\"...\",\"agreement\":-1..1,\"quality\":0..1}} — if you comment on a post, you must rate that post in the same action: include both scores.\n")
	sb.WriteString("          {\"op\":\"idle\"} — do nothing this turn (reading is fine; not every turn needs a post).\n")
	return sb.String()
}

// clip truncates s to at most n characters (an ellipsis marking the
// cut), for prompt-sized snippets of post bodies and payloads.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// actionMenu renders the action space compactly from the live
// registry's own documentation — module.op with its request fields,
// never hand-copied, modules in sorted order so the prompt is stable
// turn to turn. Harness-internal ops (the moderation kill switch) are
// left off the menu.
func (b *LLMBrain) actionMenu() string {
	var sb strings.Builder
	for _, module := range sortedKeys(b.space.Ops) {
		ops := b.space.Ops[module]
		for _, op := range ops {
			if module == "moderation" && op == "setEffects" {
				continue
			}
			doc := b.space.Schemas[module][op]
			fields := make([]string, 0, len(doc.Request))
			for _, f := range doc.Request {
				fields = append(fields, f.Name)
			}
			fmt.Fprintf(&sb, "  %s.%s (%s)\n", module, op, strings.Join(fields, ", "))
		}
	}
	return sb.String()
}
