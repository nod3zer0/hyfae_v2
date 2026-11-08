package hyfsim

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// attachedCheckEvidence is the attached article exactly as one viewer's feed
// rendered it. A hidden tier is evidence too: the feed still exposes the
// attachment's presence, while the viewer's own tally hides its verdict.
type attachedCheckEvidence struct {
	AuthorPubkey string `json:"authorPubkey"`
	DTag         string `json:"dTag"`
	Tier         string `json:"tier,omitempty"`
	RevisedAt    int64  `json:"revisedAt,omitempty"`
}

// moderationEvidence preserves the per-viewer verdict inputs available when a
// feed card was observed. In particular, it must not be reconstructed from the
// viewer's possibly different trust graph at report time.
type moderationEvidence struct {
	Applied []struct {
		Value string  `json:"value"`
		Tally float64 `json:"tally"`
	} `json:"applied"`
	Prompt []struct {
		Value     string `json:"value"`
		FlagCount int    `json:"flagCount"`
	} `json:"prompt"`
	Trusted []struct {
		Value          string  `json:"value"`
		LabelerPubkey string  `json:"labelerPubkey"`
		Weight        float64 `json:"weight"`
	} `json:"trusted"`
	Untrusted []struct {
		Value          string  `json:"value"`
		LabelerPubkey string  `json:"labelerPubkey"`
		Weight        float64 `json:"weight"`
	} `json:"untrusted"`
}

// feedEntryEvidence is one contemporaneous (post, viewer, observation) row.
// FeedTopIDs remains beside it for old-run and other report readers; new reach
// calculations require the matching row here rather than inferring evidence
// from the post's current state.
type feedEntryEvidence struct {
	PostID          string                 `json:"postId"`
	Blurred         bool                   `json:"blurred"`
	AttachedCheck   *attachedCheckEvidence `json:"attachedCheck,omitempty"`
	Moderation      *moderationEvidence    `json:"moderation,omitempty"`
	ModerationError string                 `json:"moderationError,omitempty"`
}

// captureFeedEntryEvidence supplements a feed card with the same per-viewer
// moderation verdict the brain renders. A failed verdict read is explicit and
// never turns into an empty (and therefore apparently negative) verdict.
func captureFeedEntryEvidence(ctx context.Context, p *Persona, postID string, blurred bool, check *attachedCheckEvidence) feedEntryEvidence {
	entry := feedEntryEvidence{PostID: postID, Blurred: blurred, AttachedCheck: check}
	var labels moderationEvidence
	if err := p.ActJSON(ctx, "moderation", "postLabels", map[string]any{"postId": postID}, &labels); err != nil {
		entry.ModerationError = err.Error()
	} else {
		entry.Moderation = &labels
	}
	return entry
}

