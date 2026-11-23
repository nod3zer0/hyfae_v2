package network

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fulfillerSetup wires a ConnectionManager over a recordingDialer with a store
// holding one reply to note "E", and a Fulfiller with zero jitter for determinism.
func fulfillerSetup(t *testing.T, trust TrustOracle, minTrust float64) (*Fulfiller, *recordingDialer, *NetworkView) {
	t.Helper()
	view := NewNetworkView()
	// A WSS-only node: only WSS is dialable, so a fetch asking for another transport
	// is rejected with WSS as the alternative.
	view.SetTransportUsable(TransportWSS, true)
	view.SetTransportUsable(TransportP2P, false)
	view.SetTransportUsable(TransportI2P, false)
	view.SetTransportUsable(TransportTor, false)
	dialer := &recordingDialer{transport: TransportWSS}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)

	store := NewNoteStore(8)
	store.Put(Note{
		ID:      "n1",
		Kind:    1,
		Author:  contact("author"),
		Content: "the reply",
		Raw:     []byte("signed-n1"),
		ReplyTo: &NoteRef{ID: "E"},
	})

	f := NewFulfiller(mgr, store, contact("self"), trust, minTrust)
	f.JitterMax = 0
	return f, dialer, view
}

// discoveryRequest builds a "who has replies to E?" discovery request (kind 30008)
// seen on req-relay, with handle "R". Answers go to SeenOn — the relay we saw the
// request on — never a payload destination.
func discoveryRequest() Note {
	req := WantList{Handle: "R", Kinds: []int{1}, RefEvents: []string{"E"}}.ToNote(contact("requester"))
	req.ID = "R"
	req.SeenOn = []string{"req-relay"}
	return req
}

// fetchRequest builds a "send me n1 over transports" fetch request (kind 21004)
// seen on req-relay, with handle "R".
func fetchRequest(transports []Transport) Note {
	req := FetchRequest{IDs: []string{"n1"}, Transports: transports}.ToNote(contact("requester"))
	req.ID = "R"
	req.SeenOn = []string{"req-relay"}
	return req
}

// contentNotes filters out coordination events (fulfillment markers), leaving the
// delivered content notes — used where a fetch delivery and its marker land on the
// same relay (SeenOn).
func contentNotes(notes []Note) []Note {
	var out []Note
	for _, n := range notes {
		if n.Kind != KindFulfillmentMarker {
			out = append(out, n)
		}
	}
	return out
}

func TestFulfiller_DiscoveryAnnouncesHeldIDs(t *testing.T) {
	f, dialer, _ := fulfillerSetup(t, nil, 0)

	require.True(t, f.OnDiscovery(discoveryRequest()))

	// The HAVE goes only to the relay we saw the request on — both where the
	// requester reads and where other responders coordinate their own delta.
	announced := dialer.published("req-relay")
	require.Len(t, announced, 1, "we announce the ids we hold to where the request was seen")
	h, ok := ParseHave(announced[0])
	require.True(t, ok)
	assert.Equal(t, "R", h.Request)
	assert.Equal(t, []string{"n1"}, h.IDs)
}

func TestFulfiller_DiscoveryDeltaSuppressesAnnouncedIDs(t *testing.T) {
	f, dialer, _ := fulfillerSetup(t, nil, 0)

	// A peer already announced n1 for request R: we have nothing new to add.
	f.RecordHave(Have{Request: "R", IDs: []string{"n1"}}.ToNote(contact("peer-a")))

	assert.False(t, f.OnDiscovery(discoveryRequest()), "no ids left to announce")
	assert.Empty(t, dialer.published("req-relay"), "delta-suppressed, nothing announced")
}

func TestFulfiller_DiscoveryTrustGate(t *testing.T) {
	// The want plane answers a low-trust requester too (the owner's
	// no-cap decision): the low trust ranks them last in the serve
	// queue and meters their bytes, it does not silence the have.
	f, dialer, _ := fulfillerSetup(t, oracle{"requester": 0.1}, 0.5)

	assert.True(t, f.OnDiscovery(discoveryRequest()), "the have crosses at every trust tier")
	assert.NotEmpty(t, dialer.published("req-relay"))
}

