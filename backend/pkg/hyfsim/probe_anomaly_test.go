package hyfsim

// Ticket 13 minimal repro: one hub, one churn client (subscribe/cancel
// storm), one probe client querying continuously. When a probe query goes
// hook-silent (the hub's QueryEvents hook not called) while the store
// holds matching events, the repro is deterministic and the hub-side
// frame accounting localizes the loss.

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/localrelay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func TestProbeTransportAnomaly(t *testing.T) {
	hub, err := localrelay.Start("127.0.0.1:0")
	if err != nil {
		t.Fatalf("hub: %v", err)
	}
	defer func() { _ = hub.Stop() }()

	// The author whose posts the probe queries.
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity: %v", err)
	}
	pubkey := id.Signer.Pubkey()

	// Publisher: plants 2 posts through a raw client.
	pub, err := nostr.RelayConnect(context.Background(), hub.URL)
	if err != nil {
		t.Fatalf("pub dial: %v", err)
	}
	defer pub.Close()
	for n := range 2 {
		note := network.Note{
			Kind: network.KindTextNote, Content: fmt.Sprintf("post %d", n), Timestamp: time.Now(),
			Author: social.Contact{Node: social.NewNode(pubkey, "")},
		}
		signed, err := network.SignNote(id.Signer, note)
		if err != nil {
			t.Fatalf("sign: %v", err)
		}
		var evt nostr.Event
		if err := json.Unmarshal(signed.Raw, &evt); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		pctx, pcancel := context.WithTimeout(context.Background(), 5*time.Second)
		err = pub.Publish(pctx, evt)
		pcancel()
		if err != nil {
			t.Fatalf("publish: %v", err)
		}
	}

	held, err := hub.Count(context.Background(), nostr.Filter{Kinds: []int{1}, Authors: []string{pubkey}})
	if err != nil || held != 2 {
		t.Fatalf("store should hold 2 posts, got %v/%v", held, err)
	}
	t.Logf("REPRO store holds %d posts", held)

	stop := make(chan struct{})
	var churnLoops atomic.Int64
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			since := nostr.Timestamp(time.Now().Add(-time.Hour).Unix())
			for {
				select {
				case <-stop:
					return
				default:
				}
				// The study's churn shape: each replan dials FRESH
				// connections and the old ones linger established — the
				// pool's ~4400 unexplained removals plus the ~9000 live
				// sockets. Hold every dial open, never close.
				rl, err := nostr.RelayConnect(context.Background(), hub.URL)
				if err != nil {
					continue
				}
				_, serr := rl.Subscribe(context.Background(), nostr.Filters{{
					Kinds: []int{1, 6, 7}, Authors: []string{pubkey}, Since: &since,
				}})
				if serr == nil {
					churnLoops.Add(1)
				}
				time.Sleep(8 * time.Millisecond)
			}
		}()
	}

	// The probe client: the same query shape as the study's wire probe.
	// In the study the query rides a pooled connection shared with 5-6
	// live REQ legs; replicate that — subscribe to the six study shapes
	// first, hold them live, then run the query loop on the same conn.
	probe, err := nostr.RelayConnect(context.Background(), hub.URL)
	if err != nil {
		t.Fatalf("probe dial: %v", err)
	}
	defer probe.Close()

	since := nostr.Timestamp(time.Now().Add(-time.Hour).Unix())
	legShapes := []nostr.Filter{
		{Kinds: []int{1985, 1059, 1111, 0, 3, 5}}, // control-family kinds the study's control leg carries
		{Kinds: []int{1, 6, 7}, Authors: []string{pubkey}, Since: &since},
		{Kinds: []int{1, 6, 7}}, // serve-read: kinds-only
		{Kinds: network.CoordinationKinds()},
		{Kinds: []int{30011}, Authors: []string{pubkey}, Since: &since},
		{Kinds: []int{1059}, Authors: []string{pubkey}, Since: &since},
	}
	for i := range legShapes {
		sub, serr := probe.Subscribe(context.Background(), nostr.Filters{legShapes[i]})
		if serr != nil {
			t.Fatalf("probe leg %d: %v", i, serr)
		}
		defer sub.Unsub()
	}

	deadline := time.Now().Add(30 * time.Second)
	queries, hits, silent := 0, 0, 0
	for time.Now().Before(deadline) {
		qctx, qcancel := context.WithTimeout(context.Background(), 10*time.Second)
		evs, qerr := probe.QuerySync(qctx, nostr.Filter{
			Kinds: []int{1}, Authors: []string{pubkey}, Since: &since,
		})
		qcancel()
		queries++
		if qerr != nil {
			t.Logf("REPRO query %d: err=%v after %d queries", queries, qerr, queries)
			break
		}
		if len(evs) > 0 {
			hits++
		} else {
			silent++
			if silent == 1 {
				t.Logf("REPRO first silent query at #%d (churn loops so far: %d)", queries, churnLoops.Load())
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	close(stop)
	wg.Wait()
	t.Logf("REPRO queries=%d hits=%d silent=%d churnLoops=%d", queries, hits, silent, churnLoops.Load())
	if silent > 0 {
		t.Fatalf("REPRO: %d of %d queries went hook-silent under churn", silent, queries)
	}
}
