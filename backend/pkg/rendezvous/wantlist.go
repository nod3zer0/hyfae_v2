package rendezvous

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/wiki"
)

// Wantlist requester side (Archive Mode): broadcasting wants, tracking per-context gap
// state so repeat scrolling doesn't re-request an already-covered window, and driving
// the asynchronous backfill_status FFI event stream described in the plan (§4) so the
// Flutter UI can show non-blocking progress instead of blocking on a network round
// trip that may never resolve.
const (
	// backfillTimeout is the deterministic window a pending want waits for responses
	// before resolving to "completed" (got at least one item) or "timeout" (got none).
	backfillTimeout = 5 * time.Second

	// minBroadcastInterval is a defensive per-context debounce enforced here too, even
	// though the Flutter UI is expected to already debounce (~300ms viewport-idle
	// pause) before calling into this — a safety net against a buggy/fast caller, not
	// the primary debounce mechanism.
	minBroadcastInterval = 250 * time.Millisecond
)

// rangeCursor tracks what's already been fetched for one (author) or (tag) context, so
// a client scrolling through the same profile/tag repeatedly doesn't re-request a
// window it already has.
type rangeCursor struct {
	Newest int64
	Oldest int64
}

// pendingWant tracks one outstanding want while it's within its backfill_status
// lifecycle (started -> receiving -> completed|timeout).
type pendingWant struct {
	query     WantQuery
	startedAt time.Time
	newItems  int
	cancel    context.CancelFunc
}

// WantlistManager is the requester-side counterpart to gossip_sync.go's fulfiller. It
// is constructed early (RegisterWantlistSync) and wired up with the manager once it
// exists, mirroring bridge.go's Bridger — see that file's doc comment for why this
// two-step construction is necessary.
type WantlistManager struct {
	db       *store.DB
	emitToUI func(typ, mod, op string, payload []byte)

	mu  sync.Mutex
	mgr *relay.Manager

	cursorMu sync.Mutex
	cursors  map[string]*rangeCursor // key: "author:<pub>" or "tag:<tag>"

	debounceMu sync.Mutex
	lastCall   map[string]time.Time // key: same context key as cursors

	pendingMu sync.Mutex
	pending   map[string]*pendingWant // key: WantQuery.Key()
}

func newWantlistManager(db *store.DB, emitToUI func(typ, mod, op string, payload []byte)) *WantlistManager {
	return &WantlistManager{
		db:       db,
		emitToUI: emitToUI,
		cursors:  make(map[string]*rangeCursor),
		lastCall: make(map[string]time.Time),
		pending:  make(map[string]*pendingWant),
	}
}

func (w *WantlistManager) SetManager(mgr *relay.Manager) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.mgr = mgr
}

func (w *WantlistManager) manager() *relay.Manager {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.mgr
}

// debounced applies the defensive per-context cooldown described above. Returns true
// if the call should proceed.
func (w *WantlistManager) debounced(contextKey string) bool {
	now := time.Now()
	w.debounceMu.Lock()
	defer w.debounceMu.Unlock()
	if last, ok := w.lastCall[contextKey]; ok && now.Sub(last) < minBroadcastInterval {
		return false
	}
	w.lastCall[contextKey] = now
	return true
}

// NeedsAuthorRangeWant reports whether scrolling a profile timeline down to
// viewportOldest requires a new want, and if so, the (since, until) window to request —
// the gap-tracking piece: if the existing cursor already covers everything down to
// viewportOldest, no want is needed at all.
func (w *WantlistManager) NeedsAuthorRangeWant(author string, viewportOldest int64) (since, until int64, needed bool) {
	key := "author:" + author
	w.cursorMu.Lock()
	defer w.cursorMu.Unlock()

	c, ok := w.cursors[key]
	if !ok {
		// Never fetched anything for this author yet — want everything down to the
		// viewport boundary.
		return 0, viewportOldest, true
	}
	if c.Oldest <= viewportOldest {
		return 0, 0, false // already covered this far down
	}
	return 0, c.Oldest, true // fill the gap between what we have and the viewport
}

