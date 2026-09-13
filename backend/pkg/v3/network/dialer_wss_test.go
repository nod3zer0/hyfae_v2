package network_test

import (
	"encoding/json"
	"runtime"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/testbench/localrelay"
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