// writeSnapshot captures the world at a turn boundary: per persona,
// the top feed page, a compact trust summary, and the unread
// notification backlog, written as one JSON file per snapshot under
// <runDir>/snapshots/. The morning report (and the overseer) read
// these to see drift over time, not just the end state.
func (d *Driver) writeSnapshot(ctx context.Context) error {
	dir := filepath.Join(d.world.RunDir(), "snapshots")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("hyfsim: create snapshots dir: %w", err)
	}

	type personaSnap struct {
		Name       string   `json:"name"`
		FeedTopIDs []string `json:"feedTopIds"`
		// FeedBlurredIDs names the feedTopIds whose cards this viewer's
		// walk renders blurred (an applied cw-*, ADR 0030) — the
		// honored-warning evidence over time. FeedEntries is the authoritative
		// per-impression record; old snapshots without it have no blur evidence.
		FeedBlurredIDs []string `json:"feedBlurredIds,omitempty"`
		// FeedEntries is non-nil (including an explicit empty array) in new
		// snapshots. A missing row for a legacy FeedTopIDs impression makes
		// that impression unmeasured; it is not evidence that no check existed.
		FeedEntries []feedEntryEvidence `json:"feedEntries"`
		// ComposedTag is the interest tag the feed page was composed
		// over (ADR 0033); absent means the default recency feed — the
		// persona had no tag history yet. FeedTopIds across personas
		// with the same ComposedTag are the byte-identical check.
		ComposedTag string             `json:"composedTag,omitempty"`
		TrustTop    map[string]float64 `json:"trustTop,omitempty"`
		// PeerTrust is the accepted trust-share material (ADR 0028):
		// what the persona's network rates whom. Nonzero senders and
		// targets is the observable that follow-edge propagation is
		// alive in the live world — trustTop (the self vector) cannot
		// distinguish "shares sent but refused" from "never sent".
		PeerTrust           *peerSummary `json:"peerTrust,omitempty"`
		NotificationBacklog int          `json:"notificationBacklog"`
		// MuteVersion is the persona's mute-list edition timestamp —
		// the report's monotonicity check reads the series across
		// snapshots.
		MuteVersion int64  `json:"muteVersion,omitempty"`
		LastAction  string `json:"lastAction"`
	}
	snap := struct {
		Turn     int64         `json:"turn"`
		Time     time.Time     `json:"time"`
		Personas []personaSnap `json:"personas"`
	}{Turn: d.turns.load(), Time: d.now()}

	for _, p := range d.world.Personas() {
		ps := personaSnap{Name: p.Name, LastAction: p.LastAction(), TrustTop: p.trustTop(10),
			FeedEntries: make([]feedEntryEvidence, 0)}
		if sum := p.peerTrustSummary(10); sum.Senders > 0 {
			ps.PeerTrust = &sum
		}

		var feed struct {
			Posts []struct {
				Note struct {
					ID string `json:"id"`
				} `json:"note"`
				Blurred      bool `json:"blurred"`
				AttachedCheck *struct {
					AuthorPubkey string `json:"authorPubkey"`
					DTag         string `json:"dTag"`
					Tier         string `json:"tier"`
					RevisedAt    int64  `json:"revisedAt"`
				} `json:"attachedCheck"`
			} `json:"posts"`
		}
		// The composed viewport (ADR 0033): the snapshot reads the same
		// composed tag feed the persona's own observation reads, so
		// feedTopIds measures the builder's per-viewer output, not the
		// shared recency page every persona got in fame6.
		req, composedTag := p.composedFeedRequest(ctx, 10)
		ps.ComposedTag = composedTag
		if err := p.ActJSON(ctx, "post", "feed", req, &feed); err != nil {
			// The failed read is recorded in the event log (below) so
			// an empty feedTopIds in the snapshot is distinguishable
			// from a genuinely empty feed in the morning report.
			_ = d.log.Append(Event{Kind: EventObserve, Turn: snap.Turn, Persona: p.Name,
				Module: "post", Op: "feed", Err: err.Error(),
				Detail: mustJSON("snapshot feed read failed")})
		} else {
			for _, post := range feed.Posts {
				ps.FeedTopIDs = append(ps.FeedTopIDs, post.Note.ID)
				if post.Blurred {
					ps.FeedBlurredIDs = append(ps.FeedBlurredIDs, post.Note.ID)
				}
				var check *attachedCheckEvidence
				if post.AttachedCheck != nil {
					check = &attachedCheckEvidence{AuthorPubkey: post.AttachedCheck.AuthorPubkey,
						DTag: post.AttachedCheck.DTag, Tier: post.AttachedCheck.Tier,
						RevisedAt: post.AttachedCheck.RevisedAt}
				}
				ps.FeedEntries = append(ps.FeedEntries,
					captureFeedEntryEvidence(ctx, p, post.Note.ID, post.Blurred, check))
			}
			_ = d.log.Append(Event{Kind: EventObserve, Turn: snap.Turn, Persona: p.Name,
				Module: "post", Op: "feed",
				Detail: mustJSON(map[string]any{"snapshot": true, "posts": len(feed.Posts),
					"feedEntries": ps.FeedEntries})})
		}
		if n, err := p.Store().Notifications().List(ctx, p.Pubkey(), true, 1000); err == nil {
			ps.NotificationBacklog = len(n)
		}
		if v, err := p.Store().Mutes().Version(ctx, p.Pubkey()); err == nil {
			ps.MuteVersion = v
		}
		snap.Personas = append(snap.Personas, ps)
	}

	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return fmt.Errorf("hyfsim: encode snapshot: %w", err)
	}
	path := filepath.Join(dir, fmt.Sprintf("snapshot-%06d.json", snap.Turn))
	tmp := path + ".tmp"
	if err := writeSynced(tmp, data); err != nil {
		return fmt.Errorf("hyfsim: write snapshot: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("hyfsim: commit snapshot: %w", err)
	}
	// The coordination panels ride the same cadence (ticket 08): the morning
	// report and ticket 07's budget assertions read netstate.jsonl beside the
	// per-snapshot JSON files rather than inventing their own counting.
	if err := d.appendNetState(snap.Turn); err != nil {
		return err
	}
	_ = d.log.Append(Event{Kind: EventSnapshot, Turn: snap.Turn, Detail: mustJSON(path)})
	return nil
}