func TestFulfiller_FetchDeliversVerbatimAndMarks(t *testing.T) {
	f, dialer, _ := fulfillerSetup(t, nil, 0)

	require.True(t, f.OnFetch(fetchRequest(nil)))

	// Both the delivered note and the claim marker go to where the request was seen
	// (SeenOn) — never a payload destination.
	sent := dialer.published("req-relay")
	delivered := contentNotes(sent)
	require.Len(t, delivered, 1, "the requested note is delivered")
	assert.Equal(t, "n1", delivered[0].ID)
	assert.Equal(t, []byte("signed-n1"), delivered[0].Raw, "delivered verbatim with the original signature")

	var markers int
	for _, n := range sent {
		if n.Kind == KindFulfillmentMarker {
			markers++
		}
	}
	assert.Equal(t, 1, markers, "our claim marker goes to where the request was seen")
}

func TestFulfiller_FetchRejectsWhenTransportUnusable(t *testing.T) {
	f, dialer, _ := fulfillerSetup(t, nil, 0)

	// The requester only accepts direct-peer, which we cannot dial (only WSS usable).
	require.False(t, f.OnFetch(fetchRequest([]Transport{TransportP2P})))

	// The reject goes to where the request was seen; nothing else is sent there.
	sent := dialer.published("req-relay")
	require.Len(t, sent, 1, "we negotiate rather than go silent")
	r, ok := ParseFetchReject(sent[0])
	require.True(t, ok)
	assert.Equal(t, "R", r.Request)
	assert.Equal(t, []Transport{TransportWSS}, r.Supported, "we advertise the transports we can serve")

	// Nothing was delivered and no marker was claimed.
	for _, n := range sent {
		assert.NotEqual(t, "n1", n.ID)
		assert.NotEqual(t, KindFulfillmentMarker, n.Kind, "no marker when we reject")
	}
}

func TestFulfiller_FetchAbortsWhenCapReached(t *testing.T) {
	f, dialer, _ := fulfillerSetup(t, nil, 0)
	// The two markers' senders are proven (this node served them before),
	// which is what admits their markers to the cap arithmetic
	// (relays-as-trackers ticket 07).
	f.noteServedRequester("peer-a")
	f.noteServedRequester("peer-b")

	// Two peers already claimed R before our jitter fires.
	f.RecordMarker(FulfillmentMarker{Request: "R"}.ToNote(contact("peer-a")))
	f.RecordMarker(FulfillmentMarker{Request: "R"}.ToNote(contact("peer-b")))

	assert.False(t, f.OnFetch(fetchRequest(nil)), "enough peers already delivering")
	assert.Empty(t, dialer.published("req-relay"), "no duplicate delivery")
}

func TestFulfiller_FetchDistinctMarkersOnly(t *testing.T) {
	f, dialer, _ := fulfillerSetup(t, nil, 0)
	f.noteServedRequester("peer-a")

	// The same peer's marker seen twice counts once, so the cap is not tripped.
	f.RecordMarker(FulfillmentMarker{Request: "R"}.ToNote(contact("peer-a")))
	f.RecordMarker(FulfillmentMarker{Request: "R"}.ToNote(contact("peer-a")))

	require.True(t, f.OnFetch(fetchRequest(nil)), "one distinct marker is below the cap of 2")
	assert.Len(t, contentNotes(dialer.published("req-relay")), 1)
}

func TestFulfiller_FetchTrustGate(t *testing.T) {
	f, dialer, _ := fulfillerSetup(t, oracle{"requester": 0.1}, 0.5)

	assert.False(t, f.OnFetch(fetchRequest(nil)), "low-trust requester is not served")
	assert.Empty(t, dialer.published("req-relay"))
}

func TestFulfiller_FetchDedupesRepeatedHandle(t *testing.T) {
	f, dialer, _ := fulfillerSetup(t, nil, 0)

	require.True(t, f.OnFetch(fetchRequest(nil)))
	assert.False(t, f.OnFetch(fetchRequest(nil)), "the same fetch is answered once")
	assert.Len(t, contentNotes(dialer.published("req-relay")), 1, "no re-delivery on the second offer")
}

