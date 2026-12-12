package localrelay

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fiatjaf/eventstore"
	"github.com/fiatjaf/eventstore/slicestore"
	"github.com/fiatjaf/khatru"
	"github.com/nbd-wtf/go-nostr"
)

// storeHookBudget caps every store hook's context. The slicestore hands
// back lazily-fed channels and honors ctx.Done on each send, so a starved
// feeder (millions of goroutines competing for the scheduler) releases
// the store lock within this budget instead of holding it for minutes.
// 120s (up from 30s): a coordination REQ replays the hub's whole
// coordination archive — thousands of presence editions, wants, claims —
// and the materialization is the replay's carrier. A 30s budget truncated
// it to a handful of events: the acks stored on the hub never reached the
// subscriber's replay, so ack-backed coverage evidence could not rebuild
// even after the ack kind was made storable (31007). The budget releases
// the lock, never the replay: the slicestore still honors ctx.Done per
// send, so a starved feeder releases within 120s instead of minutes.
const storeHookBudget = 120 * time.Second

type LocalRelay struct {
	relay  *khatru.Relay
	server *http.Server
	URL    string
	store  *slicestore.SliceStore
	// queryDelay is the optional real-relay response delay in nanoseconds.
	// Atomic because relayhub activates it after seeding while readers run.
	queryDelay atomic.Int64
	// storeMu serializes the slicestore access (shared by pointer with
	// the hooks below). The store's own comparator dereferences event
	// pointers during its binary search, and a concurrent SaveEvent
	// mid-search segfaults the reader — the crash the resilience
	// showcase's heavier connection churn kept tripping. The app's real
	// relays run behind databases with their own serialization; the
	// testbench owes its stores the same.
	storeMu *sync.RWMutex
}

