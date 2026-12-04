package network

import (
	"encoding/json"
	"fmt"
	"github.com/nbd-wtf/go-nostr"
	"slices"
	"strconv"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// KindComment is the unified NIP-22 comment kind. The generic want
// protocol carries the value here so reply discovery can include it
// without importing the comment module.
const KindComment = 1111

// Relay-coordination event kinds. Both are trust-gated on ingest so a hostile
// peer cannot steer honest clients off a relay.
//
// The split mostly follows the relay's lifetime:
//   - a temp/topical relay getting crowded is transient news → an ephemeral kind
//     (relays are not expected to store it);
//   - a change to a stable outbox/inbox relay is durable state → a replaceable
//     kind (the latest one per author wins, like a NIP-65 relay list).
//
// KindWantList is the one exception (relays-as-trackers ticket 12): a want is
// transient in content but not in the sense a late-arriving fulfiller cares
// about, so it rides the parameterized-replaceable range instead — see its
// own doc comment.
const (
	// KindTextNote and KindWikiRevision are the two content indexes a
	// Query-carrying want may address. They live with the want protocol so
	// requesters and responders cannot silently disagree about which kind
	// selects post FTS versus wiki FTS.
	KindTextNote = 1
	// KindFollowList is the NIP-02 contact list (replaceable, latest per
	// author wins): the wire kind the follow module publishes and the
	// audience leg of the publish planner reads — a new follow must reach
	// the person being followed, or they never learn they have a follower.
	// The follow module's own KindFollow aliases the same protocol number.
	KindFollowList   = 3
	KindWikiRevision = 8818

	// KindWantList is the discovery request (NIP-HR phase A): "which events matching
	// this filter do you hold?" Peers answer with a Have (kind 21003) listing the
	// ids they have; the requester then fetches the ones it lacks with a
	// FetchRequest (kind 21004).
	//
	// Parameterized-replaceable (30000-39999, relays-as-trackers ticket 12), not
	// ephemeral: an ephemeral want is invisible to a fulfiller who was offline
	// when it went out, leaving offline catch-up entirely to Backfill's 2-minute
	// resweep landing while both peers happen to be online together. The d-tag is
	// the request's Handle (ToNote fills one in if the caller left it empty), so
	// multiple concurrent wants per author stay addressable individually — unlike
	// plain replaceable, which would collapse to one outstanding want per node.
	// A closed want (IDs populated) retracts itself once satisfied (see
	// WantList.Retracted); other open wants never do — there is no "complete"
	// state for "replies to post X," so they are simply superseded by the next
	// sweep's updated want. The standing-queries ticket's explicit-search wants
	// are the open-want exception, withdrawn by an explicit retraction when
	// the user cancels.
	KindWantList = 30008
	// KindFulfillmentMarker announces "I am delivering the content for request R" so
	// responders can coordinate a cap on how many of them serve the same fetch.
	// Ephemeral. Scoped to the fetch phase, not discovery.
	KindFulfillmentMarker = 21001
	// KindRelayCongestion announces that a temp/topical relay is overloaded and
	// suggests an alternative. Ephemeral range (20000-29999); sits with the
	// 21001/21003-21005 want-fulfillment family (KindWantList itself moved to
	// the parameterized-replaceable range under relays-as-trackers ticket 12,
	// but the rest of this numeric neighborhood is unchanged).
	KindRelayCongestion = 21002
	// KindHave is a discovery response (NIP-HR phase A): "for request R, I hold
	// these event ids." Additive — a responder announces only ids not already
	// announced for R — so the id set converges without a responder cap. Ephemeral.
	KindHave = 21003
	// KindFetchRequest is the fetch request (NIP-HR phase B): "send me these ids,
	// over one of these transports (in preference order)." Its handle coordinates
	// the delivery cap. Ephemeral.
	KindFetchRequest = 21004
	// KindFetchReject answers a fetch a responder holds content for but cannot serve
	// over any requested transport: it names the transports the responder does
	// support, so the requester can re-issue over a compatible route. Ephemeral.
	KindFetchReject = 21005
	// KindTrustAsk is a receiver's request for a fresh trust-table refresh
	// (trust-share-slices): "author, your trust table at my end is stale
	// past TrustStaleWindow (or I hit a chunk gap); publish your current
	// vector." Ephemeral, p-tagged at the author whose table is stale, so
	// only that author's node answers; the ANSWER is the ordinary public
	// kind-8803 refresh, which serves every peer listening — the ask is
	// the trigger, never the payload. Cursor semantics ride the content:
	// "I hold everything stamped <= Cursor" (0 means "send everything"),
	// which re-orders the refresh so the asker's missing cells land in
	// the first chunks. Sits after KindReconciliation (21009) in the
	// coordination family.
	KindTrustAsk = 21010
	// KindRelayMigration announces that author moved one of its own
	// outbox/inbox relays. Replaceable range (10000-19999). 11002 used rather
	// than 10063 avoid Blossom BUD-03 server-list overlap.
	KindRelayMigration = 11002
	// KindRelayList is the NIP-65 relay-list edition (replaceable, latest per
	// author wins): the wire's own name for the kind the rendezvous module
	// publishes and every peer's relay-list subscription ingests. Defined here
	// among the wire kinds because the publish planner needs it — the
	// edition's audience leg targets the followed authors' hubs — and the
	// module-side constant aliases this one.
	KindRelayList = 10002

	// KindSubscriptionAck is a forwarder's acknowledgment of one
	// co-follower's subscription want: "I picked up your want for Subject
	// and will forward its notices to you." Parameterized-replaceable in
	// the coordination family's addressable range (31007; the original
	// 21007 sat in NIP-1's ephemeral band, which relays never store — an
	// ephemeral ack could not survive a replay, so the subscriber's
	// ack-backed records could never rebuild and every re-stand re-opened
	// coverage from zero). FulfillmentMarker cannot play this role: it
	// asserts content delivery for a tracked fetch and the requester's
	// arithmetic treats an unbacked marker claim as false until ids
	// arrive, so a subscription — which promises future notices, not
	// present content — needs its own assertion. Storing loses no
	// liveness: AckFreshnessWindow ages stale acks out of the gate, and
	// freshness anchors on the ack event's own creation timestamp.
	KindSubscriptionAck = 31007

	// KindVouchList is the author's current vouch set (moderation-
	// standing ticket 05): "these are the people I endorse as
	// trustworthy flaggers." Replaceable (latest per author wins, the
	// whole set replaced wholesale by each new edition), plain JSON
	// array of hex pubkeys in content. The number moved off the
	// forwarding family's 11005 when the vouch list claimed it: the
	// renumber is wire-incompatible BETWEEN BUILDS by design (no
	// back-compat directive, 2026-11-22) and every producer and
	// consumer in this tree updated in the same change.
	KindVouchList = 11005

	// KindPresence says "I currently hold standing connections to these
	// relays." Replaceable (latest per author wins), like the relay-list
	// edition it complements. It is the forwarding family's single
	// periodic emission (republished on PresenceRepublishCadence, stale
	// after PresenceFreshnessWindow): claim freshness borrows from it, so
	// no per-subject republication exists to burn a per-sender tier.
	// Renumbered 11005 -> 11006 (moderation-standing ticket 05) to make
	// room for KindVouchList.
	KindPresence = 11006

	// KindForwarderClaim says "I hold a standing connection serving
	// Subject and will forward its notices." Parameterized-replaceable
	// per (signaler, subject) — d-tag ClaimDTag — published when the
	// relationship starts, retracted (Retracted edition) when it ends,
	// never republished on a timer. Readers adopt claims weighted by
	// their WoT trust in the claimant, the same discipline kind:30002
	// topic-relay signals use.
	KindForwarderClaim = 30010

	// KindPostNotice is the forwarder's "author A posted something new"
	// hint: replaceable-latest per (forwarder, author) — d-tag = subject
	// author — so a burst of posts collapses into one edition.
	// Parameterized-replaceable rather than plain replaceable because
	// plain replaceable would collapse different forwarders' notices for
	// the same author into each other. Carries the latest post ID +
	// timestamp, never content; the watermark (30006) is the
	// completeness net for anything missed between editions.
	KindPostNotice = 30011
)

// IsCoordinationKind reports whether a kind is a relay-coordination event (the
// NIP-HR want-list family plus relay congestion/migration) rather than user
// content. It is the single source of truth for that classification: the
// Subscriber routes these kinds to the responder/requester instead of the caller,
// and the Mirror must never re-broadcast them as if they were content.
func IsCoordinationKind(kind int) bool {
	switch kind {
	case KindWantList, KindFulfillmentMarker, KindRelayCongestion, KindHave,
		KindFetchRequest, KindFetchReject, KindRelayMigration,
		KindFollowObserved, KindRelayVerdict, KindReconciliation, KindTrustAsk,
		KindSubscriptionAck:
		return true
	default:
		return false
	}
}

// CoordinationKinds lists every coordination kind, for a caller standing a
// wire subscription that must see them all (the composition root's
// responder leg: peers' want-lists and the answers to this node's own
// requests both arrive over it).
//
// The filter names no Authors or GraphScoped directive, so an empty plan uses
// the pinned relays plus bootstrap relays rather than constraining discovery
// to an already-known social graph.
func CoordinationKinds() []int {
	return []int{
		KindWantList, KindFulfillmentMarker, KindRelayCongestion, KindHave,
		KindFetchRequest, KindFetchReject, KindRelayMigration,
		KindFollowObserved, KindRelayVerdict, KindReconciliation, KindTrustAsk,
		KindSubscriptionAck,
	}
}

// CongestionNotice says "the relay CrowdedRelay is too busy for Tag; use
// SuggestedRelay instead". It is advisory and expires — while current, receivers
// exclude it from plans with a healthy alternative; otherwise it is a last resort.
type CongestionNotice struct {
	From           string    `json:"from"`            // sender pubkey
	CrowdedRelay   string    `json:"crowded_relay"`   // relay ID that is overloaded
	SuggestedRelay string    `json:"suggested_relay"` // relay ID to use instead
	Tag            string    `json:"tag,omitempty"`   // topic the congestion applies to, if any
	ExpiresAt      time.Time `json:"expires_at"`      // after this the notice is ignored
}

// RelayMigration says "I, From, moved my OldRelay to NewRelay" for the given
// relay role. Receivers rewrite that pubkey's relay list, mirroring a NIP-65
// update, so future delivery to From follows the move.
type RelayMigration struct {
	From      string    `json:"from"`       // author whose relay list changes
	OldRelay  string    `json:"old_relay"`  // relay ID being retired
	NewRelay  string    `json:"new_relay"`  // relay ID replacing it
	Type      RelayType `json:"relay_type"` // RelayOutbox or RelayInbox
	Addresses []Address `json:"addresses"`  // how to reach NewRelay
}

// ToNote encodes the notice as a publishable Note. author is the sender, whose
// pubkey also fills From so the ingest side can trust-gate on it.
func (n CongestionNotice) ToNote(author social.Contact) Note {
	n.From = author.Node.Pubkey
	return eventNote(author, KindRelayCongestion, n)
}

func (n *CongestionNotice) stampFrom(pubkey string) { n.From = pubkey }

// ParseCongestion decodes a congestion notice from a note, returning false if the
// note is not one or is malformed. From is taken from the note author, not the
// payload, so it always reflects who actually signed it.
func ParseCongestion(note Note) (CongestionNotice, bool) {
	return parseEvent[CongestionNotice](note, KindRelayCongestion, func(n CongestionNotice) bool {
		// The expiry bound (the sweep's security H1): a zero ExpiresAt
		// makes the congestion permanent per congestedLocked's IsZero
		// branch — one forged notice would demote a relay forever.
		// Require a bounded, non-zero expiry.
		return n.CrowdedRelay != "" && !n.ExpiresAt.IsZero()
	})
}

// ToNote encodes the migration as a publishable Note.
func (m RelayMigration) ToNote(author social.Contact) Note {
	m.From = author.Node.Pubkey
	return eventNote(author, KindRelayMigration, m)
}

func (m *RelayMigration) stampFrom(pubkey string) { m.From = pubkey }

// ParseMigration decodes a migration from a note, returning false if the note is
// not one or is malformed. From is taken from the note author.
func ParseMigration(note Note) (RelayMigration, bool) {
	return parseEvent[RelayMigration](note, KindRelayMigration, func(m RelayMigration) bool {
		return m.NewRelay != ""
	})
}

// WantList is the discovery request (NIP-HR, KindWantList = 30008): "which events matching
// this filter do you hold?" It is a generic filter, so the one event covers every
// historical search — replies to a note, a user's older posts, a topic archive —
// by varying which fields are set, not by adding event kinds. Peers answer with a
// Have listing the ids they hold; the requester then fetches the missing ones.
//
// RefEvents and RefPubkeys capture the two reference searches a plain relay
// Filter cannot express: RefEvents asks for notes that *reference* an id (the
// replies/reactions to it — the motivating "does anyone have replies to this?"),
// RefPubkeys for notes that reference a pubkey. Those are served by peers from
// their own store rather than by relay REQ.
type WantList struct {
	From       string    `json:"from"`                  // requester pubkey (from the note author on parse)
	Handle     string    `json:"handle,omitempty"`      // request handle responses key off; falls back to the note id
	IDs        []string  `json:"ids,omitempty"`         // specific missing event ids
	Authors    []string  `json:"authors,omitempty"`     // wanted authors
	Kinds      []int     `json:"kinds,omitempty"`       // wanted kinds
	Tags       []string  `json:"tags,omitempty"`        // wanted topic tags
	RefEvents  []string  `json:"ref_events,omitempty"`  // notes referencing these ids (replies/reactions)
	RefPubkeys []string  `json:"ref_pubkeys,omitempty"` // notes referencing these pubkeys
	DTag       string    `json:"d_tag,omitempty"`       // wanted d-tag: a revision of a parameterized-replaceable event (kind + d-tag, author optional)
	Query      string    `json:"query,omitempty"`       // free-text local-index search: kind 0 searches profile names, kind 1 posts, kind 8818 wiki revisions
	Since      time.Time `json:"since,omitempty"`       // lower time bound
	Until      time.Time `json:"until,omitempty"`       // upper time bound / pagination cursor
	Limit      int       `json:"limit,omitempty"`       // soft cap on events to return
	// Retracted supersedes an earlier want at the same Handle/d-tag with "this
	// is no longer wanted" (relays-as-trackers ticket 12): the requester
	// publishes one once every id a CLOSED want (IDs populated) named is held,
	// so a fulfiller that queries the relay after the fact — the exact
	// offline-catch-up read the parameterized-replaceable move exists for —
	// does not spend effort answering a stale claim. The standing-queries
	// ticket extends the rule to OPEN wants of the two explicit-search shapes
	// (Query, or Tags over a content-search kind): the user who asked can
	// withdraw the ask, and the retraction is the withdrawal — the only
	// mechanism that reaches a fulfiller holding a relay's stored copy after
	// the fact. A retracted want carries no other constraint — Retracted
	// alone is what makes it valid despite otherwise looking empty (see
	// isEmpty/ParseWantList).
	Retracted bool `json:"retracted,omitempty"`
}

// ToNote encodes the want-list as a publishable request note. author is the
// requester, whose pubkey also fills From so responders can trust-gate on it.
// A Handle is minted if the caller left one unset: unlike the note's own id
// (available only after signing), the d-tag must be known before signing, so
// an empty Handle can no longer fall back to "the note id" the way responses
// correlating against handleOf still may.
func (w WantList) ToNote(author social.Contact) Note {
	w.From = author.Node.Pubkey
	if w.Handle == "" {
		w.Handle = randomHandle()
	}
	note := eventNote(author, KindWantList, w)
	note.DTag = w.Handle
	note.ExtraTags = w.filterTags()
	return note
}

// filterTags is the want-list's generic-client projection (relays-as-
// trackers ticket 25): the NIP-documented tag grammar a relay can
// filter on (#k, #e, #p, #t, #i, #d) and a client that does not
// understand the content JSON can read — every constraint field
// except Query, which has no tag form and stays content-only. Hyfae's
// own parser reads the content JSON (full semantics: RefEvents vs
// RefPubkeys vs IDs distinctions that one-letter tags cannot carry);
// the tags are the projection, not the source of truth. If the two
// disagree on a received note, the content wins and the tags are
// advisory — they were authored by the same signer either way.
func (w WantList) filterTags() nostr.Tags {
	var tags nostr.Tags
	for _, k := range w.Kinds {
		tags = append(tags, nostr.Tag{"k", strconv.Itoa(k)})
	}
	for _, id := range w.RefEvents {
		tags = append(tags, nostr.Tag{"e", id})
	}
	for _, pk := range w.RefPubkeys {
		tags = append(tags, nostr.Tag{"p", pk})
	}
	for _, t := range w.Tags {
		tags = append(tags, nostr.Tag{"t", t})
	}
	for _, id := range w.IDs {
		tags = append(tags, nostr.Tag{"i", id})
	}
	if !w.Since.IsZero() {
		tags = append(tags, nostr.Tag{"since", strconv.FormatInt(w.Since.Unix(), 10)})
	}
	if !w.Until.IsZero() {
		tags = append(tags, nostr.Tag{"until", strconv.FormatInt(w.Until.Unix(), 10)})
	}
	if w.Limit > 0 {
		tags = append(tags, nostr.Tag{"limit", strconv.Itoa(w.Limit)})
	}
	if w.Handle != "" {
		tags = append(tags, nostr.Tag{"handle", w.Handle})
	}
	return tags
}

func (w *WantList) stampFrom(pubkey string) { w.From = pubkey }

// ParseWantList decodes a want-list from a note, returning false if the note is
// not one or carries no selective constraint and is not a retraction (a
// plain empty want-list would match the whole store, so it is rejected; a
// retraction is deliberately that shape and is let through on Retracted
// alone). From is taken from the note author.
func ParseWantList(note Note) (WantList, bool) {
	if w, ok := parseEvent[WantList](note, KindWantList, func(w WantList) bool {
		return w.Retracted || !w.isEmpty()
	}); ok {
		return w, true
	}
	// Ticket 25's fallback: a want that carries only the NIP-documented
	// tag grammar — written by a client that never spoke the content
	// JSON — still parses. Content wins when both are present (it
	// carries the richer semantics: Query, and the IDs-vs-RefEvents
	// distinction one-letter tags cannot); this path serves the
	// generic client whose note never had content at all.
	return parseWantListTags(note)
}

// parseWantListTags reconstructs a want from bare tags, the mirror of
// filterTags. The d-tag fills the handle when no explicit handle tag
// rode along — both address the same replaceable row.
func parseWantListTags(note Note) (WantList, bool) {
	if note.Kind != KindWantList {
		return WantList{}, false
	}
	var w WantList
	for _, tag := range note.ExtraTags {
		if len(tag) < 2 || tag[1] == "" {
			continue
		}
		switch tag[0] {
		case "k":
			if k, err := strconv.Atoi(tag[1]); err == nil {
				w.Kinds = append(w.Kinds, k)
			}
		case "e":
			w.RefEvents = append(w.RefEvents, tag[1])
		case "p":
			w.RefPubkeys = append(w.RefPubkeys, tag[1])
		case "t":
			w.Tags = append(w.Tags, tag[1])
		case "i":
			w.IDs = append(w.IDs, tag[1])
		case "since":
			if v, err := strconv.ParseInt(tag[1], 10, 64); err == nil {
				w.Since = time.Unix(v, 0)
			}
		case "until":
			if v, err := strconv.ParseInt(tag[1], 10, 64); err == nil {
				w.Until = time.Unix(v, 0)
			}
		case "limit":
			if v, err := strconv.Atoi(tag[1]); err == nil && v > 0 {
				w.Limit = v
			}
		case "handle":
			w.Handle = tag[1]
		}
	}
	w.From = note.Author.Node.Pubkey
	if w.Handle == "" {
		w.Handle = note.DTag
	}
	if w.isEmpty() {
		return WantList{}, false
	}
	return w, true
}

// isEmpty reports whether the want-list carries no selective constraint. Such a
// request is rejected rather than served, so it can never fan out the whole store.
func (w WantList) isEmpty() bool {
	return len(w.IDs) == 0 && len(w.Authors) == 0 && len(w.Kinds) == 0 &&
		len(w.Tags) == 0 && len(w.RefEvents) == 0 && len(w.RefPubkeys) == 0 &&
		w.DTag == "" && w.Query == ""
}

// closed reports whether the want names a satisfiable target rather than an
// open-ended filter — the retraction rule's own distinction (relays-as-
// trackers ticket 12): a closed want is satisfiable (every named id held, or
// a revision at the named d-tag held, means nothing more will usefully
// answer it) and gets retracted; an open want is not and never does. A
// d-tag-only want (relays-as-trackers ticket 19: a saved wiki article's
// missing revision) is closed the same way an IDs want is — it names one
// specific address, not a filter over however many events might match.
func (w WantList) closed() bool {
	return len(w.IDs) > 0 || w.DTag != ""
}

// contentSearchKind returns the one local FTS index selected by this want.
// A query without Kinds retains the legacy profile-name meaning; mixed-kind
// queries are unsupported rather than being answered as an accidental union.
func (w WantList) contentSearchKind() (int, bool) {
	if w.Query == "" || len(w.Kinds) != 1 {
		return 0, false
	}
	kind := w.Kinds[0]
	return kind, kind == KindTextNote || kind == KindWikiRevision
}

// ToFilter maps the want-list to the relay-expressible subset of a Filter, in
// historical mode, for the relay-first fulfillment layer. RefEvents/RefPubkeys
// are dropped — relays cannot serve reference searches; peers answer those.
func (w WantList) ToFilter() Filter {
	return Filter{
		IDs:     w.IDs,
		Authors: w.Authors,
		Kinds:   w.Kinds,
		Tags:    w.Tags,
		Since:   w.Since,
		Until:   w.Until,
		Limit:   w.Limit,
		Mode:    QueryHistorical,
	}
}

// Match reports whether a stored note satisfies the want-list: every set
// dimension must hold (AND across dimensions), matching any of its values (OR
// within a dimension), mirroring Nostr REQ filter semantics.
func (w WantList) Match(n Note) bool {
	// A name-search want is not matched against note fields at all:
	// the answering peer resolves it against its own nodes table
	// (profile metadata), then answers the ids of the matching
	// authors' kind-0 events -- not the notes whose text happens to
	// contain the query. A kind-0 event whose author's stored name
	// matches is the match, so the generic note matcher only gates on
	// kind here and the Fulfiller's name-search hook does the rest.
	if w.Query != "" {
		return len(w.Kinds) == 0 || slices.Contains(w.Kinds, n.Kind)
	}
	if len(w.IDs) > 0 && !containsStr(w.IDs, n.ID) {
		return false
	}
	if len(w.Kinds) > 0 && !slices.Contains(w.Kinds, n.Kind) {
		return false
	}
	if len(w.Authors) > 0 && !containsStr(w.Authors, n.Author.Node.Pubkey) {
		return false
	}
	if len(w.Tags) > 0 && !overlapStr(w.Tags, n.Tags) {
		return false
	}
	if len(w.RefEvents) > 0 && !refsAnyEvent(n, w.RefEvents) {
		return false
	}
	if len(w.RefPubkeys) > 0 && !overlapStr(w.RefPubkeys, n.Recipients()) {
		return false
	}
	if w.DTag != "" && n.DTag != w.DTag {
		return false
	}
	if !w.Since.IsZero() && n.Timestamp.Before(w.Since) {
		return false
	}
	if !w.Until.IsZero() && n.Timestamp.After(w.Until) {
		return false
	}
	return true
}

// matchingIDs returns the ids of the given notes that satisfy the want-list — the
// discovery response set, before delta-suppression against ids already announced.
func (w WantList) matchingIDs(notes []Note) []string {
	var out []string
	for _, n := range notes {
		if n.ID != "" && w.Match(n) {
			out = append(out, n.ID)
		}
	}
	return out
}

// FulfillmentMarker (NIP-HR kind 21001) says "I am answering request R", letting
// responders coordinate the answer cap. Request is the want-list note's handle.
type FulfillmentMarker struct {
	From    string `json:"from"`    // responder pubkey (from the note author on parse)
	Request string `json:"request"` // the request handle being answered
}

// ToNote encodes the marker as a publishable note authored by the responder.
func (m FulfillmentMarker) ToNote(author social.Contact) Note {
	m.From = author.Node.Pubkey
	return eventNote(author, KindFulfillmentMarker, m)
}

func (m *FulfillmentMarker) stampFrom(pubkey string) { m.From = pubkey }

// ParseMarker decodes a fulfillment marker from a note, returning false if the
// note is not one or names no request. From is taken from the note author.
func ParseMarker(note Note) (FulfillmentMarker, bool) {
	return parseEvent[FulfillmentMarker](note, KindFulfillmentMarker, func(m FulfillmentMarker) bool {
		return m.Request != ""
	})
}

// Have (NIP-HR kind 21003) is a discovery response: "for request R, I hold these
// event ids." Answers are additive — a responder announces only ids not already
// announced for R — so the id set converges without a responder cap.
type Have struct {
	From    string   `json:"from"`    // responder pubkey (from the note author on parse)
	Request string   `json:"request"` // the discovery request handle these ids answer
	IDs     []string `json:"ids"`     // event ids the responder holds for the request
	// Authors names the kind-0 authors behind a name-search answer's
	// ids (user-search fix 2026-11-22): the fetch handshake delivers
	// the originals as a verbatim relay publish, which a requester's
	// watermarked pump drops when the profile predates the session —
	// with the authors the requester runs a recent-mode metadata
	// query instead, the no-since shape profile.fetch established.
	// Query carries the name-search ask the have answers (name-search
	// answers only), so the requester's completion hook needs no
	// want-side tracking: the Have is self-describing.
	Authors []string `json:"authors,omitempty"`
	Query   string   `json:"query,omitempty"`
}

// ToNote encodes the Have as a publishable note authored by the responder.
func (h Have) ToNote(author social.Contact) Note {
	h.From = author.Node.Pubkey
	return eventNote(author, KindHave, h)
}

func (h *Have) stampFrom(pubkey string) { h.From = pubkey }

// ParseHave decodes a discovery response, returning false if the note is not one,
// names no request, or lists no ids. From is taken from the note author.
func ParseHave(note Note) (Have, bool) {
	return parseEvent[Have](note, KindHave, func(h Have) bool {
		return h.Request != "" && len(h.IDs) > 0
	})
}

// FetchRequest (NIP-HR kind 21004) is the second phase: "send me these specific
// event ids, over one of these transports (in preference order)." The request's
// handle coordinates the delivery cap. Transports lets a requester steer delivery
// — a mesh peer, a relay, a direct p2p link — and lets a responder that cannot
// carry any preferred transport reject with an alternative instead of going silent.
type FetchRequest struct {
	From       string      `json:"from"`                 // requester pubkey (from the note author on parse)
	Handle     string      `json:"handle,omitempty"`     // fetch handle responses key off; falls back to the note id
	IDs        []string    `json:"ids"`                  // the specific event ids wanted
	Transports []Transport `json:"transports,omitempty"` // delivery transports, most preferred first; empty = any
}

// ToNote encodes the fetch request as a publishable note authored by the requester.
func (f FetchRequest) ToNote(author social.Contact) Note {
	f.From = author.Node.Pubkey
	return eventNote(author, KindFetchRequest, f)
}

func (f *FetchRequest) stampFrom(pubkey string) { f.From = pubkey }

// ParseFetchRequest decodes a fetch request, returning false if the note is not
// one or names no ids. From is taken from the note author.
func ParseFetchRequest(note Note) (FetchRequest, bool) {
	return parseEvent[FetchRequest](note, KindFetchRequest, func(f FetchRequest) bool {
		return len(f.IDs) > 0
	})
}

// FetchReject (NIP-HR kind 21005) answers a fetch a responder holds content for
// but cannot deliver over any requested transport. It names the transports the
// responder can serve, so the requester re-issues over a compatible one. It is
// transport negotiation, not a refusal to serve.
type FetchReject struct {
	From      string      `json:"from"`      // responder pubkey (from the note author on parse)
	Request   string      `json:"request"`   // the fetch handle being rejected
	Supported []Transport `json:"supported"` // transports the responder can deliver over
}

// ToNote encodes the rejection as a publishable note authored by the responder.
func (r FetchReject) ToNote(author social.Contact) Note {
	r.From = author.Node.Pubkey
	return eventNote(author, KindFetchReject, r)
}

func (r *FetchReject) stampFrom(pubkey string) { r.From = pubkey }

// ParseFetchReject decodes a fetch rejection, returning false if the note is not
// one or names no request. From is taken from the note author.
func ParseFetchReject(note Note) (FetchReject, bool) {
	return parseEvent[FetchReject](note, KindFetchReject, func(r FetchReject) bool {
		return r.Request != ""
	})
}

// handleOf resolves a request's coordination handle: the explicit payload handle
// when set (which works before a signing layer assigns note ids), otherwise the
// note's own id, as the NIP specifies.
func handleOf(note Note, payloadHandle string) string {
	if payloadHandle != "" {
		return payloadHandle
	}
	return note.ID
}

// refsAnyEvent reports whether n replies to any of the given event ids (matching
// either the direct parent or the thread root).
func refsAnyEvent(n Note, ids []string) bool {
	if n.ReplyTo == nil {
		return false
	}
	return containsStr(ids, n.ReplyTo.ID) || containsStr(ids, n.ReplyTo.Root)
}

// containsStr reports whether xs contains s (s == "" never matches).
func containsStr(xs []string, s string) bool {
	if s == "" {
		return false
	}
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// overlapStr reports whether a and b share any element.
func overlapStr(a, b []string) bool {
	for _, x := range a {
		if containsStr(b, x) {
			return true
		}
	}
	return false
}

// eventNote is the shared JSON-in-Content encoding for coordination events.
func eventNote(author social.Contact, kind int, payload any) Note {
	body, _ := json.Marshal(payload)
	return Note{
		Author:    author,
		Kind:      kind,
		Content:   string(body),
		Timestamp: time.Now(),
	}
}

// SignNote signs a coordination note built by the ToNote/eventNote family
// and returns the wire-publishable version — the shared signed-emission
// seam for kinds 21001/21003-21005 and the want-list's 30008 (also writing
// its d-tag, when the note carries one — the parameterized-replaceable
// cases). eventNote deliberately carries no Raw, and
// wssConn.Publish refuses such notes by doctrine ("carry, don't
// transcode", ADR 0002); until this seam existed the whole family queued,
// retried against the 24 h horizon, and never crossed a single relay
// (pkg/hyfsim/signedcoord_test.go guards that fact at the hub). The
// signature covers the structured fields, so re-marshaled Raw verifies
// identically at the relay — the same sign-then-Raw shape as
// Watermark.SignedNote, which pioneered it.
func SignNote(signer SignerOfEvents, note Note) (Note, error) {
	if signer == nil {
		return Note{}, fmt.Errorf("network: kind %d note needs a signer", note.Kind)
	}
	at := note.Timestamp
	if at.IsZero() {
		at = time.Now()
	}
	evt := nostr.Event{
		PubKey:    note.Author.Node.Pubkey,
		Kind:      note.Kind,
		Content:   note.Content,
		CreatedAt: nostr.Timestamp(at.Unix()),
	}
	if note.DTag != "" {
		evt.Tags = append(evt.Tags, nostr.Tag{"d", note.DTag})
	}
	// ExtraTags ride along verbatim (ticket 25's projection): the
	// signature covers them like any tag, so a relay can filter on
	// them and a generic client can read them.
	evt.Tags = append(evt.Tags, note.ExtraTags...)
	if err := signer.Sign(&evt); err != nil {
		return Note{}, fmt.Errorf("network: sign kind %d: %w", note.Kind, err)
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		return Note{}, fmt.Errorf("network: marshal kind %d: %w", note.Kind, err)
	}
	note.ID = evt.ID
	note.Raw = raw
	return note, nil
}

// fromStamper is implemented by every coordination payload so parseEvent can
// stamp the authenticated author into From — the security-critical invariant that
// From always reflects who signed the note, never a value the payload supplied.
type fromStamper interface {
	stampFrom(pubkey string)
}

// parseEvent is the shared decoder for the JSON-in-Content coordination events: it
// kind-guards the note, unmarshals the payload, stamps From from the note author
// (never the payload), and rejects anything valid reports as malformed. Centralising
// it means a new event type cannot be parsed without the From stamping applied. The
// PT constraint lets the generic unmarshal and stamp through a pointer to T; callers
// name only T (e.g. parseEvent[Have]), and PT = *T is inferred.
func parseEvent[T any, PT interface {
	*T
	fromStamper
}](note Note, kind int, valid func(T) bool) (T, bool) {
	var x T
	if note.Kind != kind {
		return x, false
	}
	if err := json.Unmarshal([]byte(note.Content), PT(&x)); err != nil {
		return x, false
	}
	PT(&x).stampFrom(note.Author.Node.Pubkey)
	// The wire-shaped ceiling (relays-as-trackers ticket 07): an
	// oversized id or author list is clipped to the budget before any
	// consumer sees it, so a hostile event cannot spend our memory on
	// slices the protocol never meant to carry. Clipping, not rejecting:
	// the honest prefix of an oversized ask is still an ask.
	clampCoordinationSlices(PT(&x))
	if !valid(x) {
		return x, false
	}
	return x, true
}

// clampCoordinationSlices clips id/author slices ticket-07 budgets
// bound. Each coordination type's getter nil-ignored: type without
// field untouched. Implemented per type reflectively —
// the switch grows with the coordination family, and a reflect walk on
// the hot parse path costs more than the type switches.
func clampCoordinationSlices(x any) {
	switch v := x.(type) {
	case *WantList:
		v.IDs = clipStrings(v.IDs, BudgetWantIDsPerRequest)
		v.Authors = clipStrings(v.Authors, BudgetWantAuthorsPerRequest)
		v.RefEvents = clipStrings(v.RefEvents, BudgetWantIDsPerRequest)
		v.RefPubkeys = clipStrings(v.RefPubkeys, BudgetWantAuthorsPerRequest)
	case *Have:
		v.IDs = clipStrings(v.IDs, BudgetWantIDsPerRequest)
	case *FetchRequest:
		v.IDs = clipStrings(v.IDs, BudgetWantIDsPerRequest)
	case *Presence:
		v.Relays = clipStrings(v.Relays, BudgetPresenceRelays)
	case *PostNotice:
		v.Tags = clipStrings(v.Tags, BudgetNoticeTags)
	}
}

// clipStrings returns the first n strings, the budget's cut.
func clipStrings(in []string, n int) []string {
	if len(in) <= n {
		return in
	}
	return in[:n]
}
