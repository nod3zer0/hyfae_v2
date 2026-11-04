package network

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Gap is a hole in the history we hold, discovered from the note store: either
// referenced notes we point at but do not have (thread completion) or a per-author
// cursor for fetching older posts (profile backfill).
type Gap struct {
	// IDs are referenced note ids not present in the store (dangling thread refs).
	IDs []string
	// Authors are authors we want deeper history for; Until is the cursor to fetch
	// older than. Set together for a profile backfill gap.
	Authors []string
	Until   time.Time
	// RelayHints are thread-home relays to prefer when fetching, taken from where
	// the notes that referenced the gap were seen.
	RelayHints []string
}

// toFilter turns a gap into a historical query.
func (g Gap) toFilter() Filter {
	return Filter{
		IDs:        g.IDs,
		Authors:    g.Authors,
		Until:      g.Until,
		RelayHints: g.RelayHints,
		Mode:       QueryHistorical,
	}
}

// DetectGaps scans the store and returns the history holes worth filling:
//
//   - one gap listing every referenced-but-missing note id (dangling ReplyTo /
//     Root refs), with the thread-home relay hints of the notes that referenced
//     them, so thread completion fetches where the thread lives;
//   - one gap per author, cursored at the oldest note we hold for them, for
//     paging older history.
//
// The result is deterministic (ids and authors sorted) so callers and tests see a
// stable order.
func DetectGaps(store ContentSource) []Gap {
	notes := store.Snapshot()

	missing := make(map[string]struct{})
	hints := make(map[string]struct{})
	oldest := make(map[string]time.Time)

	for _, n := range notes {
		for _, ref := range refIDs(n) {
			if ref != "" && !store.Has(ref) {
				missing[ref] = struct{}{}
				for _, id := range n.SeenOn {
					hints[id] = struct{}{}
				}
				if n.ReplyTo != nil {
					for _, id := range n.ReplyTo.RelayHints {
						hints[id] = struct{}{}
					}
				}
			}
		}
		if pk := n.Author.Node.Pubkey; pk != "" {
			if t, ok := oldest[pk]; !ok || n.Timestamp.Before(t) {
				oldest[pk] = n.Timestamp
			}
		}
	}

	var gaps []Gap
	if len(missing) > 0 {
		gaps = append(gaps, Gap{IDs: slices.Sorted(maps.Keys(missing)), RelayHints: slices.Sorted(maps.Keys(hints))})
	}
	for _, pk := range slices.Sorted(maps.Keys(oldest)) {
		gaps = append(gaps, Gap{Authors: []string{pk}, Until: oldest[pk]})
	}
	return gaps
}

// refIDs returns the note ids n references: its reply parent and thread root.
func refIDs(n Note) []string {
	if n.ReplyTo == nil {
		return nil
	}
	return []string{n.ReplyTo.ID, n.ReplyTo.Root}
}