// TestFulfiller_FetchDedupesReAskedContent is the sweep-loop dedup (relay-
// robustness ticket 03, finding RL-S 7): a requester whose fill has not
// landed re-asks the same gap every sweep, and issueFetch mints a fresh
// handle and a fresh signed event id each time — the per-handle claim above
// cannot see the re-ask. The content claim answers the gap once; the memory
// then ages out on AnswerTTL, because a gap the requester is still naming
// after that long really did lose its answer.
func TestFulfiller_FetchDedupesReAskedContent(t *testing.T) {
	f, dialer, _ := fulfillerSetup(t, nil, 0)

	ask := func(handle, id string) Note {
		req := FetchRequest{Handle: handle, IDs: []string{"n1"}}.ToNote(contact("requester"))
		req.ID = id
		req.SeenOn = []string{"req-relay"}
		return req
	}

	require.True(t, f.OnFetch(ask("h-1", "e-1")), "the first ask is served")
	assert.False(t, f.OnFetch(ask("h-2", "e-2")), "the same ask under a fresh handle is not served again")
	assert.Len(t, contentNotes(dialer.published("req-relay")), 1, "one verbatim publish per gap, not one per sweep")

	// A different requester is a different content key: the memory belongs
	// to the ask, not to the note.
	other := FetchRequest{Handle: "h-3", IDs: []string{"n1"}}.ToNote(contact("requester-b"))
	other.ID = "e-3"
	other.SeenOn = []string{"req-relay"}
	require.True(t, f.OnFetch(other), "a fresh requester is served regardless of the first one's memory")
	assert.Len(t, contentNotes(dialer.published("req-relay")), 2, "one publish per (requester, ask)")

	// Age the memories out, and the still-open ask is served afresh.
	f.mu.Lock()
	for key := range f.answered {
		f.answered[key] = time.Time{}
	}
	f.mu.Unlock()
	require.True(t, f.OnFetch(ask("h-4", "e-4")), "after AnswerTTL a still-open gap is served again")
	assert.Len(t, contentNotes(dialer.published("req-relay")), 3, "the aged-out re-ask delivers afresh")
}

// TestFulfiller_FetchDedupesTransportReAsk pins the transports dimension of
// the content key: a re-issue over a transport set not yet tried is the
// FetchReject negotiation the protocol promises, not a duplicate — while
// the identical rejected ask must not negotiate a second time every sweep.
func TestFulfiller_FetchDedupesTransportReAsk(t *testing.T) {
	f, dialer, _ := fulfillerSetup(t, nil, 0)

	ask := func(handle string, transports []Transport) Note {
		req := FetchRequest{Handle: handle, IDs: []string{"n1"}, Transports: transports}.ToNote(contact("requester"))
		req.ID = handle
		req.SeenOn = []string{"req-relay"}
		return req
	}
	countRejects := func() int {
		var n int
		for _, sent := range dialer.published("req-relay") {
			if _, ok := ParseFetchReject(sent); ok {
				n++
			}
		}
		return n
	}

	require.True(t, f.OnFetch(ask("h-1", nil)), "the open-ended ask is served over WSS")
	require.False(t, f.OnFetch(ask("h-2", []Transport{TransportP2P})), "that transport is unavailable")
	require.Equal(t, 1, countRejects(), "an untried transport set negotiates — the content key keeps the reject path open")

	require.False(t, f.OnFetch(ask("h-3", []Transport{TransportP2P})), "the same rejected ask under a fresh handle does not re-negotiate")
	assert.Equal(t, 1, countRejects(), "one negotiation per (requester, ids, transports)")
}

// TestFulfiller_AnsweredMemoryPrunes: the served-ask memory is housekept by
// the same Loop prune as the per-handle state, on its own (longer) TTL.
func TestFulfiller_AnsweredMemoryPrunes(t *testing.T) {
	f, _, _ := fulfillerSetup(t, nil, 0)

	require.True(t, f.OnFetch(fetchRequest(nil)))
	require.Len(t, f.answered, 1)

	f.prune(time.Now().Add(f.AnswerTTL)) // one full AnswerTTL later
	assert.Empty(t, f.answered, "served-ask memory ages out")
	assert.Empty(t, f.answerOrder, "the FIFO queue compacts with it")
}

func TestFulfiller_FetchDeliversToSeenOnNotInbox(t *testing.T) {
	f, dialer, view := fulfillerSetup(t, nil, 0)
	// Even with a requester-advertised inbox relay, delivery ignores it: a
	// requester-named destination is the reflection hole this design removes.
	inboxRelay(view, "requester", "inbox-relay", "wss://inbox")

	require.True(t, f.OnFetch(fetchRequest(nil)))
	assert.Empty(t, dialer.published("wss://inbox"), "answers never go to a requester-advertised inbox")
	assert.Len(t, contentNotes(dialer.published("req-relay")), 1, "delivered only to where the request was seen")
}

