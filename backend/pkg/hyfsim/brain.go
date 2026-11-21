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
// RetryDecide is Decide after a backend rejection (the sweep's
// product-insights... rather, hyfsim ticket 05): the persona sees its
// failed action and the backend's EXACT reason, and answers with a
// corrected action. The same parse and action-space validation
// gauntlet runs; a second failure is the caller's idle.
func (b *LLMBrain) RetryDecide(ctx context.Context, p *Persona, d *Driver, failed ScriptedAction, backendErr error) ScriptedAction {
	obs := b.observe(ctx, p, d)
	notable := b.notableEvents(ctx, p)
	msgs := []Message{
		{Role: "system", Content: personaSystemPrompt(p)},
		{Role: "user", Content: b.turnPrompt(p, obs, notable)},
		{Role: "assistant", Content: string(mustJSON(failed))},
		{Role: "user", Content: fmt.Sprintf(
			"The engine rejected your action with exactly this error: %v\n"+
				"The request you sent was: %s\n"+
				"Reply with ONE corrected JSON action using only targets that exist in the observation above — "+
				"copy post ids, revision ids and label event ids exactly as rendered — or {\"op\":\"idle\"}.",
			backendErr, mustJSON(failed))},
	}
	reply, usage, err := b.client.Complete(ctx, msgs)
	b.logCall(p, d, 1, len(msgs), reply, usage, err)
	if ctx.Err() != nil || err != nil {
		return ScriptedAction{Op: "idle"}
	}
	action, perr := parseAction(reply)
	if perr != nil {
		return ScriptedAction{Op: "idle"}
	}
	if action.Op != "idle" && !b.space.Has(action.Module, action.Op) {
		return ScriptedAction{Op: "idle"}
	}
	return action
}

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
		// accepted as-is at brain level; the backend then validates it rather than supplying a vote.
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
// already rated carry their own rating next to the compass, and the
// walk's moderation verdicts are shown too (ADR 0030 observability):
// what this persona honors as hidden is simply not here, so the
// observation names what remains — blurred cards, and each post's
// applied/prompted label tiers with flaggers rendered by name and
// weight, so a persona can second or dissent a flag via
// moderation.vote. Rendering a post into the prompt is also the
// persona reading it: the rendered ids are reported to post.markRead,
// so the next observation serves the next page (ADR 0031) — the
// attention model a real viewport has, which repeated identical feeds
// never gave the sim.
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
			NumRaters      int     `json:"numRaters"`
			AvgQuality     float64 `json:"avgQuality"`
			AvgAgreement   float64 `json:"avgAgreement"`
			Blurred        bool    `json:"blurred"`
			CommentCount   int     `json:"commentCount"`
			RepostCount    int     `json:"repostCount"`
			RepostedBySelf bool    `json:"repostedBySelf"`
			Resurfaced     bool    `json:"resurfaced"`
			NewComments    int     `json:"newComments"`
			AttachedCheck  *struct {
				AuthorPubkey string `json:"authorPubkey"`
				DTag         string `json:"dTag"`
				Tier         string `json:"tier"`
				RevisedAt    int64  `json:"revisedAt"`
			} `json:"attachedCheck"`
		} `json:"posts"`
	}
	// The composed viewport (ADR 0033): the feed request carries rank
	// params over the persona's strongest interest tag, all defaults —
	// the run finally measures the builder, not the shared recency
	// timeline that made every persona's page byte-identical in fame6.
	req, composedTag := p.composedFeedRequest(ctx, 10)
	if err := p.ActJSON(ctx, "post", "feed", req, &feed); err != nil {
		_ = d.log.Append(Event{Kind: EventObserve, Persona: p.Name, Turn: d.turns.load(),
			Module: "post", Op: "feed", Err: err.Error()})
		return "(your feed could not be read this turn)"
	}
	feedEntries := make([]feedEntryEvidence, 0, len(feed.Posts))

	// The persona's own past ratings, keyed by post — rendered next to
	// each rated post so the model knows what it already judged.
	own := map[string][2]float64{} // postID → {quality, agreement}
	if rated, err := p.Store().Ratings().ListByRater(ctx, p.Pubkey(), "", 1000); err == nil {
		for _, r := range rated {
			own[r.PostID] = [2]float64{r.Quality, r.Agreement}
		}
	}

	var sb strings.Builder
	// The feed header says which tag was composed — the persona should
	// know their viewport is theirs, ranked by their own trust and
	// rating history, not the room's timeline.
	if composedTag != "" && len(feed.Posts) > 0 {
		fmt.Fprintf(&sb, "(composed for you from #%s, ranked by your trust in authors and your own agreement history)\n", composedTag)
	}
	seen := make([]string, 0, len(feed.Posts))
	// ONE batched verdict read for the whole page (the sweep's ticket
	// 11 shape): per-post postLabels rehydrates the trust graph per
	// call, and the 2026-11-21 campaign measured the cost — one
	// observe stalled 25 minutes on ten calls once the flag stock and
	// the trust graphs grew. The same response feeds the per-card
	// evidence and the pending-flag inventory below.
	batchLabels := map[string]*moderationEvidence{}
	if len(feed.Posts) > 0 {
		ids := make([]string, 0, len(feed.Posts))
		for _, post := range feed.Posts {
			ids = append(ids, post.Note.ID)
		}
		var batch struct {
			Posts []struct {
				PostID string `json:"postId"`
				Err    string `json:"err,omitempty"`
				moderationEvidence
			} `json:"posts"`
		}
		if err := p.ActJSON(ctx, "moderation", "postLabelsBatch", map[string]any{"postIds": ids}, &batch); err == nil {
			for _, item := range batch.Posts {
				if item.Err != "" {
					continue
				}
				ev := item.moderationEvidence
				batchLabels[item.PostID] = &ev
			}
		}
	}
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
		if post.CommentCount > 0 {
			compass += fmt.Sprintf(" [%d comments]", post.CommentCount)
		}
		if post.RepostCount > 0 {
			compass += fmt.Sprintf(" [%d reposts]", post.RepostCount)
		}
		if post.RepostedBySelf {
			compass += " [you reposted this]"
		}
		if post.Resurfaced {
			compass += fmt.Sprintf(" [resurfaced: %d new comments since you last saw it]",
				post.NewComments)
		}
		if q, ok := own[post.Note.ID]; ok {
			compass += fmt.Sprintf(" [you rated: quality %.1f, agreement %+.1f]", q[0], q[1])
		}
		if post.Blurred {
			compass += " [your walk blurs this: an applied content warning]"
		}
		// The attached-check marker (ADR 0034): the top article check
		// on the post as this persona's own tally ranks it — the
		// per-viewer verdict reaching the persona at feed level, not
		// only when they open the post. Tier "hidden" still shows
		// (presence is a fact; the verdict is the judgment); an empty
		// tier means the community tally was unavailable. The revision
		// id rides along so a fork of the checked article is writable:
		// wiki.fork names its source by revision id, and the marker is
		// the only surface that carries one.
		if post.AttachedCheck != nil {
			who := post.AttachedCheck.AuthorPubkey
			if name := d.world.personaName(who); name != "" {
				who = name
			}
			verdict := post.AttachedCheck.Tier
			if verdict == "" {
				verdict = "unknown"
			}
			marker := fmt.Sprintf(" [attached check: %s by %s — your verdict: %s]", post.AttachedCheck.DTag, who, verdict)
			if revID := b.attachedRevisionID(ctx, p, post.Note.ID, post.AttachedCheck.AuthorPubkey, post.AttachedCheck.DTag); revID != "" {
				marker = fmt.Sprintf(" [attached check: %s by %s — your verdict: %s, revision %s]",
					post.AttachedCheck.DTag, who, verdict, revID)
			}
			compass += marker
		}
		var check *attachedCheckEvidence
		if post.AttachedCheck != nil {
			check = &attachedCheckEvidence{AuthorPubkey: post.AttachedCheck.AuthorPubkey,
				DTag: post.AttachedCheck.DTag, Tier: post.AttachedCheck.Tier,
				RevisedAt: post.AttachedCheck.RevisedAt}
		}
		entry := feedEntryEvidence{PostID: post.Note.ID, Blurred: post.Blurred, AttachedCheck: check}
		if ev, ok := batchLabels[post.Note.ID]; ok {
			entry.Moderation = ev
		} else {
			entry.ModerationError = "batched verdict read unavailable"
		}
		compass += b.verdictMarker(d, entry.Moderation)
		feedEntries = append(feedEntries, entry)
		fmt.Fprintf(&sb, "%d. [%s] %s (tags: %s)%s\n    %q\n",
			i+1, post.Note.ID, who, strings.Join(post.Note.Tags, ", "), compass, clip(post.Note.Content, 140))
		if post.Resurfaced {
			sb.WriteString(b.resurfacedComments(ctx, p, d, post.Note.ID))
		}
		seen = append(seen, post.Note.ID)
	}
	_ = d.log.Append(Event{Kind: EventObserve, Persona: p.Name, Turn: d.turns.load(),
		Module: "post", Op: "feed",
		Detail: mustJSON(map[string]any{"brain": true, "posts": len(feed.Posts),
			"feedEntries": feedEntries})})
	// The post-flag inventory (the same ticket 05 surface, post side):
	// the flag stock ON the posts the persona just saw, with the exact
	// vote targets. Without it the "vote when your feed shows an
	// undecided flag" instruction is unactionable — the observation
	// rendered only applied verdicts, never the undecided stock, and
	// both overnight runs measured the result: zero votes in six
	// thousand turns. Best-effort like the rest.
	// The pending-flag inventory renders from the SAME batched read
	// that fed the per-card evidence — one call, two surfaces.
	if len(seen) > 0 {
		var rows []string
		for _, postID := range seen {
			ev, ok := batchLabels[postID]
			if !ok {
				continue
			}
			for _, l := range ev.Trusted {
				who := d.world.personaName(l.LabelerPubkey)
				if who == "" {
					who = l.LabelerPubkey
				}
				rows = append(rows, fmt.Sprintf("  [postId %s] %q by %s (trusted: weigh and vote)",
					postID, l.Value, who))
			}
			for _, l := range ev.Untrusted {
				who := d.world.personaName(l.LabelerPubkey)
				if who == "" {
					who = l.LabelerPubkey
				}
				rows = append(rows, fmt.Sprintf("  [postId %s] %q by %s (untrusted: weigh it yourself)",
					postID, l.Value, who))
			}
		}
		if len(rows) > 0 {
			sb.WriteString("\nPending flags you can second or dissent (moderation.vote names postId, labeler, namespace: ugc, value, agree):\n")
			for _, r := range rows {
				sb.WriteString(r)
				sb.WriteByte('\n')
			}
		}
	}

	// The person-label inventory (the sweep's product-insights ticket
	// 05): the labels this persona HOLDS on other people, with the
	// exact identifiers votePerson targets — the model cannot vote on
	// a label it cannot see. Best-effort: an unreadable inventory
	// renders as its absence, never a failed turn.
	var flags map[string]any
	if err := p.ActJSON(ctx, "moderation", "personFlags", map[string]any{
		"pubkey": p.Pubkey(),
	}, &flags); err == nil && flags != nil {
		if trusted, ok := flags["trusted"].([]any); ok && len(trusted) > 0 {
			sb.WriteString("\nLabels you can vote on (other people's labels you hold):\n")
			for _, row := range trusted {
				if m, ok := row.(map[string]any); ok {
					fmt.Fprintf(&sb, "  [labelEventId %s] %s by %s: %s\n",
						m["eventId"], m["value"], m["labelerPubkey"], m["reason"])
				}
			}
		}
	}

	digest := b.wikiDigest(ctx, p, d)
	if sb.Len() == 0 {
		if digest == "" {
			return "(your feed is empty)"
		}
		sb.WriteString("(your feed is empty)\n")
		sb.WriteString(digest)
		return sb.String()
	}
	// The observation IS the viewport (ADR 0031): the posts rendered
	// into this prompt are the ones the persona has now actually seen,
	// so they are reported read and the NEXT observation serves a
	// different page. Best-effort by design — a failed report leaves
	// the feed unrotated, never a failed turn — and snapshot, report,
	// and MCP feed reads never mark anything (they measure, they do
	// not attend).
	if len(seen) > 0 {
		var marked struct {
			Marked int `json:"marked"`
		}
		if err := p.ActJSON(ctx, "post", "markRead", map[string]any{"postIds": seen}, &marked); err != nil {
			_ = d.log.Append(Event{Kind: EventObserve, Persona: p.Name, Turn: d.turns.load(),
				Module: "post", Op: "markRead", Err: err.Error()})
		}
	}
	sb.WriteString(digest)
	return sb.String()
}