// Backfill is a BackgroundService that reconstructs missing history in the
// background so foreground reads stay snappy. It is also the requester side of the
// two-phase content-request protocol (docs/nips/content-requests.md). On each slow
// tick it detects gaps and fills them:
//
//   - Layer 1 (relay-first): a historical Query by id/author, paginating older
//     via a shrinking Until, results merged into the store;
//   - Layer 2 (peer fetch): for ids still missing after Layer 1 — ids we can name —
//     a FetchRequest (kind 21004) asks WoT peers to deliver them verbatim over one
//     of our preferred transports.
//
// Reply discovery — "does anyone have replies to this?" — is not gap-detectable
// (we do not know the reply ids), so it is triggered explicitly via RequestReplies,
// which publishes a discovery want-list (kind 21000). Peers answer with Have (kind
// 21003); RecordHave accumulates the newly-learned ids, and the next sweep fetches
// the ones we still lack. A peer that cannot serve our transports answers with a
// FetchReject (kind 21005); RecordReject re-issues the fetch over a transport it
// does support.
type Backfill struct {
	conn   *ConnectionManager
	store  ContentSource
	sink   NoteSink // where relay-fetched notes land; see NoteSink's own doc comment
	self   social.Contact
	queue  *DeliveryQueue // outbound request publish path
	direct *DirectFetcher // optional; see SetDirectFetcher

	// Signer signs the coordination notes this component emits. nil
	// leaves them unsigned — a test posture: eventNote-built notes carry
	// no Raw, and wssConn.Publish refuses Raw-less notes by doctrine
	// ("carry, don't transcode", ADR 0006), so an unsigned emission dies
	// at the dialer exactly as it did before this seam existed (the
	// dead-wire bug pkg/hyfsim/signedcoord_test.go guards). The
	// production composition root sets it; see SignNote.
	Signer SignerOfEvents

	// recordServedBy is the contribution ledger's requester-side
	// attribution hook: when a fulfillment marker names one of our
	// outstanding fetch handles, it fires with the serving peer and the
	// ids that fetch asked for. Wired from the composition root (see
	// SetServedRecorder); nil in tests that do not care about
	// attribution, like Fulfiller's own recordServing.
	recordServedBy func(peer string, ids []string)

	// relayRank is the relay-usefulness sink (relays-as-trackers ticket 03):
	// when this node had to go and dig for a note, the relays that actually
	// handed it over get credited, so the next coverage plan prefers them.
	// Wired from the composition root (see SetRelayRanker); a nil *RelayRanker
	// is nil-receiver-safe, which is every test and every host that is not
	// measuring — today's ranking, unchanged.
	relayRank *RelayRanker

	// coord is the diagnostics recorder (ticket 08): every request this node
	// emits and every answer it folds in reports there. Defaults to
	// (*NetState)(nil), the nil-receiver-safe zero, so the calls below are
	// unconditional.
	coord CoordRecorder

	// MaxPages caps how many older pages Layer 1 fetches per author gap.
	MaxPages int
	// SweepInterval is the Loop's tick period. Zero (the default, and what
	// every composition root leaves) means the 2-minute cadence Start arms;
	// a positive value only shortens the wait between sweeps, never what a
	// sweep does. It exists for callers whose clock is compressed — hyfsim's
	// scripted relay gates run sweeps in seconds, not minutes.
	SweepInterval time.Duration
	// Transports is our fetch delivery preference, most preferred first. Empty means
	// any transport (the responder delivers over whatever the target relays allow).
	Transports []Transport

	// newHandle generates a fresh correlation handle per request; injectable so
	// tests get deterministic handles. Defaults to a random hex token.
	newHandle func() string

	mu sync.Mutex
	// wanted are ids peers have announced (via Have) that we do not yet hold; the
	// next sweep issues a fetch for them.
	wanted map[string]struct{}
	// authorHints are the relays peers referred us to (kind 21007) for authors
	// whose content we lack, keyed by author. Memory and not storage on
	// purpose: a referral is a lead about where to LOOK, and a lead that
	// outlives its own trust window is worse than no lead — it sends a query
	// to a relay on the strength of gossip months old. See RecordReferral.
	authorHints map[string]relayHint
	// fetches tracks in-flight fetches by handle, so a FetchReject can re-issue the
	// same ids over the next compatible transport without retrying an exhausted one.
	fetches map[string]*fetchState
	// pendingIDs and pendingProfiles are ids/pubkeys a RequestByID/
	// RequestProfile call is chasing on demand — the "still loading" state
	// ticket 13 asks for when a client opens something cold, distinct from
	// sweep's own periodic, unannounced background fetching. Value is when
	// the request was made, so a request that never resolves (peer doesn't
	// have it, network partition, no queue configured) ages out via
	// PendingTTL rather than staying pending forever.
	pendingIDs      map[string]time.Time
	pendingProfiles map[string]time.Time
	// PendingTTL bounds how long pendingIDs/pendingProfiles entries survive
	// without resolving — the same aging-out Fulfiller's own coordination
	// state gets via ServeTTL/prune. Checked both lazily (IsPending/
	// IsProfilePending expire an entry the moment they notice it's stale)
	// and proactively (prunePending, run once per sweep), so memory is
	// bounded even for a caller that requests something and never polls
	// again.
	PendingTTL time.Duration
	// now is injectable so tests can control PendingTTL aging
	// deterministically without a real sleep.
	now func() time.Time

	// wg tracks RequestProfile's background goroutines, so Stop can
	// actually wait for them rather than leaving one running past
	// shutdown with the resources it's using possibly already torn down.
	wg sync.WaitGroup

	tick <-chan time.Time
	done chan struct{}

	// inFlight marks an early sweep (sweepNow) currently running, so a
	// burst of Have answers collapses into one fetch round.
	inFlight bool
}

// fetchState is one outstanding FetchRequest: the ids it asked for and the
// transports already tried, so a reject picks the next untried compatible one.
type fetchState struct {
	ids  []string
	sent map[Transport]struct{}
}

// relayHint is one author's referred relays and the instant the referral that
// named them stops being worth a query: SeenAt plus the referrer's TTL, clipped
// to ReferralFreshnessFloor when the hint was taken. Storing the deadline rather
// than the stamp keeps the one question the read path asks — "is this still a
// lead" — a comparison against the node's own clock.
type relayHint struct {
	relays    []string
	expiresAt time.Time
}

