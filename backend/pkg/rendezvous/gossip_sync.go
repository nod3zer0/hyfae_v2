package rendezvous

import (
	"context"
	"encoding/json"
	"log"
	"math/rand"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	"nod3zer0/hyfae-v2/backend/pkg/wiki"
)

// Wantlist fulfiller side (Archive Mode): answers other peers' kind-21000 wants.
// Because wants are ephemeral, a node can only fulfill one if it's actively listening
// at that moment — RegisterFulfillmentSync's subscription must be a persistent
// background REQ, not an on-demand one (see the plan's §2 "Fulfiller requirement").
const (
	fulfillJitterMax = 5 * time.Second

	// fullModeMaxWidth bounds how wide an author-range want can be and still be
	// answered with mode:"full" (direct republish of every matching event) rather
	// than being forced into mode:"refs" — required so a wide/unbounded range can't
	// turn into an uncontrolled burst of republishes from one want.
	fullModeMaxWidth = 24 * time.Hour

	fulfillQueryLimit = 200 // defense in depth alongside the width threshold above
)

// Fulfiller holds the manager reference, wired up late for the same reason as
// bridge.go's Bridger and wantlist.go's WantlistManager — RegisterFulfillmentSync runs
// before the manager exists.
type Fulfiller struct {
	db *store.DB

	mu  sync.Mutex
	mgr *relay.Manager
}

func newFulfiller(db *store.DB) *Fulfiller {
	return &Fulfiller{db: db}
}

func (f *Fulfiller) SetManager(mgr *relay.Manager) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mgr = mgr
}

func (f *Fulfiller) manager() *relay.Manager {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.mgr
}

// handleWant is the relay.Subscription handler for kind 21000. It only parses and
// dispatches — the actual work happens in a goroutine so a slow/jittered fulfillment
// never blocks the shared per-relay dispatch loop (Manager.subscribeRelay) from
// processing subsequent events.
func (f *Fulfiller) handleWant(ctx context.Context, ev *nostr.Event) {
	q, err := ParseWantQuery(ev)
	if err != nil {
		return
	}
	go f.tryFulfill(context.Background(), q)
}

func (f *Fulfiller) tryFulfill(ctx context.Context, q *WantQuery) {
	mgr := f.manager()
	if mgr == nil {
		return
	}

	key := q.Key()
	if f.alreadyFulfilled(ctx, key) {
		return
	}

	// Jittered passive-listening delay: spreads out when different fulfillers
	// respond, and gives time for another peer's (or our own earlier) fulfillment to
	// land before committing to redundant work.
	jitter := time.Duration(rand.Int63n(int64(fulfillJitterMax)))
	select {
	case <-time.After(jitter):
	case <-ctx.Done():
		return
	}

	if f.alreadyFulfilled(ctx, key) {
		return
	}
	fulfilled := false
	switch q.Type {
	case WantTypeEvent:
		fulfilled = f.fulfillEvent(ctx, mgr, q)
	case WantTypeAuthorRange:
		fulfilled = f.fulfillAuthorRange(ctx, mgr, q)
	case WantTypeTagRange:
		fulfilled = f.fulfillTagRange(ctx, mgr, q)
	case WantTypeDTag:
		fulfilled = f.fulfillDTag(ctx, mgr, q)
	}

	if fulfilled {
		f.recordFulfilled(ctx, key)
	}
}

func (f *Fulfiller) alreadyFulfilled(ctx context.Context, key string) bool {
	_, err := f.db.Q.GetWantlistCacheEntry(ctx, key)
	return err == nil
}

func (f *Fulfiller) recordFulfilled(ctx context.Context, key string) {
	me, _ := f.db.Q.GetUser(ctx)
	if err := f.db.Q.UpsertWantlistCacheEntry(ctx, dbgen.UpsertWantlistCacheEntryParams{
		WantKey:     key,
		FulfilledBy: me.NostrPub,
	}); err != nil {
		log.Printf("[rendezvous] fulfiller: failed to record wantlist_cache entry for %s: %v", key, err)
	}
}

