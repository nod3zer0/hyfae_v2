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

	// AnswerBudget bounds one relay round trip when set: each endpoint's
	// read is abandoned after this long and reported as silent, the
	// same treatment queryAll gives seed-fallback rounds. Zero keeps
	// the existing shapes (seed rounds budgeted by SeedAnswerBudget,
	// everything else bounded only by the transport's own dialer
	// ceiling). Set by callers whose read runs INSIDE a foreground
	// handler — a slow or silent relay must not hold the UI's request
	// past its own deadline (the feed's cold-start widen: five serial
	// per-tag fetches at an unbounded per-relay wait turned one feed
	// request into tens of seconds of in-handler network wait).
	AnswerBudget time.Duration

	// GraphScoped plans the read from the social graph on top of what the
	// fields above match: the endpoint set gains the relays the followed
	// authors publish to — NetworkView.SelectByCoverageOutbox's greedy
	// set-cover, capped at BudgetCoverageRelays, exactly the set Convergence
	// keeps connected — plus the pinned relays, which keep their ears
	// whatever coverage selects. It is a PLANNING directive, not a match
	// directive: the REQ a relay receives stays whatever Authors/Kinds/
	// Tags say, because toNostrFilter maps fields explicitly and this one
	// is deliberately unmapped.
	//
	// The two roles are kept apart on purpose. Authors both plans and
	// filters, and the standing control-plane subscription needs the plan
	// without the filter: labels, ratings, replies and attached checks
	// (ADR 0035's kind:30007) about a post a reader can see are typically
	// authored by someone the reader does not follow, so author-filtering
	// that REQ would discard the stranger signal the fact-check tiering
	// is built on — while a filter naming neither author nor tag plans
	// nothing, and "nothing" degrades to the pinned fallback: home only,
	// for the whole session. That is the hole ADR 0036 closes; relayrun
	// measured it as 457 attachment rows published across three hubs with
	// 0 delivered off their author's hub.
	GraphScoped bool

	// ServeRead is the post-notice forwarding serve-read leg's planning
	// directive (ticket 12): the endpoints are THIS node's own NIP-65
	// inbox relays (NetworkView.InboxRelays of the planner's self) — the
	// relays the forwarder volunteering to serve names as where it
	// reads. Like GraphScoped it is a PLANNING directive, not a match
	// directive: the REQ stays whatever Kinds/Authors say. A caller
	// whose self-list names no inbox relays plans nothing; the pump's
	// own emptiness gate keeps the leg from standing onto the day-zero
	// fallback (pins plus bootstrap seeds) — an author-free firehose REQ
	// against public bootstrap relays is the one plan this leg must
	// never degrade into.
	ServeRead bool
}

// RelayFailure identifies one attempted relay and its concrete refusal.
type RelayFailure struct {
	Relay string `json:"relay"`
	Error string `json:"error"`
}

// Subscription is a live handle to a Subscribe call. Notes matching the filter
// arrive on Notes until the subscription is cancelled — and only until then: a
// relay whose push stream dies mid-subscription is re-dialled and re-stood by the
// ConnectionManager itself (streamFromRelay), which is why this channel's contract
// can be "cancelled, not dropped" at all. It is returned both by
// ConnectionManager.Subscribe and by Subscriber.Subscribe, whose addition is the
// ingest, dedup and pull-queue handling above the stream, not a different lifetime.
//
// Cancel is in fact the ONLY thing that ever closes Notes. A filter describing a
// finite result (`Until` set, or historical mode) stops being re-stood once its
// stream ends — the relay finished the job rather than dropping us — but the
// channel stays open until its owner cancels it, so a caller reading a bounded
// subscription should Cancel it rather than ranging over the channel and waiting
// for a close that represents intent, not exhaustion.
type Subscription struct {
	ID     string
	Filter Filter
	Notes  <-chan Note

	// Relays names the relays the stream is actually live on — the
	// subset of the plan whose dial and REQ handshake succeeded. It is
	// read-only bookkeeping for whoever owns the subscription: a standing
	// pump cannot otherwise report how wide its ears ended up, which is
	// the number ADR 0036's fan-out claim is measured by (and the fact
	// that a graph-scoped plan and a pinned fallback are distinguishable
	// from the outside rather than only from the log).
	Relays []string

	// Attempted is the concrete plan in order; Failed names every endpoint
	// that was not accepted. Fallback distinguishes pin/bootstrap routing from
	// a source-directed author, tag, or origin plan.
	Attempted []string       `json:"attempted"`
	Failed    []RelayFailure `json:"failed,omitempty"`
	Fallback  bool           `json:"fallback"`

	cancel func()
}

// Cancel stops the subscription and releases its relay resources. Safe to call
// more than once.
func (s *Subscription) Cancel() {
	if s.cancel != nil {
		s.cancel()
	}
}