// alive reports whether the hint is still a lead as of now. The comparison is
// deliberately the one Referral.trustableAt makes — inclusive at the deadline —
// because the alternative is a hint the intake accepts and the read path then
// refuses at the same instant, which reads as a hint that never arrived. Two
// spellings of "is this still alive" is how that bug survives review.
func (h relayHint) alive(now time.Time) bool { return !now.After(h.expiresAt) }

// NewBackfill creates a backfiller that fills store's gaps over conn,
// landing relay-fetched notes in sink, publishing requests through queue
// as self. store and sink are ordinarily the same *NoteStore (which
// satisfies both); passing a wider ContentSource for store (e.g. a
// MultiSource including a repository-backed source) lets gap detection
// and held-content checks see content sink itself was never told about,
// while fetched notes still land in sink specifically.
func NewBackfill(conn *ConnectionManager, store ContentSource, sink NoteSink, self social.Contact, queue *DeliveryQueue) *Backfill {
	return &Backfill{
		conn:            conn,
		store:           store,
		sink:            sink,
		self:            self,
		queue:           queue,
		MaxPages:        4,
		newHandle:       randomHandle,
		wanted:          make(map[string]struct{}),
		authorHints:     make(map[string]relayHint),
		fetches:         make(map[string]*fetchState),
		pendingIDs:      make(map[string]time.Time),
		pendingProfiles: make(map[string]time.Time),
		PendingTTL:      10 * time.Minute,
		now:             time.Now,
		done:            make(chan struct{}),
		// The counting zero, not a nil interface: see CoordRecorder.
		coord: (*NetState)(nil),
	}
}

// SetCoordRecorder installs the node's diagnostics recorder (ticket 08):
// want-lists and fetch requests this node emits, and the Have / marker /
// reject answers it folds back in, all report there. Pass nil to count
// nothing.
func (b *Backfill) SetCoordRecorder(rec CoordRecorder) {
	if rec == nil {
		b.coord = (*NetState)(nil)
		return
	}
	b.coord = rec
}

// randomHandle returns a fresh random correlation handle for a request, used
// before a signing layer assigns note ids.
func randomHandle() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Start launches Loop in the background.
func (b *Backfill) Start() error {
	if b.tick == nil {
		interval := b.SweepInterval
		if interval <= 0 {
			interval = 2 * time.Minute
		}
		b.tick = time.NewTicker(interval).C
	}
	go b.Loop()
	return nil
}

// Loop runs one backfill sweep per tick until Stop.
func (b *Backfill) Loop() {
	for {
		select {
		case <-b.done:
			return
		case <-b.tick:
			b.sweep()
		}
	}
}

// sweep detects gaps and fills each one, then fetches ids peers have announced
// (via Have) that we still lack. Exposed-by-name for deterministic tests.
func (b *Backfill) sweep() {
	b.prunePending()
	for _, gap := range DetectGaps(b.store) {
		b.fill(gap)
	}
	b.fetchWanted()
}

// prunePending drops pendingIDs/pendingProfiles entries older than
// PendingTTL, bounding memory for requests that never resolve. IsPending/
// IsProfilePending also expire a stale entry lazily on query, so this is
// the backstop for a caller that requests something and never checks
// again.
func (b *Backfill) prunePending() {
	if b.PendingTTL <= 0 {
		return
	}
	now := b.now()
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, requestedAt := range b.pendingIDs {
		if now.Sub(requestedAt) >= b.PendingTTL {
			delete(b.pendingIDs, id)
		}
	}
	for pubkey, requestedAt := range b.pendingProfiles {
		if now.Sub(requestedAt) >= b.PendingTTL {
			delete(b.pendingProfiles, pubkey)
		}
	}
}

// fill runs the two fulfillment layers for one gap.
func (b *Backfill) fill(gap Gap) {
	// Layer 1: relay-first. An author gap pages older history; an id gap is a
	// single targeted fetch.
	if len(gap.Authors) > 0 {
		b.paginate(gap)
	} else {
		b.fetch(gap.toFilter())
	}

	// Layer 2: for referenced ids still missing after Layer 1, fetch them from
	// peers directly — we can name them, so no discovery round is needed.
	if stillMissing := b.unheld(gap.IDs); len(stillMissing) > 0 {
		b.issueFetch(stillMissing, b.Transports, nil)
	}
}

// fetchWanted drains the ids peers announced (via Have) that we still lack into a
// single fetch, clearing them from the wanted set.
func (b *Backfill) fetchWanted() {
	b.mu.Lock()
	ids := make([]string, 0, len(b.wanted))
	for id := range b.wanted {
		ids = append(ids, id)
	}
	b.wanted = make(map[string]struct{})
	b.mu.Unlock()

	slices.Sort(ids) // deterministic request order
	if ids = b.unheld(ids); len(ids) > 0 {
		b.issueFetch(ids, b.Transports, nil)
	}
}

