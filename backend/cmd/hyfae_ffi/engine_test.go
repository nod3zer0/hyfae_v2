package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// noopConn/noopDialer stand in for the real network.WSSDialer in every
// test in this file: without this substitution, newNetworkPublisher's
// Convergence would dial network.DefaultBootstrapRelays (real public
// relays) over the actual network on every InitEngine call, making the
// suite flaky/slow in a network-isolated environment instead of
// deterministic. Published notes are recorded (not sent) so a test can
// observe what the engine put on the wire.
var publishedMu sync.Mutex
var published []network.Note

func publishedNotes() []network.Note {
	publishedMu.Lock()
	defer publishedMu.Unlock()
	return append([]network.Note{}, published...)
}

type noopConn struct{ ep network.Endpoint }

func (c *noopConn) Endpoint() network.Endpoint { return c.ep }
func (c *noopConn) Publish(n network.Note) error {
	publishedMu.Lock()
	published = append(published, n)
	publishedMu.Unlock()
	return nil
}
func (c *noopConn) Query(network.Filter) ([]network.Note, error) { return nil, nil }
func (c *noopConn) Close() error                                 { return nil }
func (c *noopConn) Subscribe(network.Filter) (<-chan network.Note, func(), error) {
	ch := make(chan network.Note)
	return ch, func() { close(ch) }, nil
}

type noopDialer struct{}

func (noopDialer) Transport() network.Transport { return network.TransportWSS }
func (noopDialer) Dial(addr network.Address) (network.Conn, error) {
	return &noopConn{ep: network.Endpoint{Address: addr}}, nil
}

func init() {
	peerDialer = func() network.Dialer { return noopDialer{} }
}

// collectResponses drains the sink until every one of ids has been answered, and
// hands back the answer carrying each request id.
//
// Two properties of the sink shape this, and both are easy to get wrong from the
// test side.
//
// The sink is ONE stream shared by every request, and it also carries module
// notifications (engine.go's forwarder emits Type "notification" with no request
// id), so "take the next event and assert on it" asserts about whatever the
// engine had to say in the meantime rather than about the request under test.
//
// And the stream is not in submission order: eventLoop dispatches each request
// with `go handleRequest(req)` (engine.go), so answers arrive in the order the
// modules finish. A helper that waits for request 1, then request 2, then request
// 3 therefore DISCARDS whichever answer came back first and times out on it —
// which is not a hypothetical: written that way, this file's multi-request test
// failed in five seconds on every run, deterministically, while the
// first-N-events version it replaced passed by comparing ids as a set.
//
// So: drain, key by request id, keep draining until all are in. What is asserted
// afterwards is per-request (this id answered with this module and operation),
// which is more than the set comparison could say, and the ordering assumption
// the set comparison implicitly tolerated is gone rather than merely untested.
//
// A request answered twice is not failed: a request still in flight when the
// PREVIOUS test shut its engine down emits into this test's channel (setupTestEngine
// swaps the package-level eventSink before InitEngine), so duplicates across tests
// are expected and benign. Unique request ids per test, below, keep that noise from
// being mistaken for an answer.
func collectResponses(t *testing.T, ch chan []byte, timeout time.Duration, ids ...int) map[int]EngineEvent {
	t.Helper()
	waiting := make(map[int]bool, len(ids))
	for _, id := range ids {
		waiting[id] = true
	}
	answers := make(map[int]EngineEvent, len(ids))
	var other []string
	deadline := time.After(timeout)

	for len(waiting) > 0 {
		select {
		case raw := <-ch:
			var evt EngineEvent
			if err := json.Unmarshal(raw, &evt); err != nil {
				t.Fatalf("failed to unmarshal event: %v", err)
			}
			if waiting[evt.RequestID] {
				answers[evt.RequestID] = evt
				delete(waiting, evt.RequestID)
				continue
			}
			other = append(other, fmt.Sprintf("%d/%s %s/%s", evt.RequestID, evt.Type, evt.Module, evt.Operation))
		case <-deadline:
			// Named rather than counted: "requestId 2 never came back" sends the
			// next reader hunting through the engine, when the answer is usually
			// already in the events drained here.
			missing, got := make([]int, 0, len(waiting)), make([]int, 0, len(answers))
			for id := range waiting {
				missing = append(missing, id)
			}
			for id := range answers {
				got = append(got, id)
			}
			sort.Ints(missing)
			sort.Ints(got)
			t.Fatalf("no answer within %s for requestId(s) %d; answered %d; drained instead: %s",
				timeout, missing, got, strings.Join(other, ", "))
			return nil
		}
	}
	return answers
}

// waitForRequest is the single-request case of collectResponses.
func waitForRequest(t *testing.T, ch chan []byte, id int, timeout time.Duration) EngineEvent {
	t.Helper()
	return collectResponses(t, ch, timeout, id)[id]
}

func waitForEvent(t *testing.T, ch chan []byte, timeout time.Duration) EngineEvent {
	t.Helper()
	select {
	case raw := <-ch:
		var evt EngineEvent
		if err := json.Unmarshal(raw, &evt); err != nil {
			t.Fatalf("failed to unmarshal event: %v", err)
		}
		return evt
	case <-time.After(timeout):
		t.Fatal("timed out waiting for event")
		return EngineEvent{}
	}
}

// ffiContains reports whether list holds want — the tiny membership
// check consultedRelays assertions share.
func ffiContains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// setupTestEngine boots a throwaway engine in a throwaway data directory — and,
// since user-testing ticket 05, a throwaway account with it: eleven of the twenty
// manifest modules refuse to run without a key and no key may sit unsealed, so an
// engine under test now arrives the way a real one does, createAccount + password.
// The cost is one Argon2 derivation per boot (measured in pkg/sealedkey: ~137 ms
// native), which is the honest price of testing the path users take rather than
// a keyhole around it.
//
// Tests that want to argue about the account itself — locked versus absent, a
// wrong passphrase, a legacy plaintext key — go to account_test.go and call
// resolveAccount or accountFor directly instead of bending this helper.
//
// It also now fails the test when boot fails. Silently ignoring InitEngine's
// error used to mean a broken boot surfaced as twenty tests each waiting out a
// five-second event timeout, which reads in CI like slow tests rather than like
// one broken setup.
func setupTestEngine(t *testing.T) (chan []byte, string) {
	t.Helper()
	dir := t.TempDir()
	ch := make(chan []byte, 100)
	eventSink = func(b []byte) {
		ch <- b
	}
	config, err := json.Marshal(map[string]any{
		"dataDir":       dir,
		"createAccount": true,
		"password":      testPassphrase,
	})
	if err != nil {
		t.Fatalf("setup: marshal config: %v", err)
	}
	if err := InitEngine(string(config)); err != nil {
		t.Fatalf("setup: InitEngine: %v", err)
	}
	return ch, dir
}

func TestInitShutdownLifecycle(t *testing.T) {
	ch, dir := setupTestEngine(t)
	defer ShutdownEngine()
	_ = ch

	// The store lives in the account's slot directory (multi-account ticket
	// 02): the open account's short key is the one piece of the path the boot
	// itself chose.
	dbPath := filepath.Join(dir, slotKey(currentAccount.Identity.Signer.Pubkey()), "hyfae_v3.db")
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		t.Fatalf("database file not created at %s", dbPath)
	}
}

