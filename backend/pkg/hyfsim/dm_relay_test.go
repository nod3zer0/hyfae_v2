package hyfsim

import (
	"context"
	"testing"
	"time"
)

// TestRelayFabric_DMDeliverySurvivesBackdatedWrap is the live-wire DM path:
// two personas share one hub, alice sends, and bob's gift-wrap subscription
// must accept the wrap. NIP-59 deliberately backdates the outer created_at, so
// this fails if the control REQ imposes the ordinary fresh-event since cutoff.
func TestRelayFabric_DMDeliverySurvivesBackdatedWrap(t *testing.T) {
	cfg := &Config{
		Net:       "relay",
		Relays:    1,
		RelayPins: map[string]int{"alice": 0, "bob": 0},
		Personas:  []PersonaConfig{{Name: "alice"}, {Name: "bob"}},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	alice, bob := w.Persona("alice"), w.Persona("bob")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := alice.ActJSON(ctx, "dm", "send", map[string]any{
		"peerPubkey": bob.Pubkey(),
		"content":    "hello over the fabric",
	}, nil); err != nil {
		t.Fatalf("alice dm.send: %v", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for {
		var hist struct {
			Messages []struct {
				Author  string `json:"author"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := bob.ActJSON(ctx, "dm", "history", map[string]any{
			"peerPubkey": alice.Pubkey(),
		}, &hist); err != nil {
			t.Fatalf("bob dm.history: %v", err)
		}
		for _, m := range hist.Messages {
			if m.Author == alice.Pubkey() && m.Content == "hello over the fabric" {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("bob's history stayed empty: %+v", hist)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
