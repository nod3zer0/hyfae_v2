package topic

import (
	"context"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// Interest-gated auto topic signals (network-pooling ticket 03): the
// relay-kind atlas's per-tag top relays published as kind:30002 editions,
// through the exact same publishEdition seam a manual signal rides — so
// the interest that gates publication is PUBLIC BY CONSTRUCTION: only
// tags this node has itself posted under (observed through its own-posts
// subscription) are ever auto-signaled. The atlas is never bulk-published,
// a stranger's tags never reach the wire from this node, and every gate
// below exists so a relay never receives data nobody is interested in.

const (
	// maxAutoSignaledTags caps how many tags carry live auto-editions.
	// Ten, the same handful-scale as the interest picker a fresh node
	// sees; beyond it, the least-recently-posted tag's edition is not
	// refreshed (its stored edition goes stale and the replaceable
	// coordinate lets it lapse).
	maxAutoSignaledTags = 10
)

// AutoSignalCadence bounds how often the Run worker considers an
// auto-edition per tag: one per day at most, and only when the tag's
// top-relay set actually changed (the change gate reads this node's own
// live edition). A var (the WatermarkCadence rule) so tests shrink it
// before the engine is constructed.
var AutoSignalCadence = 24 * time.Hour

// autoSignalTick runs one pass of the auto-signal gates. Called from Run's
// cadence loop; exposed as a method so the cadence itself stays the only
// untestable part.
func (t *Topic) autoSignalTick(ctx context.Context) {
	st := t.snapshot()
	enabled := t.autoEnabled
	self := st.self
	if !enabled {
		return
	}

	// Candidates: the tags of this node's own posts, most recently posted
	// first, capped. The interest set is bounded by what the node posts —
	// a tag never publicly used can never reach it.
	t.autoMu.Lock()
	candidates := make([]interestCandidate, 0, len(t.autoInterest))
	for tag, last := range t.autoInterest {
		candidates = append(candidates, interestCandidate{tag: tag, last: last})
	}
	t.autoMu.Unlock()
	if len(candidates) == 0 {
		return
	}
	sortCandidates(candidates)

	now := time.Now()
	for i, c := range candidates {
		if i >= maxAutoSignaledTags {
			break // cardinality cap: the tail is not interesting enough to signal
		}

		// The atlas's own answer for the tag — decayed top relays
		// (network-pooling ticket 07), at most BudgetTagRelays of them.
		relays := t.snapshotTopRelays(c.tag)
		if len(relays) == 0 {
			continue
		}

		// Change + cadence gates read this node's own live edition: an
		// unchanged relay set republishes nothing, and a changed set may
		// only leave once per AutoSignalCadence (the manual signal op
		// shares the edition, so a manual re-signal resets the cadence
		// honestly — one edition per node per tag, whichever way it came).
		t.mu.Lock()
		current := t.sig[self][c.tag]
		t.mu.Unlock()
		if sameRelaySet(current.relays, relays) {
			continue
		}
		if current.updatedAt != 0 && now.Unix()-current.updatedAt < int64(AutoSignalCadence.Seconds()) {
			continue
		}

		if _, err := t.publishEdition(ctx, c.tag, func([]string) []string {
			return relays
		}); err != nil {
			// Best-effort like every Run leg: a failed publish retries
			// next cadence, nothing is lost — the atlas is still here.
			continue
		}
	}
}

// ingestOwnPost records the tags of one of this node's own kind:1 posts —
// the interest gate's whole evidence. Posted tags are already public (the
// post is on the wire); the auto-edition for such a tag discloses nothing
// the post did not.
func (t *Topic) ingestOwnPost(_ module.Context, evt *nostr.Event) error {
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "t" {
			if topic := normalizeTag(tag[1]); topic != "" {
				t.autoMu.Lock()
				t.autoInterest[topic] = time.Now()
				t.autoMu.Unlock()
			}
		}
	}
	return nil
}

// snapshotTopRelays reads the atlas's decayed top relays for tag from the
// host view; nil view (module-test setups without the host) reads empty.
func (t *Topic) snapshotTopRelays(tag string) []string {
	st := t.snapshot()
	if st.view == nil {
		return nil
	}
	relays := st.view.RelaysByTagActivity(tag, network.BudgetTagRelays)
	out := make([]string, 0, len(relays))
	for _, r := range relays {
		out = append(out, r.ID)
	}
	return out
}

// sameRelaySet compares two editions' relay sets unordered — the change
// gate's equality.
func sameRelaySet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]struct{}, len(a))
	for _, r := range a {
		seen[r] = struct{}{}
	}
	for _, r := range b {
		if _, ok := seen[r]; !ok {
			return false
		}
	}
	return true
}

// sortCandidates orders interest candidates most-recently-posted first,
// ties by tag for determinism — the same discipline every plan list
// carries. An insertion sort: the set is bounded by the node's own tag
// vocabulary, single digits in practice.
func sortCandidates(rows []interestCandidate) {
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0; j-- {
			a, b := rows[j-1], rows[j]
			if a.last.After(b.last) || (a.last.Equal(b.last) && a.tag < b.tag) {
				break
			}
			rows[j-1], rows[j] = rows[j], rows[j-1]
		}
	}
}

// interestCandidate is one tag's interest evidence: when this node last
// posted under it.
type interestCandidate struct {
	tag  string
	last time.Time
}

// Run is the auto-signal cadence worker (network-pooling ticket 03): one
// pass of the gates per AutoSignalCadence, disabled entirely (the default)
// until the autoSignals op opts in. Every pass is best-effort — a failed
// publish retries next cadence and nothing is lost — and a disabled or
// empty-interest node costs exactly one ticker and an early return.
func (t *Topic) Run(ctx context.Context) error {
	ticker := time.NewTicker(AutoSignalCadence)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			t.autoSignalTick(ctx)
		}
	}
}

// AutoSignalsRequest is the quiet-mode switch's payload.
type AutoSignalsRequest struct {
	Enabled bool `json:"enabled"`
}

// AutoSignalsResponse confirms the switch's state.
type AutoSignalsResponse struct {
	Enabled bool `json:"enabled"`
}

// handleAutoSignals is the topic.autoSignals op: the explicit opt-in for
// interest-gated auto-editions (the spec's open question 1, answered
// conservatively — off until the user says otherwise, because publishing
// tag routing advice is a disclosure even when the tag itself is already
// public).
func (t *Topic) handleAutoSignals(_ context.Context, req AutoSignalsRequest) (AutoSignalsResponse, error) {
	t.mu.Lock()
	t.autoEnabled = req.Enabled
	t.mu.Unlock()
	return AutoSignalsResponse{Enabled: req.Enabled}, nil
}