// wikiDigest renders the shared-wiki surface beneath the feed: every
// article this node holds (synced revisions arrive from anywhere),
// newest pages first, others' and own alike. This is the only honest
// supply line for foreign attaches and forks: attachContext is a
// node-local annotation that never federates, so the attached-check
// marker shows only what THIS node attached — without this digest a
// persona never lays eyes on another checker's dTag at all and can
// only ever attach its own articles, which leaves wiki.revised
// stake-holders zero by construction (ADR 0034, factcheck1: 811
// attaches, all self).
func (b *LLMBrain) wikiDigest(ctx context.Context, p *Persona, d *Driver) string {
	var got struct {
		Articles []struct {
			AuthorPubkey string `json:"authorPubkey"`
			DTag         string `json:"dTag"`
			Revision     struct {
				Title string `json:"title"`
			} `json:"revision"`
		} `json:"articles"`
	}
	if err := p.ActJSON(ctx, "wiki", "trending", map[string]any{"limit": 8}, &got); err != nil {
		return ""
	}
	if len(got.Articles) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("\nThe shared wiki holds, newest first — attach one to a post it fits (attachContext), fork it (wiki.fork), or save it (wiki.save) to stay notified of its revisions:\n")
	for _, a := range got.Articles {
		who := a.AuthorPubkey
		if name := d.world.personaName(who); name != "" {
			who = name
		}
		mine := ""
		if a.AuthorPubkey == p.Pubkey() {
			mine = " [yours]"
		}
		fmt.Fprintf(&sb, "  - \"%s\" by %s%s: %q\n", a.DTag, who, mine, clip(a.Revision.Title, 60))
	}
	return sb.String()
}

