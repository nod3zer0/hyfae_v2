package rating

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// Implicit endorsement (spec Q1-Q9, mechanism A): a followed author's
// plain NIP-18 repost or "+" NIP-25 reaction is treated as their
// (derived) rating of the target post — one bit of support; a "-"
// reaction is one bit of opposition; every other reaction content is
// noise we do not guess sentiment from (Q1). Derived rows are ordinary
// ratings rows with a source and source_event_id, so the existing
// recompute, community-average (mechanism B's free half) and history
// paths all work without modification.
//
// Scoping (Q3): only signal authors this node follows are derived from.
// The pump already restricts kinds 6/7 to the author-scoped REQ (engine
// ticket 03), so the membership check below is belt-and-braces for
// direct DeliverEvent calls (tests, future transports) rather than the
// primary gate.
//
// Trust semantics (Q2/Q3): an endorsement is a prediction of self's own
// quality verdicts. Each post both the endorser and self have judged
// contributes one (prediction, truth) pair; the endorser's derived
// trust in a tag starts at neutral 0.5 and moves toward the implicit
// cap (0.5 of the compass range) or toward 0 by how well their lean
// matches self's verdicts. Recompute fires on every derived write, on
// every retraction, and on self's own compass rating of a post someone
// else also judged (the truth changed under an existing prediction).
//
// Propagation (Q8): derived rows are local-only in detail — the self
// vector value they produce does ride the broadcast like any trust
// value, but the row itself never leaves this node; friends re-derive
// from the public kind:6/7 wire events themselves.

// Endorsement damping constants (spec Q3, tunable later in wot.Config):
// a derived row's axes carry these magnitudes, and mechanism-A trust is
// clamped to implicitTrustCap so no one becomes highly trusted on
// reposts alone.
const (
	implicitAgreement = 0.5  // support: +0.5, opposition: -0.5
	implicitQuality   = 0.75 // support: 0.75, opposition: 0.25
	implicitTrustCap  = 0.5  // ceiling on mechanism-A-derived trust
)

// KindRepost/KindReaction are the NIP-18/NIP-25 wire kinds (kept local
// rather than importing the post module, whose repost handler owns the
// post_reposts half of the same events; the post module owns kind:6's
// engagement counter, this module owns the endorsement derivation).
const (
	KindRepost   = 6
	KindReaction = 7
)

// endorsements returns the subscriptions this module adds on top of its
// base set: the implicit endorsement ingest (kinds 6/7) and the NIP-09
// retraction (kind 5). Kept in this file so the module's base
// subscription shape (rating/dispute/trust-share ingest) stays intact.
func (r *Rating) endorsements() []module.Subscription {
	return []module.Subscription{
		{
			Name: "endorsements",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindRepost, KindReaction}}
			},
			Handle: r.ingestEndorsement,
		},
		{
			Name: "deletions",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{nostr.KindDeletion}}
			},
			Handle: r.ingestDeletion,
		},
	}
}

// isGraphMember reports whether pub is connected to self's graph (spec
// Q3: self, follows, or a wot_peers entry). The FollowRepository leg
// reads the same ground truth the pump's author-scoped REQ does; the
// peer-matrix leg catches a peer whose trust-shares self received
// before (or without) following them — the ratings sub is
// stranger-legitimate, so a peer's endorsement can arrive over it even
// though the pump's authors sub never carried their kind:6/7.
func (st state) isGraphMember(ctx context.Context, pub string) bool {
	if pub == st.self {
		return true
	}
	if st.follows != nil {
		follows, err := st.follows.List(ctx, st.self)
		if err == nil {
			for _, f := range follows {
				if f == pub {
					return true
				}
			}
		}
	}
	if st.wotStore != nil {
		matrix, err := st.wotStore.LoadPeerMatrix(ctx)
		if err == nil {
			for _, tagTargets := range matrix {
				if _, ok := tagTargets[pub]; ok {
					return true
				}
			}
		}
	}
	return false
}

