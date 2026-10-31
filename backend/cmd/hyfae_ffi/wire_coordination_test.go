package main

// The composition-root half of relays-as-trackers ticket 01.
//
// pkg/v3/modules/rendezvous proves the mechanism — a changed pin set becomes
// one signed kind-10002 — but it stands a fake host and calls the hook
// itself, so nothing there fails if this binary never registers the hook. A
// feature whose wiring is untested is a feature that is off. This file boots
// the real engine through the real request path and checks that pinning a
// relay ends up on the wire.

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// publishedRelayLists returns every recorded publication of the relay-list
// kind, so the assertion reads our own traffic and not the engine's other
// legs (watermark, profile), which share the same recording sink.
func publishedRelayLists() []network.Note {
	var out []network.Note
	for _, note := range publishedNotes() {
		if note.Kind == rendezvous.KindRelayList {
			out = append(out, note)
		}
	}
	return out
}

// TestWireOwnRelayList_PinReachesTheWire is the wiring proof: relay.add
// through hy_send_json's envelope ends as a signed kind-10002 naming the
// relay, with no test-side call into the rendezvous module.
func TestWireOwnRelayList_PinReachesTheWire(t *testing.T) {
	restore := rendezvous.RelayListPublishDebounce
	rendezvous.RelayListPublishDebounce = 20 * time.Millisecond
	t.Cleanup(func() { rendezvous.RelayListPublishDebounce = restore })

	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	req := EngineRequest{
		RequestID: 4711,
		Module:    "relay",
		Operation: "add",
		Type:      "command",
		Payload:   json.RawMessage(`{"url":"wss://pin-wiring.example"}`),
	}
	raw, err := json.Marshal(req)
	require.NoError(t, err)
	EnqueueRequest(string(raw))
	// The answer is not the assertion — the publish is — but waiting for it
	// removes the race in which the debounce leg fires before the row exists.
	waitForRequest(t, ch, 4711, 5*time.Second)

	var lists []network.Note
	require.Eventually(t, func() bool {
		lists = publishedRelayLists()
		return len(lists) > 0
	}, 5*time.Second, 20*time.Millisecond, "pinning a relay must publish our NIP-65 list")

	note := lists[len(lists)-1]
	var evt nostr.Event
	require.NoError(t, json.Unmarshal(note.Raw, &evt), "the publish path refuses a note without its wire bytes (ADR 0002)")
	ok, err := evt.CheckSignature()
	require.NoError(t, err)
	assert.True(t, ok, "an unsigned coordination event dies at the relay")

	markers := map[string]string{}
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "r" {
			markers[tag[1]] = ""
			if len(tag) >= 3 {
				markers[tag[1]] = tag[2]
			}
		}
	}
	assert.Contains(t, markers, "wss://pin-wiring.example",
		"the relay the user just pinned is what we advertise")
}