// resurfacedComments renders the tail of a resurfaced post's thread —
// the "with some comments showing" half of requirement three: a post
// coming back must show WHAT came back, or the persona sees a stranger
// to its own past. The latest two comments only (prompt budget), each
// by name the model can address. A failed read stays quiet — the
// marker line above already says the discussion moved on.
func (b *LLMBrain) resurfacedComments(ctx context.Context, p *Persona, d *Driver, postID string) string {
	var list struct {
		Comments []struct {
			Content string `json:"content"`
			Author  struct {
				Node struct {
					Pubkey string `json:"pubkey"`
				} `json:"node"`
			} `json:"author"`
		} `json:"comments"`
	}
	if err := p.ActJSON(ctx, "comment", "list", map[string]any{"rootId": postID}, &list); err != nil || len(list.Comments) == 0 {
		return ""
	}
	var sb strings.Builder
	tail := list.Comments
	if len(tail) > 2 {
		tail = tail[len(tail)-2:]
	}
	for _, c := range tail {
		who := c.Author.Node.Pubkey
		if name := d.world.personaName(who); name != "" {
			who = name
		}
		fmt.Fprintf(&sb, "      %s: %q\n", who, clip(c.Content, 100))
	}
	return sb.String()
}

// verdictMarker reads one post's moderation verdict as this persona's
// own node computes it (moderation.postLabels) and renders it into a
// feed line: the values whose effects this walk already honors (hide
// applied upstream simply removes the post, so anything named here is
// visible-but-flagged: a blur or a badge), each trusted carrier by
// name and weight, and the prompt-tier values whose vote question this
// persona could move with moderation.vote. A failed read stays quiet —
// the observation degrades to the unannotated line rather than failing
// the turn.
func (b *LLMBrain) verdictMarker(d *Driver, labels *moderationEvidence) string {
	if labels == nil || (len(labels.Applied) == 0 && len(labels.Prompt) == 0) {
		return ""
	}
	// Trusted carriers only for the "you honor" line (the people whose
	// flags this viewer's node counts); every carrier, trusted or not,
	// for the undecided line — a prompt-tier flag's author can sit on
	// either side of the trust line, and the vote question needs the
	// name regardless.
	carriers := map[string][]string{} // value → trusted "name w 0.4"
	flaggers := map[string][]string{} // value → every flagger's name
	for _, t := range labels.Trusted {
		who := t.LabelerPubkey
		if name := d.world.personaName(who); name != "" {
			who = name
		}
		carriers[t.Value] = append(carriers[t.Value], fmt.Sprintf("%s w %.1f", who, t.Weight))
		flaggers[t.Value] = append(flaggers[t.Value], who)
	}
	for _, t := range labels.Untrusted {
		who := t.LabelerPubkey
		if name := d.world.personaName(who); name != "" {
			who = name
		}
		flaggers[t.Value] = append(flaggers[t.Value], who)
	}
	var sb strings.Builder
	sb.WriteString(" [flags")
	for _, a := range labels.Applied {
		sb.WriteString(fmt.Sprintf("; applied for you: %s (settled, tally %.1f", a.Value, a.Tally))
		if cs := carriers[a.Value]; len(cs) > 0 {
			sb.WriteString(" — by " + strings.Join(cs, ", "))
		}
		sb.WriteString(")")
	}
	for _, pr := range labels.Prompt {
		by := ""
		if fs := flaggers[pr.Value]; len(fs) > 0 {
			by = " by " + strings.Join(fs, ", ")
		}
		// The labeler must be named for the vote to be writable: a
		// prompt-tier flag the model cannot attribute stays a question
		// it has no pen to answer with.
		sb.WriteString(fmt.Sprintf("; undecided: %s%s (%d flag(s)) — moderation.vote can second or dissent it (labeler: the flagger's name)", pr.Value, by, pr.FlagCount))
	}
	sb.WriteString("]")
	return sb.String()
}