// unheld filters ids down to those not present in the store.
func (b *Backfill) unheld(ids []string) []string {
	var out []string
	for _, id := range ids {
		if !b.store.Has(id) {
			out = append(out, id)
		}
	}
	return out
}

// issueFetch publishes a FetchRequest for ids over the given transport preference,
// recording it under a fresh handle so a FetchReject can re-issue over an untried
// compatible transport. sent carries transports already tried for these ids (nil
// for a first attempt).
func (b *Backfill) issueFetch(ids []string, transports []Transport, sent map[Transport]struct{}) {
	if b.queue == nil || len(ids) == 0 {
		return
	}
	handle := b.newHandle()
	tried := make(map[Transport]struct{}, len(sent))
	for t := range sent {
		tried[t] = struct{}{}
	}
	for _, t := range transports {
		tried[t] = struct{}{}
	}
	b.mu.Lock()
	b.fetches[handle] = &fetchState{ids: ids, sent: tried}
	b.mu.Unlock()

	fr := FetchRequest{Handle: handle, IDs: ids, Transports: transports}
	if signed, ok := b.signEmit(fr.ToNote(b.self)); ok {
		b.coord.RecordEmitted("fetch")
		b.queue.Enqueue(signed)
	}
}

// RecordHave folds a peer's discovery response into the wanted set: ids we do not
// already hold are queued for the next sweep's fetch. Implements Requester.
func (b *Backfill) RecordHave(note Note) {
	h, ok := ParseHave(note)
	if !ok {
		return
	}
	b.coord.RecordReceived("have")
	added := 0
	b.mu.Lock()
	for _, id := range h.IDs {
		if id != "" && !b.store.Has(id) {
			b.wanted[id] = struct{}{}
			added++
		}
	}
	// Kick an early sweep when this Have actually contributed ids
	// (user-search ticket 01): the 2-minute tick exists for gap
	// detection's own cadence, but a name-search's Have answers are
	// user-visible work — the originator re-queries its store until
	// the kind-0s land, and waiting a full tick before even issuing
	// the fetch would read as "search found nothing" to anyone who
	// waited less than two minutes. Only one sweep is in flight at a
	// time (sweepNow's mutex + inFlight flag), so a burst of Haves
	// collapses into one fetch rather than a goroutine per answer.
	b.mu.Unlock()
	if added > 0 {
		b.sweepNow()
	}
}

// RecordReferral folds a peer's "this author publishes here" hint (kind 21007,
// relays-as-trackers ticket 02) into the targeting of our own author-shaped
// reads. Implements Requester.
//
// The hint is a lead, not knowledge, and it is treated as one: it goes into
// memory and never into the store, it is never re-published (the Subscriber
// returns before the mirror sees a referral, so a hint dies with the node that
// heard it — the reason this plane needs no hop counter, unlike DirectFetcher's
// suggestion walk, which acts by asking the next peer), and acting on it costs
// one historical query whose results still have to verify.
//
// The exposure is real and bounded rather than absent: a hint's relay strings
// reach Filter.RelayHints, and GetHistoricalRelays dials a hint it cannot
// resolve as a WSS address (relay.go). So a hostile peer can spend our
// bandwidth on a relay of its choosing. That is the same exposure the note
// payload already carries — ReplyTo.RelayHints, seeded from a stranger's own
// NIP-10 field, lands in the same field today — and the answers to it are the
// same two: the count is capped (BudgetReferralsPerWant per hint, one accepted
// hint per author per window) and the value is nil, because nothing a relay
// returns is believed without its signature.
func (b *Backfill) RecordReferral(note Note) {
	ref, ok := ParseReferral(note)
	if !ok {
		return
	}
	b.coord.RecordReceived("referral")
	if ref.From == b.self.Node.Pubkey {
		// Our own hint, echoed back by a relay we published it on. Not
		// knowledge about ourselves we did not have, and counting it as an
		// accepted hint would make the panel read "peers refer us to our own
		// relays" on every round trip.
		b.coord.RecordDeclined("referral-from-self")
		return
	}
	if !ref.trustableAt(b.now()) {
		b.coord.RecordDeclined("referral-expired")
		return
	}

	hint := relayHint{
		relays:    slices.Clip(ref.Relays),
		expiresAt: ref.SeenAt.Add(referralTTL(ref.TTLSeconds)),
	}
	if len(hint.relays) > BudgetReferralsPerWant {
		// Parse accepts what the wire can carry; the budget is what we keep.
		hint.relays = hint.relays[:BudgetReferralsPerWant]
	}
	accepted := false
	b.mu.Lock()
	if prev, have := b.authorHints[ref.Author]; !have || prev.expiresAt.Before(hint.expiresAt) {
		// The hint that stays trustable longer is the newer knowledge, since
		// both halves age from the author's own edition stamp. A peer with a
		// stale copy of the list therefore cannot overwrite a fresh one, and
		// two honest peers referring the same edition agree either way.
		if !have && len(b.authorHints) >= maxAnswered {
			b.evictStalestHintLocked()
		}
		b.authorHints[ref.Author] = hint
		accepted = true
	}
	b.mu.Unlock()

	if accepted {
		// The lead is worth acting on now, not on the next tick: an author gap
		// we could not reach is reachable as of this message, which is the
		// same "user-visible work, don't wait two minutes" reasoning a Have
		// answer gets. inFlight collapses a burst of peer hints into one sweep.
		b.sweepNow()
		return
	}
	// Every non-acceptance is labelled, so "hints we were told" minus
	// "hints we refused" is exactly the directory's growth: a tally that
	// silently swallowed a case could not be reconciled against the panel.
	b.coord.RecordDeclined("referral-not-newer")
}

