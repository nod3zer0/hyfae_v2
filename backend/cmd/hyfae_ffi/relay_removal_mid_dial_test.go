package main

import (
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// midDialRemovalDialer holds a target relay's real Dial until the test
// releases it, and reports when a released dial has produced its
// connection — the pool insertion the subsequent cleanup must forget.
type midDialRemovalDialer struct {
	target     string
	entered    chan struct{}
	release    chan struct{}
	inserted   chan struct{}
	dialOnce   sync.Once
	insertOnce sync.Once
	block      atomic.Bool
}

func (d *midDialRemovalDialer) Transport() network.Transport { return network.TransportWSS }

func (d *midDialRemovalDialer) Dial(addr network.Address) (network.Conn, error) {
	conn := &noopConn{ep: network.Endpoint{Address: addr}}
	if addr.Addr != d.target {
		return conn, nil
	}
	if d.block.Load() {
		d.dialOnce.Do(func() { close(d.entered) })
		<-d.release
	}
	if d.target == addr.Addr {
		d.insertOnce.Do(func() { close(d.inserted) })
	}
	return conn, nil
}

// -count gives each iteration a disjoint request-ID range, so a late response
// from an earlier engine cannot be accepted as the current iteration's answer.
var relayRemovalRequestSeq atomic.Int64

func nextRelayRemovalRequestBlock() int {
	return 7001 + int(relayRemovalRequestSeq.Add(1000)) - 1000
}

// TestRelayRemovalWhileSupersededPumpIsDialing schedules the reported
// interleaving through the complete FFI composition root:
//
//	pinned target -> stand A dials -> remove unpins and replans
//	-> stand A finishes its dial and subscribes
//
// startMu prevents a pump from reusing relay.add's direct connection between
// that add and the test arming its dial gate. Disconnecting that direct
// connection while starts are held forces the pump to perform the gated Dial.
// The public remove operation then lands before that dial inserts into the
// pool. stand A's superseded cleanup must forget the resulting idle pool entry.
func TestRelayRemovalWhileSupersededPumpIsDialing(t *testing.T) {
	const target = "wss://mid-dial-remove.example"
	requestID := nextRelayRemovalRequestBlock()
	nextRequestID := func() int {
		requestID++
		return requestID - 1
	}
	d := &midDialRemovalDialer{
		target:     target,
		entered:    make(chan struct{}),
		release:    make(chan struct{}),
		inserted:   make(chan struct{}),
	}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(d.release) }) }
	peerDialer = func() network.Dialer { return d }
	t.Cleanup(func() {
		release()
		peerDialer = func() network.Dialer { return noopDialer{} }
	})

	startMu.Lock()
	startHeld := true
	t.Cleanup(func() {
		if startHeld {
			startMu.Unlock()
		}
	})
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	sendRelayMutation := func(operation string) EngineEvent {
		t.Helper()
		requestID := nextRequestID()
		payload, err := json.Marshal(map[string]string{"url": target})
		if err != nil {
			t.Fatal(err)
		}
		request, err := json.Marshal(EngineRequest{
			RequestID: requestID, Module: "relay", Operation: operation, Type: "command",
			Payload: payload,
		})
		if err != nil {
			t.Fatal(err)
		}
		EnqueueRequest(string(request))
		return waitForRequest(t, ch, requestID, 5*time.Second)
	}

	if evt := sendRelayMutation("add"); evt.Type != "ack" && evt.Type != "result" {
		t.Fatalf("relay.add = %s (%v), want success", evt.Type, evt.Payload)
	}

	// No pump can consume the pooled direct connection while startMu is held.
	// From this point the target's next actual dial is the scheduled pump path.
	d.block.Store(true)
	if err := netConn.Disconnect(target); err != nil {
		t.Fatalf("disconnect direct target connection: %v", err)
	}
	startMu.Unlock()
	startHeld = false

	select {
	case <-d.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("pump never reached the scheduled target dial")
	}

	if evt := sendRelayMutation("remove"); evt.Type != "ack" && evt.Type != "result" {
		t.Fatalf("relay.remove = %s (%v), want success despite the blocked dial", evt.Type, evt.Payload)
	}

	// Waiting for the released dial to reach its pool insertion makes the
	// absence assertion meaningful rather than an artifact of querying
	// immediately after release, before the old pump's goroutine was
	// scheduled. (It waits for the INSERT, not a subscription: after the
	// remove clears self's seeded list, the superseded stand's replacement
	// plan can name only the fallback fleet — a Subscribe on this relay is
	// not guaranteed to ever happen, and waiting for it gated the test on
	// an event the schedule does not produce.)
	release()
	select {
	case <-d.inserted:
	case <-time.After(5 * time.Second):
		t.Fatal("released target dial never inserted its connection into the pool")
	}
	waitForRelayAbsent(t, ch, target, nextRequestID())
}

// waitForRelayAbsent keeps the public-list assertion while treating the
// bounded in-flight cleanup window separately from a persistent ghost. It is
// shared with the original FFI round trip so both tests compare the same user
// observable, not a helper-only view of the connection pool.
func waitForRelayAbsent(t *testing.T, ch chan []byte, target string, firstRequestID int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	last := []byte(nil)
	for requestID := firstRequestID; ; requestID++ {
		listJSON, err := json.Marshal(EngineRequest{
			RequestID: requestID, Module: "relay", Operation: "list", Type: "query",
		})
		if err != nil {
			t.Fatal(err)
		}
		EnqueueRequest(string(listJSON))
		evt := waitForRequest(t, ch, requestID, 5*time.Second)
		var response struct {
			Items []struct {
				URL string `json:"url"`
			} `json:"items"`
		}
		if err := json.Unmarshal(evt.Payload, &response); err != nil {
			t.Fatalf("decode relay.list payload: %v", err)
		}
		found := false
		for _, item := range response.Items {
			if item.URL == target {
				found = true
			}
		}
		if !found {
			return
		}
		last = evt.Payload
		if time.Now().After(deadline) {
			t.Fatalf("removed relay still visible in relay.list after 5s: %s", last)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