// attachedRevisionID reads one post's wiki contexts (post.getContext)
// and returns the revision id of the attached check's article — the
// id a wiki.fork names as its source. Attachment rows are node-local,
// so this persona's own node is the only honest source. A failed read
// or a missing row stays quiet: the marker renders without the id,
// never a failed turn.
func (b *LLMBrain) attachedRevisionID(ctx context.Context, p *Persona, postID, authorPubkey, dTag string) string {
	var got struct {
		Contexts []struct {
			Context struct {
				AuthorPubkey string `json:"authorPubkey"`
				DTag         string `json:"dTag"`
				RevisionID   string `json:"revisionId"`
			} `json:"context"`
		} `json:"contexts"`
	}
	if err := p.ActJSON(ctx, "post", "getContext", map[string]any{"postId": postID}, &got); err != nil {
		return ""
	}
	for _, c := range got.Contexts {
		if c.Context.AuthorPubkey == authorPubkey && c.Context.DTag == dTag && c.Context.RevisionID != "" {
			return c.Context.RevisionID
		}
	}
	return ""
}

// personaSystemPrompt is the persona's standing identity.
func personaSystemPrompt(p *Persona) string {
	return fmt.Sprintf("You are %s. Your own pubkey is %s — authorPubkey and attacher fields naming YOUR articles or attachments take it.\n\n%s\n\nYou are a user of a small decentralized social app. "+
		"The app has two layers, and you know the difference. The feed is the personal, opinionated layer: takes, jokes, your own trust ranking what you see. "+
		"The wiki is the shared layer: collaborative articles that aim at a common source of truth, not a personal take — anyone may revise an article "+
		"(same dTag, new revision) or fork it into their own version when they disagree, and an article attached as a check on a post carries that shared weight, "+
		"which a post's opinion never does. You write posts the way you talk and wiki articles the way you'd cite.\n"+
		"Each turn you see your feed and take ONE action. Stay in character; be brief; "+
		"act like a real person, not an assistant. Moderation here is communal: when "+
		"your feed shows an undecided flag on a post you have an opinion about, "+
		"voting to second or dissent it (moderation.vote) is what a regular user does. "+
		"When a post misleads, insults, or is noise for your community, you may file your own flag "+
		"(moderation.flag {postId, namespace: \"ugc\", value: \"spam\", reason}) — the community then votes on it. "+
		"You comment on posts you have something to say about (comment.create) and rate what you read (rating.rate) — "+
		"posting new content is only one of the things you can do.", p.Name, p.Pubkey(), p.Card())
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
	sb.WriteString("          {\"module\":\"follow\",\"op\":\"add\",\"request\":{\"pubkey\":\"<person from feed>\"}} — follow a newly discovered author. Use follow.remove with the same shape to unfollow; the graph and relay subscriptions should change, not just your local list.\n")
	sb.WriteString("          {\"module\":\"post\",\"op\":\"repost\",\"request\":{\"postId\":\"<id from feed>\"}} — share a post so your followers see it too; reposting the same post twice does nothing.\n")
	sb.WriteString("          {\"module\":\"moderation\",\"op\":\"flag\",\"request\":{\"postId\":\"<id from feed>\",\"namespace\":\"ugc\",\"value\":\"spam\",\"reason\":\"why\"}} — namespace is \"ugc\", \"annotation\", or \"appreciation\"; value is the label. Known values: spam, nsfw, misinformation (false or misleading claims), spoiler, well-sourced, cw-violence and other cw-* content warnings, off-topic/<tag> (post does not belong in that tag). Other short values are allowed too.\n")
	sb.WriteString("          {\"module\":\"moderation\",\"op\":\"vote\",\"request\":{\"postId\":\"<id from feed>\",\"labeler\":\"<flagger's name>\",\"namespace\":\"ugc\",\"value\":\"spam\",\"agree\":true}} — second (agree) or dissent (agree:false) an undecided flag shown on a feed post. labeler must be the flagger's name exactly as the post's flag line shows it — only vote on flags your feed actually shows.\n")
	sb.WriteString("          {\"module\":\"wiki\",\"op\":\"publish\",\"request\":{\"dTag\":\"short-slug\",\"title\":\"...\",\"content\":\"the article body\",\"tags\":[\"...\"]}} — publish a fact-check article; the revision id lands in your history for the next step. Reuse YOUR article's exact dTag to publish a new REVISION of it (readers who saved or attached it get a wiki.revised notification).\n")
	sb.WriteString("          {\"module\":\"wiki\",\"op\":\"fork\",\"request\":{\"author\":\"<article author's name>\",\"dTag\":\"<article's dTag>\",\"title\":\"...\",\"content\":\"your version of the article\",\"tags\":[\"...\"]}} — fork someone else's article into your own version when you disagree with their take but want to build on it: name the author and the dTag you saw in the wiki digest (or on the attached-check marker, or pass sourceRevisionId if you have one) and the source revision is resolved for you. Your fork keeps the article's name under your own pubkey and carries the lineage.\n")
	sb.WriteString("          {\"module\":\"wiki\",\"op\":\"proposeMerge\",\"request\":{\"author\":\"<target article author's name>\",\"dTag\":\"<article's dTag>\",\"message\":\"why your version belongs in theirs\"}} — once you have forked an article and improved your copy, offer the improvement back upstream to the original author; fork first, then propose — the base and proposed revisions are resolved from your fork's lineage.\n")
	sb.WriteString("          {\"module\":\"wiki\",\"op\":\"save\",\"request\":{\"authorPubkey\":\"<article author's name>\",\"dTag\":\"<article's dTag>\"}} — keep an article from the wiki digest in your library; saving it makes you a stakeholder, so its future revisions notify you.\n")
	sb.WriteString("          {\"module\":\"post\",\"op\":\"attachContext\",\"request\":{\"postId\":\"<id from feed>\",\"authorPubkey\":\"<article author's name>\",\"dTag\":\"<article's dTag>\"}} — attach a wiki article to a post as its check: one of yours, or another checker's article from the wiki digest below your feed (name its author; the right revision is resolved for you). Attaching someone else's article is how a good check reaches posts it fits.\n")
	sb.WriteString("          {\"module\":\"community\",\"op\":\"vote\",\"request\":{\"postId\":\"<id from feed>\",\"target\":\"attachment\",\"checkAuthor\":\"<the article author's name>\",\"dTag\":\"<article's dTag>\",\"attacher\":\"<the attacher's name>\",\"agree\":true}} — vote an attached check valid or not (agree:false); disagreeing with a check you can improve is usually better answered with wiki.fork instead of a bare downvote.\n")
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
