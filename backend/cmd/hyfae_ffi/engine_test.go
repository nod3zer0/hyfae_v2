package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// noopConn/noopDialer stand in for the real network.WSSDialer in every
// test in this file: without this substitution, newNetworkPublisher's
// Convergence would dial network.DefaultBootstrapRelays (real public
// relays) over the actual network on every InitEngine call, making the
// suite flaky/slow in a network-isolated environment instead of
// deterministic.
type noopConn struct{ ep network.Endpoint }

func (c *noopConn) Endpoint() network.Endpoint                   { return c.ep }
func (c *noopConn) Publish(network.Note) error                   { return nil }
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

func collectEvents(ch chan []byte, count int, timeout time.Duration) []EngineEvent {
	var events []EngineEvent
	deadline := time.After(timeout)
	for {
		select {
		case raw := <-ch:
			var evt EngineEvent
			if err := json.Unmarshal(raw, &evt); err == nil {
				events = append(events, evt)
				if len(events) >= count {
					return events
				}
			}
		case <-deadline:
			return events
		}
	}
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

func setupTestEngine(t *testing.T) (chan []byte, string) {
	t.Helper()
	dir := t.TempDir()
	ch := make(chan []byte, 100)
	eventSink = func(b []byte) {
		ch <- b
	}
	config, _ := json.Marshal(map[string]string{"dataDir": dir})
	InitEngine(string(config))
	return ch, dir
}

func TestInitShutdownLifecycle(t *testing.T) {
	ch, dir := setupTestEngine(t)
	defer ShutdownEngine()
	_ = ch

	dbPath := filepath.Join(dir, "hyfae_v3.db")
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

	evt := waitForEvent(t, ch, 5*time.Second)

	if evt.RequestID != 42 {
		t.Errorf("expected requestId 42, got %d", evt.RequestID)
	}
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

	evt := waitForEvent(t, ch, 5*time.Second)

	if evt.Type != "error" {
		t.Errorf("expected error event for unknown module, got %s", evt.Type)
	}
	if evt.RequestID != 99 {
		t.Errorf("expected requestId 99, got %d", evt.RequestID)
	}
}

func TestQueueOverflowNoPanic(t *testing.T) {
	_, _ = setupTestEngine(t)
	defer ShutdownEngine()

	req := EngineRequest{
		RequestID: 1,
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

	events := collectEvents(ch, 3, 5*time.Second)
	if len(events) < 3 {
		t.Fatalf("expected at least 3 events, got %d", len(events))
	}

	seen := make(map[int]bool)
	for _, evt := range events {
		seen[evt.RequestID] = true
	}
	for i := 1; i <= 3; i++ {
		if !seen[i] {
			t.Errorf("missing response for requestId %d", i)
		}
	}
}

func TestLoadOrGenerateIdentity_PersistsAcrossCalls(t *testing.T) {
	dir := t.TempDir()

	first, err := loadOrGenerateIdentity(dir)
	if err != nil {
		t.Fatalf("loadOrGenerateIdentity (first): %v", err)
	}
	second, err := loadOrGenerateIdentity(dir)
	if err != nil {
		t.Fatalf("loadOrGenerateIdentity (second): %v", err)
	}

	if first.Signer.Pubkey() != second.Signer.Pubkey() {
		t.Fatalf("pubkeys differ across calls (%q vs %q), want the same persisted identity reloaded, not a fresh one generated each time",
			first.Signer.Pubkey(), second.Signer.Pubkey())
	}
}

func TestLoadOrGenerateIdentity_DifferentDataDirsGetDifferentIdentities(t *testing.T) {
	a, err := loadOrGenerateIdentity(t.TempDir())
	if err != nil {
		t.Fatalf("loadOrGenerateIdentity (a): %v", err)
	}
	b, err := loadOrGenerateIdentity(t.TempDir())
	if err != nil {
		t.Fatalf("loadOrGenerateIdentity (b): %v", err)
	}
	if a.Signer.Pubkey() == b.Signer.Pubkey() {
		t.Fatal("two separate, empty data directories produced the same identity — mnemonics are not actually random, or a fixture leaked")
	}
}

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
	firstDBPath := filepath.Join(dir, "hyfae_v3.db")
	if _, err := os.Stat(firstDBPath); err != nil {
		t.Fatalf("first InitEngine did not create a store: %v", err)
	}

	secondDir := t.TempDir()
	secondCh := make(chan []byte, 100)
	eventSink = func(b []byte) { secondCh <- b }
	config, _ := json.Marshal(map[string]string{"dataDir": secondDir})
	InitEngine(string(config)) // re-init without an intervening ShutdownEngine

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

	list2 := EngineRequest{RequestID: 5, Module: "relay", Operation: "list", Type: "query"}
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
	for _, item := range payload2.Items {
		if item.URL == "wss://pinned.example" {
			t.Fatalf("removed relay still visible in relay.list: %s", evt.Payload)
		}
	}
}

// Ticket 34's user-facing regression: relays added through the wire
// reappear after a real InitEngine → ShutdownEngine → InitEngine cycle on
// the same dataDir — the module's own restart test covers the engine
// layer; this one proves the FFI composition root hands the module the
// same store across cycles.
func TestRelayPinsSurviveFfiRestart(t *testing.T) {
	dir := t.TempDir()
	config, _ := json.Marshal(map[string]string{"dataDir": dir})

	ch := make(chan []byte, 100)
	eventSink = func(b []byte) { ch <- b }
	_ = config
	InitEngine(string(config))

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
	InitEngine(string(config))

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
