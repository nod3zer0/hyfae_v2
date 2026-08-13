package rendezvous

import (
	"fmt"
	"strconv"
	"time"

	"github.com/nbd-wtf/go-nostr"
)

// Wantlist (Archive Mode): on-demand historical retrieval — thread backfill, profile
// scroll-bottom, and historical tag search. Ephemeral by design (no relay storage
// burden, self-healing if missed): if nobody happens to be listening when a want is
// broadcast, the requester just tries again later. See
// features/09-Data-Routing-Sync-Architecture.md's Tier 2 spec, which this generalizes
// from single-event lookup to three query types.
const (
	KindWantEvent        = 21000
	KindWantRefsResponse = 21001

	WantTTL = 300 * time.Second

	// maxRefsPerResponse is a required amplification-protection cap, not a tuning
	// knob: without it, a malicious or buggy fulfiller could return an enormous ref
	// list and trigger an equally large burst of follow-up individual "event" wants
	// from the requester. Enforced both when building a response (the well-behaved
	// path) and when parsing one (defense in depth — never trust a remote peer's cap
	// compliance).
	maxRefsPerResponse = 50
)

// WantType discriminates the three query shapes carried under kind 21000.
type WantType string

const (
	WantTypeEvent       WantType = "event"
	WantTypeAuthorRange WantType = "author-range"
	WantTypeTagRange    WantType = "tag-range"

	// WantTypeDTag requests revisions of a parameterized-replaceable event addressed by
	// (kind, d-tag) rather than by a specific event_id or author's created_at window —
	// used by pkg/wiki to fetch a NIP-54 (kind 30818) wiki article revision a peer
	// doesn't have locally yet. Unlike the three Kind-1-only types above, this one
	// carries its own Kind, since "kind 1" isn't a meaningful default here.
	WantTypeDTag WantType = "d-tag"
)

// WantQuery is the parsed form of a kind-21000 event, regardless of which of the four
// types it is — only the fields relevant to Type are populated.
type WantQuery struct {
	Type WantType

	// Kind is the target event's kind. Implicitly 1 (a plain post) for the three
	// original types; explicit and required for WantTypeDTag, which can address any
	// parameterized-replaceable kind.
	Kind int

	EventID string // WantTypeEvent: the specific missing event_id
	Author  string // WantTypeAuthorRange: the author pubkey; WantTypeDTag: optional author scoping
	Tag     string // WantTypeTagRange: the tag value (without leading '#')
	DTag    string // WantTypeDTag: the d-tag identifying the parameterized-replaceable event

	Since int64 // WantTypeAuthorRange/WantTypeTagRange: 0 = open-ended
	Until int64 // WantTypeAuthorRange/WantTypeTagRange: 0 = open-ended

	Mode string // "full" | "refs" — range types only; WantTypeEvent always answers in full

	TTL int64

	AuthorPub string // the want event's signer (parse only)
	WantID    string // the want event's own id, for correlating a refs-response (parse only)
}

// BuildWantEvent creates a kind-21000 want for one specific missing event — e.g. a
// reply/quote references an event_id not stored locally, and normal backfill didn't
// find it (commonly because it's been deleted or aged out of every relay's retention).
func BuildWantEvent(eventID string) nostr.Event {
	return nostr.Event{
		Kind:      KindWantEvent,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"want", string(WantTypeEvent), eventID},
			{"ttl", ttlTag()},
		},
	}
}

// BuildWantAuthorRange creates a kind-21000 want for one author's posts in a
// created_at window — e.g. scrolling to the bottom of their profile timeline. until=0
// means open-ended ("everything newer than since"). mode must be "full" or "refs";
// callers are responsible for the width/size threshold that requires "refs" (see
// features/09-Data-Routing-Sync-Architecture.md and the plan's §2).
func BuildWantAuthorRange(author string, since, until int64, mode string) nostr.Event {
	return nostr.Event{
		Kind:      KindWantEvent,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"want", string(WantTypeAuthorRange), author, strconv.FormatInt(since, 10), untilTag(until)},
			{"mode", mode},
			{"ttl", ttlTag()},
		},
	}
}

