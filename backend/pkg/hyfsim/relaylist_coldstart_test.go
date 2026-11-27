package hyfsim

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
)

// TestRelayListColdstartBetweenStrangers reproduces the live-app report:
// two clients share one relay, neither follows the other, and the one
// created LATER publishes its relay list to that relay. The older client's
// control REQ (author-free, kinds-including-10002, open-ended) should
// ingest the newer client's list from the live wire — no follow, no
// handshake. This test exists to find out whether that actually happens.
func TestRelayListColdstartBetweenStrangers(t *testing.T) {
	cfg := &Config{
		Net:    "relay",
		Relays: 1,
		RelayPins: map[string]int{
			"ada": 0, // the older client
			"ben": 0, // the newer client: same relay
		},
		Personas: []PersonaConfig{
			{Name: "ada", Card: "coldstart older client"},
			{Name: "ben", Card: "coldstart newer client"},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	ada, ben := w.Persona("ada"), w.Persona("ben")

	// The sweep's cadence and the publish debounce are package-level
	// vars, test-shrinkable by contract: the sweep fires two seconds in,
	// ben's list publishes at boot regardless.
	rendezvous.RelayListReconcileCadence = 2 * time.Second
	defer func() { rendezvous.RelayListReconcileCadence = 15 * time.Minute }()

	// The discovery source: ben sets his profile; kind 0 rides ada's
	// author-free control REQ, ada's ingest records ben as an observed
	// author, and the sweep handshakes him — the chicken-and-egg the
	// live wire cannot break alone (coverage needs the peer's list, the
	// peer's list only reaches the planner after the handshake).
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := ben.ActJSON(ctx, "profile", "set", map[string]any{"name": "ben coldstart"}, nil); err != nil {
		t.Fatalf("ben profile set: %v", err)
	}

	deadline := time.Now().Add(30 * time.Second)
	benSeen := false
	adaSeen := false
	for time.Now().Before(deadline) {
		if !benSeen {
			if rel := ada.stack.view.OutboxRelays(ben.Pubkey()); len(rel) > 0 {
				benSeen = true
				t.Logf("ada ingested ben's relay list after %v: %v", time.Since(deadline.Add(-30*time.Second)), rel)
			}
		}
		if !adaSeen {
			if rel := ben.stack.view.OutboxRelays(ada.Pubkey()); len(rel) > 0 {
				adaSeen = true
			}
		}
		if benSeen && adaSeen {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !benSeen {
		t.Fatalf("ada never ingested ben's relay list within %v — the coldstart gap is real: two same-relay strangers exchange nothing", 30*time.Second)
	}
	if !adaSeen {
		t.Fatalf("ben never ingested ada's relay list — the exchange is one-directional")
	}
	t.Log("coldstart relay-list exchange between same-relay strangers WORKS")
}