// NeedsTagRangeWant is the tag-search equivalent of NeedsAuthorRangeWant.
func (w *WantlistManager) NeedsTagRangeWant(tag string, viewportOldest int64) (since, until int64, needed bool) {
	key := "tag:" + tag
	w.cursorMu.Lock()
	defer w.cursorMu.Unlock()

	c, ok := w.cursors[key]
	if !ok {
		return 0, viewportOldest, true
	}
	if c.Oldest <= viewportOldest {
		return 0, 0, false
	}
	return 0, c.Oldest, true
}

func (w *WantlistManager) recordCursor(contextKey string, since, until int64) {
	w.cursorMu.Lock()
	defer w.cursorMu.Unlock()
	c, ok := w.cursors[contextKey]
	if !ok {
		c = &rangeCursor{Newest: until, Oldest: since}
		w.cursors[contextKey] = c
		return
	}
	if until > c.Newest {
		c.Newest = until
	}
	if since < c.Oldest || c.Oldest == 0 {
		c.Oldest = since
	}
}

// BroadcastEvent wants one specific missing event — a reply/quote referenced an
// event_id not found locally or via normal backfill.
func (w *WantlistManager) BroadcastEvent(ctx context.Context, eventID string) {
	q := WantQuery{Type: WantTypeEvent, EventID: eventID}
	if !w.debounced(q.Key()) {
		return
	}
	evt := BuildWantEvent(eventID)
	w.publishAndTrack(ctx, evt, q)
}

// BroadcastAuthorRange wants an author's posts in [since, until] (until=0 open-ended).
// mode should be "refs" for wide/unbounded ranges and "full" for narrow ones — see the
// plan's §2 for the threshold rationale; callers decide the threshold, this just sends
// whatever mode is asked for.
func (w *WantlistManager) BroadcastAuthorRange(ctx context.Context, author string, since, until int64, mode string) {
	q := WantQuery{Type: WantTypeAuthorRange, Author: author, Since: since, Until: until, Mode: mode}
	if !w.debounced("author:" + author) {
		return
	}
	evt := BuildWantAuthorRange(author, since, until, mode)
	w.publishAndTrack(ctx, evt, q)
	w.recordCursor("author:"+author, since, until)
}

// BroadcastTagRange wants a hashtag's posts in [since, until] — always mode:"refs".
func (w *WantlistManager) BroadcastTagRange(ctx context.Context, tag string, since, until int64) {
	q := WantQuery{Type: WantTypeTagRange, Tag: tag, Since: since, Until: until, Mode: "refs"}
	if !w.debounced("tag:" + tag) {
		return
	}
	evt := BuildWantTagRange(tag, since, until)
	w.publishAndTrack(ctx, evt, q)
	w.recordCursor("tag:"+tag, since, until)
}

// BroadcastDTag wants a revision of a parameterized-replaceable event addressed by
// (kind, d-tag) — e.g. a NIP-54 wiki article a peer's reader/DAG inspector doesn't have
// locally yet. author == "" broadcasts to any author; author != "" targets one specific
// author's revision.
func (w *WantlistManager) BroadcastDTag(ctx context.Context, dTag, author string, kind int) {
	q := WantQuery{Type: WantTypeDTag, DTag: dTag, Author: author, Kind: kind}
	if !w.debounced(q.Key()) {
		return
	}
	evt := BuildWantDTag(dTag, author, kind)
	w.publishAndTrack(ctx, evt, q)
}