// BuildWantTagRange creates a kind-21000 want for a hashtag's posts in a created_at
// window — historical `#t` tag search. Always mode:"refs" per the design (tag ranges
// can span many unrelated authors' posts, so an unbounded full-content response isn't
// safe to offer at all). Tag param order is (until, since) to match "scrolling
// backward through history from the newest boundary," the natural direction for this
// specific UI trigger — deliberately different from author-range's (since, until),
// which is a forward gap-fill.
func BuildWantTagRange(tag string, since, until int64) nostr.Event {
	return nostr.Event{
		Kind:      KindWantEvent,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"want", string(WantTypeTagRange), "t", tag, untilTag(until), strconv.FormatInt(since, 10)},
			{"mode", "refs"},
			{"ttl", ttlTag()},
		},
	}
}

// BuildWantDTag creates a kind-21000 want for a revision of a parameterized-replaceable
// event addressed by (kind, d-tag) — e.g. a NIP-54 wiki article. author == "" broadcasts
// "does anyone have any revision of this d-tag"; author != "" targets one specific
// author's revision (used when a fork/defer edge references a revision not fetched
// locally yet).
func BuildWantDTag(dTag, author string, kind int) nostr.Event {
	return nostr.Event{
		Kind:      KindWantEvent,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"want", string(WantTypeDTag), strconv.Itoa(kind), dTag, author},
			{"ttl", ttlTag()},
		},
	}
}

func ttlTag() string {
	return strconv.FormatInt(int64(WantTTL.Seconds()), 10)
}

func untilTag(until int64) string {
	if until <= 0 {
		return ""
	}
	return strconv.FormatInt(until, 10)
}

// ParseWantQuery extracts a WantQuery from a kind-21000 event, dispatching on the
// "want" tag's type discriminator.
func ParseWantQuery(ev *nostr.Event) (*WantQuery, error) {
	if ev.Kind != KindWantEvent {
		return nil, fmt.Errorf("expected kind %d, got %d", KindWantEvent, ev.Kind)
	}

	q := &WantQuery{AuthorPub: ev.PubKey, WantID: ev.ID}

	for _, tag := range ev.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "want":
			if len(tag) < 2 {
				continue
			}
			q.Type = WantType(tag[1])
			switch q.Type {
			case WantTypeEvent:
				if len(tag) >= 3 {
					q.EventID = tag[2]
				}
			case WantTypeAuthorRange:
				if len(tag) >= 5 {
					q.Author = tag[2]
					q.Since, _ = strconv.ParseInt(tag[3], 10, 64)
					q.Until, _ = strconv.ParseInt(tag[4], 10, 64)
				}
			case WantTypeTagRange:
				// ["want", "tag-range", "t", "<tag>", "<until>", "<since>"]
				if len(tag) >= 6 && tag[2] == "t" {
					q.Tag = tag[3]
					q.Until, _ = strconv.ParseInt(tag[4], 10, 64)
					q.Since, _ = strconv.ParseInt(tag[5], 10, 64)
				}
			case WantTypeDTag:
				// ["want", "d-tag", "<kind>", "<d-tag>", "<author-or-empty>"]
				if len(tag) >= 4 {
					q.Kind, _ = strconv.Atoi(tag[2])
					q.DTag = tag[3]
					if len(tag) >= 5 {
						q.Author = tag[4]
					}
				}
			}
		case "mode":
			q.Mode = tag[1]
		case "ttl":
			q.TTL, _ = strconv.ParseInt(tag[1], 10, 64)
		}
	}

	switch q.Type {
	case WantTypeEvent:
		if q.EventID == "" {
			return nil, fmt.Errorf("want:event missing event_id")
		}
	case WantTypeAuthorRange:
		if q.Author == "" {
			return nil, fmt.Errorf("want:author-range missing author")
		}
	case WantTypeTagRange:
		if q.Tag == "" {
			return nil, fmt.Errorf("want:tag-range missing tag")
		}
	case WantTypeDTag:
		if q.DTag == "" {
			return nil, fmt.Errorf("want:d-tag missing d-tag")
		}
		if q.Kind == 0 {
			return nil, fmt.Errorf("want:d-tag missing kind")
		}
	default:
		return nil, fmt.Errorf("unknown or missing want type: %q", q.Type)
	}

	return q, nil
}