func TestRequestResponseRoundtrip(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	req := EngineRequest{
		RequestID: 42,
		Module:    "bazaar",
		Operation: "items.list",
		Type:      "query",
	}
	reqJSON, _ := json.Marshal(req)
	EnqueueRequest(string(reqJSON))

	// The request id is what the helper matched on, so it is not re-asserted
	// here: an assertion the helper already guarantees reads as coverage while
	// testing nothing.
	evt := waitForRequest(t, ch, 42, 5*time.Second)

	if evt.Module != "bazaar" {
		t.Errorf("expected module bazaar, got %s", evt.Module)
	}
	if evt.Operation != "items.list" {
		t.Errorf("expected operation items.list, got %s", evt.Operation)
	}
	if evt.Type != "result" && evt.Type != "ack" {
		t.Errorf("expected result or ack event, got %s", evt.Type)
	}
}

func TestUnknownModuleReturnsError(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	req := EngineRequest{
		RequestID: 99,
		Module:    "nonexistent_module",
		Operation: "do_something",
		Type:      "query",
	}
	reqJSON, _ := json.Marshal(req)
	EnqueueRequest(string(reqJSON))

	evt := waitForRequest(t, ch, 99, 5*time.Second)

	if evt.Type != "error" {
		t.Errorf("expected error event for unknown module, got %s", evt.Type)
	}
}

func TestQueueOverflowNoPanic(t *testing.T) {
	_, _ = setupTestEngine(t)
	defer ShutdownEngine()

	// An id range of its own, because the sink is a package-level stream that
	// setupTestEngine hands to the NEXT test before this engine's in-flight
	// requests have finished: a request still being handled at
	// ShutdownEngine answers into whoever reads next. Flooding 150 of them makes
	// that likelier than anywhere else in the file, so these ids must not be ids
	// another test is waiting on.
	req := EngineRequest{
		RequestID: 900,
		Module:    "bazaar",
		Operation: "items.list",
		Type:      "query",
	}
	reqJSON, _ := json.Marshal(req)

	for i := 0; i < 150; i++ {
		EnqueueRequest(string(reqJSON))
	}
}

func TestMultipleRequestsGetCorrectResponses(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	for i := 1; i <= 3; i++ {
		req := EngineRequest{
			RequestID: i,
			Module:    "bazaar",
			Operation: "items.list",
			Type:      "query",
		}
		reqJSON, _ := json.Marshal(req)
		EnqueueRequest(string(reqJSON))
	}

	// Collected by id and asserted per request, rather than by taking the first
	// three events off the sink (see collectResponses for why the order cannot be
	// assumed). This says something the old id-set could not: that the answer to
	// request 2 came FROM the module and operation request 2 asked for, not merely
	// that some event carrying a 2 appeared somewhere in the window.
	answers := collectResponses(t, ch, 5*time.Second, 1, 2, 3)
	for i := 1; i <= 3; i++ {
		evt := answers[i]
		if evt.Module != "bazaar" || evt.Operation != "items.list" {
			t.Errorf("requestId %d answered by %s/%s, want bazaar/items.list", i, evt.Module, evt.Operation)
		}
		if evt.Type != "result" && evt.Type != "ack" {
			t.Errorf("requestId %d answered with type %s, want result or ack", i, evt.Type)
		}
	}
}

// The account-side versions of what TestLoadOrGenerateIdentity_* used to assert
// live in identity_other_test.go, next to the file store they exercise: since
// user-testing ticket 05 an identity arrives through a passphrase, so "the same
// identity comes back next boot" is a statement about opening a sealed key, and
// it belongs with the code that decides whether it may be opened at all.

// ShutdownEngine calling convergence.Stop() (fixing a real leak caught
// while wiring newNetworkPublisher — nothing originally retained the
// *Convergence returned by construction, so nothing could ever stop it)
// is covered at the right level by
// pkg/v3/network's own TestConvergence_StopEndsLoopGoroutine: a
// whole-engine version of that test here would conflate the fix with the
// swarm module's own, separate, pre-existing real libp2p/yggdrasil
// startup cost — out of this ticket's scope to relitigate.

func TestShutdownEngine_CalledTwiceDoesNotPanic(t *testing.T) {
	_, _ = setupTestEngine(t)

	ShutdownEngine()
	ShutdownEngine() // must not double-close a channel and panic
}

func TestShutdownEngine_BeforeAnyInitEngineIsANoOp(t *testing.T) {
	// Package state may already be non-nil from an earlier test in this
	// binary; explicitly clear it first so this exercises the genuine
	// "never initialized" path.
	lifecycleMu.Lock()
	shutdownLocked()
	lifecycleMu.Unlock()

	ShutdownEngine() // must not panic on nil eng/store/convergence/done
}

func TestInitEngine_CalledTwiceTearsDownThePreviousInstanceRatherThanLeakingIt(t *testing.T) {
	ch, dir := setupTestEngine(t)
	defer ShutdownEngine()
	firstDBPath := filepath.Join(dir, slotKey(currentAccount.Identity.Signer.Pubkey()), "hyfae_v3.db")
	if _, err := os.Stat(firstDBPath); err != nil {
		t.Fatalf("first InitEngine did not create a store: %v", err)
	}

	secondDir := t.TempDir()
	secondCh := make(chan []byte, 100)
	eventSink = func(b []byte) { secondCh <- b }
	config, _ := json.Marshal(map[string]any{"dataDir": secondDir, "createAccount": true, "password": testPassphrase})
	if err := InitEngine(string(config)); err != nil { // re-init without an intervening ShutdownEngine
		t.Fatalf("second InitEngine: %v", err)
	}

	// The second engine must actually be the live one: a request now
	// reaches secondCh, not the first setup's channel.
	req := EngineRequest{RequestID: 7, Module: "bazaar", Operation: "items.list", Type: "query"}
	reqJSON, _ := json.Marshal(req)
	EnqueueRequest(string(reqJSON))
	waitForEvent(t, secondCh, 5*time.Second)

	select {
	case <-ch:
		t.Fatal("the first (torn-down) engine instance's event channel received a delivery it shouldn't have")
	default:
	}
}

func TestNewNetworkPublisher_NeverDialsARealRelay(t *testing.T) {
	// This is really a guard on the test fixture itself: if some other
	// test in this package ever resets peerDialer back to the real
	// network.WSSDialer, every test in this file would start making real
	// outbound connections to network.DefaultBootstrapRelays.
	if _, ok := peerDialer().(noopDialer); !ok {
		t.Fatalf("peerDialer() = %T, want the test package's noopDialer — real dials must never happen in this suite", peerDialer())
	}
}

