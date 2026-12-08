package rating

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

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
// contributes one (prediction, truth) pair, massed by source (see the
// constants below); the matched fraction — reward-damped — is the lean
// of the endorser's derived trust in the tag, derived like any other
// evidence cell. Recompute fires on every derived write, on every
// retraction, on every ingested rating that completes a new pair, and
// on self's own compass rating of a post someone else also judged (the
// truth changed under an existing prediction). The cell each recompute
// writes fuses this alignment slice with the compass slice (self's
// ratings of the endorser's own posts) by count addition, so neither
// mechanism erases the other.
//
// Propagation (Q8): derived rows are local-only in detail — the self
// vector value they produce does ride the broadcast like any trust
// value, but the row itself never leaves this node; friends re-derive
// from the public kind:6/7 wire events themselves.

// Endorsement evidence policy (ticket 06 — the implicitTrustCap clamp
// retired here): mechanism A now carries its anti-gaming intent in two
// explicit dials instead of a hidden clamp.
//
//   - implicitRewardSlope damps the REWARD half of the alignment lean:
//     above coin-flip prediction accuracy the lean grows at 1/5 slope,
//     so endorsement-built trust asymptotically tops out at
//     0.5 + 0.5·slope = 0.6 — modest standing, never "highly trusted
//     on reposts alone". The punishment half keeps full strength: a
//     consistently wrong predictor is honest information of the
//     ordinary kind, and the cheapness of the signal does not excuse
//     it. The old cap hard-clamped the lean at exactly neutral 0.5 —
//     flattening even a perfect predictor to "certainly neutral" while
//     their certainty grew without bound; the audit's claim that the
//     cap "falls out of u" was refuted in sources.md §4.4 (P's
//     asymptote is the lean, not the mass), so the ceiling has to live
//     in the lean mapping, not in hope.
//   - implicitPairMass vs implicitCompassPairMass carry the mass
//     asymmetry: a repost or reaction is one cheap click (scrap mass
//     per prediction pair), a stated compass judgement is a full unit
//     like any explicit rating (sources.md §2). One compass rating an
//     endorser gives outweighs four reposts, and a whole repost season
//     converges only slowly. Ticket 08's forgetting (Eq 16.8, p.294)
//     adds an independent bound on sustained accumulation when it
//     lands.
const (
	implicitAgreement       = 0.5  // support: +0.5, opposition: -0.5
	implicitQuality         = 0.75 // support: 0.75, opposition: 0.25
	implicitPairMass        = 0.25 // per derived (repost/reaction) alignment pair
	implicitCompassPairMass = 1.0  // per stated (compass) alignment pair
	implicitRewardSlope     = 0.2  // reward-half slope; ceiling 0.5 + 0.5·slope = 0.6
	alignmentSurpriseBonus  = 0.5  // 6c bridge-agreement: max extra r-mass a surprising match earns (bounded: bonus × ≤0.5 history gap)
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
		cells, err := st.wotStore.LoadPeerCells(ctx)
		if err == nil {
			for _, cell := range cells {
				if cell.Sender == pub {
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
	if st.vouchingFrozen(ctx, evt.PubKey) {
		return nil // ADR 0041: an endorsement from a quarantined key endorses nothing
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
	return r.recomputeEndorserTrust(ctx, st, evt.PubKey, post.Tags)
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
// exactly the tags of the post that triggered it, from the alignment
// material. The scope is the triggering post's tags, never the
// endorser's whole history: a new (prediction, truth) row changes
// alignment material only under the tags that post carries, and
// mechanism B's compass slice moves only when that post is the
// endorser's own — an unscoped sweep would absolute-SET cells
// unconnected to the event, and a manual override in an unrelated tag
// is store-unbacked, so a zero-material rewrite there would silently
// erase it (the pair-completion guard narrows WHICH recomputes run;
// this scope narrows WHAT each may write). With no doubly-judged posts
// in a passed tag, the endorser is left untouched (unknown) there —
// unconnected bots get nothing (Q3).
func (r *Rating) recomputeEndorserTrust(ctx context.Context, st state, endorser string, tags []string) error {
	now := Now()
	for _, tag := range tags {
		pairs, err := st.ratings.EndorserAlignmentForTag(ctx, endorser, st.self, tag)
		if err != nil {
			return fmt.Errorf("rating: endorser alignment for tag %q: %w", tag, err)
		}
		// The cell fuses BOTH mechanisms' evidence by count addition
		// (Thm 12.2, p.227): mechanism A's alignment slice plus
		// mechanism B's compass slice — self's own ratings of the
		// endorser's posts. Pre-ticket-06 each mechanism absolutely SET
		// the cell from its own ground truth alone, so whichever
		// recomputed last clobbered the other — with the cap gone,
		// endorsement volume could have erased compass-earned standing.
		// When both slices are empty the fused value is honest absence:
		// SetSelf prunes zero-mass evidence, so a fully retracted
		// fossil reads as unknown again rather than lingering (the
		// deletion path relies on exactly this). Ticket 08: both
		// slices decay per row to now before pooling — the recompute
		// must not re-materialize ancient testimony at full mass every
		// time it re-derives the cell.
		compass, err := st.ratings.QualityHistoryForAuthorTag(ctx, st.self, endorser, tag)
		if err != nil {
			return fmt.Errorf("rating: compass slice for tag %q: %w", tag, err)
		}
		ev := alignmentEvidence(pairs, now).Add(decayedQualityEvidence(compass, now))
		if err := r.applyTrust(ctx, st, tag, endorser, ev); err != nil {
			return fmt.Errorf("rating: apply endorser trust for tag %q: %w", tag, err)
		}
	}
	return nil
}

// alignmentEvidence maps the (prediction, truth) pairs onto mechanism-A
// evidence: each directional pair is a Bernoulli trial — matched when
// the endorser's lean and self's quality verdict land on the same side
// of neutral; a neutral side abstains rather than recording a mismatch.
// Trials are massed by source (stated compass judgements full, derived clicks
// scrap) and DECAYED from when the pair's newer half was committed
// (ticket 08: ancient predictions fade; the lean's match fraction is
// computed over the decayed weights, so a stale record shifts its
// certainty down, never its verdict), then the matched fraction is
// remapped full-strength below neutral and slope-damped above (see the
// policy constants), so the lean's asymptote tops out at
// 0.5 + 0.5·implicitRewardSlope and mass controls only how fast the
// opinion gets there.
func alignmentEvidence(pairs []repository.EndorserAlignment, now time.Time) wot.Evidence {
	var mass, matched float64
	for _, p := range pairs {
		pm, m := pairEvidenceAt(p, now)
		mass += pm
		matched += m
	}
	if mass == 0 {
		return wot.Evidence{}
	}
	lean := matched / mass
	if lean > 0.5 {
		lean = 0.5 + implicitRewardSlope*(lean-0.5)
	}
	// Unlike a compass quality, this lean is a remapped matched/total
	// trial statistic. Preserve every trial's mass across both outcomes:
	// an exactly balanced record is conflicting evidence, not abstention.
	// FromLean would discard the neutral half and eventually prune real
	// alignment testimony merely because it lacked directional confidence.
	//
	// The 6c bridge-agreement trust half: a match from an endorser whose
	// decayed matched-fraction in this tag is LOW is a surprise — the
	// reader disagreed with this endorser before, so this match is the
	// endorser stepping toward the reader's camp, and it earns a bounded
	// bonus of extra r-mass on top of the damped split (a long
	// disagreeing history still dominates: each pair's bonus is capped
	// by the history's own gap and the base mass scales with history
	// length). Reader-local by construction: the pair list is the
	// reader's own (endorser, tag) history, which the function already
	// receives; nothing global is read or written. The damped lean
	// mapping above is untouched — the surprise is additive, not a
	// replacement of the R/W split.
	if lean < 0.5 {
		bonus := alignmentSurpriseBonus * matched * (0.5 - lean)
		return wot.Evidence{R: lean*mass + bonus, W: (1-lean)*mass - bonus}
	}
	return wot.Evidence{R: lean * mass, W: (1 - lean) * mass}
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

	retractedTags := map[string]struct{}{}
	retracted := false
	etagCount := 0
	for _, tag := range evt.Tags {
		if len(tag) < 2 || tag[0] != "e" {
			continue
		}
		etagCount++
		if etagCount > 256 {
			break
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
		if _, err := st.ratings.DeleteBySourceEvent(ctx, tag[1]); err != nil {
			return fmt.Errorf("rating: retract derived row: %w", err)
		}
		retracted = true
		// The recompute's tag scope is the retracted post's tags, read
		// off the note (which the deletion leaves alone) rather than
		// the row that just vanished.
		if st.notes != nil {
			if note, err := st.notes.Get(ctx, derived.PostID); err == nil {
				for _, t := range note.Tags {
					retractedTags[t] = struct{}{}
				}
			}
		}
	}
	if !retracted {
		return nil
	}
	if !st.isGraphMember(ctx, evt.PubKey) {
		// Q3, symmetric with every other mechanism-A trigger: the row
		// retraction is honored for anyone (retracted signals must stop
		// counting), but an endorser outside the graph earns no cell
		// writes off the back of it.
		return nil
	}
	tags := make([]string, 0, len(retractedTags))
	for tag := range retractedTags {
		tags = append(tags, tag)
	}
	return r.recomputeEndorserTrust(ctx, st, evt.PubKey, tags)
}

// recomputeAfterOwnRating is the mechanism-A maintenance hook handleRate
// calls after self's own compass rating lands: every co-rater of that
// post now has a new (prediction, truth) pair whose truth half just
// became known, so their fused trust needs the same recompute the
// endorsement path runs. Ticket 06 widened the co-rater set to ALL
// sources (the old derived-only filter existed to stop the retired
// cap-clamped formula from overwriting compass-built trust; the fused
// write clobbers nothing, and a compass co-rater's stated judgement is
// exactly the full-mass alignment material mechanism A wants) — and
// gates each recompute to graph members, keeping Q3's "unconnected
// accounts earn nothing" true for the compass-pair path too. Errors
// are swallowed per-rater by design: this is a post-write maintenance
// pass, not a user-facing operation — one rater's failed recompute
// must neither fail the rating op that triggered it nor skip the
// remaining co-raters' maintenance.
func (r *Rating) recomputeAfterOwnRating(ctx context.Context, postID string, tags []string) {
	st := r.snapshot()
	if st.ratings == nil {
		return
	}
	raters, err := st.ratings.ListRatersOfPost(ctx, postID, st.self)
	if err != nil || len(raters) == 0 {
		return
	}
	for _, rater := range raters {
		if !st.isGraphMember(ctx, rater) {
			continue // Q3: unconnected accounts earn no standing here
		}
		_ = r.recomputeEndorserTrust(ctx, st, rater, tags) // swallowed per the doc comment — the rating itself already succeeded
	}
}
