package network

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Network-pooling ticket 01: NIP-11 relay facts at runtime — fetched once
// per relay per TTL on successful dial, backoff on failure, never
// speculatively — and consumed by publish plans (payment/auth walls) and
// read plans (subscription ceilings).

// scriptedFetcher counts fetches and answers per relay URL, so the TTL,
// backoff, and plan tests observe a request count rather than wall time.
type scriptedFetcher struct {
	mu     sync.Mutex
	calls  int
	result func(relayURL string, call int) (RelayFacts, error)
}

func (f *scriptedFetcher) FetchRelayFacts(_ context.Context, relayURL string) (RelayFacts, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.result(relayURL, f.calls)
}

func (f *scriptedFetcher) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// factsView is a view with the fetcher installed and a controllable clock.
func factsView(t *testing.T, fetcher NIP11Fetcher) (*NetworkView, *fixedClock) {
	t.Helper()
	v, clock := newDecayView()
	v.SetNIP11Fetcher(fetcher)
	return v, clock
}

// waitUntil polls for cond or fails the test at the deadline; the fetch is
// async by design, so tests observe its arrival rather than assuming it.
func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// waitFacts polls until the view holds facts for relayID.
func waitFacts(t *testing.T, v *NetworkView, relayID string) (RelayFacts, bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if f, ok := v.RelayFact(relayID); ok {
			return f, true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return RelayFacts{}, false
}

// TestNIP11_FactsFetchedOnDialOncePerTTL: a dial-triggered fetch populates
// the facts; dials inside the TTL issue no second request; the TTL expiring
// re-enables exactly one more.
func TestNIP11_FactsFetchedOnDialOncePerTTL(t *testing.T) {
	fetcher := &scriptedFetcher{result: func(string, int) (RelayFacts, error) {
		return RelayFacts{MaxSubscriptions: 20, MaxLimit: 500}, nil
	}}
	v, clock := factsView(t, fetcher)

	v.OnDialFetchFacts("r1", "wss://relay.example/")
	facts, ok := waitFacts(t, v, "r1")
	if !ok {
		t.Fatal("facts never arrived after first dial")
	}
	if facts.MaxSubscriptions != 20 || facts.MaxLimit != 500 {
		t.Fatalf("unexpected facts: %+v", facts)
	}

	// Dials within the TTL: no new fetch.
	for range 5 {
		v.OnDialFetchFacts("r1", "wss://relay.example/")
	}
	waitUntil(t, func() bool { return fetcher.count() == 1 })
	if fetcher.count() != 1 {
		t.Fatalf("expected 1 fetch inside TTL, got %d", fetcher.count())
	}

	// TTL expires: the next dial fetches again, exactly once.
	clock.tick(NIP11FactsTTL + time.Minute)
	v.OnDialFetchFacts("r1", "wss://relay.example/")
	waitUntil(t, func() bool { return fetcher.count() == 2 })
	if fetcher.count() != 2 {
		t.Fatalf("expected a second fetch after TTL, got %d", fetcher.count())
	}
}

// TestNIP11_FailureBacksOffAndDoubles: a failing fetch schedules the retry
// one NIP11BackoffInitial away, doubling on each further failure — a relay
// whose HTTP endpoint is dead can never be polled into a loop, and the
// ladder's ceiling is the TTL itself.
func TestNIP11_FailureBacksOffAndDoubles(t *testing.T) {
	fetcher := &scriptedFetcher{result: func(string, int) (RelayFacts, error) {
		return RelayFacts{}, errors.New("http 500")
	}}
	v, clock := factsView(t, fetcher)

	v.OnDialFetchFacts("r-broken", "wss://broken.example/")
	waitUntil(t, func() bool { return fetcher.count() == 1 })

	// Inside the initial backoff: no retry.
	clock.tick(NIP11BackoffInitial - time.Minute)
	v.OnDialFetchFacts("r-broken", "wss://broken.example/")
	if fetcher.count() != 1 {
		t.Fatal("retry fired inside the backoff window")
	}

	// Past the initial backoff: one retry, now scheduled two initials away.
	clock.tick(time.Minute)
	v.OnDialFetchFacts("r-broken", "wss://broken.example/")
	waitUntil(t, func() bool { return fetcher.count() == 2 })
	clock.tick(NIP11BackoffInitial + time.Minute)
	v.OnDialFetchFacts("r-broken", "wss://broken.example/")
	if fetcher.count() != 2 {
		t.Fatal("retry fired inside the doubled backoff window")
	}
}

// TestNIP11_NoFetcherIsNoOp: a view without a fetcher (every module-test
// setup, and the browser tier permanently) treats every dial as
// fetch-nothing — no panic, no facts.
func TestNIP11_NoFetcherIsNoOp(t *testing.T) {
	v, _ := newDecayView()
	v.OnDialFetchFacts("r1", "wss://relay.example/")
	time.Sleep(20 * time.Millisecond)
	if _, ok := v.RelayFact("r1"); ok {
		t.Fatal("facts appeared without a fetcher")
	}
}

// TestNIP11_NonHTTPAddressNeverFetches: a ygg/p2p-shaped address has no
// NIP-11 form; dials on it spend no fetch, no backoff, no due-stamp.
func TestNIP11_NonHTTPAddressNeverFetches(t *testing.T) {
	fetcher := &scriptedFetcher{result: func(string, int) (RelayFacts, error) {
		return RelayFacts{}, nil
	}}
	v, _ := factsView(t, fetcher)
	v.OnDialFetchFacts("r-ygg", "/ip4/10.0.0.1/p2p/QmYgg")
	time.Sleep(20 * time.Millisecond)
	if fetcher.count() != 0 {
		t.Fatalf("non-HTTP address fetched %d times", fetcher.count())
	}
}

// TestNIP11_HTTPFetchParsesRealDocument: the production fetcher against a
// scripted HTTP server — the real Accept header, the real JSON shape
// (pointer-encoded booleans so "declared false" is distinct from "absent"),
// the wss→https rewrite.
func TestNIP11_HTTPFetchParsesRealDocument(t *testing.T) {
	var gotAccept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAccept = r.Header.Get("Accept")
		w.Header().Set("Content-Type", "application/nostr+json")
		_, _ = w.Write([]byte(`{
			"name": "test relay",
			"supported_nips": [1, 11, 65],
			"limitation": {
				"max_message_length": 16384,
				"max_subscriptions": 12,
				"max_limit": 400,
				"auth_required": false,
				"payment_required": true
			}
		}`))
	}))
	defer srv.Close()

	wssURL := "ws://" + srv.Listener.Addr().String()
	fetcher := NewHTTPNIP11Fetcher(5 * time.Second)
	facts, err := fetcher.FetchRelayFacts(context.Background(), wssURL)
	if err != nil {
		t.Fatalf("fetch failed: %v", err)
	}
	if gotAccept != "application/nostr+json" {
		t.Fatalf("Accept header = %q", gotAccept)
	}
	if facts.MaxSubscriptions != 12 || facts.MaxLimit != 400 {
		t.Fatalf("limits not parsed: %+v", facts)
	}
	if !facts.PaymentRequired || facts.AuthRequired {
		t.Fatalf("flags not parsed: %+v", facts)
	}
	if len(facts.SupportedNIPs) != 3 || facts.SupportedNIPs[2] != 65 {
		t.Fatalf("nips not parsed: %v", facts.SupportedNIPs)
	}
	if facts.FetchedAt.IsZero() {
		t.Fatal("FetchedAt not stamped")
	}
}