// Key returns a stable identifier for deduping/caching this want, independent of the
// want event's own id (which differs on every rebroadcast of a logically identical
// request) — used as wantlist_cache's primary key.
func (q *WantQuery) Key() string {
	switch q.Type {
	case WantTypeEvent:
		return "event:" + q.EventID
	case WantTypeAuthorRange:
		return fmt.Sprintf("author-range:%s:%d:%d", q.Author, q.Since, q.Until)
	case WantTypeTagRange:
		return fmt.Sprintf("tag-range:%s:%d:%d", q.Tag, q.Since, q.Until)
	case WantTypeDTag:
		return fmt.Sprintf("d-tag:%d:%s:%s", q.Kind, q.DTag, q.Author)
	default:
		return "unknown:" + q.WantID
	}
}

// WantRef is one matched event referenced (not included in full) by a refs-mode
// response — the wantlist equivalent of a lightweight content pointer.
type WantRef struct {
	EventID   string
	CreatedAt int64
}

// WantRefsResponse is the parsed form of a kind-21001 event, published by a fulfiller
// answering a range want in "refs" mode instead of republishing full content.
type WantRefsResponse struct {
	WantEventID string // correlates to the original want's own event id
	Refs        []WantRef
	AuthorPub   string // responder (parse only)
}

// BuildWantRefsResponse creates a kind-21001 event. refs is truncated to
// maxRefsPerResponse (most-recent-first — callers should pass refs already sorted
// newest-first) rather than erroring, since a caller with more matches than the cap
// should just let the requester follow up with a narrower want for the remainder.
func BuildWantRefsResponse(wantEventID string, refs []WantRef) nostr.Event {
	if len(refs) > maxRefsPerResponse {
		refs = refs[:maxRefsPerResponse]
	}

	tags := nostr.Tags{
		{"e", wantEventID},
	}
	for _, r := range refs {
		tags = append(tags, nostr.Tag{"ref", r.EventID, strconv.FormatInt(r.CreatedAt, 10)})
	}

	return nostr.Event{
		Kind:      KindWantRefsResponse,
		CreatedAt: nostr.Now(),
		Tags:      tags,
	}
}

// ParseWantRefsResponse extracts a WantRefsResponse from a kind-21001 event, capping
// the ref count defensively even though a well-behaved fulfiller already capped it on
// send — never trust a remote peer's cap compliance.
func ParseWantRefsResponse(ev *nostr.Event) (*WantRefsResponse, error) {
	if ev.Kind != KindWantRefsResponse {
		return nil, fmt.Errorf("expected kind %d, got %d", KindWantRefsResponse, ev.Kind)
	}

	r := &WantRefsResponse{AuthorPub: ev.PubKey}

	for _, tag := range ev.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "e":
			r.WantEventID = tag[1]
		case "ref":
			if len(r.Refs) >= maxRefsPerResponse {
				continue
			}
			ref := WantRef{EventID: tag[1]}
			if len(tag) >= 3 {
				ref.CreatedAt, _ = strconv.ParseInt(tag[2], 10, 64)
			}
			r.Refs = append(r.Refs, ref)
		}
	}

	if r.WantEventID == "" {
		return nil, fmt.Errorf("want refs response missing e (correlation) tag")
	}

	return r, nil
}