// fulfillEvent answers a want:event by republishing the exact original signed event,
// if this node has it (with a non-empty raw_event — older rows predating that column
// can't be republished, see schema.sql's comment on post.raw_event).
func (f *Fulfiller) fulfillEvent(ctx context.Context, mgr *relay.Manager, q *WantQuery) bool {
	post, err := f.db.Q.GetPostById(ctx, q.EventID)
	if err != nil || post.RawEvent == "" {
		return false
	}

	var evt nostr.Event
	if err := json.Unmarshal([]byte(post.RawEvent), &evt); err != nil {
		log.Printf("[rendezvous] fulfiller: failed to unmarshal raw_event for %s: %v", short(q.EventID), err)
		return false
	}

	mgr.PublishToAll(ctx, evt)
	log.Printf("[rendezvous] fulfilled want:event %s", short(q.EventID))
	return true
}

// fulfillAuthorRange answers a want:author-range, either by republishing full events
// (mode:"full", only within fullModeMaxWidth) or by responding with a compact
// KindWantRefsResponse (mode:"refs", or forced when the range is too wide to safely
// answer in full).
func (f *Fulfiller) fulfillAuthorRange(ctx context.Context, mgr *relay.Manager, q *WantQuery) bool {
	rows, err := f.db.Q.GetPostsByAuthorInRange(ctx, dbgen.GetPostsByAuthorInRangeParams{
		AuthorPub: q.Author,
		Column2:   q.Since,
		Column3:   q.Until,
		Limit:     fulfillQueryLimit,
	})
	if err != nil || len(rows) == 0 {
		return false
	}

	if !canAnswerInFull(q) {
		return f.respondWithRefs(ctx, mgr, q, postsToRefs(rows))
	}

	count := 0
	for _, post := range rows {
		if post.RawEvent == "" {
			continue
		}
		var evt nostr.Event
		if err := json.Unmarshal([]byte(post.RawEvent), &evt); err != nil {
			continue
		}
		mgr.PublishToAll(ctx, evt)
		count++
	}
	if count == 0 {
		return false
	}
	log.Printf("[rendezvous] fulfilled want:author-range %s (%d events, full mode)", short(q.Author), count)
	return true
}

// fulfillTagRange answers a want:tag-range — always mode:"refs" per the design (a tag
// range can span many unrelated authors' posts, so an unbounded full-content response
// isn't safe to offer at all).
func (f *Fulfiller) fulfillTagRange(ctx context.Context, mgr *relay.Manager, q *WantQuery) bool {
	rows, err := f.db.Q.GetPostsByTagInRange(ctx, dbgen.GetPostsByTagInRangeParams{
		TagName: q.Tag,
		Column2: q.Since,
		Column3: q.Until,
		Limit:   fulfillQueryLimit,
	})
	if err != nil || len(rows) == 0 {
		return false
	}

	refs := make([]WantRef, 0, len(rows))
	for _, r := range rows {
		refs = append(refs, WantRef{EventID: r.EventID, CreatedAt: r.CreatedAt})
	}
	return f.respondWithRefs(ctx, mgr, q, refs)
}

// fulfillDTag answers a want:d-tag (e.g. a NIP-54 wiki article revision) by
// republishing the matching head revision(s) in full. Always full mode, never refs:
// unlike author-range/tag-range, per-d-tag author counts are small (competing article
// authors, not a feed-scale volume), so the amplification concern that motivates refs
// mode elsewhere doesn't apply here.
func (f *Fulfiller) fulfillDTag(ctx context.Context, mgr *relay.Manager, q *WantQuery) bool {
	if q.Kind != wiki.KindWikiArticle {
		return false // only wiki articles are wired up as a d-tag want target so far
	}

	var rows []dbgen.WikiArticle
	if q.Author != "" {
		row, err := f.db.Q.GetWikiArticleHead(ctx, dbgen.GetWikiArticleHeadParams{DTag: q.DTag, AuthorPub: q.Author})
		if err != nil {
			return false
		}
		rows = []dbgen.WikiArticle{row}
	} else {
		heads, err := f.db.Q.ListWikiHeadsByDTag(ctx, q.DTag)
		if err != nil || len(heads) == 0 {
			return false
		}
		rows = heads
	}

	count := 0
	for _, wa := range rows {
		if wa.RawEvent == "" {
			continue
		}
		var evt nostr.Event
		if err := json.Unmarshal([]byte(wa.RawEvent), &evt); err != nil {
			continue
		}
		mgr.PublishToAll(ctx, evt)
		count++
	}
	if count == 0 {
		return false
	}
	log.Printf("[rendezvous] fulfilled want:d-tag %s (%d revision(s))", short(q.DTag), count)
	return true
}