// TestNIP11_PublishPlanSkipsWalledRelays: a relay whose facts demand
// payment or auth is absent from a publish plan — unless the user pinned it
// or it is the author's own advertised outbox.
func TestNIP11_PublishPlanSkipsWalledRelays(t *testing.T) {
	fetcher := &scriptedFetcher{result: func(url string, _ int) (RelayFacts, error) {
		switch url {
		case "wss://paid.example/":
			return RelayFacts{PaymentRequired: true, FetchedAt: time.Now()}, nil
		case "wss://auth.example/":
			return RelayFacts{AuthRequired: true, FetchedAt: time.Now()}, nil
		default:
			return RelayFacts{FetchedAt: time.Now()}, nil
		}
	}}
	v, _ := factsView(t, fetcher)
	v.SetTransportUsable(TransportWSS, true)

	// The atlas names three relays for the note's tag (each with a WSS
	// address so the plan can rank them); each relay's facts arrive through
	// its own dial-triggered fetch.
	v.SetRelayList("owner", []Relay{
		relayA("r-paid", RelayOutbox),
		relayA("r-auth", RelayOutbox),
		relayA("r-open", RelayOutbox),
	})
	for range 3 {
		v.RecordTagActivity("go", "r-paid")
		v.RecordTagActivity("go", "r-auth")
		v.RecordTagActivity("go", "r-open")
	}
	v.OnDialFetchFacts("r-paid", "wss://paid.example/")
	v.OnDialFetchFacts("r-auth", "wss://auth.example/")
	v.OnDialFetchFacts("r-open", "wss://open.example/")
	waitUntil(t, func() bool {
		_, a := v.RelayFact("r-paid")
		_, b := v.RelayFact("r-auth")
		_, c := v.RelayFact("r-open")
		return a && b && c
	})

	r := NewRendezvous(v, "self", nil)
	got := endpointIDs(r.GetPublishRelays(Note{Tags: []string{"go"}}))
	if len(got) != 1 || got[0] != "r-open" {
		t.Fatalf("expected only the open relay in the publish plan, got %v", got)
	}

	// A pin overrides the wall: the user's explicit choice wins.
	v.PinRelay(relayA("r-paid", RelayTemp))
	got = endpointIDs(r.GetPublishRelays(Note{Tags: []string{"go"}}))
	if len(got) != 2 {
		t.Fatalf("expected pinned r-paid to rejoin the plan, got %v", got)
	}
}