func (w *WantlistManager) publishAndTrack(ctx context.Context, evt nostr.Event, q WantQuery) {
	mgr := w.manager()
	if mgr == nil {
		return
	}

	me, err := w.db.Q.GetUser(ctx)
	if err != nil {
		log.Printf("[rendezvous] wantlist: no active user, cannot sign want: %v", err)
		return
	}
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		log.Printf("[rendezvous] wantlist: failed to sign want: %v", err)
		return
	}

	mgr.PublishToAll(ctx, evt)

	pendingCtx, cancel := context.WithTimeout(context.Background(), backfillTimeout)
	pw := &pendingWant{query: q, startedAt: time.Now(), cancel: cancel}

	w.pendingMu.Lock()
	w.pending[q.Key()] = pw
	w.pendingMu.Unlock()

	w.emitBackfillStatus(q.Key(), "started", 0, false)

	go func() {
		<-pendingCtx.Done()
		w.resolvePending(q.Key())
	}()
}

func (w *WantlistManager) resolvePending(key string) {
	w.pendingMu.Lock()
	pw, ok := w.pending[key]
	if ok {
		delete(w.pending, key)
	}
	w.pendingMu.Unlock()
	if !ok {
		return
	}

	if pw.newItems > 0 {
		w.emitBackfillStatus(key, "completed", pw.newItems, false)
	} else {
		w.emitBackfillStatus(key, "timeout", 0, false)
	}
}

// noteItemReceived records that a new item arrived for a pending want (a matching
// Kind-1 event, or a ref from a WantRefsResponse) and emits a "receiving" progress
// update. hasMore signals a refs-response hit the maxRefsPerResponse cap, meaning more
// results likely exist beyond what was returned.
func (w *WantlistManager) noteItemReceived(key string, hasMore bool) {
	w.pendingMu.Lock()
	pw, ok := w.pending[key]
	if ok {
		pw.newItems++
	}
	count := 0
	if ok {
		count = pw.newItems
	}
	w.pendingMu.Unlock()
	if !ok {
		return // no longer pending (already resolved) — nothing to update
	}
	w.emitBackfillStatus(key, "receiving", count, hasMore)
}

func (w *WantlistManager) emitBackfillStatus(queryID, state string, newItemsCount int, hasMore bool) {
	if w.emitToUI == nil {
		return
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"event_type":      "backfill_status",
		"query_id":        queryID,
		"state":           state,
		"new_items_count": newItemsCount,
		"has_more":        hasMore,
	})
	w.emitToUI("event", "rendezvous", "backfill_status", payload)
}

// HandleCandidateEvent is registered against a broad Kind-1 subscription so incoming
// posts can be matched against any pending "event" or "author-range mode:full" want —
// there's no explicit "this fulfills your want" signal on the wire for a plain
// republish, so this just checks whether an arriving event's shape matches something
// currently pending.
func (w *WantlistManager) HandleCandidateEvent(_ context.Context, ev *nostr.Event) {
	w.pendingMu.Lock()
	var matchedKeys []string
	for key, pw := range w.pending {
		switch pw.query.Type {
		case WantTypeEvent:
			if ev.ID == pw.query.EventID {
				matchedKeys = append(matchedKeys, key)
			}
		case WantTypeAuthorRange:
			if pw.query.Mode == "full" && ev.PubKey == pw.query.Author &&
				withinRange(int64(ev.CreatedAt), pw.query.Since, pw.query.Until) {
				matchedKeys = append(matchedKeys, key)
			}
		}
	}
	w.pendingMu.Unlock()

	for _, key := range matchedKeys {
		w.noteItemReceived(key, false)
	}
}

// HandleWikiCandidateEvent is registered against a kind-30818 (wiki article)
// subscription, matching arriving revisions against any pending "d-tag" want — the
// parameterized-replaceable-event counterpart to HandleCandidateEvent's Kind-1 match.
func (w *WantlistManager) HandleWikiCandidateEvent(_ context.Context, ev *nostr.Event) {
	a, err := wiki.ParseWikiArticle(ev)
	if err != nil {
		return
	}

	w.pendingMu.Lock()
	var matchedKeys []string
	for key, pw := range w.pending {
		if pw.query.Type != WantTypeDTag || pw.query.Kind != ev.Kind || pw.query.DTag != a.DTag {
			continue
		}
		if pw.query.Author != "" && pw.query.Author != ev.PubKey {
			continue
		}
		matchedKeys = append(matchedKeys, key)
	}
	w.pendingMu.Unlock()

	for _, key := range matchedKeys {
		w.noteItemReceived(key, false)
	}
}

