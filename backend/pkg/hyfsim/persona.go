package hyfsim

import (
	"context"
	"encoding/json"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Persona is one simulated user: a name, the identity it signs with,
// its engine, its store, and the small live state the driver keeps
// between turns (rolling memory, follow graph handle for seeding).
type Persona struct {
	Name string

	identity *identity.Identity
	eng      *engine.Engine
	store    *sqlstore.SQLStore
	follows  *social.FollowGraph

	// card is the persona's system-prompt material (traits, stances),
	// fixed at config load.
	card string

	// memory is the persona's rolling event memory — bounded, appended
	// by the driver after each turn, and persisted with the run state
	// so a resumed run continues with its history intact.
	memory []string

	// lastAction summarizes the persona's previous turn for the next
	// prompt (empty before the first turn).
	lastAction string
}

// Pubkey is the persona's identity on the wire.
func (p *Persona) Pubkey() string { return p.identity.Signer.Pubkey() }

// Mnemonic is the persona's persisted identity material — the resume
// path stores it in the run's identity file; the run state never holds
// private keys in any other form.
func (p *Persona) Mnemonic() string { return p.identity.Mnemonic }

// Engine exposes the persona's engine for read paths (snapshots, MCP
// tools). Write paths go through Act so the event log sees them all.
func (p *Persona) Engine() *engine.Engine { return p.eng }

// Store exposes the persona's store for read-only inspection (metrics,
// snapshots) and the seeded state the driver writes before turn one.
func (p *Persona) Store() *sqlstore.SQLStore { return p.store }

// Follows exposes the follow graph handle for seed-time edge writes —
// the same graph the relayhost sibling handed the modules.
func (p *Persona) Follows() *social.FollowGraph { return p.follows }

// Card is the persona's prompt card.
func (p *Persona) Card() string { return p.card }

// Memory returns a copy of the persona's rolling memory.
func (p *Persona) Memory() []string {
	out := make([]string, len(p.memory))
	copy(out, p.memory)
	return out
}

// Remember appends one memory entry, bounded to memoryLimit entries
// (oldest dropped) — the persona prompt carries the recent past, not
// the whole run.
func (p *Persona) Remember(entry string) {
	p.memory = append(p.memory, entry)
	if len(p.memory) > memoryLimit {
		p.memory = p.memory[len(p.memory)-memoryLimit:]
	}
}

// LastAction is what the persona did on its previous turn.
func (p *Persona) LastAction() string { return p.lastAction }

// SetLastAction records the turn summary for the next prompt.
func (p *Persona) SetLastAction(s string) { p.lastAction = s }

// memoryLimit bounds the rolling memory a persona prompt carries.
const memoryLimit = 30

// Act dispatches one op through the persona's engine — the single
// write path every simulated action takes, so the event log can wrap
// it and nothing bypasses engine.Handle.
func (p *Persona) Act(ctx context.Context, moduleID, operation string, payload []byte) ([]byte, error) {
	return p.eng.Handle(ctx, moduleID, operation, payload)
}

// ActJSON is Act with marshaling: req may be any JSON-marshalable value
// (nil for no payload), resp (if non-nil) is unmarshaled into.
func (p *Persona) ActJSON(ctx context.Context, moduleID, operation string, req, resp any) error {
	var payload []byte
	if req != nil {
		b, err := json.Marshal(req)
		if err != nil {
			return fmt.Errorf("hyfsim: marshal %s.%s request: %w", moduleID, operation, err)
		}
		payload = b
	}
	out, err := p.Act(ctx, moduleID, operation, payload)
	if err != nil {
		return err
	}
	if resp != nil && len(out) > 0 {
		if err := json.Unmarshal(out, resp); err != nil {
			return fmt.Errorf("hyfsim: unmarshal %s.%s response: %w", moduleID, operation, err)
		}
	}
	return nil
}

// close tears the persona down: engine first (Shutdown drains workers
// and in-flight calls), then the store. Called by World.Shutdown in
// reverse order; idempotent by engine.Shutdown's own contract, and the
// store close is guarded by the engine being the only concurrent user.
func (p *Persona) close() {
	_ = p.eng.Shutdown(context.Background())
	_ = p.store.Close()
}

// strongestTag returns the persona's strongest interest tag: the modal
// tag over their own rating history — the tags of the posts they chose
// to engage with, the same history the composed feed's stance model
// learns from — falling back to the modal tag over their own posts,
// "" when the persona has neither yet. Ties break alphabetically so
// the same store always composes the same feed. A failed read is no
// tag, never a failed turn: the viewport falls back to the default
// recency feed.
func (p *Persona) strongestTag(ctx context.Context) string {
	counts := map[string]int{}
	rated, err := p.store.Ratings().ListByRater(ctx, p.Pubkey(), "", 1000)
	switch {
	case err == nil && len(rated) > 0:
		for _, r := range rated {
			for _, tag := range r.Tags {
				counts[tag]++
			}
		}
	default:
		// No ratings to learn from (or the read failed): what the
		// persona posts about is the remaining interest signal.
		notes, err := p.store.Notes().ListByAuthor(ctx, p.Pubkey())
		if err != nil {
			return ""
		}
		for _, n := range notes {
			if n.Kind != 1 {
				continue // a comment rides its root's tags; interests are posts
			}
			for _, tag := range n.Tags {
				counts[tag]++
			}
		}
	}
	best, bestN := "", 0
	for tag, n := range counts {
		if n > bestN || (n == bestN && tag < best) {
			best, bestN = tag, n
		}
	}
	return best
}

// composedFeedRequest is the viewport's post.feed request (ADR 0033's
// measurement half): over the persona's strongest interest tag with
// rank params left at every default — the defaults are exactly what a
// run must exercise — or the bare recency feed when the persona has no
// tag history yet. The returned tag names what was composed ("" for
// the default feed) so the prompt header and the snapshot can say it.
func (p *Persona) composedFeedRequest(ctx context.Context, limit int) (map[string]any, string) {
	req := map[string]any{"limit": limit}
	tag := p.strongestTag(ctx)
	if tag == "" {
		return req, ""
	}
	req["tag"] = tag
	req["rank"] = map[string]any{}
	return req, tag
}
