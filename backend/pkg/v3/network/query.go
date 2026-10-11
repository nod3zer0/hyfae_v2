package network

import "time"

// QueryMode distinguishes the two read intents of the network layer. It defaults
// to the zero value QueryRecent, so every existing caller keeps its behaviour.
type QueryMode int

const (
	// QueryRecent is the live read: fan in whatever the currently-serving relays
	// hold for the filter. This is what Query/Subscribe have always done.
	QueryRecent QueryMode = iota
	// QueryHistorical is the backfill read: reconstruct complete older history —
	// old threads, a user's early posts — from archival/thread-home relays. It
	// routes relay selection through GetHistoricalRelays and paginates via Until
	// rather than honouring a single Limit page.
	QueryHistorical
)

// Filter selects notes for a Query or Subscribe call. Zero-valued fields impose
// no constraint. It mirrors the subset of a Nostr REQ filter this layer needs.
type Filter struct {
	IDs     []string  // match these specific note IDs
	Authors []string  // match notes authored by these pubkeys
	Kinds   []int     // match these note kinds
	Tags    []string  // match notes carrying any of these tags
	Since   time.Time // notes at or after this time
	Until   time.Time // notes at or before this time
	Limit   int       // max notes to return (0 = no limit)

	// TagValues matches notes carrying a single-letter tag with any of
	// the mapped values: TagValues{"e": {"abc"}} is the wire REQ filter
	// {"#e": ["abc"]}, TagValues{"l": {"cs"}} is {"#l": ["cs"]}. NIP-01
	// expects relays to index single-letter tags, so these queries are
	// servable by an unmodified relay. Deliberately NOT the Tags field:
	// Tags is the TOPIC path - it lands on the note_tags SQL join and
	// feeds tag-activity relay planning - and a caller passing "e"
	// through it would silently match nothing (i18n ticket 05, spec
	// decision 5). Two separate fields, two separate meanings.
	//
	// Which letters the LOCAL store can answer (Query parity) is
	// per-letter: "l" matches the note's declared Lang (the NIP-32
	// label has no note_tags row); "e" matches post_editions and
	// post_mentions edge membership; "d" matches the parameterized-
	// replaceable DTag. A letter this store genuinely cannot evaluate
	// answers empty rather than being ignored - see QueryByTagValues'
	// own doc comment for which is which.
	TagValues map[string][]string

	// Mode selects the read intent (recent vs historical). Query dispatches to the
	// matching Rendezvous planner on it.
	Mode QueryMode
	// RelayHints names relays a historical read should prefer — typically the
	// thread-home relays where a referenced note was seen. Only consulted by the
	// historical planner; ignored for recent reads.
	RelayHints []string
	// FallbackToBootstrap makes an empty relay plan fall back to
	// DefaultBootstrapRelays instead of querying nothing — the same
	// day-zero treatment Publish already gives an empty plan. Set by
	// callers whose read must ask the network even when no peer has
	// signalled a relay for the topic (a freshly pinned tag's first
	// fetch: "unknown users should have benefit of the doubt").
	FallbackToBootstrap bool
}

// Subscription is a live handle to a Subscribe call. Notes matching the filter
// arrive on Notes until the subscription is cancelled. It is returned both by
// ConnectionManager.Subscribe (raw, one call) and Subscriber.Subscribe
// (managed, kept alive across relay churn).
type Subscription struct {
	ID     string
	Filter Filter
	Notes  <-chan Note

	cancel func()
}

// Cancel stops the subscription and releases its relay resources. Safe to call
// more than once.
func (s *Subscription) Cancel() {
	if s.cancel != nil {
		s.cancel()
	}
}
