package network_test

import (
	"encoding/json"
	"fmt"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/localrelay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

func startTestRelay(t *testing.T) string {
	t.Helper()
	relay, err := localrelay.Start("127.0.0.1:0")
	if err != nil {
		t.Fatalf("localrelay.Start: %v", err)
	}
	t.Cleanup(func() { relay.Stop() })
	return relay.URL
}

func signedRaw(t *testing.T, priv string, kind int, content string) []byte {
	t.Helper()
	pub, err := nostr.GetPublicKey(priv)
	if err != nil {
		t.Fatalf("GetPublicKey: %v", err)
	}
	evt := nostr.Event{
		PubKey:    pub,
		Kind:      kind,
		Content:   content,
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"t", "golang"}},
	}
	if err := evt.Sign(priv); err != nil {
		t.Fatalf("Sign: %v", err)
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	return raw
}

func TestWSSDialer_PublishThenQueryRoundTripsAgainstARealRelay(t *testing.T) {
	url := startTestRelay(t)

	d := &network.WSSDialer{}
	conn, err := d.Dial(network.Address{Transport: network.TransportWSS, Addr: url})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()

	priv := nostr.GeneratePrivateKey()
	raw := signedRaw(t, priv, 1, "hello real relay")

	if err := conn.Publish(network.Note{Raw: raw}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	notes, err := conn.Query(network.Filter{Kinds: []int{1}})
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(notes) != 1 {
		t.Fatalf("Query returned %d notes, want 1", len(notes))
	}
	if notes[0].Content != "hello real relay" {
		t.Fatalf("Content = %q, want %q", notes[0].Content, "hello real relay")
	}
	if len(notes[0].Tags) != 1 || notes[0].Tags[0] != "golang" {
		t.Fatalf("Tags = %v, want [golang]", notes[0].Tags)
	}
	if len(notes[0].Raw) == 0 {
		t.Fatal("returned note has no Raw form")
	}
}

func TestWSSDialer_PublishChargesByteMeter(t *testing.T) {
	url := startTestRelay(t)
	var charged int64
	d := &network.WSSDialer{ByteMeter: func(n int64) { charged += n }}
	conn, err := d.Dial(network.Address{Transport: network.TransportWSS, Addr: url})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()

	raw := signedRaw(t, nostr.GeneratePrivateKey(), 1, "metered publish")
	if err := conn.Publish(network.Note{Raw: raw}); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if charged != int64(len(raw)) {
		t.Fatalf("meter charged %d bytes, want %d for the successful publish", charged, len(raw))
	}
}

func TestWSSDialer_PublishRejectsAnUnsignedNote(t *testing.T) {
	url := startTestRelay(t)
	d := &network.WSSDialer{}
	conn, err := d.Dial(network.Address{Transport: network.TransportWSS, Addr: url})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()

	err = conn.Publish(network.Note{Content: "no raw form"})
	if err == nil {
		t.Fatal("expected Publish to reject a note with no signed Raw form")
	}
}

// TestWSSDialer_SubscribeReceivesALiveEvent passes functionally every run
// (see repeated non -race runs) but trips Go's race detector on a data race
// entirely inside go-nostr v0.52.3's own Relay.Close()/ConnectWithTLS
// internals (relay.go:576 vs relay.go:175), not in this package's code. It is
// a pre-existing upstream issue, not something fixable here.
func TestWSSDialer_SubscribeReceivesALiveEvent(t *testing.T) {
	url := startTestRelay(t)

	d := &network.WSSDialer{}
	subConn, err := d.Dial(network.Address{Transport: network.TransportWSS, Addr: url})
	if err != nil {
		t.Fatalf("Dial (subscriber): %v", err)
	}
	defer subConn.Close()

	events, cancel, err := subConn.Subscribe(network.Filter{Kinds: []int{1}})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer cancel()

	pubConn, err := d.Dial(network.Address{Transport: network.TransportWSS, Addr: url})
	if err != nil {
		t.Fatalf("Dial (publisher): %v", err)
	}
	defer pubConn.Close()

	priv := nostr.GeneratePrivateKey()
	raw := signedRaw(t, priv, 1, "live event")
	if err := pubConn.Publish(network.Note{Raw: raw}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	select {
	case n := <-events:
		if n.Content != "live event" {
			t.Fatalf("Content = %q, want %q", n.Content, "live event")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("subscription never received the published event")
	}
}

// This test passes functionally every run but, like
// TestWSSDialer_SubscribeReceivesALiveEvent, trips Go's race detector on the
// same pre-existing upstream data race inside go-nostr v0.52.3's own
// Relay.Close()/ConnectWithTLS internals — any Close() call exercises it,
// not something specific to this test or fixable here.
func TestWSSDialer_SubscribeCancelStopsTheForwardingGoroutineEvenWithAnUnreadEventPending(t *testing.T) {
	url := startTestRelay(t)

	d := &network.WSSDialer{}
	subConn, err := d.Dial(network.Address{Transport: network.TransportWSS, Addr: url})
	if err != nil {
		t.Fatalf("Dial (subscriber): %v", err)
	}
	defer subConn.Close()

	events, cancel, err := subConn.Subscribe(network.Filter{Kinds: []int{1}})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	pubConn, err := d.Dial(network.Address{Transport: network.TransportWSS, Addr: url})
	if err != nil {
		t.Fatalf("Dial (publisher): %v", err)
	}
	defer pubConn.Close()

	priv := nostr.GeneratePrivateKey()
	raw := signedRaw(t, priv, 1, "never read")
	if err := pubConn.Publish(network.Note{Raw: raw}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	// Give the relay time to push the event to the forwarding goroutine.
	// Nothing reads `events`, so it is now blocked mid-send with only
	// cancellation able to unblock it.
	time.Sleep(200 * time.Millisecond)

	before := runtime.NumGoroutine()
	cancel()

	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() >= before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if runtime.NumGoroutine() >= before {
		t.Fatalf("goroutine count did not drop after cancel (before=%d, after=%d): forwarding goroutine appears leaked", before, runtime.NumGoroutine())
	}
	_ = events
}

func TestWSSDialer_DialFailsForAnUnreachableAddress(t *testing.T) {
	d := &network.WSSDialer{DialTimeout: 500 * time.Millisecond}
	_, err := d.Dial(network.Address{Transport: network.TransportWSS, Addr: "ws://127.0.0.1:1"})
	if err == nil {
		t.Fatal("expected Dial to fail for an unreachable address")
	}
}

func TestWSSDialer_ReportsItsTransport(t *testing.T) {
	d := &network.WSSDialer{}
	if d.Transport() != network.TransportWSS {
		t.Fatalf("Transport() = %v, want TransportWSS", d.Transport())
	}
}

// TestWSSDialer_AuthorQueriesWorkAlongsideAStandingSub pins the HEALTHY
// baseline the world-scale gate's wedge (ticket 06, finding 5) must be
// read against: a single-author REQ on a conn that already carries a
// standing subscription works — the simple shape does NOT reproduce
// the wedge. The gate's diagnosis localized it further: the OBSERVER'S
// LONG-LIVED POOLED conn to a hub answers EOSE-empty for author REQs
// the same hub answers correctly on a FRESH dial (run 9: direct query
// 0 notes via the pool; per-hub bare dial answered=1). The focused
// long-lived-conn repro (suspected lost-unsub / per-connection
// subscription state under load) is the next chase; this test keeps
// the baseline from regressing while it runs.
func TestWSSDialer_AuthorQueriesWorkAlongsideAStandingSub(t *testing.T) {
	url := startTestRelay(t)

	d := &network.WSSDialer{}
	conn, err := d.Dial(network.Address{Transport: network.TransportWSS, Addr: url})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()

	// The standing leg first, exactly the gate's shape: the same pooled
	// socket carries a live REQ while the rotation's queries ride it.
	// The channel is drained in the background — a real pump consumes
	// its legs; a full buffer backpressuring the socket is a different
	// shape than the one under test.
	events, cancel, err := conn.Subscribe(network.Filter{Kinds: []int{1}})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer cancel()
	drained := 0
	go func() {
		for range events {
			drained++
		}
	}()

	// Three distinct authors, one post each, stored on the hub.
	priv1 := nostr.GeneratePrivateKey()
	priv2 := nostr.GeneratePrivateKey()
	priv3 := nostr.GeneratePrivateKey()
	for i, priv := range []string{priv1, priv2, priv3} {
		pub, err := nostr.GetPublicKey(priv)
		if err != nil {
			t.Fatalf("GetPublicKey: %v", err)
		}
		evt := nostr.Event{
			PubKey:    pub,
			Kind:      1,
			Content:   "author post",
			CreatedAt: nostr.Now(),
		}
		if err := evt.Sign(priv); err != nil {
			t.Fatalf("Sign: %v", err)
		}
		raw, err := json.Marshal(evt)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		if err := conn.Publish(network.Note{Raw: raw}); err != nil {
			t.Fatalf("Publish %d: %v", i, err)
		}
	}

	// Wait for the hub to hold all three (the plants' own verification).
	for range 50 {
		notes, err := conn.Query(network.Filter{Kinds: []int{1}})
		if err == nil && len(notes) == 3 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	// The maintenance shape: single-author, recent mode, limit 1.
	for i, priv := range []string{priv1, priv2, priv3} {
		pub, err := nostr.GetPublicKey(priv)
		if err != nil {
			t.Fatalf("GetPublicKey: %v", err)
		}
		notes, err := conn.Query(network.Filter{
			Authors: []string{pub}, Kinds: []int{1}, Limit: 1,
		})
		if err != nil {
			t.Fatalf("author %d query: %v", i, err)
		}
		if len(notes) != 1 {
			t.Fatalf("author %d: query returned %d notes, want 1 — the standing-sub baseline regressed", i, len(notes))
		}
	}
}

// TestWSSDialer_QuerySyncUnderLoadDoesNotDropStoredEvents drives the
// world-scale gate's intermittent single-author query behavior (ticket
// 06, finding 5) directly: a "newest edition of this author" query
// (Authors+Limit:1, the maintenance rotation's exact Filter) must
// return exactly one event even while the hub is under live write
// traffic — never zero (a lost stored event) and never two (a live
// writer's post inflating the stored answer). The owned-lifecycle
// Query keeps the two sides apart: EOSE is the stored-set boundary,
// and the limit clamp discards any live event that slipped in before
// the unsubscribe. The hub here holds exactly 2 posts per author at
// query time (the wait block below proves it); under load the newest
// may be a live post — still exactly one answer.
func TestWSSDialer_QuerySyncUnderLoadDoesNotDropStoredEvents(t *testing.T) {
	url := startTestRelay(t)

	d := &network.WSSDialer{}
	conn, err := d.Dial(network.Address{Transport: network.TransportWSS, Addr: url})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()

	// Scheduler pressure: park 2,000 goroutines the way the gate's
	// world sits parked (blocked, resumable, released at cleanup).
	// GOMAXPROCS(1) is the honest stress axis: a single scheduler
	// thread widens the dispatch-vs-EOSE race window to human scale —
	// the gate's real world sits between the two (thousands of
	// goroutines competing with live SQL and socket churn for a
	// bounded pool of threads).
	restoreProcs := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(restoreProcs)
	park := make(chan struct{})
	defer close(park)
	for range 2000 {
		go func() { <-park }()
	}

	const authors = 10
	const postsPerAuthor = 2
	privs := make([]string, authors)
	for i := range privs {
		privs[i] = nostr.GeneratePrivateKey()
		for n := 0; n < postsPerAuthor; n++ {
			pub, err := nostr.GetPublicKey(privs[i])
			if err != nil {
				t.Fatalf("GetPublicKey: %v", err)
			}
			evt := nostr.Event{
				PubKey:    pub,
				Kind:      1,
				Content:   fmt.Sprintf("author %d post %d", i, n),
				CreatedAt: nostr.Now(),
			}
			if err := evt.Sign(privs[i]); err != nil {
				t.Fatalf("Sign: %v", err)
			}
			raw, err := json.Marshal(evt)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			if err := conn.Publish(network.Note{Raw: raw}); err != nil {
				t.Fatalf("Publish: %v", err)
			}
		}
	}

	// Wait until the hub holds everything (one general query reads 20).
	deadline := time.Now().Add(10 * time.Second)
	for {
		notes, err := conn.Query(network.Filter{Kinds: []int{1}})
		if err == nil && len(notes) == authors*postsPerAuthor {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("hub never held all %d posts", authors*postsPerAuthor)
		}
		time.Sleep(100 * time.Millisecond)
	}

	// The rotation's shape: sequential single-author queries, limit 1
	// — the exact Filter the maintenance turn runs, on the same
	// long-lived conn, under the parked pressure PLUS concurrent hub
	// traffic: the gate's hubs were never idle at query time (five
	// personas' legs, the fulfiller's answers and the want floods rode
	// the same stores). The load writers publish steadily from
	// separate conns during the measurement phase; the
	// authors/postsPerAuthor constants above serve both phases.
	stopLoad := make(chan struct{})
	defer close(stopLoad)
	loadDropped := 0
	var loadMu sync.Mutex
	for w := 0; w < 3; w++ {
		go func(w int) {
			lc, err := d.Dial(network.Address{Transport: network.TransportWSS, Addr: url})
			if err != nil {
				return
			}
			defer lc.Close()
			n := 0
			for {
				select {
				case <-stopLoad:
					return
				default:
				}
				pub, err := nostr.GetPublicKey(privs[n%authors])
				if err != nil {
					return
				}
				evt := nostr.Event{
					PubKey:    pub,
					Kind:      1,
					Content:   fmt.Sprintf("load writer %d round %d", w, n),
					CreatedAt: nostr.Now(),
				}
				if err := evt.Sign(privs[n%authors]); err != nil {
					return
				}
				raw, err := json.Marshal(evt)
				if err != nil {
					return
				}
				if err := lc.Publish(network.Note{Raw: raw}); err != nil {
					loadMu.Lock()
					loadDropped++
					loadMu.Unlock()
				}
				n++
				time.Sleep(20 * time.Millisecond)
			}
		}(w)
	}

	drops := 0
	zeroDrops := 0
	for round := 0; round < 50; round++ {
		for i, priv := range privs {
			pub, err := nostr.GetPublicKey(priv)
			if err != nil {
				t.Fatalf("GetPublicKey: %v", err)
			}
			notes, err := conn.Query(network.Filter{
				Authors: []string{pub}, Kinds: []int{1}, Limit: 1,
			})
			if err != nil {
				t.Fatalf("author %d round %d: %v", i, round, err)
			}
			if len(notes) != 1 {
				drops++
				if len(notes) == 0 {
					zeroDrops++
				}
			}
		}
	}
	loadMu.Lock()
	ld := loadDropped
	loadMu.Unlock()
	if ld > 0 {
		t.Logf("load writers dropped %d publishes (hub backpressure observed)", ld)
	}
	t.Logf("drops=%d zeroDrops=%d (len!=1; zero means a lost stored event, >1 means a live writer post raced in)", drops, zeroDrops)
	if drops > 0 {
		t.Fatalf("%d of %d single-author queries returned the wrong count — a lost stored event (len=0) or a live post inflating a Limit:1 answer (len>1)", drops, 50*authors)
	}
}