// ingestEndorsement derives a rating row from a kind:6/7 event. The
// author must be followed (Q3); the target must resolve to a held post
// or to the raw kind:1 embedded in the kind:6's content (Q9); the
// endorser is not the post's author (self-repost is noise); and an
// existing explicit compass rating by the endorser never gets
// overwritten (Q7's collapse rule). Idempotence is by (post, rater):
// Save's upsert re-writes the same row for a replayed event.
func (r *Rating) ingestEndorsement(ctx module.Context, evt *nostr.Event) error {
	st := r.snapshot()
	if st.ratings == nil || st.notes == nil {
		return nil // no store; nothing to derive into
	}

	if evt.PubKey != st.self && !st.isGraphMember(ctx, evt.PubKey) {
		return nil // Q3: only graph members' signals derive
	}

	post, ok := resolveEndorsementTarget(ctx, st, evt)
	if !ok {
		return nil
	}
	if post.Author.Node.Pubkey == evt.PubKey {
		return nil // self-repost: endorsing your own post is noise
	}

	// The lean: support reads +implicitAgreement agreement and
	// implicitQuality quality; opposition reads the negatives. A kind:6
	// repost is always support (NIP-18 has no negative wrapper).
	agreement := implicitAgreement
	quality := implicitQuality
	source := repository.RatingSourceRepost
	if evt.Kind == KindReaction {
		switch evt.Content {
		case "+", "":
			// support
		case "-":
			agreement, quality = -implicitAgreement, 1-implicitQuality
		default:
			return nil // emoji/arbitrary content: no sentiment guessing (Q1)
		}
		source = repository.RatingSourceReaction
	}

	// Q7's collapse rule: an explicit compass rating of the same post by
	// the same rater outranks any derived row — never overwrite it.
	if existing, err := st.ratings.Get(ctx, post.ID, evt.PubKey); err == nil {
		if existing.Source == repository.RatingSourceCompass {
			return nil
		}
		// Q6's guard discipline (the ratings-table created_at rule):
		// a replayed older endorsement event must not overwrite a newer
		// derived row — the row keys by (post, rater), so a kind:6 and a
		// later kind:7 from the same endorser collide, and whichever
		// arrives last would otherwise win regardless of which actually
		// happened last. On a same-second tie (Nostr timestamps are
		// second-granular; a reaction and a repost inside one second is
		// reachable without any clock games) the events' own ids break
		// it — lexicographic, the same deterministic pick the repo's
		// correlated-subquery queries use for tied rows — so the
		// outcome does not depend on relay delivery order.
		if int64(evt.CreatedAt) < existing.CreatedAt ||
			(int64(evt.CreatedAt) == existing.CreatedAt && evt.ID <= existing.SourceEventID) {
			return nil
		}
	}

	rt := repository.Rating{
		PostID:        post.ID,
		RaterPubkey:   evt.PubKey,
		AuthorPubkey:  post.Author.Node.Pubkey,
		Agreement:     agreement,
		Quality:       quality,
		CreatedAt:     int64(evt.CreatedAt),
		Source:        source,
		SourceEventID: evt.ID,
	}
	if err := st.ratings.Save(ctx, rt); err != nil {
		return fmt.Errorf("rating: save derived endorsement: %w", err)
	}

	// Mechanism A recompute, synchronously — the same discipline
	// handleRate's mutateMu block uses for its own recompute.
	return r.recomputeEndorserTrust(ctx, st, evt.PubKey)
}