// relayOpsRoundTrip drives the full add→list→set_type→list→remove→list
// sequence the ticket demands (live engine round-trip through the FFI
// shim, not the module harness): the relay module ends up threading the
// same engine → module → NetworkView/ConnectionManager loop as every other
// transport request, with noopDialer standing in for the wire.
func TestRelayModuleFfiRoundTrip(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	add := EngineRequest{
		RequestID: 1, Module: "relay", Operation: "add", Type: "command",
		Payload: json.RawMessage(`{"url":"wss://pinned.example"}`),
	}
	addJSON, _ := json.Marshal(add)
	EnqueueRequest(string(addJSON))

	evt := waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "ack" && evt.Type != "result" {
		t.Fatalf("relay.add expected ack/result, got %s (%v)", evt.Type, evt.Payload)
	}

	list := EngineRequest{RequestID: 2, Module: "relay", Operation: "list", Type: "query"}
	listJSON, _ := json.Marshal(list)
	EnqueueRequest(string(listJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	// Parse the payload and look for wss://pinned.example with isCustom=true.
	var payload struct {
		Items []struct {
			URL      string `json:"url"`
			IsCustom bool   `json:"isCustom"`
		} `json:"items"`
	}
	if err := json.Unmarshal(evt.Payload, &payload); err != nil {
		t.Fatalf("decode relay.list payload: %v", err)
	}
	found := false
	for _, item := range payload.Items {
		if item.URL == "wss://pinned.example" && item.IsCustom {
			found = true
		}
	}
	if !found {
		t.Fatalf("pinned relay not visible in relay.list: %s", evt.Payload)
	}

	setType := EngineRequest{
		RequestID: 3, Module: "relay", Operation: "set_type", Type: "command",
		Payload: json.RawMessage(`{"url":"wss://pinned.example","relayType":"inbox"}`),
	}
	stJSON, _ := json.Marshal(setType)
	EnqueueRequest(string(stJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "ack" && evt.Type != "result" {
		t.Fatalf("relay.set_type expected ack/result, got %s (%v)", evt.Type, evt.Payload)
	}

	rm := EngineRequest{
		RequestID: 4, Module: "relay", Operation: "remove", Type: "command",
		Payload: json.RawMessage(`{"url":"wss://pinned.example"}`),
	}
	rmJSON, _ := json.Marshal(rm)
	EnqueueRequest(string(rmJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "ack" && evt.Type != "result" {
		t.Fatalf("relay.remove expected ack/result, got %s (%v)", evt.Type, evt.Payload)
	}

	// The removed relay must not *linger* in the list — which is not the
	// same claim as "gone the instant relay.remove returns". relay.add
	// fired a pump replan whose dial half runs on its own goroutine, and a
	// stand still mid-dial when the removal landed can re-pool
	// wss://pinned.example moments before it notices it was superseded;
	// standPump's cleanup then forgets it (network.ForgetIdle), which
	// closes the window in scheduling jitter rather than in Convergence's
	// five-minute tick. Poll with a bound — a single snapshot would read
	// that jitter as the ghost the product fix actually removes.
	var ghost string
	deadline := time.Now().Add(5 * time.Second)
	for reqID := 5; ; reqID++ {
		list2 := EngineRequest{RequestID: reqID, Module: "relay", Operation: "list", Type: "query"}
		list2JSON, _ := json.Marshal(list2)
		EnqueueRequest(string(list2JSON))
		evt = waitForEvent(t, ch, 5*time.Second)
		var payload2 struct {
			Items []struct {
				URL string `json:"url"`
			} `json:"items"`
		}
		if err := json.Unmarshal(evt.Payload, &payload2); err != nil {
			t.Fatalf("decode relay.list payload: %v", err)
		}
		ghost = ""
		for _, item := range payload2.Items {
			if item.URL == "wss://pinned.example" {
				ghost = string(evt.Payload)
			}
		}
		if ghost == "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("removed relay still visible in relay.list after 5s: %s (health=%+v, self outbox=%+v, graph plan=%v)",
				ghost, netView.Health("wss://pinned.example"), netView.OutboxRelays(selfPubkey),
				netConn.StandRelays(network.Filter{GraphScoped: true}))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Ticket 34's user-facing regression: relays added through the wire
// reappear after a real InitEngine → ShutdownEngine → InitEngine cycle on
// the same dataDir — the module's own restart test covers the engine
// layer; this one proves the FFI composition root hands the module the
// same store across cycles.
func TestRelayPinsSurviveFfiRestart(t *testing.T) {
	dir := t.TempDir()
	// The first boot creates the account, the second one unlocks it: that is
	// what a restart on a real device looks like since user-testing ticket 05,
	// and it is the shape this test needs anyway — the same store, and the same
	// identity, handed to a second engine.
	config, _ := json.Marshal(map[string]any{"dataDir": dir, "createAccount": true, "password": testPassphrase})

	ch := make(chan []byte, 100)
	eventSink = func(b []byte) { ch <- b }
	if err := InitEngine(string(config)); err != nil {
		t.Fatalf("first InitEngine: %v", err)
	}

	add := EngineRequest{
		RequestID: 1, Module: "relay", Operation: "add", Type: "command",
		Payload: json.RawMessage(`{"url":"wss://persist.example","relayType":"inbox"}`),
	}
	addJSON, _ := json.Marshal(add)
	EnqueueRequest(string(addJSON))
	evt := waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "ack" && evt.Type != "result" {
		t.Fatalf("relay.add expected ack/result, got %s (%v)", evt.Type, evt.Payload)
	}

	ShutdownEngine()
	config, _ = json.Marshal(map[string]any{"dataDir": dir, "password": testPassphrase})
	if err := InitEngine(string(config)); err != nil {
		t.Fatalf("re-init after shutdown: %v", err)
	}

	list := EngineRequest{RequestID: 2, Module: "relay", Operation: "list", Type: "query"}
	listJSON, _ := json.Marshal(list)
	EnqueueRequest(string(listJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	var payload struct {
		Items []struct {
			URL       string `json:"url"`
			IsCustom  bool   `json:"isCustom"`
			RelayType string `json:"relayType"`
		} `json:"items"`
	}
	if err := json.Unmarshal(evt.Payload, &payload); err != nil {
		t.Fatalf("decode relay.list payload: %v", err)
	}
	found := false
	for _, item := range payload.Items {
		if item.URL == "wss://persist.example" {
			found = true
			if !item.IsCustom {
				t.Errorf("restored relay lost its custom flag: %+v", item)
			}
			if item.RelayType != "inbox" {
				t.Errorf("restored relay lost its type: got %q, want inbox", item.RelayType)
			}
		}
	}
	if !found {
		t.Fatalf("relay added before restart not visible after restart: %s", evt.Payload)
	}
	ShutdownEngine()
}

// Ticket 35: a relay pinned mid-session must join the standing ingestion
// pump's plan the same session, not after the next restart. relay.add
// fires the pins-changed callback, which tears the pump down and stands
// it up again — the fresh Subscribe consults PinnedRelays() through the
// ConnectionManager's fallback union. With the noop dialer standing in
// for the wire, the observable is the dial: the pinned address is dialed
// by the re-planned pump where the original one never touched it.
func TestPinnedRelayJoinsPumpWithoutRestart(t *testing.T) {
	var dialedMu sync.Mutex
	var dialed []string
	peerDialer = func() network.Dialer {
		return dialRecordingDialer{inner: noopDialer{}, onDial: func(addr string) {
			dialedMu.Lock()
			dialed = append(dialed, addr)
			dialedMu.Unlock()
		}}
	}
	t.Cleanup(func() { peerDialer = func() network.Dialer { return noopDialer{} } })

	ch, _ := setupTestEngine(t)

	// The init-time pump dials only the bootstrap fallback (empty plan +
	// no pins). Give it a moment to settle, then record the baseline.
	time.Sleep(50 * time.Millisecond)
	dialedMu.Lock()
	baseline := len(dialed)
	dialedMu.Unlock()

	add := EngineRequest{
		RequestID: 1, Module: "relay", Operation: "add", Type: "command",
		Payload: json.RawMessage(`{"url":"wss://mid-session.example","relayType":"general"}`),
	}
	addJSON, _ := json.Marshal(add)
	EnqueueRequest(string(addJSON))
	evt := waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "ack" && evt.Type != "result" {
		t.Fatalf("relay.add expected ack/result, got %s (%v)", evt.Type, evt.Payload)
	}

	// The re-planned pump dials the pinned relay (plus the bootstrap
	// fallback again — a fresh Subscribe re-dials every plan entry).
	dialedMu.Lock()
	defer dialedMu.Unlock()
	deadline := time.After(5 * time.Second)
	for !containsString(dialed, "wss://mid-session.example") {
		select {
		case <-deadline:
			t.Fatalf("re-planned pump never dialed the pinned relay; dialed=%v (baseline %d)", dialed, baseline)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// dialRecordingDialer wraps another dialer, recording every dialed
// address for assertions.
type dialRecordingDialer struct {
	inner  network.Dialer
	onDial func(addr string)
}

func (d dialRecordingDialer) Transport() network.Transport { return d.inner.Transport() }
func (d dialRecordingDialer) Dial(addr network.Address) (network.Conn, error) {
	d.onDial(addr.Addr)
	return d.inner.Dial(addr)
}

// rendezvousFfiRoundTrip drives both rendezvous ops through the real FFI
// shim (ticket 24): coverage.get over a follow with a known outbox, and
// wantlist.broadcast of a tag-range accepted with a query id. The follow
// graph starts empty over a fresh data dir, so the follow is written
// directly into the live graph the host exposes — the same state
// follow.add (ticket 25) will produce over the wire.
func TestRendezvousModuleFfiRoundTrip(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	// The published accumulator is package-global; reset it so this test
	// observes only what its own broadcast put on the wire.
	publishedMu.Lock()
	published = nil
	publishedMu.Unlock()

	// Follow a test peer with a known outbox, the state coverage.get reads.
	self := engSelfPubkey(t, ch)
	netFollows.Follow(self, "testpeer")
	netView.SetRelayList("testpeer", []network.Relay{{
		ID:        "wss://outbox.example",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://outbox.example"}},
		Type:      network.RelayOutbox,
	}})
	// Our own outbox: where the want-list note itself is published. Without
	// it GetPublishRelays has no target and the broadcast silently lands
	// nowhere (publishTo returns nil for an empty endpoint set).
	netView.SetRelayList(self, []network.Relay{{
		ID:        "wss://self-outbox.example",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://self-outbox.example"}},
		Type:      network.RelayOutbox,
	}})

	cov := EngineRequest{RequestID: 1, Module: "rendezvous", Operation: "coverage.get", Type: "query"}
	covJSON, _ := json.Marshal(cov)
	EnqueueRequest(string(covJSON))
	evt := waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("coverage.get expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var covPayload struct {
		TotalFollows     int     `json:"totalFollows"`
		ReachableFollows int     `json:"reachableFollows"`
		CoverageRatio    float64 `json:"coverageRatio"`
		PerRelay         []struct {
			RelayURL     string `json:"relayUrl"`
			CoveredCount int    `json:"coveredCount"`
			UniqueCount  int    `json:"uniqueCount"`
		} `json:"perRelay"`
	}
	if err := json.Unmarshal(evt.Payload, &covPayload); err != nil {
		t.Fatalf("decode coverage.get payload: %v", err)
	}
	if covPayload.TotalFollows != 1 || covPayload.ReachableFollows != 1 {
		t.Fatalf("coverage.get = %d/%d, want 1/1: %s", covPayload.ReachableFollows, covPayload.TotalFollows, evt.Payload)
	}
	if covPayload.CoverageRatio != 1.0 {
		t.Fatalf("coverageRatio = %f, want 1.0", covPayload.CoverageRatio)
	}
	if len(covPayload.PerRelay) != 1 || covPayload.PerRelay[0].RelayURL != "wss://outbox.example" {
		t.Fatalf("perRelay = %+v, want the peer's outbox", covPayload.PerRelay)
	}

	// wantlist.broadcast of a tag-range is accepted (ack + query id echo).
	bcast := EngineRequest{
		RequestID: 2, Module: "rendezvous", Operation: "wantlist.broadcast", Type: "command",
		Payload: json.RawMessage(`{"type":"tag-range","tag":"mycology","since":1700000000,"until":1700003600}`),
	}
	bcastJSON, _ := json.Marshal(bcast)
	EnqueueRequest(string(bcastJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("wantlist.broadcast expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var bcastPayload struct {
		QueryID string `json:"queryId"`
	}
	if err := json.Unmarshal(evt.Payload, &bcastPayload); err != nil {
		t.Fatalf("decode wantlist.broadcast payload: %v", err)
	}
	if bcastPayload.QueryID != "tag-range:mycology:1700000000:1700003600" {
		t.Fatalf("queryId = %q, want the tag-range key", bcastPayload.QueryID)
	}

	// The broadcast must be observable on the wire: a kind-30008 want-list
	// for the tag, published through the delivery queue. handleBroadcast
	// enqueues on its own goroutine (the ack must not block on the wire),
	// so poll for the note instead of asserting it had already landed.
	var want *network.WantList
	deadline := time.Now().Add(5 * time.Second)
	for want == nil && time.Now().Before(deadline) {
		for _, n := range publishedNotes() {
			if w, ok := network.ParseWantList(n); ok && len(w.Tags) == 1 && w.Tags[0] == "mycology" {
				got := w
				want = &got
			}
		}
		if want == nil {
			time.Sleep(10 * time.Millisecond)
		}
	}
	if want == nil {
		t.Fatal("no kind-30008 want-list for #mycology reached the wire")
	}
}

// engSelfPubkey returns the live engine's own pubkey — the identity the
// follow graph's edges and the want-list's author are keyed on — by asking
// the identity module over the same FFI channel everything else uses.
func engSelfPubkey(t *testing.T, ch chan []byte) string {
	t.Helper()
	who := EngineRequest{RequestID: 90, Module: "identity", Operation: "whoami", Type: "query"}
	whoJSON, _ := json.Marshal(who)
	EnqueueRequest(string(whoJSON))
	evt := waitForEvent(t, ch, 5*time.Second)
	var p struct {
		Pubkey string `json:"pubkey"`
	}
	if err := json.Unmarshal(evt.Payload, &p); err != nil || p.Pubkey == "" {
		t.Fatalf("whoami failed: %v (%s)", err, evt.Payload)
	}
	return p.Pubkey
}

// topicFfiRoundTrip drives the topic module's signal and candidates ops
// through the real FFI shim (ticket 10): a self-signal (implicit
// self-trust) comes back as the tag's one weighted candidate, and the
// relay is adopted into the live NetworkView and connected — the surface
// ticket 20's routing and the convergence union read.
func TestTopicModuleFfiRoundTrip(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	self := engSelfPubkey(t, ch)

	sig := EngineRequest{
		RequestID: 1, Module: "topic", Operation: "signal", Type: "command",
		Payload: json.RawMessage(`{"tag":"mycology","relay":"wss://topic.example"}`),
	}
	sigJSON, _ := json.Marshal(sig)
	EnqueueRequest(string(sigJSON))
	evt := waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("topic.signal expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var sigPayload struct {
		Tag       string   `json:"tag"`
		Relays    []string `json:"relays"`
		Published bool     `json:"published"`
	}
	if err := json.Unmarshal(evt.Payload, &sigPayload); err != nil {
		t.Fatalf("decode topic.signal payload: %v", err)
	}
	if sigPayload.Tag != "mycology" || len(sigPayload.Relays) != 1 || sigPayload.Relays[0] != "wss://topic.example" {
		t.Fatalf("topic.signal = %+v, want the mycology edition with one relay", sigPayload)
	}

	cand := EngineRequest{
		RequestID: 2, Module: "topic", Operation: "candidates", Type: "query",
		Payload: json.RawMessage(`{"tag":"mycology"}`),
	}
	candJSON, _ := json.Marshal(cand)
	EnqueueRequest(string(candJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("topic.candidates expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var candPayload struct {
		Tag        string `json:"tag"`
		Candidates []struct {
			Relay     string   `json:"relay"`
			Weight    float64  `json:"weight"`
			Signalers []string `json:"signalers"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(evt.Payload, &candPayload); err != nil {
		t.Fatalf("decode topic.candidates payload: %v", err)
	}
	if candPayload.Tag != "mycology" || len(candPayload.Candidates) != 1 {
		t.Fatalf("topic.candidates = %s, want one mycology candidate", evt.Payload)
	}
	c := candPayload.Candidates[0]
	if c.Relay != "wss://topic.example" || c.Weight != 1.0 || len(c.Signalers) != 1 || c.Signalers[0] != self {
		t.Fatalf("candidate = %+v, want self-signalled wss://topic.example at weight 1.0", c)
	}

	// Adopted into the live view and connected — the composition the
	// convergence union and ticket 20's routing build on.
	adopted := netView.DiscoveredRelaysByTag("mycology", 10)
	if len(adopted) != 1 || adopted[0].ID != "wss://topic.example" {
		t.Fatalf("discovered relays = %+v, want wss://topic.example", adopted)
	}
	if !containsID(netConn.ConnectedRelayIDs(), "wss://topic.example") {
		t.Fatalf("wss://topic.example not connected after adoption")
	}
}

func containsID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

// TestFeedRoutingObservesTopicSignals is ticket 20's criterion 4 at the
// FFI boundary, as amended by the day-zero fallback: a known self-signal
// flips which relay a thin-tag feed query asks. Before the signal the
// cold tag still asks the bootstrap seeds (the user's "benefit of the
// doubt" rule — a freshly pinned tag must search the network, not stay
// empty until a peer posts); after it, the same query reports only the
// signalled relay as consulted — the routing decision is wire-observable
// from Dart, no test hook needed. The signalled relay is unroutable
// (nothing listens on wss://127.0.0.1:1), which is exactly the point:
// the dial fails and the decision is still observable.
func TestFeedRoutingObservesTopicSignals(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	// Baseline: no signal yet, so a cold tag consults the bootstrap seeds.
	feed := EngineRequest{
		RequestID: 1, Module: "post", Operation: "feed", Type: "query",
		Payload: json.RawMessage(`{"tag":"mycology"}`),
	}
	feedJSON, _ := json.Marshal(feed)
	EnqueueRequest(string(feedJSON))
	evt := waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("post.feed expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var before struct {
		ConsultedRelays []string `json:"consultedRelays"`
	}
	if err := json.Unmarshal(evt.Payload, &before); err != nil {
		t.Fatalf("decode post.feed payload: %v", err)
	}
	if !ffiContains(before.ConsultedRelays, "wss://relay.damus.io") {
		t.Fatalf("before signal, consultedRelays = %v, want the bootstrap seeds (cold tag)", before.ConsultedRelays)
	}

	// A self-signal adopts wss://127.0.0.1:1 for the tag (unroutable on
	// purpose: the dial fails, the decision stays observable).
	sig := EngineRequest{
		RequestID: 2, Module: "topic", Operation: "signal", Type: "command",
		Payload: json.RawMessage(`{"tag":"mycology","relay":"wss://127.0.0.1:1"}`),
	}
	sigJSON, _ := json.Marshal(sig)
	EnqueueRequest(string(sigJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("topic.signal expected result, got %s (%v)", evt.Type, evt.Payload)
	}

	// Same thin feed again: now the routing decision flips.
	again := EngineRequest{
		RequestID: 3, Module: "post", Operation: "feed", Type: "query",
		Payload: json.RawMessage(`{"tag":"mycology"}`),
	}
	againJSON, _ := json.Marshal(again)
	EnqueueRequest(string(againJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("post.feed expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var after struct {
		ConsultedRelays []string `json:"consultedRelays"`
	}
	if err := json.Unmarshal(evt.Payload, &after); err != nil {
		t.Fatalf("decode post.feed payload: %v", err)
	}
	if len(after.ConsultedRelays) != 1 || after.ConsultedRelays[0] != "wss://127.0.0.1:1" {
		t.Fatalf("after signal, consultedRelays = %v, want [wss://127.0.0.1:1]", after.ConsultedRelays)
	}
}

// TestWikiCurationOpsRoundTrip is ticket 19 group B at the FFI boundary:
// endorse lands a kind:8820 event whose counts the DAG then renders,
// backlinks see a [[wikilink]] referencing article, and acceptVersion
// echoes the direct trust score it recorded — all through the standard
// manifest, no test hooks. (The end-to-end read-back through rating.trust
// lives in the module test; this boundary can't know the engine's pubkey
// up front, so it asserts on the computed score instead.)
func TestWikiCurationOpsRoundTrip(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	// This node's pubkey, for the article-scoped queries.
	who := EngineRequest{RequestID: 1, Module: "identity", Operation: "whoami", Type: "query"}
	whoJSON, _ := json.Marshal(who)
	EnqueueRequest(string(whoJSON))
	evt := waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("identity.whoami expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var me struct {
		Pubkey string `json:"pubkey"`
	}
	if err := json.Unmarshal(evt.Payload, &me); err != nil {
		t.Fatalf("decode identity.whoami payload: %v", err)
	}

	// Publish an article to endorse, wikilink, and accept.
	pub := EngineRequest{
		RequestID: 2, Module: "wiki", Operation: "publish", Type: "command",
		Payload: json.RawMessage(`{"title":"Go Basics","content":"learn go"}`),
	}
	pubJSON, _ := json.Marshal(pub)
	EnqueueRequest(string(pubJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("wiki.publish expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var published struct {
		Revision struct {
			ID   string `json:"id"`
			DTag string `json:"dTag"`
		} `json:"revision"`
	}
	if err := json.Unmarshal(evt.Payload, &published); err != nil {
		t.Fatalf("decode wiki.publish payload: %v", err)
	}

	// Endorse it.
	end := EngineRequest{
		RequestID: 3, Module: "wiki", Operation: "endorse", Type: "command",
		Payload: json.RawMessage(`{"revisionId":"` + published.Revision.ID + `","verdict":"endorse","reason":"ffi"}`),
	}
	endJSON, _ := json.Marshal(end)
	EnqueueRequest(string(endJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("wiki.endorse expected result, got %s (%v)", evt.Type, evt.Payload)
	}

	// A second article wikilinks the first.
	link := EngineRequest{
		RequestID: 4, Module: "wiki", Operation: "publish", Type: "command",
		Payload: json.RawMessage(`{"title":"Nix notes","content":"see also [[go-basics]]"}`),
	}
	linkJSON, _ := json.Marshal(link)
	EnqueueRequest(string(linkJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("wiki.publish (wikilink) expected result, got %s (%v)", evt.Type, evt.Payload)
	}

	// The DAG renders the revision with its endorsement count.
	dag := EngineRequest{
		RequestID: 5, Module: "wiki", Operation: "dag", Type: "query",
		Payload: json.RawMessage(`{"authorPubkey":"` + me.Pubkey + `","dTag":"go-basics"}`),
	}
	dagJSON, _ := json.Marshal(dag)
	EnqueueRequest(string(dagJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("wiki.dag expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var dagPayload struct {
		Nodes []struct {
			EndorseCount int `json:"endorseCount"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(evt.Payload, &dagPayload); err != nil {
		t.Fatalf("decode wiki.dag payload: %v", err)
	}
	if len(dagPayload.Nodes) != 1 || dagPayload.Nodes[0].EndorseCount != 1 {
		t.Fatalf("dag nodes = %+v, want one node with one endorsement", dagPayload.Nodes)
	}

	// Backlinks sees the wikilink.
	links := EngineRequest{
		RequestID: 6, Module: "wiki", Operation: "backlinks", Type: "query",
		Payload: json.RawMessage(`{"authorPubkey":"` + me.Pubkey + `","dTag":"go-basics"}`),
	}
	linksJSON, _ := json.Marshal(links)
	EnqueueRequest(string(linksJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("wiki.backlinks expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var linkPayload struct {
		Backlinks []struct {
			Kind string `json:"kind"`
		} `json:"backlinks"`
	}
	if err := json.Unmarshal(evt.Payload, &linkPayload); err != nil {
		t.Fatalf("decode wiki.backlinks payload: %v", err)
	}
	if len(linkPayload.Backlinks) == 0 || linkPayload.Backlinks[0].Kind != "wikilink" {
		t.Fatalf("backlinks = %+v, want a wikilink entry", linkPayload.Backlinks)
	}

	// Accept the revision: a direct trust score for its author. The FFI
	// test cannot know its own pubkey from the Dart side of the wire, so
	// the assertion is on the response's own echo of the computed score
	// (5 of 5 -> 1.0) — the Go-side module test reads the persisted
	// vector back through rating.trust for the end-to-end check.
	accept := EngineRequest{
		RequestID: 7, Module: "wiki", Operation: "acceptVersion", Type: "command",
		Payload: json.RawMessage(`{"revisionId":"` + published.Revision.ID + `","score":5}`),
	}
	acceptJSON, _ := json.Marshal(accept)
	EnqueueRequest(string(acceptJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("wiki.acceptVersion expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var acceptPayload struct {
		Accepted bool    `json:"accepted"`
		Trust    float64 `json:"trust"`
	}
	if err := json.Unmarshal(evt.Payload, &acceptPayload); err != nil {
		t.Fatalf("decode wiki.acceptVersion payload: %v", err)
	}
	if !acceptPayload.Accepted || acceptPayload.Trust != 1.0 {
		t.Fatalf("acceptVersion = %+v, want accepted with trust 1.0", acceptPayload)
	}
}

// TestModerationFlagRoundTrip is ticket 14 at the FFI boundary: flag
// publishes a signed kind:1985 NIP-32 label the wire can see, the
// label lands in storage, and the post's own labels read back split by
// trust (a self-label is trivially trusted). Everything through the
// standard manifest, no test hooks.
func TestModerationFlagRoundTrip(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	// Create a post to flag.
	create := EngineRequest{
		RequestID: 1, Module: "post", Operation: "create", Type: "command",
		Payload: json.RawMessage(`{"content":"flag me","tags":["golang"]}`),
	}
	createJSON, _ := json.Marshal(create)
	EnqueueRequest(string(createJSON))
	evt := waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("post.create expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var created struct {
		Note struct {
			ID string `json:"id"`
		} `json:"note"`
	}
	if err := json.Unmarshal(evt.Payload, &created); err != nil {
		t.Fatalf("decode post.create payload: %v", err)
	}

	// Flag it — an annotation/nsfw self-label (an own-content warning:
	// the community-verdict values are rejected for self-labels since the
	// moderation-02 review, and this post is the local user's own).
	flag := EngineRequest{
		RequestID: 2, Module: "moderation", Operation: "flag", Type: "command",
		Payload: json.RawMessage(`{"postId":"` + created.Note.ID + `","namespace":"annotation","value":"nsfw","reason":"ffi"}`),
	}
	flagJSON, _ := json.Marshal(flag)
	EnqueueRequest(string(flagJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("moderation.flag expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var flagged struct {
		Label struct {
			Namespace string `json:"namespace"`
			Value     string `json:"value"`
		} `json:"label"`
		Published bool `json:"published"`
	}
	if err := json.Unmarshal(evt.Payload, &flagged); err != nil {
		t.Fatalf("decode moderation.flag payload: %v", err)
	}
	if !flagged.Published || flagged.Label.Namespace != "annotation" || flagged.Label.Value != "nsfw" {
		t.Fatalf("flag = %+v, want a published annotation/nsfw label", flagged)
	}

	// The post's labels, split by this node's trust: the self-label is
	// on the trusted side (trust in oneself is the strongest signal
	// there is).
	labels := EngineRequest{
		RequestID: 3, Module: "moderation", Operation: "postLabels", Type: "query",
		Payload: json.RawMessage(`{"postId":"` + created.Note.ID + `"}`),
	}
	labelsJSON, _ := json.Marshal(labels)
	EnqueueRequest(string(labelsJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("moderation.postLabels expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var summary struct {
		Trusted   []map[string]any `json:"trusted"`
		Untrusted []map[string]any `json:"untrusted"`
	}
	if err := json.Unmarshal(evt.Payload, &summary); err != nil {
		t.Fatalf("decode moderation.postLabels payload: %v", err)
	}
	if len(summary.Trusted) != 1 || len(summary.Untrusted) != 0 {
		t.Fatalf("labels = trusted %v / untrusted %v, want the self-label trusted", summary.Trusted, summary.Untrusted)
	}
}

// TestMediaPutGetRoundTrip pins the FFI surface of the media plane
// (ticket 21): put a file, get it back by CID, local source, verified
// identity — the pair ticket 30's Dart cutover will sit on.
func TestMediaPutGetRoundTrip(t *testing.T) {
	ch, dir := setupTestEngine(t)
	defer ShutdownEngine()

	src := filepath.Join(dir, "attach.png")
	payload := []byte("fake png bytes for the ffi round trip")
	if err := os.WriteFile(src, payload, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	put := EngineRequest{
		RequestID: 1, Module: "media", Operation: "put", Type: "command",
		Payload: json.RawMessage(`{"filePath":` + strconv.Quote(src) + `}`),
	}
	putJSON, _ := json.Marshal(put)
	EnqueueRequest(string(putJSON))
	evt := waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("media.put expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var stored struct {
		CID    string `json:"cid"`
		SHA256 string `json:"sha256"`
		Size   int64  `json:"size"`
	}
	if err := json.Unmarshal(evt.Payload, &stored); err != nil {
		t.Fatalf("decode media.put payload: %v", err)
	}
	if stored.CID == "" || stored.SHA256 == "" || stored.Size != int64(len(payload)) {
		t.Fatalf("put = %+v, want full identity", stored)
	}
	sum := sha256.Sum256(payload)
	if stored.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("put sha256 = %s, want the file's", stored.SHA256)
	}

	get := EngineRequest{
		RequestID: 2, Module: "media", Operation: "get", Type: "query",
		Payload: json.RawMessage(`{"cid":` + strconv.Quote(stored.CID) + `}`),
	}
	getJSON, _ := json.Marshal(get)
	EnqueueRequest(string(getJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("media.get expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var got struct {
		Source string `json:"source"`
		Path   string `json:"path"`
	}
	if err := json.Unmarshal(evt.Payload, &got); err != nil {
		t.Fatalf("decode media.get payload: %v", err)
	}
	if got.Source != "local" {
		t.Fatalf("get source = %q, want local", got.Source)
	}
	data, err := os.ReadFile(got.Path)
	if err != nil || string(data) != string(payload) {
		t.Fatalf("get bytes = %q (%v), want the originals", data, err)
	}
}

// TestFollowRoundTrip pins the FFI surface of the follow module (ticket
// 25): add a follow, list shows the target, the follow feed's
// authors-filtered post.feed returns a post the target authored, remove
// empties the list — the exact loop the profile screen and the Friends
// tab run.
func TestFollowRoundTrip(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	// The target identity: a second engine would over-complicate this —
	// the follow feed only needs a post authored by the target pubkey,
	// and any author the feed can filter on works. Publish as this node
	// first, then follow a fabricated third party and prove the negative
	// (no posts), so the filter is exercised both ways.
	create := EngineRequest{
		RequestID: 1, Module: "post", Operation: "create", Type: "command",
		Payload: json.RawMessage(`{"content":"follow roundtrip post","tags":["ffi"]}`),
	}
	createJSON, _ := json.Marshal(create)
	EnqueueRequest(string(createJSON))
	evt := waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("post.create expected result, got %s (%v)", evt.Type, evt.Payload)
	}

	target := strings.Repeat("b", 64) // a fabricated followed pubkey
	add := EngineRequest{
		RequestID: 2, Module: "follow", Operation: "add", Type: "command",
		Payload: json.RawMessage(`{"pubkey":"` + target + `"}`),
	}
	addJSON, _ := json.Marshal(add)
	EnqueueRequest(string(addJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("follow.add expected result, got %s (%v)", evt.Type, evt.Payload)
	}

	list := EngineRequest{RequestID: 3, Module: "follow", Operation: "list", Type: "query"}
	listJSON, _ := json.Marshal(list)
	EnqueueRequest(string(listJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("follow.list expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var listed struct {
		Pubkeys []string `json:"pubkeys"`
	}
	if err := json.Unmarshal(evt.Payload, &listed); err != nil {
		t.Fatalf("decode follow.list payload: %v", err)
	}
	if len(listed.Pubkeys) != 1 || listed.Pubkeys[0] != target {
		t.Fatalf("follow.list = %v, want [%s]", listed.Pubkeys, target)
	}

	// The follow feed: authors filter to the followed set. The target
	// authored nothing, so the feed is empty — the filter actually
	// filtering, not a passthrough.
	feed := EngineRequest{
		RequestID: 4, Module: "post", Operation: "feed", Type: "query",
		Payload: json.RawMessage(`{"authors":["` + target + `"]}`),
	}
	feedJSON, _ := json.Marshal(feed)
	EnqueueRequest(string(feedJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("post.feed expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var fr struct {
		Posts []json.RawMessage `json:"posts"`
	}
	if err := json.Unmarshal(evt.Payload, &fr); err != nil {
		t.Fatalf("decode post.feed payload: %v", err)
	}
	if len(fr.Posts) != 0 {
		t.Fatalf("follow feed for a silent target = %d posts, want 0", len(fr.Posts))
	}

	remove := EngineRequest{
		RequestID: 5, Module: "follow", Operation: "remove", Type: "command",
		Payload: json.RawMessage(`{"pubkey":"` + target + `"}`),
	}
	removeJSON, _ := json.Marshal(remove)
	EnqueueRequest(string(removeJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("follow.remove expected result, got %s (%v)", evt.Type, evt.Payload)
	}

	EnqueueRequest(string(listJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("follow.list after remove expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	if err := json.Unmarshal(evt.Payload, &listed); err != nil {
		t.Fatalf("decode follow.list payload: %v", err)
	}
	if len(listed.Pubkeys) != 0 {
		t.Fatalf("follow.list after remove = %v, want empty", listed.Pubkeys)
	}
}

// Ticket 31 phase 2: the dm module's ops round-trip through the FFI
// shim. send persists locally and (with no real peer online) errors at
// publish — the local-survival contract the module test pins — so the
// FFI test drives the ops that must succeed over the shim: history and
// conversations over the rows send wrote, plus the send error path.
func TestDmModuleFfiRoundTrip(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	// A send to a fabricated peer: publish fails (no relay plan for a
	// stranger), which must surface as an error event, not a success.
	send := EngineRequest{
		RequestID: 1, Module: "dm", Operation: "send", Type: "command",
		Payload: json.RawMessage(`{"peerPubkey":"` + strings.Repeat("b", 64) + `","content":"over ffi"}`),
	}
	sendJSON, _ := json.Marshal(send)
	EnqueueRequest(string(sendJSON))

	var sendErr *EngineEvent
	for {
		evt := waitForEvent(t, ch, 5*time.Second)
		if evt.Type == "result" {
			continue // not expected for this op, but never miss the error
		}
		if evt.Type == "error" {
			sendErr = &evt
			break
		}
	}
	if sendErr == nil {
		t.Fatal("dm.send to a fabricated peer must surface the publish failure as an error event")
	}

	// The message survived locally despite the failed publish.
	hist := EngineRequest{
		RequestID: 2, Module: "dm", Operation: "history", Type: "query",
		Payload: json.RawMessage(`{"peerPubkey":"` + strings.Repeat("b", 64) + `"}`),
	}
	histJSON, _ := json.Marshal(hist)
	EnqueueRequest(string(histJSON))
	evt := waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("dm.history expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var histPayload struct {
		Messages []struct {
			Content string `json:"content"`
			Author  string `json:"author"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(evt.Payload, &histPayload); err != nil {
		t.Fatalf("decode dm.history payload: %v", err)
	}
	if len(histPayload.Messages) != 1 || histPayload.Messages[0].Content != "over ffi" {
		t.Fatalf("history after failed send = %s, want the one retained message", evt.Payload)
	}

	// conversations derives the one thread from the same rows.
	convs := EngineRequest{RequestID: 3, Module: "dm", Operation: "conversations", Type: "query"}
	convsJSON, _ := json.Marshal(convs)
	EnqueueRequest(string(convsJSON))
	evt = waitForEvent(t, ch, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("dm.conversations expected result, got %s (%v)", evt.Type, evt.Payload)
	}
	var convsPayload struct {
		Conversations []struct {
			Content string `json:"content"`
		} `json:"conversations"`
	}
	if err := json.Unmarshal(evt.Payload, &convsPayload); err != nil {
		t.Fatalf("decode dm.conversations payload: %v", err)
	}
	if len(convsPayload.Conversations) != 1 || convsPayload.Conversations[0].Content != "over ffi" {
		t.Fatalf("conversations = %s, want the single derived thread", evt.Payload)
	}
}

// hangingDialer simulates this host's relay-restricted reality once
// armed: every dial after arm() blocks until release — the 10s WSS
// timeouts that made follow.add's replan freeze the whole request
// channel. Unarmed it behaves like noopDialer, because InitEngine's
// own initial pump start dials synchronously inside the constructor
// and would otherwise deadlock init before the test even starts.
type hangingDialer struct {
	armed   atomic.Bool
	release chan struct{}
}

func (h *hangingDialer) arm() { h.armed.Store(true) }

func (h *hangingDialer) Transport() network.Transport { return network.TransportWSS }
func (h *hangingDialer) Dial(addr network.Address) (network.Conn, error) {
	if h.armed.Load() {
		<-h.release // hang until the test lets go
	}
	return &noopConn{ep: network.Endpoint{Address: addr}}, nil
}

// TestFollowDoesNotFreezeRequestChannel pins the follow-timeout fix's
// second half (user report: "when I click follow it freezes then says
// failed to load follows"): the pump replan that follow.add triggers
// re-dials every endpoint serially, and when it ran under lifecycleMu
// — the same lock EnqueueRequest takes for EVERY request — one follow
// froze the whole FFI request channel (every follow.list refresh timed
// out behind it). The replan now runs on its own goroutine serialized
// by pumpMu; here, with every dial hanging forever, the follow must ack
// and a follow.list immediately after must answer within the budget a
// real UI would give it.
func TestFollowDoesNotFreezeRequestChannel(t *testing.T) {
	d := &hangingDialer{release: make(chan struct{})}
	peerDialer = func() network.Dialer { return d }
	t.Cleanup(func() {
		peerDialer = func() network.Dialer { return noopDialer{} }
		close(d.release) // never leave the suite's dials hanging
	})

	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	d.arm() // from here on, every dial the replan makes hangs

	self := engSelfPubkey(t, ch)
	target := strings.Repeat("c", 64)

	// follow.add must ack even though every dial the replan makes hangs.
	add := EngineRequest{
		RequestID: 1, Module: "follow", Operation: "add", Type: "command",
		Payload: json.RawMessage(`{"pubkey":"` + target + `"}`),
	}
	addJSON, _ := json.Marshal(add)
	EnqueueRequest(string(addJSON))
	evt := waitForEvent(t, ch, 2*time.Second)
	if evt.Type != "result" && evt.Type != "ack" {
		t.Fatalf("follow.add = %s (%v), want ack/result despite hanging dials", evt.Type, evt.Payload)
	}

	// The immediate follow.list — the profile screen's own refresh —
	// must answer within a UI budget, not queue behind the replan. The
	// old code held lifecycleMu across the drain-and-redial, which
	// EnqueueRequest needs for every request: 2s is generous for a
	// graph read, hopeless for a minute of hung dials.
	list := EngineRequest{
		RequestID: 2, Module: "follow", Operation: "list", Type: "query",
	}
	listJSON, _ := json.Marshal(list)
	start := time.Now()
	EnqueueRequest(string(listJSON))
	evt = waitForEvent(t, ch, 2*time.Second)
	if evt.Type != "result" {
		t.Fatalf("follow.list = %s (%v), want result (the request channel must not freeze behind the replan)", evt.Type, evt.Payload)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("follow.list took %v behind the replan — the request channel froze", elapsed)
	}
	var listed struct {
		Pubkeys []string `json:"pubkeys"`
	}
	if err := json.Unmarshal(evt.Payload, &listed); err != nil {
		t.Fatalf("decode follow.list: %v", err)
	}
	if len(listed.Pubkeys) != 1 || listed.Pubkeys[0] != target {
		t.Fatalf("follow.list = %v, want the followed target (self is %s)", listed.Pubkeys, self)
	}

}

// TestInitDoesNotBlockOnPumpDials pins the cold-start fix (user report: "it
// takes really long to start the app ... it should boot right away and load
// new posts as app is used"). InitEngine used to stand the ingestion pump
// inline, and standing it means dialing every planned relay: three
// subscriptions over a bootstrap plan containing unreachable relays held
// hy_init — which the Dart side awaits before its first frame — for the full
// dial timeout of every one of them (measured ~21s serial, ~10s parallel).
// The pump now stands through standPump, the same handoff replanNetPump
// always used. Here every dial hangs indefinitely: InitEngine must still
// return, and so must the ShutdownEngine that follows it, because shutdown
// skips the pump wait while netPumpDone is nil and the hanging start
// self-cancels once it sees the cycle's done channel closed.
func TestInitDoesNotBlockOnPumpDials(t *testing.T) {
	d := &hangingDialer{release: make(chan struct{})}
	d.arm() // every dial from the very first one hangs
	peerDialer = func() network.Dialer { return d }
	t.Cleanup(func() {
		peerDialer = func() network.Dialer { return noopDialer{} }
		close(d.release) // let the hanging pump finish its self-cancel
	})

	dir := t.TempDir()
	eventSink = func(b []byte) {}
	config, _ := json.Marshal(map[string]any{"dataDir": dir, "createAccount": true, "password": testPassphrase})

	start := time.Now()
	if err := InitEngine(string(config)); err != nil {
		t.Fatalf("InitEngine: %v", err)
	}
	initElapsed := time.Since(start)

	// Generous as a wall-clock bound and hopeless as a dial-marathon bound:
	// a hung bootstrap fan-out is tens of seconds, local boot is well
	// under a second.
	if initElapsed > 5*time.Second {
		t.Fatalf("InitEngine took %v with every dial hanging — the pump is being stood inline again", initElapsed)
	}

	shut := make(chan struct{})
	go func() {
		ShutdownEngine()
		close(shut)
	}()
	select {
	case <-shut:
	case <-time.After(5 * time.Second):
		t.Fatal("ShutdownEngine blocked behind an in-flight pump start — the mid-dial shutdown handshake broke")
	}
}

// TestEnqueueRequestReportsRefusal pins hy_send_json's honesty
// contract (main.go / main_js.go both translate this bool): a request
// the engine did not accept returns false, so the caller's send
// surfaces as failed rather than waiting forever on a response that
// can never arrive. Two refusal shapes: the torn-down engine and the
// full request buffer.
func TestEnqueueRequestReportsRefusal(t *testing.T) {
	// Torn-down engine: no queue at all.
	_, _ = setupTestEngine(t)
	ShutdownEngine()
	if EnqueueRequest(`{}`) {
		t.Fatal("enqueue after shutdown must report refusal")
	}

	// Full buffer: fill the 100-slot queue to capacity. Suppressing the
	// event loop first — with the live loop running (InitEngine starts
	// one unconditionally) the fill and the drain raced each other, so
	// the buffer might never actually be full at the probe moment.
	// Malformed JSON is the filler of choice: a restored loop that did
	// drain some would log and continue without spawning handlers or
	// emitting events, so the filler is inert either way.
	loopSuppressed := startEventLoop
	startEventLoop = func(chan string, chan struct{}) {}
	defer func() { startEventLoop = loopSuppressed }()
	_, _ = setupTestEngine(t)
	defer ShutdownEngine()
	lifecycleMu.Lock()
	q := reqQueue
	lifecycleMu.Unlock()
	for i := 0; i < cap(q); i++ {
		q <- "not json"
	}
	if EnqueueRequest(`{}`) {
		t.Fatal("enqueue onto a full buffer must report refusal")
	}

	// And the healthy path stays true (drain the filler first so the
	// request is actually enqueued, not just reported as such).
	for i := 0; i < cap(q); i++ {
		<-q
	}
	if !EnqueueRequest(`{}`) {
		t.Fatal("enqueue onto a drained engine must be accepted")
	}
}