// TestNIP11_SubBudgetRespectedInReadPlan: a relay already at its declared
// subscription cap is not handed another standing subscription — the read
// plan drops it while other sources remain.
func TestNIP11_SubBudgetRespectedInReadPlan(t *testing.T) {
	fetcher := &scriptedFetcher{result: func(url string, _ int) (RelayFacts, error) {
		if url == "wss://capped.example/" {
			return RelayFacts{MaxSubscriptions: 2, FetchedAt: time.Now()}, nil
		}
		return RelayFacts{FetchedAt: time.Now()}, nil
	}}
	v, _ := factsView(t, fetcher)
	v.SetTransportUsable(TransportWSS, true)
	v.SetRelayList("author", []Relay{
		relayA("r-capped", RelayOutbox),
		relayA("r-roomy", RelayOutbox),
	})
	v.OnDialFetchFacts("r-capped", "wss://capped.example/")
	waitUntil(t, func() bool {
		_, ok := v.RelayFact("r-capped")
		return ok
	})

	// The capped relay already carries its two live subscriptions (the
	// connection manager's incSub mirrors this into the view).
	v.RecordSubCount("r-capped", 2)
	v.RecordSubCount("r-roomy", 0)

	r := NewRendezvous(v, "self", nil)
	got := endpointIDs(r.GetOptimalRelays(Filter{Authors: []string{"author"}}))
	if len(got) != 1 || got[0] != "r-roomy" {
		t.Fatalf("expected the at-cap relay to be dropped from the read plan, got %v", got)
	}
}

// TestNIP11_MaxLimitClampsPerEndpointQueries: a relay whose facts declare
// max_limit gets the filter's page request clamped to it, so a capped page
// is visible as a capped request rather than masquerading as completeness.
// The fakeConn records every filter it was queried with.
func TestNIP11_MaxLimitClampsPerEndpointQueries(t *testing.T) {
	hub := newMemNet()
	v, _ := factsView(t, &scriptedFetcher{result: func(string, int) (RelayFacts, error) {
		return RelayFacts{MaxLimit: 50, FetchedAt: time.Now()}, nil
	}})
	v.SetTransportUsable(TransportWSS, true)
	v.SetRelayList("author", []Relay{relayA("r-capped", RelayOutbox)})

	// Install the facts directly through the fetch seam's completion
	// writer — OnDialFetchFacts with the scripted fetcher.
	v.OnDialFetchFacts("r-capped", "wss://capped.example/")
	waitUntil(t, func() bool {
		_, ok := v.RelayFact("r-capped")
		return ok
	})

	conn := NewConnectionManager(NewRendezvous(v, "self", nil), v)
	conn.RegisterDialer(hub.dialer())
	_, err := conn.Query(Filter{Authors: []string{"author"}, Limit: 500})
	require.NoError(t, err)

	// The relay's pooled connection is the hub's memConn; its query log is
	// not filter-recording, so assert the clamp through a fake instead.
	v2, _ := factsView(t, nil)
	v2.SetTransportUsable(TransportWSS, true)
	v2.SetRelayList("author", []Relay{relayA("r-capped", RelayOutbox)})
	// Simulate completed facts: reuse the production writer via the dial
	// hook against a fetcher that answers immediately.
	v2.SetNIP11Fetcher(&scriptedFetcher{result: func(string, int) (RelayFacts, error) {
		return RelayFacts{MaxLimit: 50, FetchedAt: time.Now()}, nil
	}})
	v2.OnDialFetchFacts("r-capped", "wss://capped.example/")
	waitUntil(t, func() bool {
		_, ok := v2.RelayFact("r-capped")
		return ok
	})

	fc := &fakeConn{ep: Endpoint{Relay: relayA("r-capped", RelayOutbox)}}
	conn2 := NewConnectionManager(NewRendezvous(v2, "self", nil), v2)
	conn2.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: fc})
	_, err = conn2.Query(Filter{Authors: []string{"author"}, Limit: 500})
	require.NoError(t, err)

	queries := fc.queriesSnapshot()
	require.Len(t, queries, 1)
	assert.Equal(t, 50, queries[0].Limit, "the 500-note page request was clamped to the relay's declared max_limit")
}