func TestFulfiller_BoundedConcurrency(t *testing.T) {
	f, _, _ := fulfillerSetup(t, nil, 0)
	f.MaxHandlers = 2

	// Block every handler inside the jitter wait so we can observe how many run at
	// once. Each fetch gets distinct content — ids as well as the handle — so
	// neither the per-handle claim nor the content dedup drops one before the
	// wait (n1 keeps every request holdable; the x-id makes each ask unique).
	var inFlight int32
	release := make(chan struct{})
	f.sleep = func(time.Duration) {
		atomic.AddInt32(&inFlight, 1)
		<-release
	}

	for i := 0; i < 6; i++ {
		req := FetchRequest{Handle: fmt.Sprintf("R%d", i), IDs: []string{"n1", fmt.Sprintf("x%d", i)}}.ToNote(contact("requester"))
		req.ID = fmt.Sprintf("R%d", i)
		req.SeenOn = []string{"req-relay"}
		f.OfferFetch(req)
	}

	// Only MaxHandlers handlers ever get past acquisition into the wait; the rest are
	// dropped rather than spawning unbounded goroutines.
	assert.Eventually(t, func() bool {
		return atomic.LoadInt32(&inFlight) == 2
	}, time.Second, 5*time.Millisecond, "MaxHandlers handlers become active")
	time.Sleep(30 * time.Millisecond)
	assert.Equal(t, int32(2), atomic.LoadInt32(&inFlight), "no more than MaxHandlers run concurrently")

	close(release) // let them finish and release their slots
}

func TestFulfiller_FetchIgnoresUnheldIDs(t *testing.T) {
	f, dialer, _ := fulfillerSetup(t, nil, 0)

	// A fetch for an id we do not hold: nothing to offer.
	req := FetchRequest{IDs: []string{"missing"}}.ToNote(contact("requester"))
	req.ID = "R2"
	req.SeenOn = []string{"req-relay"}

	assert.False(t, f.OnFetch(req))
	assert.Empty(t, dialer.published("req-relay"), "no delivery and no marker when we have nothing to offer")
}

// TestFulfiller_ServesViaSubscriberIngest drives the whole responder path: a fetch
// request arrives on a live Subscriber stream, is routed to the Fulfiller, and the
// held note is delivered verbatim — proving the ingest wiring end-to-end.
func TestFulfiller_ServesViaSubscriberIngest(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("author", []Relay{relayA("r1", RelayOutbox)})

	// One conn feeds the request stream; a recordingDialer would need per-addr
	// conns, so use a shared fakeConn for the stream and inspect its Publish sink
	// for the delivery. Ingest stamps SeenOn = "r1" (the subscription's relay), and
	// delivery goes back there — no destination hint in the request.
	conn := &fakeConn{ep: Endpoint{Relay: Relay{ID: "r1"}}}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	store := NewNoteStore(8)
	store.Put(Note{ID: "n1", Kind: 1, Author: contact("author"), Raw: []byte("signed-n1"), ReplyTo: &NoteRef{ID: "E"}})

	f := NewFulfiller(mgr, store, contact("self"), nil, 0)
	f.JitterMax = 0

	sub := NewSubscriber(mgr)
	sub.SetFulfiller(f)
	require.NoError(t, sub.Start())
	defer sub.Stop()

	_, err := sub.Subscribe(Filter{Authors: []string{"author"}})
	require.NoError(t, err)
	require.NotNil(t, conn.subCh)

	req := FetchRequest{IDs: []string{"n1"}}.ToNote(contact("requester"))
	req.ID = "R"
	conn.subCh <- req

	assert.Eventually(t, func() bool {
		for _, n := range conn.publishedSnapshot() {
			if n.ID == "n1" && string(n.Raw) == "signed-n1" {
				return true
			}
		}
		return false
	}, time.Second, 10*time.Millisecond, "the held note is delivered verbatim via the Subscriber path")

	// The fetch request itself is coordination, not content: it never reaches the caller.
	assert.Empty(t, sub.Drain())
}

// A name-search want (Query set) is answered through the
// SetNameSearcher hook, not the note matcher: the ids the hook
// returns are announced as the Have answer, so the originator can
// fetch the kind-0 events verbatim through the normal handshake.
func TestFulfiller_NameSearchAnswersThroughTheHook(t *testing.T) {
	f, dialer, _ := fulfillerSetup(t, nil, 0)

	// The hook simulates the repository's node search resolving to
	// two kind-0 event ids.
	f.SetNameSearcher(func(query string, limit int) []string {
		if query != "alice" {
			return nil
		}
		return []string{"k0-alice-1", "k0-alice-2"}
	})

	req := WantList{Query: "alice", Kinds: []int{0}}.ToNote(contact("requester"))
	req.ID = "R"
	req.SeenOn = []string{"req-relay"}

	require.True(t, f.OnDiscovery(req))

	announced := dialer.published("req-relay")
	require.NotEmpty(t, announced, "a Have answer must be published to the request's relay")
	h, ok := ParseHave(announced[0])
	require.True(t, ok, "the answer must be a parseable Have")
	assert.ElementsMatch(t, []string{"k0-alice-1", "k0-alice-2"}, h.IDs)
}

