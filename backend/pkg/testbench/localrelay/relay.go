package localrelay

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/fiatjaf/eventstore/slicestore"
	"github.com/fiatjaf/khatru"
	"github.com/nbd-wtf/go-nostr"
)

type LocalRelay struct {
	relay  *khatru.Relay
	server *http.Server
	URL    string
}

func Start(addr string) (*LocalRelay, error) {
	rl := khatru.NewRelay()
	rl.Info.Name = "hyfae-testbench"
	rl.Info.Description = "Local testbench relay"

	store := &slicestore.SliceStore{}
	store.Init()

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
		return store.SaveEvent(ctx, ev)
	})
	rl.QueryEvents = append(rl.QueryEvents, store.QueryEvents)
	rl.DeleteEvent = append(rl.DeleteEvent, store.DeleteEvent)
	rl.ReplaceEvent = append(rl.ReplaceEvent, store.ReplaceEvent)
	rl.CountEvents = append(rl.CountEvents, store.CountEvents)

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
		relay:  rl,
		server: srv,
		URL:    wsURL,
	}, nil
}

func (lr *LocalRelay) Stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return lr.server.Shutdown(ctx)
}
