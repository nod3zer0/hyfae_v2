package hyfsim

import (
	"context"
	"testing"
	"time"
)

// TestNameSearchWantRoundTrip reproduces the live-app search report: user 2
// searches for user 1's name; user 1's log shows the want read and the
// query found (the answer half works); user 2 never sees the profile land.
// The test runs the whole chain - want broadcast, responder query, Have,
// fetch, kind-0 ingest, nodes-table save - and stops at whichever link
// drops, so the fix targets the named link instead of a guess.
func TestNameSearchWantRoundTrip(t *testing.T) {
	cfg := &Config{
		Net:    "relay",
		Relays: 1,
		RelayPins: map[string]int{
			"ada": 0, // the searched user: answers the want
			"ben": 0, // the searcher: asks for ada's name
		},
		Personas: []PersonaConfig{
			{Name: "ada", Card: "name search target"},
			{Name: "ben", Card: "name search origin"},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	ada, ben := w.Persona("ada"), w.Persona("ben")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Both set their profiles: the name is what the search matches, and
	// the kind-0 event is what the responder answers with.
	if err := ada.ActJSON(ctx, "profile", "set", map[string]any{"name": "Ada Lovelace"}, nil); err != nil {
		t.Fatalf("ada profile set: %v", err)
	}
	if err := ben.ActJSON(ctx, "profile", "set", map[string]any{"name": "Ben Test"}, nil); err != nil {
		t.Fatalf("ben profile set: %v", err)
	}

	// ben's search: the ask-network flow the search screen drives -
	// the wantlist broadcast with the name-search type.
	if err := ben.ActJSON(ctx, "rendezvous", "wantlist.broadcast", map[string]any{
		"type":  "name-search",
		"query": "Ada Lovelace",
	}, nil); err != nil {
		t.Fatalf("ben wantlist broadcast: %v", err)
	}

	// The round trip: ben's store must hold ada's kind-0 within the
	// sweep + fetch budget. The ingest is the link under test; a miss
	// here means the Have reply or the fetch dropped, not the search.
	deadline := time.Now().Add(20 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		nodes, err := ben.Store().Nodes().Search(ctx, "Ada Lovelace", 10)
		if err == nil {
			for _, n := range nodes {
				if n.Pubkey == ada.Pubkey() {
					found = true
				}
			}
		}
		if found {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !found {
		t.Fatalf("ben's search never found ada's name within %v - the want->Have->fetch->ingest chain dropped somewhere", 20*time.Second)
	}
	t.Log("name-search want round trip WORKS: the searched profile ingested and the local search finds it")
}