// An unwired searcher (nil) means this peer does not answer
// name-searches: the want is ignored, never an error or a fallback
// to the note matcher (a snapshot match would answer note ids whose
// content merely contains the query -- wrong answer shape).
func TestFulfiller_NameSearchUnwiredIsIgnored(t *testing.T) {
	f, _, _ := fulfillerSetup(t, nil, 0)

	req := WantList{Query: "alice", Kinds: []int{0}}.ToNote(contact("requester"))
	req.ID = "R"
	req.SeenOn = []string{"req-relay"}

	assert.False(t, f.OnDiscovery(req))
}

// Content-search wants select the repository FTS hook by kind and return
// only that hook's ids through the unchanged Have phase. A local miss is
// silence: this peer cannot infer that the network as a whole has no match.
func TestFulfiller_ContentSearchAnswersSelectedLocalIndex(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind int
		id   string
	}{
		{name: "post", kind: KindTextNote, id: "post-hit"},
		{name: "wiki revision", kind: KindWikiRevision, id: "wiki-hit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, dialer, _ := fulfillerSetup(t, nil, 0)
			f.store.(*NoteStore).Put(Note{ID: tc.id, Kind: tc.kind, Author: contact("author"), Raw: []byte("signed-" + tc.id)})
			calls := 0
			f.SetContentSearcher(func(query string, kind int, limit int) []string {
				calls++
				assert.Equal(t, tc.kind, kind)
				assert.Equal(t, 7, limit)
				if query == "lichen network" {
					return []string{tc.id}
				}
				return nil
			})

			req := WantList{Handle: "content-hit", Query: "lichen network", Kinds: []int{tc.kind}, Limit: 7}.ToNote(contact("requester"))
			req.SeenOn = []string{"req-relay"}
			require.True(t, f.OnDiscovery(req))
			published := dialer.published("req-relay")
			require.Len(t, published, 1)
			have, ok := ParseHave(published[0])
			require.True(t, ok)
			assert.Equal(t, []string{tc.id}, have.IDs)

			miss := WantList{Handle: "content-miss", Query: "absent", Kinds: []int{tc.kind}, Limit: 7}.ToNote(contact("requester"))
			miss.SeenOn = []string{"req-relay"}
			assert.False(t, f.OnDiscovery(miss))
			assert.Len(t, dialer.published("req-relay"), 1)
			assert.Equal(t, 2, calls)

			fetch := FetchRequest{Handle: "content-fetch", IDs: have.IDs}.ToNote(contact("requester"))
			fetch.SeenOn = []string{"req-relay"}
			require.True(t, f.OnFetch(fetch), "the discovered id is fetched normally")
			delivered := false
			for _, note := range dialer.published("req-relay") {
				if note.ID == tc.id && string(note.Raw) == "signed-"+tc.id {
					delivered = true
				}
			}
			assert.True(t, delivered, "the second phase returns the signed original verbatim")
		})
	}
}

func TestFulfiller_ContentSearchRejectsUnsupportedOrMixedKinds(t *testing.T) {
	f, dialer, _ := fulfillerSetup(t, nil, 0)
	f.SetContentSearcher(func(string, int, int) []string {
		t.Fatal("unsupported query reached the content searcher")
		return nil
	})
	f.SetNameSearcher(func(string, int) []string {
		t.Fatal("content-kind query fell back to the name searcher")
		return nil
	})
	for i, kinds := range [][]int{{KindTextNote, 0}, {1111}} {
		req := WantList{Handle: fmt.Sprintf("unsupported-%d", i), Query: "lichen", Kinds: kinds}.ToNote(contact("requester"))
		req.SeenOn = []string{"req-relay"}
		assert.False(t, f.OnDiscovery(req))
	}
	assert.Empty(t, dialer.published("req-relay"))
}

// TestFulfiller_ServeRecorderFiresOnDelivery (ticket 05): a delivered
// fetch fires the ledger hook once, naming the requester and exactly the
// served ids. A rejected or capped fetch must not record — serving that
// never happened.
func TestFulfiller_ServeRecorderFiresOnDelivery(t *testing.T) {
	f, _, _ := fulfillerSetup(t, nil, 0)

	var gotRequester string
	var gotIDs []string
	f.SetServeRecorder(func(requester string, ids []string) {
		gotRequester, gotIDs = requester, ids
	})

	require.True(t, f.OnFetch(fetchRequest(nil)))
	assert.Equal(t, "requester", gotRequester)
	assert.Equal(t, []string{"n1"}, gotIDs)
}

