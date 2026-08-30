package network

import (
	"crypto/rand"
	"encoding/hex"
	"maps"
	"slices"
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
func DetectGaps(store *NoteStore) []Gap {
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
	conn  *ConnectionManager
	store *NoteStore
	self  social.Contact
	queue *DeliveryQueue // outbound request publish path

	// MaxPages caps how many older pages Layer 1 fetches per author gap.
	MaxPages int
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
	// fetches tracks in-flight fetches by handle, so a FetchReject can re-issue the
	// same ids over the next compatible transport without retrying an exhausted one.
	fetches map[string]*fetchState

	tick <-chan time.Time
	done chan struct{}
}

// fetchState is one outstanding FetchRequest: the ids it asked for and the
// transports already tried, so a reject picks the next untried compatible one.
type fetchState struct {
	ids  []string
	sent map[Transport]struct{}
}

// NewBackfill creates a backfiller that fills store's gaps over conn, publishing
// requests through queue as self.
func NewBackfill(conn *ConnectionManager, store *NoteStore, self social.Contact, queue *DeliveryQueue) *Backfill {
	return &Backfill{
		conn:      conn,
		store:     store,
		self:      self,
		queue:     queue,
		MaxPages:  4,
		newHandle: randomHandle,
		wanted:    make(map[string]struct{}),
		fetches:   make(map[string]*fetchState),
		done:      make(chan struct{}),
	}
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
		b.tick = time.NewTicker(2 * time.Minute).C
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
	for _, gap := range DetectGaps(b.store) {
		b.fill(gap)
	}
	b.fetchWanted()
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
	b.queue.Enqueue(fr.ToNote(b.self))
}

// RecordHave folds a peer's discovery response into the wanted set: ids we do not
// already hold are queued for the next sweep's fetch. Implements Requester.
func (b *Backfill) RecordHave(note Note) {
	h, ok := ParseHave(note)
	if !ok {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, id := range h.IDs {
		if id != "" && !b.store.Has(id) {
			b.wanted[id] = struct{}{}
		}
	}
}

// RecordReject re-issues a rejected fetch over the next transport the responder
// said it supports and we have not already tried, so a peer that cannot carry our
// preferred transport still routes the content. Implements Requester.
func (b *Backfill) RecordReject(note Note) {
	r, ok := ParseFetchReject(note)
	if !ok {
		return
	}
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
func (b *Backfill) fetch(filter Filter) int {
	notes, err := b.conn.Query(filter)
	if err != nil {
		return 0
	}
	for _, n := range notes {
		b.store.Put(n)
	}
	return len(notes)
}

// paginate walks an author's older history, shrinking Until past the oldest note
// each page, until a page adds nothing or the page budget is hit.
func (b *Backfill) paginate(gap Gap) {
	until := gap.Until
	for page := 0; page < b.MaxPages; page++ {
		filter := Filter{Authors: gap.Authors, Until: until, Mode: QueryHistorical}
		notes, err := b.conn.Query(filter)
		if err != nil || len(notes) == 0 {
			return
		}
		advanced := false
		for _, n := range notes {
			b.store.Put(n)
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
	b.queue.Enqueue(w.ToNote(b.self))
}

// Stop signals Loop to exit.
func (b *Backfill) Stop() error {
	close(b.done)
	return nil
}
