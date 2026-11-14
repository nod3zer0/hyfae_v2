package post

import (
	"context"
	"fmt"
	"time"

	"encoding/json"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// EditionFetchTimeout bounds the on-demand network pass behind
// post.editions (i18n ticket 05): a slow relay must not hold the
// switcher hostage. Exported and var-typed so the bounded-failure test
// shrinks it rather than sleeping real seconds (the
// RedeliveryCooldown/EmbedBackfillCadence convention).
var EditionFetchTimeout = 5 * time.Second

// maxEditionFetch bounds the per-member network query's result cap:
// one group's sibling editions, not a relay's whole #e history for a
// popular original.
const maxEditionFetch = 50

// EditionsRequest asks for the language-edition group of one post
// (i18n ticket 04): the original plus every edition of it, and
// editions-of-editions reached transitively, over held notes only.
type EditionsRequest struct {
	ID string `json:"id"`
}

// EditionSummary is one group member in EditionsResponse: the note's
// id, its declared language, its author, and when it was published —
// plus the engagement the group's merged counts (ticket 06 scope 5)
// sum over: each member's own repost count and rating summary.
// Ratings, replies and reposts belong to the post, not the
// translation, so the card sums these across the group rather than
// showing whichever edition the viewer happens to read.
type EditionSummary struct {
	ID        string `json:"id"`
	Lang      string `json:"lang"`
	Author    string `json:"author"`
	Content   string `json:"content"`
	Timestamp int64  `json:"timestamp"`
	// RepostCount is the number of distinct reposters this node has
	// seen repost THIS member (the per-edition count the sum runs
	// over; a member nobody reposted is 0, not absent).
	RepostCount int `json:"repostCount"`
	// NumRaters/AvgQuality/AvgAgreement are this member's own rating
	// summary, same shape and same zero-means-unrated rule as
	// PostWithEngagement. The merged card sums NumRaters and
	// averages the quality means weighted by raters; zero raters
	// across the whole group renders no badge, not a lying zero.
	NumRaters    int     `json:"numRaters"`
	AvgQuality   float64 `json:"avgQuality"`
	AvgAgreement float64 `json:"avgAgreement"`
	// WeightedQuality / WeightedRaters are the viewer-specific
	// confidence-weighted projection (subjective-logic ticket 15),
	// the same pair the engagement surface carries: crowd mean and
	// viewer projection are two named answers. Absent when no trust
	// store is configured.
	WeightedQuality *float64 `json:"weightedQuality,omitempty"`
	WeightedRaters  *int     `json:"weightedRaters,omitempty"`
}

// EditionsResponse lists the group, oldest first, so the caller does
// not have to sort. An unknown id answers empty rather than an error
// (every absence is empty, the module op contract); a post with no
// editions answers just itself.
type EditionsResponse struct {
	Editions []EditionSummary `json:"editions"`
}

// handleEditions is the group read over the repository's
// connected-component walk, plus ticket 05's on-demand network pass:
// one #e query per held member (bounded by the timeout, the result
// cap, and the group's own size) asks the relays for siblings this
// node never received, ingests what comes back, and re-reads the
// group so the answer is one query over the merged set. On any
// failure — no network host, unreachable relays, a timeout — the
// held-only answer stands: a slow relay must not make the switcher
// show nothing, and an incomplete group shows the languages it
// actually has, never a promised third button.
func (p *Post) handleEditions(ctx context.Context, req EditionsRequest) (EditionsResponse, error) {
	notes, err := p.notes.EditionGroup(ctx, req.ID)
	if err != nil {
		return EditionsResponse{}, err
	}

	// The network pass (ticket 05 scope 4): only when there is a group
	// to widen and a network host to ask. Historical mode + bootstrap
	// fallback is the relay plan, now seeded with relay hints from
	// note_origins (ticket 08 made the pump's SeenOn observation
	// survive into storage — the refinement ticket 05 recorded as a
	// deviation is the plan's own hint rung, live): the sibling
	// edition is most likely on a relay that carried the original.
	if len(notes) > 0 && p.conn != nil {
		// The pass runs under its own budget and the op answers the
		// moment either side wins: ConnectionManager.Query takes no
		// context, so a relay that never answers cannot be cancelled
		// mid-flight - it can only be outrun. The orphaned goroutine
		// finishes its (bounded, per-query defaultWSSTimeout) round
		// trip and its stores are idempotent upserts, so a sibling
		// landing after the answer shows up on the next editions
		// read - the honest degrade, never a hang.
		done := make(chan int, 1)
		go func() {
			done <- p.fetchEditionSiblings(ctx, notes)
		}()
		select {
		case fetched := <-done:
			if fetched > 0 {
				if reread, err := p.notes.EditionGroup(ctx, req.ID); err == nil {
					notes = reread
				}
			}
		case <-time.After(EditionFetchTimeout):
			// The budget is spent; the held-only answer stands.
		}
	}

	// The engagement batch (ticket 06 scope 5): one repost-count and
	// one rating-summary lookup for the whole group, so the merged
	// counts a grouped card renders are the real sum over members,
	// not the card's own feed row alone. The module's own repos are
	// the single computation of these numbers — attachEngagement's
	// lookups, without the feed's PostWithEngagement wrapper.
	ids := make([]string, len(notes))
	for i, n := range notes {
		ids[i] = n.ID
	}
	repostCounts := map[string]int{}
	if p.reposts != nil {
		repostCounts, err = p.reposts.CountForPosts(ctx, ids)
		if err != nil {
			return EditionsResponse{}, fmt.Errorf("post: count group reposts: %w", err)
		}
	}
	ratingSummaries := map[string]repository.RatingSummary{}
	if p.ratings != nil {
		ratingSummaries, err = p.ratings.SummaryForPosts(ctx, ids)
		if err != nil {
			return EditionsResponse{}, fmt.Errorf("post: load group rating summaries: %w", err)
		}
	}
	// Subjective-logic ticket 15: one engine per group read, the
	// engagement batch's own shape — a failed rehydrate degrades the
	// weighted fields to absent, never the group listing itself.
	var engine *wot.WoTEngine
	if p.wotStore != nil {
		if rehydrated, rerr := wot.Rehydrate(ctx, p.wotStore); rerr == nil {
			engine = rehydrated
		}
	}

	out := make([]EditionSummary, 0, len(notes))
	for _, n := range notes {
		summary := EditionSummary{
			ID:           n.ID,
			Lang:         n.Lang,
			Author:       n.Author.Node.Pubkey,
			Content:      n.Content,
			Timestamp:    n.Timestamp.Unix(),
			RepostCount:  repostCounts[n.ID], // missing key reads as 0
			NumRaters:    0,
			AvgQuality:   0,
			AvgAgreement: 0,
		}
		if s, ok := ratingSummaries[n.ID]; ok {
			summary.NumRaters = s.NumRaters
			summary.AvgQuality = s.AvgQuality
			summary.AvgAgreement = s.AvgAgreement
			// Subjective-logic ticket 15: the viewer's projection
			// beside the crowd mean, the engagement walk's own shape —
			// the post's own tags are the topic, one engine per group
			// read.
			if engine != nil && p.ratings != nil {
				if rows, err := p.ratings.RatingsForPost(ctx, n.ID); err == nil {
					if proj := projectQuality(rows, engine, n.Tags, n.Author.Node.Pubkey); proj.Qualified {
						weighted := proj.P
						raters := proj.Raters
						summary.WeightedQuality = &weighted
						summary.WeightedRaters = &raters
					}
				}
			}
		}
		out = append(out, summary)
	}
	return EditionsResponse{Editions: out}, nil
}

// fetchEditionSiblings runs the bounded network pass: one #e query
// per held group member, under one shared timeout, results ingested
// through the module's own event→note conversion (the subscription
// path's normalization, so a fetched sibling is bit-identical to a
// subscribed one). Returns how many notes were stored. Every failure
// is silence — the caller's held-only answer stands — per the op
// contract: a network miss is an absence, not an error the UI must
// handle.
func (p *Post) fetchEditionSiblings(ctx context.Context, group []network.Note) int {
	fetchCtx, cancel := context.WithTimeout(ctx, EditionFetchTimeout)
	defer cancel()

	stored := 0
	for _, member := range group {
		// The relay plan's own hint rung (ticket 05 scope 3, made real
		// by ticket 08): the sibling edition is most likely on a relay
		// that carried the original, and note_origins holds exactly
		// that observation (the pump records it from Note.SeenOn).
		// GetHistoricalRelays consults hints first; empty origins — a
		// locally-created original, or storage from before the table
		// existed — degrade to the fallback plan below, unchanged.
		hints, err := p.notes.OriginsFor(ctx, member.ID)
		if err != nil {
			hints = nil // a failed read is the pre-ticket plan, not a failed op
		}
		notes, err := p.conn.Query(network.Filter{
			Kinds:     []int{Kind},
			TagValues: map[string][]string{"e": {member.ID}},
			Mode:      network.QueryHistorical,
			// The cost-of-a-miss reasoning (ticket scope 3): a
			// bootstrap query for a miss is one bounded REQ; the cost
			// of never asking is never finding a stranger's
			// translation, which is the entire point of the ticket.
			FallbackToBootstrap: true,
			RelayHints:          hints,
			Limit:               maxEditionFetch,
		})
		if err != nil {
			continue // one member's failed fan-in never fails the op
		}
		if fetchCtx.Err() != nil {
			break // the shared budget is spent; what landed stands
		}
		for _, n := range notes {
			if n.Kind != Kind || len(n.Raw) == 0 {
				continue
			}
			var evt nostr.Event
			if err := json.Unmarshal(n.Raw, &evt); err != nil {
				continue // not a wire event we can re-derive; skip
			}
			note := noteFromEvent(evt)
			if note.ID == member.ID {
				continue // the relay echoing the member itself
			}
			if err := p.notes.Save(fetchCtx, note); err != nil {
				continue // a blocked tag is the standing verdict; anything else degrades to held-only
			}
			stored++
			// The edge, when the fetched sibling points at a member
			// we hold: the same rule the subscription path applies —
			// persist only when the target is held, "not held yet" is
			// not an error. Every i18n e tag walks, not just the
			// first (the EditionPointsAt multi-original promise).
			for _, tag := range evt.Tags {
				if !network.IsEditionTag(tag) {
					continue
				}
				if _, err := p.notes.Get(fetchCtx, tag[1]); err == nil {
					_ = p.notes.SaveEdition(fetchCtx, evt.ID, tag[1])
				}
			}
		}
	}
	return stored
}