// hintsFor is the relay hints our reads should prefer for these authors: what
// peers referred, minus what has aged out. Sorted and deduped so two sweeps of
// the same gap plan the same query, and empty for an author nobody referred —
// the pre-ticket-02 shape, which every existing test relies on.
func (b *Backfill) hintsFor(authors []string) []string {
	if len(authors) == 0 {
		return nil
	}
	now := b.now()
	b.mu.Lock()
	defer b.mu.Unlock()
	seen := make(map[string]struct{}, BudgetReferralsPerWant)
	var out []string
	for _, author := range authors {
		hint, ok := b.authorHints[author]
		if !ok {
			continue
		}
		if !hint.alive(now) {
			// Dead as a lead: drop it rather than keep steering reads at a
			// relay a peer vouched for last month.
			delete(b.authorHints, author)
			continue
		}
		for _, id := range hint.relays {
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// evictStalestHintLocked frees room in the hint memory by dropping the hint
// that stops being trustable first — the one worth the least — rather than the
// newest arrival. Called with b.mu held, and only at the ceiling, so normal
// operation never pays for the scan.
func (b *Backfill) evictStalestHintLocked() {
	var stalest string
	var expiry time.Time
	for author, hint := range b.authorHints {
		if stalest == "" || hint.expiresAt.Before(expiry) {
			stalest, expiry = author, hint.expiresAt
		}
	}
	if stalest != "" {
		delete(b.authorHints, stalest)
	}
}

// sweepNow runs one sweep on a fresh goroutine, skipping when another
// early sweep is still running. Not the Loop's tick path: Loop owns the
// periodic cadence, this owns the Have-triggered fast path, and the
// inFlight flag is what keeps a flood of Have answers from stacking
// sweeps (each sweep's own fetchWanted drains the wanted set, so a
// skipped call's ids are picked up by whichever sweep is already
// running — the next tick reclaims anything raced between them).
func (b *Backfill) sweepNow() {
	b.mu.Lock()
	if b.inFlight {
		b.mu.Unlock()
		return
	}
	b.inFlight = true
	b.mu.Unlock()
	go func() {
		defer func() {
			b.mu.Lock()
			b.inFlight = false
			b.mu.Unlock()
		}()
		b.sweep()
	}()
}

// RecordReject re-issues a rejected fetch over the next transport the responder
// said it supports and we have not already tried, so a peer that cannot carry our
// preferred transport still routes the content. Implements Requester.
func (b *Backfill) RecordReject(note Note) {
	r, ok := ParseFetchReject(note)
	if !ok {
		return
	}
	b.coord.RecordReceived("reject")
	b.mu.Lock()
	st, tracked := b.fetches[r.Request]
	if tracked {
		delete(b.fetches, r.Request)
	}
	b.mu.Unlock()
	if !tracked {
		return
	}

	ids := b.unheld(st.ids)
	if len(ids) == 0 {
		return // already satisfied
	}
	next := firstUntried(r.Supported, st.sent)
	if next == nil {
		return // no compatible transport left to try
	}
	b.issueFetch(ids, next, st.sent)
}

// firstUntried returns the first supported transport not already tried, as a
// single-element preference, or nil when every supported transport is exhausted.
func firstUntried(supported []Transport, tried map[Transport]struct{}) []Transport {
	for _, t := range supported {
		if _, done := tried[t]; !done {
			return []Transport{t}
		}
	}
	return nil
}

// fetch runs one historical Query and merges results into the store. Returns how
// many notes it stored.
//
// Already-held results are not re-put: the cursor that drove the query is
// inclusive on the wire (nostr timestamps are whole seconds), so every page
// contains at least the note the cursor sits on, and re-putting it every
// sweep turned "page older history" into a permanent re-delivery loop —
// the unfollow gate caught it as an ex-followed author's content crossing
// a closed edge. The cost is that a re-fetch no longer refreshes a held
// note's SeenOn union; live subscriptions remain the provenance refresh
// path, and the backfill's job is learning things it did not know.
func (b *Backfill) fetch(filter Filter) int {
	notes, err := b.conn.Query(filter)
	if err != nil {
		return 0
	}
	stored := 0
	for _, n := range notes {
		if b.store.Has(n.ID) {
			continue
		}
		b.sink.Put(n)
		b.recordRelayServing(n)
		stored++
	}
	return stored
}

// paginate walks an author's older history, shrinking Until past the oldest note
// each page, until a page adds nothing or the page budget is hit.
func (b *Backfill) paginate(gap Gap) {
	until := gap.Until
	// Where peers said this author publishes (kind 21007, relays-as-trackers
	// ticket 02) joins the author's own known outboxes for the read. The case a
	// hint exists for is exactly the one where the outboxes we knew about did
	// not answer. Read once rather than per page: a hint arriving mid-walk must
	// not change the targets under a cursor that was set against the old ones.
	hints := b.hintsFor(gap.Authors)
	for page := 0; page < b.MaxPages; page++ {
		select {
		case <-b.done:
			return // Stop was called; don't start another page's network call
		default:
		}
		filter := Filter{Authors: gap.Authors, Until: until, Mode: QueryHistorical, RelayHints: hints}
		notes, err := b.conn.Query(filter)
		if err != nil || len(notes) == 0 {
			return
		}
		advanced := false
		for _, n := range notes {
			// Same rule as fetch: a page always re-contains the cursor,
			// and what this node already knows is not a thing to learn —
			// plus the same-second boundary (relay-robustness ticket 02):
			// the wire query is inclusive at whole-second precision, so a
			// note the author published in the cursor note's OWN second
			// rides the page back even though it is not older than what we
			// hold. The unfollow gate caught exactly this crossing a closed
			// edge, so an author-gap page delivers only notes strictly
			// older than the cursor that drove it. The cursor note is
			// already held, so this drops no history — only the
			// indistinguishable same-second tail. (Zero cursor = an
			// unbounded profile pull with no boundary, unchanged.)
			if !b.store.Has(n.ID) && (gap.Until.IsZero() || n.Timestamp.Before(gap.Until)) {
				b.sink.Put(n)
				b.recordRelayServing(n)
			}
			if until.IsZero() || n.Timestamp.Before(until) {
				until = n.Timestamp
				advanced = true
			}
		}
		if !advanced {
			return // no older notes than the cursor: history exhausted
		}
	}
}

// recordRelayServing credits every relay that handed over a note this node did
// not hold — the measurement behind relay ranking (relays-as-trackers ticket
// 03), and the reason both call sites sit one line after a sink.Put rather than
// after a Query:
//
//   - Only notes we went and dug for count. A note that arrived on a live
//     subscription was not a want this node had to satisfy, and crediting
//     traffic as service would rank the loudest relay highest.
//   - Only notes we did not already hold count. A relay re-showing us a thing
//     we know proved reachability, which liveness already measures;
//     usefulness is "I asked, and it was there".
//   - SeenOn is this node's own record of which of its endpoints answered:
//     ConnectionManager.Query stamps it with the endpoint that returned the
//     note, so the keys are relays we dialed, never relays a peer named for us.
//     That is what makes it safe to let a note's own field drive accounting.
//
// The ranker is nil-safe, so an uninstrumented node measures nothing. The read
// takes b.mu because SetRelayRanker writes under it; no caller of fetch/paginate
// holds that lock (fill releases it, and the profile path unlocks before its
// page walk), so this cannot re-enter.
func (b *Backfill) recordRelayServing(n Note) {
	b.mu.Lock()
	rank := b.relayRank
	b.mu.Unlock()
	for _, relayID := range n.SeenOn {
		rank.RecordServed(relayID)
	}
}

// RequestReplies publishes a discovery want-list (kind 21000) asking peers which
// replies to parent they hold — the "does anyone have replies to this?" request.
// Peers answer with Have (kind 21003), whose ids RecordHave accumulates; the next
// sweep fetches the ones we lack. Carries an explicit Handle so responses correlate
// before a signing layer assigns note ids.
func (b *Backfill) RequestReplies(parent Note) {
	if b.queue == nil || parent.ID == "" {
		return
	}
	w := WantList{
		Handle:    b.newHandle(),
		Kinds:     []int{parent.Kind},
		RefEvents: []string{parent.ID},
	}
	if signed, ok := b.signEmit(w.ToNote(b.self)); ok {
		b.coord.RecordEmitted("discovery")
		b.queue.Enqueue(signed)
	}
}

// signEmit routes one outgoing request through SignNote; see
// Fulfiller.signEmit for the ok semantics (nil Signer = unsigned pass-
// through, failed signature = drop with a log).
func (b *Backfill) signEmit(note Note) (Note, bool) {
	if b.Signer == nil {
		return note, true
	}
	signed, err := SignNote(b.Signer, note)
	if err != nil {
		log.Printf("network: backfill: %v", err)
		return Note{}, false
	}
	return signed, true
}

// SetDirectFetcher wires in the direct-mode fetch path (ticket 16)
// RequestByID tries before falling back to relay-based backfill — the
// one shared decision point ADR 0017 and ticket 16 call for, rather than
// each feature choosing relay vs. direct for itself. Nil (the default,
// and what a Backfill has if this is never called) skips straight to
// relay mode, matching ticket 13's original behavior exactly. Safe to
// call concurrently with RequestByID (e.g. wiring direct mode in after
// Backfill has already started serving requests): guarded by the same
// mutex as every other piece of Backfill's mutable state.
func (b *Backfill) SetDirectFetcher(d *DirectFetcher) {
	b.mu.Lock()
	b.direct = d
	b.mu.Unlock()
}

// directFetcher returns the currently-configured DirectFetcher, if any,
// under the same lock SetDirectFetcher writes it with.
func (b *Backfill) directFetcher() *DirectFetcher {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.direct
}

// SetServedRecorder wires the contribution ledger's requester-side
// attribution hook (ticket 05's fn:contribution axis): record fires with
// the peer that served one of our fetches and the ids that fetch asked
// for. Mirrors Fulfiller.SetServeRecorder for the other side of the same
// exchange. Nil (the default) means no attribution, matching every
// pre-ticket-05 behavior exactly.
func (b *Backfill) SetServedRecorder(record func(peer string, ids []string)) {
	b.mu.Lock()
	b.recordServedBy = record
	b.mu.Unlock()
}

// SetRelayRanker installs the sink that turns this node's filled wants into
// relay-usefulness credit (see recordRelayServing). It is the write half of the
// ranking seam the composition root installs once; the read half is
// NetworkView.SetRelayPreference, fed by the same *RelayRanker. Nil restores the
// unmeasured posture: no credit recorded, so every relay stays equal.
func (b *Backfill) SetRelayRanker(rank *RelayRanker) {
	b.mu.Lock()
	b.relayRank = rank
	b.mu.Unlock()
}

// RecordMarker folds a peer's fulfillment marker into requester-side
// attribution: a marker naming one of our outstanding fetch handles means
// that peer is delivering what the fetch asked for, so it gets a
// contribution ledger row for the ids (clipped to what we still lacked —
// the ticket's anti-gaming rule: only matched-to-want serving accrues).
// The fetch is removed from the tracked set, since it is now being served.
// Implements Requester.
func (b *Backfill) RecordMarker(note Note) {
	m, ok := ParseMarker(note)
	if !ok {
		return
	}
	b.coord.RecordReceived("marker")
	b.mu.Lock()
	st, tracked := b.fetches[m.Request]
	if tracked {
		delete(b.fetches, m.Request)
	}
	record := b.recordServedBy
	b.mu.Unlock()
	if !tracked || record == nil || m.From == "" {
		return
	}
	ids := b.unheld(st.ids)
	if len(ids) > 0 {
		record(m.From, ids)
	}
}

// RequestByID immediately fetches a single, specifically-known id — the
// on-demand path for a client opening something cold it already has the
// id for (e.g. a specific historical wiki revision), as opposed to
// sweep's periodic, unannounced background fetching. A no-op if id is
// already held.
//
// If a DirectFetcher is configured (SetDirectFetcher), it is tried
// first: asking an already-connected peer directly is faster than a
// relay round trip when it works. Only on its failure (no connected
// peer held it, or none is configured at all) does RequestByID fall
// back to the relay-based fetch ticket 13 built — the same fallback
// path, unchanged, so direct mode is strictly additive.
//
// The id is marked pending until IsPending next observes it held or
// PendingTTL elapses, for a caller to render a "still loading" state —
// covering however long the relay-mode fallback (if reached) takes,
// since a successful direct fetch resolves before pending is ever set.
func (b *Backfill) RequestByID(id string) {
	if id == "" || b.store.Has(id) {
		return
	}
	if direct := b.directFetcher(); direct != nil {
		if note, err := direct.Fetch(id); err == nil {
			b.sink.Put(note)
			return
		}
	}
	b.mu.Lock()
	b.pendingIDs[id] = b.now()
	b.mu.Unlock()
	b.issueFetch([]string{id}, b.Transports, nil)
}

// IsPending reports whether id was asked for via RequestByID and is
// neither held yet nor past PendingTTL. Lazily clears id from the pending
// set the moment either becomes true, so a caller does not need a
// separate "fetch completed" (or "gave up") callback to stop polling.
func (b *Backfill) IsPending(id string) bool {
	if b.store.Has(id) {
		b.mu.Lock()
		delete(b.pendingIDs, id)
		b.mu.Unlock()
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	requestedAt, ok := b.pendingIDs[id]
	if !ok {
		return false
	}
	if b.PendingTTL > 0 && b.now().Sub(requestedAt) >= b.PendingTTL {
		delete(b.pendingIDs, id)
		return false
	}
	return true
}

// Pending reports the backfill's outstanding work for the diagnostics
// snapshot (ticket 08). Read-only by design: unlike IsPending it clears
// nothing, because a screen being polled must not change what the next sweep
// decides to chase. Entries past PendingTTL may still appear here — prune
// runs with the sweep, and "still listed but stale" is what the age field is
// for a reader to notice.
func (b *Backfill) Pending() PendingReadout {
	if b == nil {
		return PendingReadout{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	out := PendingReadout{
		WantedIDs:       len(b.wanted),
		InFlightFetches: len(b.fetches),
	}
	// The live referral directory, counted rather than listed: the screen's
	// question is "is the hint path doing anything at all", and a relay URL is
	// not something to print to a log export. Expired leads are not counted —
	// they are still in the map only until the next read drops them. The clock
	// is read only when there is a directory to age, so a backfill scaffolded
	// without one (a test's struct literal) still reports its other panels.
	if len(b.authorHints) > 0 {
		now := b.now()
		for _, hint := range b.authorHints {
			if hint.alive(now) {
				out.ReferralHints++
			}
		}
	}
	for id, at := range b.pendingIDs {
		out.OnDemandIDs = append(out.OnDemandIDs, RequestReadout{ID: id, RequestedAt: at})
	}
	for pubkey, at := range b.pendingProfiles {
		out.OnDemandProfiles = append(out.OnDemandProfiles, RequestReadout{ID: pubkey, RequestedAt: at})
	}
	// Deterministic order, oldest first: the export is diffed and asserted
	// on, and a map iteration order would make every such assertion flaky.
	byAge := func(a, c RequestReadout) int {
		if !a.RequestedAt.Equal(c.RequestedAt) {
			return a.RequestedAt.Compare(c.RequestedAt)
		}
		return strings.Compare(a.ID, c.ID)
	}
	slices.SortFunc(out.OnDemandIDs, byAge)
	slices.SortFunc(out.OnDemandProfiles, byAge)
	return out
}

// RequestProfile immediately backfills pubkey's history older than until —
// the on-demand path for opening a profile the client has stale or no
// data for, as opposed to sweep's own periodic per-author paging (which
// only ever runs for an author this node already holds at least one note
// from — DetectGaps has nothing to cursor from otherwise). Runs in its
// own goroutine, tracked by wg and cooperatively cancelled via paginate's
// own b.done check, so Stop can actually wait for it rather than leaving
// it running past shutdown against resources Stop's caller may then tear
// down. pubkey is marked pending for the goroutine's duration (or until
// PendingTTL, if it never finishes).
func (b *Backfill) RequestProfile(pubkey string, until time.Time) {
	if pubkey == "" {
		return
	}
	b.mu.Lock()
	b.pendingProfiles[pubkey] = b.now()
	b.mu.Unlock()
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		defer func() {
			b.mu.Lock()
			delete(b.pendingProfiles, pubkey)
			b.mu.Unlock()
		}()
		b.paginate(Gap{Authors: []string{pubkey}, Until: until})
	}()
}

// IsProfilePending reports whether a RequestProfile call for pubkey is
// still in flight and not yet past PendingTTL.
func (b *Backfill) IsProfilePending(pubkey string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	requestedAt, ok := b.pendingProfiles[pubkey]
	if !ok {
		return false
	}
	if b.PendingTTL > 0 && b.now().Sub(requestedAt) >= b.PendingTTL {
		delete(b.pendingProfiles, pubkey)
		return false
	}
	return true
}

// Stop signals Loop to exit and waits for every in-flight RequestProfile
// goroutine to observe the signal and return, so a caller can rely on
// Stop having returned to mean "no more Backfill network activity" —
// including anything RequestProfile started.
func (b *Backfill) Stop() error {
	close(b.done)
	b.wg.Wait()
	return nil
}