// HandleRefsResponse is registered against the Kind-21001 subscription. Each
// referenced event not already stored locally triggers a follow-up BroadcastEvent —
// this is the "requester follows up per-id" half of refs mode described in the plan.
func (w *WantlistManager) HandleRefsResponse(ctx context.Context, ev *nostr.Event) {
	resp, err := ParseWantRefsResponse(ev)
	if err != nil {
		return
	}

	w.pendingMu.Lock()
	var matchedKey string
	for key, pw := range w.pending {
		if pw.query.WantID == resp.WantEventID {
			matchedKey = key
			break
		}
	}
	w.pendingMu.Unlock()

	if matchedKey != "" {
		hasMore := len(resp.Refs) >= maxRefsPerResponse
		w.noteItemReceived(matchedKey, hasMore)
	}

	for _, ref := range resp.Refs {
		if _, err := w.db.Q.GetPostById(ctx, ref.EventID); err == nil {
			continue // already have it
		}
		w.BroadcastEvent(ctx, ref.EventID)
	}
}

func withinRange(ts, since, until int64) bool {
	if since > 0 && ts < since {
		return false
	}
	if until > 0 && ts > until {
		return false
	}
	return true
}

var (
	wantlistMgrMu sync.Mutex
	wantlistMgrs  = make(map[*store.DB]*WantlistManager)
)

// getOrCreateWantlistManager returns one WantlistManager per *store.DB — see
// getOrCreateBridger's doc comment in bridge.go for why this must be keyed per-engine
// rather than a single process-wide singleton.
func getOrCreateWantlistManager(db *store.DB, emitToUI func(typ, mod, op string, payload []byte)) *WantlistManager {
	wantlistMgrMu.Lock()
	defer wantlistMgrMu.Unlock()
	if w, ok := wantlistMgrs[db]; ok {
		return w
	}
	w := newWantlistManager(db, emitToUI)
	wantlistMgrs[db] = w
	return w
}

// RegisterWantlistSync registers the requester-side subscriptions: a broad Kind-1
// listener (to catch fulfillments of pending "event"/"author-range mode:full" wants)
// and the Kind-21001 refs-response listener. Fulfillment (answering others' wants) is
// registered separately in gossip_sync.go.
func RegisterWantlistSync(ctx context.Context, db *store.DB, registry *relay.Registry, emitToUI func(typ, mod, op string, payload []byte)) {
	w := getOrCreateWantlistManager(db, emitToUI)

	registry.Register(relay.Subscription{
		Name:    "rendezvous-wantlist-candidates",
		Filters: nostr.Filters{{Kinds: []int{1}}},
		Handler: w.HandleCandidateEvent,
	})

	// Separate, kind-30818-scoped subscription for wiki article d-tag wants — kept
	// distinct from the Kind-1 one above rather than broadening it, so the Kind-1
	// assumption in HandleCandidateEvent stays intentional and easy to reason about.
	registry.Register(relay.Subscription{
		Name:    "rendezvous-wantlist-candidates-wiki",
		Filters: nostr.Filters{{Kinds: []int{wiki.KindWikiArticle}}},
		Handler: w.HandleWikiCandidateEvent,
	})

	registry.Register(relay.Subscription{
		Name:    "rendezvous-wantlist-refs",
		Filters: nostr.Filters{{Kinds: []int{KindWantRefsResponse}}},
		Handler: w.HandleRefsResponse,
	})

	log.Println("[rendezvous] Registered wantlist requester subscriptions")
}