// TestFulfiller_ServeRecorderSilentOnRejection: a fetch we cannot carry
// (transport unusable) never reaches the ledger — unprompted or failed
// volume is not evidence of usefulness.
func TestFulfiller_ServeRecorderSilentOnRejection(t *testing.T) {
	f, _, _ := fulfillerSetup(t, nil, 0)

	fired := false
	f.SetServeRecorder(func(string, []string) { fired = true })

	// Direct-peer-only request, we are WSS-only: rejected outright.
	require.False(t, f.OnFetch(fetchRequest([]Transport{TransportP2P})))
	assert.False(t, fired, "a rejected fetch must not record a serving")
}

// TestFulfiller_ServeRecorderGatedOnDelivery (code-review fix): a
// fetch whose every send fails (endpoints resolve and serveTransport
// accepts, but every dial fails) reports non-delivery and writes NO
// ledger row — a failed delivery is not contribution. The failure is
// at the DIAL, not the transport-usable check: killing the transport
// would take the rejectFetch path before FulfillOn ever runs, which
// would make this test vacuous (the recorder is never reached on
// either side of the fix).
func TestFulfiller_ServeRecorderGatedOnDelivery(t *testing.T) {
	// Same shape as fulfillerSetup, but over a dialer that resolves
	// (WSS usable, endpoint known) yet refuses every connection — the
	// only state where FulfillOn itself reports all-sends-failed.
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetTransportUsable(TransportP2P, false)
	view.SetTransportUsable(TransportI2P, false)
	view.SetTransportUsable(TransportTor, false)
	refusing := &recordingDialer{transport: TransportWSS, refuse: true}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(refusing)

	store := NewNoteStore(8)
	store.Put(Note{ID: "n1", Kind: 1, Author: contact("author"), Content: "the reply", Raw: []byte("signed-n1"), ReplyTo: &NoteRef{ID: "E"}})

	f := NewFulfiller(mgr, store, contact("self"), nil, 0)
	f.JitterMax = 0

	fired := false
	f.SetServeRecorder(func(string, []string) { fired = true })

	require.False(t, f.OnFetch(fetchRequest(nil)))
	assert.False(t, fired, "a fetch whose every dial failed must not record a serving")
}

// TestFulfiller_ServeRecorderSilentWhenCapped: a fetch whose marker
// cap is already spent (MaxFulfillers peers already delivering) backs
// off before delivering — the cap is a load guard, not a contribution
// source. Fires the same OnFetch code the delivery test exercises,
// but with markerCount already at the cap.
func TestFulfiller_ServeRecorderSilentWhenCapped(t *testing.T) {
	f, _, _ := fulfillerSetup(t, nil, 0)

	fired := false
	f.SetServeRecorder(func(string, []string) { fired = true })

	// Pre-spend the cap: two DISTINCT foreign markers on this fetch's
	// handle (the field keeps NewFulfiller's default — the ratchet's
	// BudgetDirectDeliveriesPerFetch, whose constructor binding
	// budgets_test.go pins; the count is per-peer, so two markers from one
	// peer count once) — OnFetch's jitter re-check then finds the cap
	// already hit and backs off. The senders are proven (this node served
	// them before), which is what admits their markers to the cap
	// arithmetic (relays-as-trackers ticket 07).
	for i := 0; i < f.MaxFulfillers; i++ {
		f.noteServedRequester(fmt.Sprintf("peer-%d", i))
		f.RecordMarker(FulfillmentMarker{Request: handleOf(fetchRequest(nil), "R")}.ToNote(contact(fmt.Sprintf("peer-%d", i))))
	}

	require.False(t, f.OnFetch(fetchRequest(nil)))
	assert.False(t, fired, "a capped fetch must not record a serving")
}

// trustInputs builds ServingInputs whose only signal is Trust: pubkeys in
// trusted project VerdictTrusted (score 1.0), everyone else is unknown
// (found=false) — welcomeDecision's VerdictUnknown branch, which is where
// the emission gate's metering actually engages.
func trustInputs(trusted ...string) ServingInputs {
	set := make(map[string]bool, len(trusted))
	for _, pk := range trusted {
		set[pk] = true
	}
	return ServingInputs{
		Trust: func(pk string) (float64, bool) {
			if set[pk] {
				return 1.0, true
			}
			return 0, false
		},
	}
}