// resolveEndorsementTarget finds the post an endorsement event points
// at: the e-tag's post when this node holds it, else the raw kind:1
// embedded in a kind:6's content (Q9 — a reposted original whose author
// we don't follow still arrives self-contained on the wire). Returns
// ok=false when nothing resolvable is pointed at; the caller drops the
// signal.
func resolveEndorsementTarget(ctx module.Context, st state, evt *nostr.Event) (network.Note, bool) {
	postTag := evt.Tags.Find("e")
	if len(postTag) < 2 {
		return network.Note{}, false
	}
	if post, err := st.notes.Get(ctx, postTag[1]); err == nil {
		return post, true
	}
	if evt.Kind == KindRepost {
		// The embedded original: parse and materialize it so tag
		// attribution and the community average both have something real
		// to work with, exactly as if the original had arrived on its
		// own. The saved note carries the embedded event's own tags,
		// author, and a Raw re-marshal — not the original JSON bytes,
		// but still valid, verifiable wire bytes for the same reason the
		// post module's noteFromEvent documents: a nostr signature is
		// computed over the structured fields, not any particular JSON
		// byte layout.
		var embedded nostr.Event
		if err := json.Unmarshal([]byte(evt.Content), &embedded); err != nil {
			return network.Note{}, false
		}
		if embedded.Kind != 1 /* kind:1 post, the only NIP-18-repostable kind */ || embedded.ID != postTag[1] {
			return network.Note{}, false
		}
		note := network.NoteFromEvent(embedded)
		if err := ctx.Store.Notes().Save(ctx, note); err != nil {
			return network.Note{}, false
		}
		return note, true
	}
	return network.Note{}, false
}

// recomputeEndorserTrust recomputes the endorser's mechanism-A trust in
// every tag their judgements touch, from the alignment material. With
// no doubly-judged posts in a tag, the endorser is left untouched
// (unknown) there — unconnected bots get nothing (Q3).
func (r *Rating) recomputeEndorserTrust(ctx context.Context, st state, endorser string) error {
	tags, err := tagsTouchedBy(ctx, st, endorser)
	if err != nil {
		return err
	}
	return r.recomputeEndorserTrustTags(ctx, st, endorser, tags)
}

// recomputeEndorserTrustTags is recomputeEndorserTrust over an explicit
// tag set — the deletion path passes the retracted row's tags (gathered
// before the row vanishes, since tagsTouchedBy reads them off exactly
// those rows).
func (r *Rating) recomputeEndorserTrustTags(ctx context.Context, st state, endorser string, tags []string) error {
	for _, tag := range tags {
		pairs, err := st.ratings.EndorserAlignmentForTag(ctx, endorser, st.self, tag)
		if err != nil {
			return fmt.Errorf("rating: endorser alignment for tag %q: %w", tag, err)
		}
		if len(pairs) == 0 {
			// No alignment material left — every derived row the
			// endorser's tag trust was computed from is gone (NIP-09
			// retraction, or the only posts were evicted). The derived
			// trust must not linger as a fossil: zero-mass evidence is
			// honest absence (SetSelf prunes it, so the endorser reads
			// as unknown again — and an always-opposed floor is exactly
			// the cap-limited [0, cap] lean of the live path below).
			if err := r.applyTrust(ctx, st, tag, endorser, wot.Evidence{}); err != nil {
				return fmt.Errorf("rating: clear endorser trust for tag %q: %w", tag, err)
			}
			continue
		}
		lean := alignmentScore(pairs)
		// Clamp to the implicit cap (Q3): mechanism A alone can never
		// push past half the compass range. (Interim form — ticket 06
		// retires the clamp once the cap provably falls out of the
		// evidence machinery.) One alignment pair is one unit of
		// testimony (sources.md §2: implicit endorsement, same mass).
		if lean > implicitTrustCap {
			lean = implicitTrustCap
		}
		if err := r.applyTrust(ctx, st, tag, endorser, wot.FromLean(lean, float64(len(pairs)))); err != nil {
			return fmt.Errorf("rating: apply endorser trust for tag %q: %w", tag, err)
		}
	}
	return nil
}

// alignmentScore maps the (prediction, truth) pairs onto one trust
// score: the fraction of the endorser's leans that matched self's
// quality verdicts (above/below 0.5), scaled into [0,1]. An endorser
// whose leans always match self's verdicts reads 1.0 (clamped to the
// cap by the caller); always-opposed reads 0.
func alignmentScore(pairs []repository.EndorserAlignment) float64 {
	if len(pairs) == 0 {
		return 0
	}
	var matched float64
	for _, p := range pairs {
		selfVerdict := 2*p.SelfQuality - 1 // -1..1
		if p.EndorserAgreement*selfVerdict > 0 {
			matched++
		}
	}
	return matched / float64(len(pairs))
}