// Count reports how many events the relay's store currently holds for
// filter — the hyfsim relay-fabric report's per-hub stored-event
// numbers (relay-topology ticket 02): a hub holding zero of some kind is
// direct evidence that kind never crossed to this hub, which no client
// view alone can distinguish from "the client never looked".
//
// diagnosticLock acquires storeMu for a direct (out-of-band) store read
// without queueing behind the wire hooks' continuous traffic. The hooks
// are bounded at storeHookBudget each, but during a churn storm hundreds
// of REQ handlers queue on this mutex and an unbounded Lock on the
// diagnostic path starves behind them for minutes (observed: goroutine 8
// parked 13 minutes in the offline-recovery scenario). Go's mutex has no
// fairness, so a direct reader must poll: TryLock in short bursts for
// diagnosticLockBudget, then give up — the caller's fallback logic
// already tolerates a failed probe (it retries on the next tick), and a
// diagnostic that wedges the study is worse than one that misses a read.
func (lr *LocalRelay) diagnosticLock() func() {
	deadline := time.Now().Add(diagnosticLockBudget)
	for {
		if lr.storeMu.TryRLock() {
			return lr.storeMu.RUnlock
		}
		if time.Now().After(deadline) {
			return nil
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// diagnosticLockBudget bounds a direct store read's wait for the store
// mutex before reporting failure to the caller (ADR 0048: every rate and
// budget is a named constant).
const diagnosticLockBudget = 2 * time.Second

func (lr *LocalRelay) Count(ctx context.Context, filter nostr.Filter) (int64, error) {
	if unlock := lr.diagnosticLock(); unlock != nil {
		defer unlock()
	} else {
		return 0, fmt.Errorf("localrelay: store busy, diagnostic read skipped")
	}
	return lr.store.CountEvents(ctx, filter)
}

// Wipe deletes every event the relay's store holds — the relay-amnesia
// fault's write half (the reconciliation-continuity scenario): the
// relay survives as a process and its sockets stay up, but its stored
// history is gone. Serialized under the same diagnostic lock as Count,
// so a wipe never races a save's binary search.
func (lr *LocalRelay) Wipe() (int, error) {
	if unlock := lr.diagnosticLock(); unlock != nil {
		defer unlock()
	} else {
		return 0, fmt.Errorf("localrelay: store busy, diagnostic read skipped")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	all, err := lr.store.QueryEvents(ctx, nostr.Filter{})
	if err != nil {
		return 0, fmt.Errorf("localrelay: query for wipe: %w", err)
	}
	deleted := 0
	for evt := range all {
		if err := lr.store.DeleteEvent(ctx, evt); err != nil {
			return deleted, fmt.Errorf("localrelay: delete during wipe: %w", err)
		}
		deleted++
	}
	return deleted, nil
}

func Start(addr string, queryDelay ...time.Duration) (*LocalRelay, error) {
	localRelay := &LocalRelay{}
	if len(queryDelay) > 0 && queryDelay[0] > 0 {
		localRelay.queryDelay.Store(int64(queryDelay[0]))
	}
	rl := khatru.NewRelay()
	rl.Info.Name = "hyfae-testbench"
	rl.Info.Description = "Local testbench relay"

	store := &slicestore.SliceStore{}
	store.Init()
	// The slicestore caps every query replay at MaxLimit (default 500,
	// newest first). A real relay's database has no such cap at the scale
	// this testbench models; leaving the default silently truncates every
	// REQ replay to the newest 500 matching events, which at fabric
	// density means a subscriber's coordination REQ never replays the
	// want editions published more than a few seconds before it stood —
	// the negotiation's own traffic ages out of its own delivery window.
	// 50k covers a multi-hour study's coordination plane with headroom.
	store.MaxLimit = 50000
	storeMu := &sync.RWMutex{}

	// hookBudget bounds every store operation's context. The slicestore
	// hands back lazily-fed channels (ReplaceEvent queries-before-
	// replacing; the QueryEvents hook materializes), and its feeder
	// goroutine can sit unscheduled for minutes when the process
	// carries millions of goroutines — the static-overlay study's
	// churn does exactly that. Without a bound, one starved feeder
	// holds storeMu across the whole feed and every later hub
	// operation queues behind it (observed: an 11-minute ReplaceEvent
	// hang with the main test goroutine stuck on the same mutex). The
	// slicestore honors ctx.Done on every channel send, so a bounded
	// context releases the lock deterministically; a truncated replay
	// is recoverable (the library re-requests, the pump re-stands),
	// a hub that never answers is not.
	hookBudget := func(ctx context.Context) (context.Context, context.CancelFunc) {
		return context.WithTimeout(ctx, storeHookBudget)
	}

	// hubURLPtr lets hooks log which hub they serve; it is set once the
	// listener's address is known (the hooks are registered before the
	// listener binds, so they capture a pointer, not a value).
	hubURLPtr := new(string)
	lrURL := func() string { return *hubURLPtr }
	rl.StoreEvent = append(rl.StoreEvent, func(ctx context.Context, ev *nostr.Event) error {
		ctx, cancel := hookBudget(ctx)
		defer cancel()
		pTag := ""
		for _, t := range ev.Tags {
			if len(t) >= 2 && t[0] == "p" {
				pTag = t[1]
				break
			}
		}
		if pTag != "" && len(pTag) > 8 {
			pTag = pTag[:8]
		}
		log.Printf("[localrelay] storing event kind=%d id=%s p=%s hub=%s", ev.Kind, ev.ID[:8], pTag, lrURL())
		storeMu.Lock()
		defer storeMu.Unlock()
		return store.SaveEvent(ctx, ev)
	})
	// QueryEvents materializes the whole result under the store lock and
	// hands back an already-closed channel: the store's own query does
	// its binary search on the caller's goroutine, so a query that
	// returns a lazily-fed channel would race the lock it released. The
	// bounded ctx caps the drain (see hookBudget); the cancel still
	// applies below.

	rl.DeleteEvent = append(rl.DeleteEvent, func(ctx context.Context, ev *nostr.Event) error {
		ctx, cancel := hookBudget(ctx)
		defer cancel()
		storeMu.Lock()
		defer storeMu.Unlock()
		return store.DeleteEvent(ctx, ev)
	})
	rl.ReplaceEvent = append(rl.ReplaceEvent, func(ctx context.Context, ev *nostr.Event) error {
		// Replace is a d-tag semantic for addressable kinds: a
		// re-published edition supersedes its older one, and the
		// slicestore's ReplaceEvent (query the author's other events of
		// the kind, delete the older, store the new) implements exactly
		// that. khatru routes EVERY incoming event through these hooks
		// before StoreEvent, and a nil return reads as "replaced,
		// nothing to do" — returning nil for non-addressable kinds made
		// khatru skip the store entirely, which is how every event in
		// the adversary scenario vanished (zero storing events, empty
		// plans, dead test). A non-addressable event has no older
		// edition to supersede: the correct replacement is an
		// idempotent save — a duplicate event id is a no-op, anything
		// else is stored.
		if !nostr.IsAddressableKind(ev.Kind) {
			storeMu.Lock()
			defer storeMu.Unlock()
			err := store.SaveEvent(ctx, ev)
			if err == eventstore.ErrDupEvent {
				return nil
			}
			return err
		}
		ctx, cancel := hookBudget(ctx)
		defer cancel()
		storeMu.Lock()
		defer storeMu.Unlock()
		return store.ReplaceEvent(ctx, ev)
	})
	rl.CountEvents = append(rl.CountEvents, func(ctx context.Context, filter nostr.Filter) (int64, error) {
		ctx, cancel := hookBudget(ctx)
		defer cancel()
		storeMu.RLock()
		defer storeMu.RUnlock()
		return store.CountEvents(ctx, filter)
	})

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("localrelay: listen %s: %w", addr, err)
	}

	wsURL := fmt.Sprintf("ws://%s", listener.Addr().String())
	*hubURLPtr = wsURL

	srv := &http.Server{Handler: rl}

	go func() {
		if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Printf("[localrelay] server error: %v", err)
		}
	}()

	log.Printf("[localrelay] Listening on %s", wsURL)
	rl.QueryEvents = append(rl.QueryEvents, func(ctx context.Context, filter nostr.Filter) (chan *nostr.Event, error) {
		ctx, cancel := hookBudget(ctx)
		defer cancel()
		if os.Getenv("HYFSIM_HUBQUERY_TRACE") != "" {
			author := ""
			if len(filter.Authors) > 0 && len(filter.Authors[0]) > 8 {
				author = filter.Authors[0][:8]
			}
			log.Printf("hubquery-trace: ENTER hub=%s ctxErr=%v kinds=%v authors=%d author=%.8s limit=%d", wsURL, ctx.Err(), filter.Kinds, len(filter.Authors), author, filter.Limit)
		}
		if delay := time.Duration(localRelay.queryDelay.Load()); delay > 0 {
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		storeMu.RLock()
		ch, err := store.QueryEvents(ctx, filter)
		if err != nil {
			storeMu.RUnlock()
			return nil, err
		}
		events := make([]*nostr.Event, 0, 16)
		for {
			select {
			case ev, ok := <-ch:
				if !ok {
					storeMu.RUnlock()
					// Replay oldest-first. The slicestore's internal order is
					// newest-first, which put a REQ replay burst's newest
					// events at the head of every bounded buffer in the
					// delivery chain — so when the ingest loop's drain pace
					// forced overflow, drop-oldest evicted exactly the events
					// that had already survived one burst (the small
					// coordination evidence set: wants, claims, acks) while
					// the newest presence editions kept re-queueing ahead of
					// them. Oldest-first flips the eviction target: overflow
					// drops the newest, which is precisely the
					// loss-tolerant, self-republishing material (presence,
					// claims), and the once-published coordination evidence
					// rides at the head of the burst.
					slices.Reverse(events)
					out := make(chan *nostr.Event, len(events))
					for _, ev := range events {
						out <- ev
					}
					close(out)
					if os.Getenv("HYFSIM_HUBQUERY_TRACE") != "" {
						total, _ := store.CountEvents(ctx, nostr.Filter{})
						var sinceV nostr.Timestamp
						if filter.Since != nil {
							sinceV = *filter.Since
						}
						kindCounts := map[int]int{}
						for _, ev := range events {
							kindCounts[ev.Kind]++
						}
						log.Printf("hubquery-trace: hub=%s kinds=%v since=%v storeTotal=%d matched=%d byKind=%v",
							wsURL, filter.Kinds, sinceV, total, len(events), kindCounts)
					}
					return out, nil
				}
				events = append(events, ev)
			case <-ctx.Done():
				storeMu.RUnlock()
				return nil, ctx.Err()
			}
		}
	})

	localRelay.relay = rl
	localRelay.server = srv
	localRelay.URL = wsURL
	localRelay.storeMu = storeMu
	localRelay.store = store
	return localRelay, nil
}

// SetQueryDelay changes the real relay's response delay after startup,
// allowing relayhub to seed at full speed before delaying profile traffic.
func (lr *LocalRelay) SetQueryDelay(delay time.Duration) {
	lr.queryDelay.Store(int64(delay))
}

// Seed adds events through the relay's own add pipeline, as if a client
// had published them — the deterministic-network fixture the widen-saves
// e2e flow needs: a tag whose feed the widen can actually fetch must
// exist on the hub, and a flow that only exercises the EMPTY path
// vacuously passes any bug in the fetch/save half (the 2026-12-10
// widen deadlock shipped exactly through that hole: the hermetic hub
// served no tag content, so no widen-with-results ever ran). AddEvent
// runs the normal pipeline (RejectEvent hooks, dedup, StoreEvent into
// the slicestore) and BROADCASTS to connected subscribers, so a flow's
// standing subscriptions see the seed like real relay traffic; the
// signature check is the websocket path's, not this one's, but the
// seed signs honestly anyway (a fixed throwaway key in relayhub's
// seed mode) so ingesting nodes' DeliverWireEvent id+sig gates pass.
func (lr *LocalRelay) Seed(ctx context.Context, events ...*nostr.Event) error {
	for _, ev := range events {
		if _, err := lr.relay.AddEvent(ctx, ev); err != nil {
			return fmt.Errorf("localrelay: seed %s: %w", ev.ID[:8], err)
		}
	}
	return nil
}

func (lr *LocalRelay) Stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return lr.server.Shutdown(ctx)
}

// QueryEvents returns the stored events matching filter, materialized —
// the diagnostic path that reads the slicestore directly, bypassing the
// WS layer entirely. The studies' fallback fetch uses this when the
// network transport provably drops a query that the store can answer.
// The storeHookBudget caps the drain and diagnosticLock bounds the wait
// for the mutex: an unbounded variant of either pinned storeMu for
// 13 minutes in the offline-recovery scenario's dump.
func (lr *LocalRelay) QueryEvents(ctx context.Context, filter nostr.Filter) ([]*nostr.Event, error) {
	ctx, cancel := context.WithTimeout(ctx, storeHookBudget)
	defer cancel()
	if unlock := lr.diagnosticLock(); unlock != nil {
		defer unlock()
	} else {
		return nil, fmt.Errorf("localrelay: store busy, diagnostic read skipped")
	}
	ch, err := lr.store.QueryEvents(ctx, filter)
	if err != nil {
		return nil, err
	}
	events := make([]*nostr.Event, 0, 16)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return events, nil
			}
			events = append(events, ev)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
