package localrelay

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/fiatjaf/eventstore/slicestore"
	"github.com/fiatjaf/khatru"
	"github.com/nbd-wtf/go-nostr"
)

type LocalRelay struct {
	relay  *khatru.Relay
	server *http.Server
	URL    string
	store  *slicestore.SliceStore
	// storeMu serializes the slicestore access (shared by pointer with
	// the hooks below). The store's own comparator dereferences event
	// pointers during its binary search, and a concurrent SaveEvent
	// mid-search segfaults the reader — the crash the resilience
	// showcase's heavier connection churn kept tripping. The app's real
	// relays run behind databases with their own serialization; the
	// testbench owes its stores the same.
	storeMu *sync.Mutex
}

// Count reports how many events the relay's store currently holds for
// filter — the hyfsim relay-fabric report's per-hub stored-event
// numbers (relay-topology ticket 02): a hub holding zero of some kind is
// direct evidence that kind never crossed to this hub, which no client
// view alone can distinguish from "the client never looked".
func (lr *LocalRelay) Count(ctx context.Context, filter nostr.Filter) (int64, error) {
	return lr.store.CountEvents(ctx, filter)
}

func Start(addr string) (*LocalRelay, error) {
	rl := khatru.NewRelay()
	rl.Info.Name = "hyfae-testbench"
	rl.Info.Description = "Local testbench relay"

	store := &slicestore.SliceStore{}
	store.Init()
	storeMu := &sync.Mutex{}

	rl.StoreEvent = append(rl.StoreEvent, func(ctx context.Context, ev *nostr.Event) error {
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
		log.Printf("[localrelay] storing event kind=%d id=%s p=%s", ev.Kind, ev.ID[:8], pTag)
		storeMu.Lock()
		defer storeMu.Unlock()
		return store.SaveEvent(ctx, ev)
	})
	// QueryEvents materializes the whole result under the store lock and
	// hands back an already-closed channel: the store's own query does
	// its binary search on the caller's goroutine, so a query that
	// returns a lazily-fed channel would race the lock it released. The
	// caller's ctx cancel still applies to the drain below.
	rl.QueryEvents = append(rl.QueryEvents, func(ctx context.Context, filter nostr.Filter) (chan *nostr.Event, error) {
		storeMu.Lock()
		ch, err := store.QueryEvents(ctx, filter)
		if err != nil {
			storeMu.Unlock()
			return nil, err
		}
		events := make([]*nostr.Event, 0, 16)
		for {
			select {
			case ev, ok := <-ch:
				if !ok {
					storeMu.Unlock()
					out := make(chan *nostr.Event, len(events))
					for _, ev := range events {
						out <- ev
					}
					close(out)
					return out, nil
				}
				events = append(events, ev)
			case <-ctx.Done():
				storeMu.Unlock()
				return nil, ctx.Err()
			}
		}
	})
	rl.DeleteEvent = append(rl.DeleteEvent, func(ctx context.Context, ev *nostr.Event) error {
		storeMu.Lock()
		defer storeMu.Unlock()
		return store.DeleteEvent(ctx, ev)
	})
	rl.ReplaceEvent = append(rl.ReplaceEvent, func(ctx context.Context, ev *nostr.Event) error {
		storeMu.Lock()
		defer storeMu.Unlock()
		return store.ReplaceEvent(ctx, ev)
	})
	rl.CountEvents = append(rl.CountEvents, func(ctx context.Context, filter nostr.Filter) (int64, error) {
		storeMu.Lock()
		defer storeMu.Unlock()
		return store.CountEvents(ctx, filter)
	})

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("localrelay: listen %s: %w", addr, err)
	}

	wsURL := fmt.Sprintf("ws://%s", listener.Addr().String())

	srv := &http.Server{Handler: rl}

	go func() {
		if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Printf("[localrelay] server error: %v", err)
		}
	}()

	log.Printf("[localrelay] Listening on %s", wsURL)

	return &LocalRelay{
		relay:   rl,
		server:  srv,
		URL:     wsURL,
		storeMu: storeMu,
		store:   store,
	}, nil
}

func (lr *LocalRelay) Stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return lr.server.Shutdown(ctx)
}