// tagsTouchedBy lists every tag carried by any post endorser has rated.
func tagsTouchedBy(ctx context.Context, st state, endorser string) ([]string, error) {
	history, err := st.ratings.ListByRater(ctx, endorser, "", 500)
	if err != nil {
		return nil, fmt.Errorf("rating: list endorser history: %w", err)
	}
	seen := make(map[string]struct{}, len(history))
	var tags []string
	for _, item := range history {
		for _, tag := range item.Tags {
			if _, dup := seen[tag]; !dup {
				seen[tag] = struct{}{}
				tags = append(tags, tag)
			}
		}
	}
	return tags, nil
}

// ingestDeletion retracts the derived row whose wire event a NIP-09
// kind:5 deletion references (spec Q6), then recomputes the endorser's
// trust — the retracted signal must stop counting. A deletion from
// anyone other than the original event's author is honored all the
// same: a NIP-09 deletion event is signed by its author, and what it
// deletes is identified by e-tags naming target event ids, so the
// signature we verify here is the deleter's, not the target author's.
// Honoring only well-formed deletions from the endorsing author would
// require a lookup we cannot do here (the wire event whose rating row
// it would retract is gone), so the check is: the deletion's e-tags
// name at least one derived row we hold.
func (r *Rating) ingestDeletion(ctx module.Context, evt *nostr.Event) error {
	st := r.snapshot()
	if st.ratings == nil {
		return nil
	}

	// Gather the affected tags before deleting: tagsTouchedBy reads
	// them off exactly the rows being retracted.
	retractedTags := map[string]struct{}{}
	retracted := false
	for _, tag := range evt.Tags {
		if len(tag) < 2 || tag[0] != "e" {
			continue
		}
		// A NIP-09 deletion may name multiple targets; retract each
		// derived row it names.
		derived, err := st.ratings.GetBySourceEvent(ctx, tag[1])
		if err != nil {
			continue // not a derived row we hold; nothing to retract
		}
		if derived.RaterPubkey != evt.PubKey {
			// Only the signal's own author can retract it (the delete
			// names their event; anything else is not theirs to delete).
			continue
		}
		// The row's tags: same join the history read uses.
		history, err := st.ratings.ListByRater(ctx, evt.PubKey, "", 500)
		if err == nil {
			for _, item := range history {
				if item.PostID == derived.PostID {
					for _, t := range item.Tags {
						retractedTags[t] = struct{}{}
					}
				}
			}
		}
		if _, err := st.ratings.DeleteBySourceEvent(ctx, tag[1]); err != nil {
			return fmt.Errorf("rating: retract derived row: %w", err)
		}
		retracted = true
	}
	if !retracted {
		return nil
	}
	tags := make([]string, 0, len(retractedTags))
	for tag := range retractedTags {
		tags = append(tags, tag)
	}
	return r.recomputeEndorserTrustTags(ctx, st, evt.PubKey, tags)
}

// recomputeAfterOwnRating is the mechanism-A maintenance hook handleRate
// calls after self's own compass rating lands: every endorser whose
// derived row sits on the same post has a (prediction, truth) pair
// whose truth just changed, so their derived trust needs the same
// recompute the endorsement path itself runs. Only derived-row raters
// (ListRatersOfPost filters to source repost/reaction): a compass
// rater's trust comes from AverageQualityForAuthorTag aggregation, and
// running the alignment formula over them would overwrite compass-built
// trust with a capped score — mechanism A never touches what mechanism
// A did not build. Errors are swallowed by design: this is a post-write
// maintenance pass, not a user-facing operation — one rater's failed
// recompute must not fail the whole rating op that triggered it.
func (r *Rating) recomputeAfterOwnRating(ctx context.Context, postID string) {
	st := r.snapshot()
	if st.ratings == nil {
		return
	}
	raters, err := st.ratings.ListRatersOfPost(ctx, postID, st.self)
	if err != nil || len(raters) == 0 {
		return
	}
	for _, rater := range raters {
		if err := r.recomputeEndorserTrust(ctx, st, rater); err != nil {
			return // logged upstream by handleRate's caller policy: swallow, the rating itself already succeeded
		}
	}
}