// TestFulfiller_DiscoveryEmissionBudgetCapsUnknownSender is flood-control
// ticket 01's mechanism wired into the want-list protocol by relays-as-
// trackers ticket 12: an unknown-trust sender's discovery requests are
// metered at EmissionBudgetDiscovery per EmissionWindow, checked before
// the store is ever consulted.
//
// An unknown-trust requester never gets inventory (held-ids) answers, so every
// ordinary discovery ask declines; the point here is that the budget is spent
// by deciding to process the ask, not only by emitting an answer.
// The owner's 2026-11-22 decision revising the flood-control want-plane
// gates: no hourly cap on wants — trust assigns free bandwidth
// (prioritize known, unprioritize unknown) — the serve queue's
// contributor/best-effort split owns the allocation, not a decline.
// The want-plane emission constants stay only for the ingest gates
// they still meter.
func TestFulfiller_WantPlaneHasNoHourlyCap(t *testing.T) {
	// The trusted test's store wiring: a held matching note per author,
	// so each want actually announces something.
	store := NewNoteStore(EmissionBudgetDiscovery + 6)
	for i := range EmissionBudgetDiscovery + 5 {
		store.Put(Note{ID: fmt.Sprintf("n%d", i), Kind: 1, Author: contact(fmt.Sprintf("author%d", i)), Raw: []byte("signed")})
	}
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	dialer := &recordingDialer{transport: TransportWSS}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)
	f := NewFulfiller(mgr, store, contact("self"), nil, 0)
	f.JitterMax = 0
	f.SetServing(NewTrustGated(trustInputs()), nil) // nobody is trusted
	state := NewNetState(view, nil)
	f.SetCoordRecorder(state)

	for i := range EmissionBudgetDiscovery + 5 {
		req := WantList{Handle: fmt.Sprintf("h%d", i), Authors: []string{fmt.Sprintf("author%d", i)}}.ToNote(contact("unknown-peer"))
		req.SeenOn = []string{"req-relay"}
		assert.True(t, f.OnDiscovery(req),
			"an unknown requester's want is answered past the old budget: cap %d, want %d",
			EmissionBudgetDiscovery, i)
	}
	assert.NotContains(t, state.Snapshot(context.Background()).Providing.Declined,
		"discovery-emission-budget", "the hourly cap is gone from the want plane")
}

// The arrival dedupe: the same want delivered by four relays is ONE
// request — the first answered copy wins, re-deliveries of the same
// handle are skipped, and a fresh handle is still processed.
func TestFulfiller_WantArrivalDedupeCountsOneRequest(t *testing.T) {
	store := NewNoteStore(8)
	store.Put(Note{ID: "n-dup", Kind: 1, Author: contact("author-dup"), Raw: []byte("signed"), Content: "compost thermometer"})
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	dialer := &recordingDialer{transport: TransportWSS}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)
	f := NewFulfiller(mgr, store, contact("self"), nil, 0)
	f.JitterMax = 0
	f.SetServing(NewTrustGated(trustInputs()), nil) // nobody is trusted
	state := NewNetState(view, nil)
	f.SetCoordRecorder(state)

	req := WantList{Handle: "h-dup", Authors: []string{"author-dup"}}.ToNote(contact("unknown-peer"))
	req.SeenOn = []string{"req-relay"}
	for i := 0; i < 4; i++ {
		req.SeenOn = []string{fmt.Sprintf("relay-%d", i)}
		if i == 0 {
			assert.True(t, f.OnDiscovery(req), "the first delivery answers")
			continue
		}
		assert.False(t, f.OnDiscovery(req), "re-delivery %d is a duplicate", i)
	}
	snap := state.Snapshot(context.Background())
	assert.Equal(t, 3, snap.Providing.Declined["discovery-duplicate"],
		"the three re-deliveries are named as duplicates")
}

