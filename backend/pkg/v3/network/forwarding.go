package network

import (
	"time"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Post-notice forwarding family (notification-forwarding ticket): the
// wire kinds that let co-followers cover an author's new posts for peers
// who hold no standing connection to the author's relay. Lifetime split
// follows the family rule at the top of events.go:
//
//   - KindPresence is the family's single periodic emission: one
//     replaceable event per node listing the relays it currently holds
//     standing connections to. Every other member is static while the
//     forwarding relationship is unchanged and borrows its freshness from
//     the claimant's presence — a claim without a fresh presence is stale —
//     because republishing per-subject claims on a timer would burn any
//     per-sender emission tier for a forwarder serving many subjects.
//   - KindForwarderClaim is parameterized-replaceable per (signaler,
//     subject), published when the relationship starts and retracted
//     (Retracted edition at the same d-tag) when it ends.
//   - KindPostNotice is replaceable-latest per (forwarder, author) —
//     d-tag = subject author — so a burst of posts collapses into one
//     edition per pair.
//   - KindSubscriptionAck is stored parameterized-replaceable coordination
//     (d-tag = subject:subscriber), answered once per subscription want;
//     the freshness window, not the kind, carries liveness.
//
// Terminology note: the wire event is a *notice*. CONTEXT.md's Notifier is
// the strictly in-app alert surface and stays untouched by this family.

// Claim subject vocabulary. Three fixed strings, never free-form: the
// subject is a routing fact the covered-set gate matches against follow
// graphs, tag interests and thread roots, and an open vocabulary would
// make that matching unauditable.
const (
	ClaimSubjectAuthor = "author"
	ClaimSubjectTag    = "tag"
	ClaimSubjectThread = "thread"
)

// ValidClaimSubject reports whether s is one of the fixed subject types.
func ValidClaimSubject(s string) bool {
	switch s {
	case ClaimSubjectAuthor, ClaimSubjectTag, ClaimSubjectThread:
		return true
	default:
		return false
	}
}

// ClaimDTag is a forwarder claim's replaceable coordinate: one live
// edition per (signaler, subject).
func ClaimDTag(subjectType, subjectID string) string {
	return subjectType + ":" + subjectID
}

// Presence says "I, From, currently hold standing connections to these
// relays." It is the honesty anchor of the whole family: a forwarder
// claim is only adopted while its claimant's presence is fresh AND names
// a relay inside the claimed subject's outbox set, because a node can only
// forward what it is connected to see.
type Presence struct {
	From   string   `json:"from"`   // sender pubkey (from the note author on parse)
	Relays []string `json:"relays"` // relay IDs the node holds standing connections to
}

// ToNote encodes presence as a publishable note authored by the sender.
func (p Presence) ToNote(author social.Contact) Note {
	p.From = author.Node.Pubkey
	return eventNote(author, KindPresence, p)
}

func (p *Presence) stampFrom(pubkey string) { p.From = pubkey }

// ParsePresence decodes presence from a note, returning false if the note
// is not one or lists no relays (an empty presence could never pass the
// claim cross-check, so it is rejected at the wire rather than stored to
// age out). From is taken from the note author, not the payload.
func ParsePresence(note Note) (Presence, bool) {
	return parseEvent[Presence](note, KindPresence, func(p Presence) bool {
		return len(p.Relays) > 0
	})
}

// ForwarderClaim says "I, From, hold a standing connection serving Subject
// and will forward its post notices to co-followers whose subscription
// wants I have acked." Published when the relationship starts, retracted
// when it ends; never republished on a timer (see the family comment).
type ForwarderClaim struct {
	From        string `json:"from"`         // claimant pubkey (from the note author on parse)
	SubjectType string `json:"subject_type"` // one of the fixed ClaimSubject* strings
	SubjectID   string `json:"subject_id"`   // author pubkey / tag / thread root event ID
	// Retracted supersedes the claim at the same d-tag with "this
	// relationship ended" — the WantList.Retracted discipline: the
	// retracted edition is valid on Retracted alone and carries no other
	// meaning.
	Retracted bool `json:"retracted,omitempty"`
}

// ToNote encodes the claim as a publishable note, filling the
// parameterized-replaceable d-tag from the subject so one live edition per
// (signaler, subject) exists.
func (c ForwarderClaim) ToNote(author social.Contact) Note {
	c.From = author.Node.Pubkey
	note := eventNote(author, KindForwarderClaim, c)
	note.DTag = ClaimDTag(c.SubjectType, c.SubjectID)
	return note
}

func (c *ForwarderClaim) stampFrom(pubkey string) { c.From = pubkey }

// ParseForwarderClaim decodes a claim from a note, returning false if the
// note is not one or names no valid subject. A retracted edition passes on
// Retracted alone — that is the supersede mechanism, and rejecting it
// would leave the stale claim answering forever.
func ParseForwarderClaim(note Note) (ForwarderClaim, bool) {
	return parseEvent[ForwarderClaim](note, KindForwarderClaim, func(c ForwarderClaim) bool {
		if c.Retracted {
			return true
		}
		return ValidClaimSubject(c.SubjectType) && c.SubjectID != ""
	})
}

// PostNotice is the forwarder's "author A posted something new" hint. It
// carries a pointer, never content: the subscriber resolves the referenced
// post from the author's relay on demand (the expensive part is holding
// standing connections, not downloading from a relay you already touch).
// Replaceable-latest per (forwarder, author) — d-tag = Author — so a burst
// of posts collapses into one edition and the watermark (kind 30006) is
// the completeness net for anything missed between editions.
type PostNotice struct {
	From        string    `json:"from"`      // forwarder pubkey (from the note author on parse)
	Author      string    `json:"author"`    // subject author whose new post this announces
	PostID      string    `json:"post_id"`   // latest post the forwarder holds for Author
	NoteKind    int       `json:"note_kind"` // the post's own kind hint (1 post, 1111 comment, ...)
	Tags        []string  `json:"tags"`      // the post's topic tags, so tag-subscription wants match without fetching
	PublishedAt time.Time `json:"published_at,omitempty"`
	// RootID is the thread root the announced post replies into (the
	// post's own ReplyTo.Root), when it is a reply at all. It exists so
	// a thread-subscription want — RefEvents=[rootId] — can match the
	// notice: WantList.Match resolves references through the note's
	// ReplyTo, which ToNote projects both onto the wire (#e tag, the one
	// reference shape a relay can filter a notice on, since the notice's
	// author is the forwarder and an author-filtered REQ cannot name it)
	// and onto the note's ReplyTo, where the matcher reads it. Optional:
	// a top-level post's notice carries no root and matches no thread
	// want, exactly as the post itself matches none.
	RootID string `json:"root_id,omitempty"`
}

// ToNote encodes the notice as a publishable note authored by the
// forwarder, d-tag = subject author so editions collapse per pair. The
// thread root, when present, rides both the #e tag (relay-side filtering)
// and the note's ReplyTo (peer-side WantList matching); the topic tags
// ride as t-tags for the same reason — a notice's subject lives in its
// payload coordinates, never in its author, so the filterable projection
// is what lets a want find it.
func (n PostNotice) ToNote(author social.Contact) Note {
	n.From = author.Node.Pubkey
	note := eventNote(author, KindPostNotice, n)
	note.DTag = n.Author
	for _, tag := range n.Tags {
		if tag != "" {
			note.ExtraTags = append(note.ExtraTags, nostr.Tag{"t", tag})
		}
	}
	if n.RootID != "" {
		note.ExtraTags = append(note.ExtraTags, nostr.Tag{"e", n.RootID})
		note.ReplyTo = &NoteRef{ID: n.RootID, Root: n.RootID}
	}
	// Tags ride the parsed field too, so the note this function returns
	// is what NoteFromEvent would rebuild from its own wire form — a
	// matcher must not care which side of the wire it is holding.
	note.Tags = append([]string(nil), n.Tags...)
	return note
}

func (n *PostNotice) stampFrom(pubkey string) { n.From = pubkey }

// ParsePostNotice decodes a notice from a note, returning false if the
// note is not one or names no author/post pair — a notice without a
// concrete post ID would give the hash-existence audit nothing to check,
// so trust penalties would be unenforceable.
func ParsePostNotice(note Note) (PostNotice, bool) {
	return parseEvent[PostNotice](note, KindPostNotice, func(n PostNotice) bool {
		return n.Author != "" && n.PostID != ""
	})
}

// SubscriptionAck is a forwarder's acknowledgment of one co-follower's
// subscription want: "I picked up your want for Subject and will forward
// its notices to you." Stored parameterized-replaceable, addressed to the
// subscriber via p-tag so inbox-relay routing can deliver it; its freshness
// window, rather than ephemerality, ages stale coverage. FulfillmentMarker cannot play
// this role — it asserts content delivery for a tracked fetch, and the
// requester's arithmetic treats an unbacked marker claim as false until
// ids arrive (see Backfill.RecordMarker).
type SubscriptionAck struct {
	From        string `json:"from"`         // forwarder pubkey (from the note author on parse)
	SubjectType string `json:"subject_type"` // one of the fixed ClaimSubject* strings
	SubjectID   string `json:"subject_id"`   // author pubkey / tag / thread root event ID
	Subscriber  string `json:"subscriber"`   // pubkey whose subscription want is acknowledged
}

// ToNote encodes the ack as a publishable note authored by the forwarder,
// addressed to the subscriber with a p-tag. The d-tag carries the
// (subject, subscriber) pair: KindSubscriptionAck lives in the
// parameterized-replaceable range, so without a d-tag every new ack from
// the same forwarder would erase the previous one — a forwarder acks many
// wants, and each must survive.
func (a SubscriptionAck) ToNote(author social.Contact) Note {
	a.From = author.Node.Pubkey
	note := eventNote(author, KindSubscriptionAck, a)
	note.DTag = a.SubjectType + ":" + a.SubjectID + ":" + a.Subscriber
	note.ExtraTags = nostr.Tags{{"p", a.Subscriber}}
	return note
}

func (a *SubscriptionAck) stampFrom(pubkey string) { a.From = pubkey }

// ParseSubscriptionAck decodes an ack from a note, returning false if the
// note is not one or names no valid subject/subscriber pair.
func ParseSubscriptionAck(note Note) (SubscriptionAck, bool) {
	return parseEvent[SubscriptionAck](note, KindSubscriptionAck, func(a SubscriptionAck) bool {
		return ValidClaimSubject(a.SubjectType) && a.SubjectID != "" && a.Subscriber != ""
	})
}
