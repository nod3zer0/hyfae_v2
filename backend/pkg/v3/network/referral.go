package network

import (
	"sort"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Referral (kind 21007) is the want-list's answer when the answer is not
// "I have it" but "I know where to look": a peer asked who holds an
// author, this node holds nothing for them, and it says what the last
// kind-10002 it stored for that author claimed.
//
// That is the whole protocol value of the kind. Today a want-list misses
// in silence — the discovery phase answers with ids, so a peer that holds
// nothing has nothing to say (fulfiller.go's "nothing-new" decline) — while
// every node sits on exactly the location knowledge that miss needs:
// peers' advertised lists. A miss becoming a hint is what turns the
// want-list into the gossip directory the design keeps promising: "does
// anyone know where X publishes?" answered by the trusted neighbourhood in
// one relay round instead of a bootstrap sweep.
//
// It is deliberately not a Have. A Have is a promise of bytes, and folding
// "I don't hold this" into it recreates the ambiguity Bitswap had to split
// back into HAVE/DONT_HAVE; it would also give the hint no budget of its
// own and no parser that could refuse a malformed one. The shape mirrors
// the peer plane's NotHeldError.Suggest (directfetch.go) — author,
// relays, when we saw it, how long that is worth — so a referral from a
// relay-plane peer and a suggestion from a direct peer feed the same
// targeting code.
//
// A referral grants nothing and proves nothing on its own. It carries the
// stamp of the list it came from so the receiver can age it (SeenAt +
// TTL), and acting on it costs one query whose result still has to verify.
// The worst a lying peer can do with it is spend our bandwidth on a relay
// that does not answer, which is why the caps are small and the trust gate
// is on the answer rather than on the content.
type Referral struct {
	// From is the referring peer, stamped from the note author on parse.
	From string `json:"from"`
	// Request is the discovery handle this answers, so a hint lands against
	// the want that earned it and not on some later ask for the same author.
	Request string `json:"request"`
	// Author is whose location this is: one author per referral, because
	// freshness is per-author knowledge and a hint we cannot age is a hint
	// we cannot use.
	Author string `json:"author"`
	// Relays are where the author was last seen publishing, already capped
	// at BudgetReferralsPerWant and sorted, so two honest referrers of the
	// same list emit byte-identical hints.
	Relays []string `json:"relays"`
	// SeenAt is the kind-10002's own edition stamp — when the AUTHOR said
	// this, not when we happened to store it. Zero is rejected at parse:
	// an unageable hint is the one shape of this message that cannot be
	// checked by the receiver, so it may not exist on the wire.
	SeenAt time.Time `json:"seen_at"`
	// TTLSeconds is how long past SeenAt the referrer asks the receiver to
	// trust this. The receiver takes the shorter of this and its own
	// ReferralFreshnessFloor: a peer advertising a year is not granted a
	// year of our gullibility.
	TTLSeconds int64 `json:"ttl"`
}

// ToNote encodes the referral as a publishable note authored by the
// referrer, whose pubkey also fills From.
func (r Referral) ToNote(author social.Contact) Note {
	r.From = author.Node.Pubkey
	return eventNote(author, KindReferral, r)
}

func (r *Referral) stampFrom(pubkey string) { r.From = pubkey }

// ParseReferral decodes a referral, rejecting the shapes a receiver could
// not act on or could not check: no request to attach it to, no author it
// describes, no relay named, or no stamp to age it against. From comes from
// the note author, never from the payload — a referral claiming to come from
// a better-known peer than the one that signed it is a forgery, and the
// signature check upstream is what says so.
func ParseReferral(note Note) (Referral, bool) {
	return parseEvent[Referral](note, KindReferral, func(r Referral) bool {
		return r.Request != "" && r.Author != "" && len(r.Relays) > 0 &&
			!r.SeenAt.IsZero() && r.TTLSeconds > 0
	})
}

// referrable reports whether a want is the kind a referral can answer: it
// names authors whose location a responder might know, and is not one of the
// wants another host hook already owns (a name-search is answered by that
// peer's nodes table, a d-tag want by the wiki store — a hint about where to
// read would contradict an answer the peer is in a position to give).
//
// A want naming specific ids as well as authors counts: the question is still
// "whose bytes are these and where do they publish", which is the question a
// relay list answers. A want with no author at all has nobody to place, so it
// gets the silence it always got.
func (w WantList) referrable() bool {
	return w.Query == "" && w.DTag == "" && len(w.Authors) > 0
}

// trustableAt reports whether the hint is still worth a query as of now:
// inside its own TTL, inside our floor, and not stamped in the future by
// more than the clock skew a relay can produce. The last clause is the
// one a hostile peer drives: SeenAt is their claim, and an unbounded one
// makes a referral eternal.
func (r Referral) trustableAt(now time.Time) bool {
	ttl := referralTTL(r.TTLSeconds)
	age := now.Sub(r.SeenAt)
	if age < 0 {
		return age >= -referralClockSkew
	}
	return age <= ttl
}

// referralTTL is the wire TTL clipped to what this node is willing to
// believe, so the floor in budgets.go stays the ceiling however generous
// the referrer claims to be.
func referralTTL(wireSeconds int64) time.Duration {
	ttl := time.Duration(wireSeconds) * time.Second
	if ttl > ReferralFreshnessFloor {
		return ReferralFreshnessFloor
	}
	return ttl
}

// referralClockSkew is how far ahead of now a referrer's own stamp may run
// and still be believed. A minute: enough for two nodes whose clocks
// disagree, far short of the "seen_at = year 3000" referral that would
// otherwise never expire.
const referralClockSkew = time.Minute

// newReferral builds the answer to one author-shaped want from what the
// node's directory said about that author. Relays are deduped, sorted and
// capped here rather than at the emission site, so every caller — and every
// future one — emits the same canonical hint for the same knowledge.
//
// ok is false when nothing survives: no relays named, or a list too old to
// refer on. Callers report that as silence, and it is the same silence a
// peer that knows nothing produces.
func newReferral(request, author string, relays []string, seenAt time.Time, now time.Time) (Referral, bool) {
	kept := make([]string, 0, len(relays))
	seen := make(map[string]struct{}, len(relays))
	for _, id := range relays {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		kept = append(kept, id)
	}
	if len(kept) > BudgetReferralsPerWant {
		kept = kept[:BudgetReferralsPerWant]
	}
	if author == "" || len(kept) == 0 || seenAt.IsZero() {
		return Referral{}, false
	}
	age := now.Sub(seenAt)
	if age < -referralClockSkew || age > ReferralFreshnessFloor {
		return Referral{}, false
	}
	sort.Strings(kept)
	return Referral{
		Request:    request,
		Author:     author,
		Relays:     kept,
		SeenAt:     seenAt.UTC().Truncate(time.Second),
		TTLSeconds: int64(ReferralFreshnessFloor / time.Second),
	}, true
}

// referralLedger is the responder's memory of the hints it has already
// given, keyed by (asked, about whom).
//
// It exists because a want-list is not asked once. Backfill re-asks an
// unfilled gap under a fresh handle every sweep, so per-handle suppression —
// what the discovery phase gets from delta-suppression — cannot see a
// re-ask at all, and an author-shaped want is precisely the one that stays
// unfilled: that is why it keeps being asked. Without this ledger a single
// unresolved author turns a peer's patience into a standing referral every
// two minutes, forever.
//
// The key is the requester, not the want: peer A's re-ask is dampened,
// peer B's first ask is answered, because B is a different audience and
// silencing B is not a saving, it is a lost referral.
type referralLedger struct {
	answered map[referralKey]time.Time
	// order is the FIFO eviction order, so the bound is enforced against
	// the oldest answers rather than by dropping new ones.
	order []referralKey
}

// referralKey is one (asker, author) pair: the gap a referral answered.
type referralKey struct {
	requester string
	author    string
}

// claim reports whether this node may answer (asker, author) now, recording
// the answer when it does. ttl is the discovery phase's own AnswerTTL: the
// hint rides the timer the rest of the coordination memory already keeps,
// because "one answer per window" means the same window here as it does for
// a served fetch.
//
// Memory is bounded by maxAnswered, the same ceiling the fetch-phase
// suppression uses — one number for "how much coordination history this node
// keeps", not two that can drift.
func (l *referralLedger) claim(requester, author string, now time.Time, ttl time.Duration) bool {
	if l.answered == nil {
		l.answered = make(map[referralKey]time.Time)
	}
	key := referralKey{requester: requester, author: author}
	if at, seen := l.answered[key]; seen && now.Sub(at) < ttl {
		return false
	}
	l.answered[key] = now
	l.order = append(l.order, key)
	if len(l.order) > maxAnswered {
		drop := l.order[0]
		l.order = l.order[1:]
		delete(l.answered, drop)
	}
	return true
}

// prune drops answers old enough that a re-ask would be answered again —
// the same pass that ages the fetch-phase memory, run from the
// fulfiller's Loop.
func (l *referralLedger) prune(now time.Time, ttl time.Duration) {
	for key, at := range l.answered {
		if now.Sub(at) >= ttl {
			delete(l.answered, key)
		}
	}
	// The eviction order is rebuilt from what survived rather than pruned
	// entry by entry: it exists only to bound memory, and a stale key in it
	// costs one slot and nothing else.
	alive := make([]referralKey, 0, len(l.answered))
	for key := range l.answered {
		alive = append(alive, key)
	}
	sort.Slice(alive, func(i, j int) bool {
		return l.answered[alive[i]].Before(l.answered[alive[j]])
	})
	l.order = alive
}