func (f *Fulfiller) respondWithRefs(ctx context.Context, mgr *relay.Manager, q *WantQuery, refs []WantRef) bool {
	if len(refs) == 0 {
		return false
	}
	resp := BuildWantRefsResponse(q.WantID, refs) // BuildWantRefsResponse enforces the 50-ref cap

	me, err := f.db.Q.GetUser(ctx)
	if err != nil {
		log.Printf("[rendezvous] fulfiller: no active user, cannot sign refs response: %v", err)
		return false
	}
	if err := resp.Sign(me.EncryptedNostrPriv); err != nil {
		log.Printf("[rendezvous] fulfiller: failed to sign refs response: %v", err)
		return false
	}

	mgr.PublishToAll(ctx, resp)
	log.Printf("[rendezvous] fulfilled want:%s %s with %d ref(s)", q.Type, short(q.Key()), len(resp.Tags)-1)
	return true
}

// canAnswerInFull decides whether an author-range want may be answered with direct
// republishes rather than refs. Explicit mode:"refs" always wins; an unbounded
// (until=0) or overly-wide range forces refs regardless of what the requester asked
// for, since a full-content response has to stay bounded in size.
func canAnswerInFull(q *WantQuery) bool {
	if q.Mode == "refs" {
		return false
	}
	if q.Until == 0 {
		return false
	}
	width := time.Duration(q.Until-q.Since) * time.Second
	return width <= fullModeMaxWidth
}

func postsToRefs(posts []dbgen.Post) []WantRef {
	refs := make([]WantRef, 0, len(posts))
	for _, p := range posts {
		refs = append(refs, WantRef{EventID: p.EventID, CreatedAt: p.CreatedAt})
	}
	return refs
}

var (
	fulfillerMu sync.Mutex
	fulfillers  = make(map[*store.DB]*Fulfiller)
)

// getOrCreateFulfiller returns one Fulfiller per *store.DB — see getOrCreateBridger's
// doc comment in bridge.go for why this must be keyed per-engine rather than a single
// process-wide singleton.
func getOrCreateFulfiller(db *store.DB) *Fulfiller {
	fulfillerMu.Lock()
	defer fulfillerMu.Unlock()
	if f, ok := fulfillers[db]; ok {
		return f
	}
	f := newFulfiller(db)
	fulfillers[db] = f
	return f
}

// RegisterFulfillmentSync registers the persistent kind-21000 subscription that
// answers other peers' wants, and starts the wantlist_cache prune loop.
func RegisterFulfillmentSync(ctx context.Context, db *store.DB, registry *relay.Registry) {
	f := getOrCreateFulfiller(db)

	registry.Register(relay.Subscription{
		Name:    "rendezvous-wantlist-fulfill",
		Filters: nostr.Filters{{Kinds: []int{KindWantEvent}}},
		Handler: f.handleWant,
	})

	go pruneWantlistCacheLoop(ctx, db)

	log.Println("[rendezvous] Registered wantlist fulfillment subscription")
}

func pruneWantlistCacheLoop(ctx context.Context, db *store.DB) {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := db.Q.PruneWantlistCache(ctx); err != nil {
				log.Printf("[rendezvous] Failed to prune wantlist_cache: %v", err)
			}
		}
	}
}
