package hyfsim

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
)

// TestSignedCoordinationEmission is the dead-wire proof for the
// coordination family, and the regression that keeps the wire alive:
// wantlist.broadcast must actually arrive at the pinned hub.
//
// The gap it names (verified end-to-end before ADR 0038's implementation
// started): every coordination note this family emits is built by
// ToNote/eventNote, which produce no Raw; wssConn.Publish refuses notes
// without Raw by doctrine ("carry, don't transcode", ADR 0002); nothing
// between the builders and the dialer signs. So a wantlist broadcast —
// and every Have, fetch request, reject, congestion notice and migration
// notice — is queued, retried against the 24 h retry horizon, and never
// reaches a single relay, with no caller the wiser because DeliveryQueue
// owns "when it reaches the wire".
//
// The assertion is a live REQ subscriber on the hub, not a ledger count:
// kind 21000 sits in the ephemeral range, and the khatru hubs never
// store ephemera — they fan them to matching subscriptions and drop
// them. A hub-side Count would read zero even on a healthy wire; an
// EVENT on an open subscription is the ledger-level fact for this kind,
// and pre-fix it never arrives.
func TestSignedCoordinationEmission(t *testing.T) {
	cfg := &Config{
		Net:       "relay",
		Relays:    1,
		RelayPins: map[string]int{"eva": 0},
		Personas:  []PersonaConfig{{Name: "eva", Card: "coordination signer"}},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	eva := w.Persona("eva")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Stand the observer REQ before the broadcast: ephemeral fan-out has
	// nothing to remember, so the subscription must already be open when
	// the event crosses the hub.
	hub := w.fabric.live[0]
	rel, err := nostr.RelayConnect(ctx, hub.URL)
	if err != nil {
		t.Fatalf("connect hub %s: %v", hub.URL, err)
	}
	defer rel.Close()
	sub, err := rel.Subscribe(ctx, nostr.Filters{{Kinds: []int{21000}}})
	if err != nil {
		t.Fatalf("subscribe kinds[21000]: %v", err)
	}
	defer sub.Close()

	// An event-variant wantlist: it names one synthetic id, needs no time
	// window, and still rides the very same ToNote -> queue -> Publish
	// pipeline every other coordination emit rides.
	payload, _ := json.Marshal(map[string]any{
		"type":    "event",
		"eventId": strings.Repeat("ab", 32),
	})
	if _, err := eva.Act(ctx, "rendezvous", "wantlist.broadcast", payload); err != nil {
		t.Fatalf("wantlist.broadcast: %v", err)
	}

	// The queue publishes asynchronously (the enqueue-off-the-request-path
	// rule), so wait on the subscription rather than assuming a window.
	select {
	case ev := <-sub.Events:
		if ev.Kind != 21000 {
			t.Fatalf("subscriber saw kind %d on a kinds[21000] REQ", ev.Kind)
		}
		if ok, err := ev.CheckSignature(); err != nil || !ok {
			t.Fatalf("delivered wantlist does not verify: ok=%v err=%v", ok, err)
		}
	case <-ctx.Done():
		t.Fatalf("no kind 21000 ever crossed the hub: coordination emission is " +
			"unsigned — wssConn.Publish refused it at the dialer")
	}
}