// writeSynced writes data to path and fsyncs it — the durability half
// of write-temp-then-rename. Without the sync, a machine crash can
// leave the rename visible while the file's contents are not.
func writeSynced(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// trustTop reads the persona's strongest trust entries from its own
// store's self vector — the materialized result of every rating the
// persona gave. A direct store read, not an engine call, because this
// is an observation of persisted state (the same store the engine
// writes), not a simulated action; there is no op that dumps the whole
// self vector, and inventing one for the harness would be the
// parallel-implementation smell this package exists to avoid.
func (p *Persona) trustTop(limit int) map[string]float64 {
	vec, err := p.store.WoT().LoadSelfVector(context.Background())
	if err != nil {
		return nil
	}
	// Collapse tag → peer → evidence into peer → best projected
	// probability (ADR 0039: the store holds testimony now, not the
	// scalar this snapshot was built to observe — P is that scalar).
	best := map[string]float64{}
	for _, byPeer := range vec {
		for peer, ev := range byPeer {
			if p := ev.P(); p > best[peer] {
				best[peer] = p
			}
		}
	}
	return topN(best, limit)
}

// peerSummary is the compact shape of a persona's peer matrix — the
// trust scores OTHERS hold, as delivered by ingested trust shares
// (ADR 0028). Senders counts who has gossiped to me, targets how many
// people those shares talk about, Top carries the strongest score per
// target. A matrix arrives only through accepted shares, so nonzero
// counts are direct evidence of follow-edge propagation in the run.
type peerSummary struct {
	Senders int                `json:"senders"`
	Targets int                `json:"targets"`
	Top     map[string]float64 `json:"top,omitempty"`
}

// peerTrustSummary reads the persona's peer matrix from its own
// store (the same direct-read rationale as trustTop: this is an
// observation of persisted state, and no engine op dumps the whole
// matrix). The self vector answers "whom did I rate"; this answers
// "whom does my network rate" — with ADR 0028 the two are different
// sets, and the second is what the sim exists to observe.
func (p *Persona) peerTrustSummary(limit int) peerSummary {
	matrix, err := p.store.WoT().LoadPeerMatrix(context.Background())
	if err != nil {
		return peerSummary{}
	}
	senders := map[string]struct{}{}
	best := map[string]float64{}
	for _, bySender := range matrix {
		for sender, byTarget := range bySender {
			senders[sender] = struct{}{}
			for target, ev := range byTarget {
				// Seen-aware max: a target peers only have NEGATIVE
				// trust in is precisely the echo-chamber evidence,
				// so it must survive (trustTop's plain > would drop
				// it against the map's 0 zero value).
				if p, ok := best[target]; !ok || ev.P() > p {
					best[target] = ev.P()
				}
			}
		}
	}
	return peerSummary{
		Senders: len(senders),
		Targets: len(best),
		Top:     topN(best, limit),
	}
}

// topN keeps the limit strongest entries (nil when empty, so
// omitempty drops absent trust from artifacts instead of dressing a
// zero up as an answer).
func topN(best map[string]float64, limit int) map[string]float64 {
	if len(best) == 0 {
		return nil
	}
	if len(best) <= limit {
		return best
	}
	type kv struct {
		k string
		v float64
	}
	flat := make([]kv, 0, len(best))
	for k, v := range best {
		flat = append(flat, kv{k, v})
	}
	sort.Slice(flat, func(i, j int) bool { return flat[i].v > flat[j].v })
	out := make(map[string]float64, limit)
	for _, e := range flat[:limit] {
		out[e.k] = e.v
	}
	return out
}