// A content search spends both the ordinary discovery allowance and its own
// tighter allowance. The unknown sender reaches the content-specific ceiling
// first, while ordinary discovery headroom and name-search behavior remain.
// Content-search wants ride the same no-hourly-cap want plane (the
// owner's decision): every distinct want is answered, the dedupe skips
// only re-deliveries of the same handle.
func TestFulfiller_ContentSearchHasNoHourlyCap(t *testing.T) {
	store := NewNoteStore(8)
	store.Put(Note{ID: "n-lichen", Kind: 1, Author: contact("author"), Raw: []byte("signed"), Content: "lichen on bark"})
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	dialer := &recordingDialer{transport: TransportWSS}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)
	f := NewFulfiller(mgr, store, contact("self"), nil, 0)
	f.JitterMax = 0
	f.SetServing(NewTrustGated(trustInputs()), nil) // nobody is trusted
	f.SetContentSearcher(func(query string, kind int, limit int) []string {
		return []string{"n-lichen"} // the store's one matching note
	})

	for i := 0; i < EmissionBudgetContentSearch + 4; i++ {
		req := WantList{
			Handle: fmt.Sprintf("search-%d", i), Query: "lichen",
			Kinds: []int{KindTextNote},
		}.ToNote(contact("unknown-peer"))
		req.SeenOn = []string{"req-relay"}
		assert.True(t, f.OnDiscovery(req),
			"content-search want %d answered past the old budget", i)
	}
}

// TestFulfiller_DiscoveryEmissionBudgetNeverCapsTrustedSender mirrors the
// above for a trusted sender: EmissionLimiter.Allow never meters
// VerdictTrusted, so a trusted peer sails past the same budget with no
// decline, drawing on its full inventory (the rung an unknown verdict
// never reaches).
func TestFulfiller_DiscoveryEmissionBudgetNeverCapsTrustedSender(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	dialer := &recordingDialer{transport: TransportWSS}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)

	total := EmissionBudgetDiscovery + 5
	store := NewNoteStore(total + 1) // large enough that nothing evicts
	for i := 0; i < total; i++ {
		store.Put(Note{ID: fmt.Sprintf("tn%d", i), Author: contact("author")})
	}

	f := NewFulfiller(mgr, store, contact("self"), nil, 0)
	f.JitterMax = 0
	f.SetServing(NewTrustGated(trustInputs("trusted-peer")), nil)

	for i := 0; i < total; i++ {
		req := WantList{Handle: fmt.Sprintf("th%d", i), IDs: []string{fmt.Sprintf("tn%d", i)}}.ToNote(contact("trusted-peer"))
		req.SeenOn = []string{"req-relay"}
		assert.True(t, f.OnDiscovery(req), "request %d from a trusted sender is never emission-capped", i)
	}
	assert.Len(t, dialer.published("req-relay"), total, "every trusted request was answered")
}

// TestFulfiller_DiscoveryMultipleFulfillersAnswerOneWant is the
// persistence-change invariant relays-as-trackers ticket 12's own text
// calls out explicitly: moving KindWantList to the parameterized-
// replaceable range changes nothing about how ANSWERS work — every
// distinct peer holding different content for the same want still
// publishes its own separate Have, unbounded, same as before the move.
func TestFulfiller_DiscoveryMultipleFulfillersAnswerOneWant(t *testing.T) {
	// Two independent fulfillers, each holding a different note matching
	// the same want (as if run by two different peers), answering the
	// identical persisted request (same Handle/d-tag, same From).
	storeA := NewNoteStore(8)
	storeA.Put(Note{ID: "a1", Author: contact("author")})
	storeB := NewNoteStore(8)
	storeB.Put(Note{ID: "b1", Author: contact("author")})

	newFulfiller := func(store ContentSource) (*Fulfiller, *recordingDialer) {
		view := NewNetworkView()
		view.SetTransportUsable(TransportWSS, true)
		dialer := &recordingDialer{transport: TransportWSS}
		mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
		mgr.RegisterDialer(dialer)
		f := NewFulfiller(mgr, store, contact("self"), nil, 0)
		f.JitterMax = 0
		return f, dialer
	}

	fA, dialerA := newFulfiller(storeA)
	fB, dialerB := newFulfiller(storeB)

	want := WantList{Handle: "shared-want", Authors: []string{"author"}}.ToNote(contact("requester"))
	want.SeenOn = []string{"req-relay"}

	require.True(t, fA.OnDiscovery(want), "fulfiller A answers with what it holds")
	require.True(t, fB.OnDiscovery(want), "fulfiller B answers with what IT holds, independently")

	haveA, ok := ParseHave(dialerA.published("req-relay")[0])
	require.True(t, ok)
	haveB, ok := ParseHave(dialerB.published("req-relay")[0])
	require.True(t, ok)
	assert.Equal(t, []string{"a1"}, haveA.IDs)
	assert.Equal(t, []string{"b1"}, haveB.IDs)
	assert.Equal(t, "shared-want", haveA.Request)
	assert.Equal(t, "shared-want", haveB.Request, "both answers key off the one persisted want's handle")
}
