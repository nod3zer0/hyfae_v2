package rendezvous

import (
	"testing"
	"time"
)

func TestBridgeCandidates(t *testing.T) {
	cases := []struct {
		name         string
		topicRelays  []string
		directOutbox map[string]bool
		want         []string
	}{
		{
			name:        "no direct outbox overlap: all topic relays are candidates",
			topicRelays: []string{"wss://a.example", "wss://b.example"},
			directOutbox: map[string]bool{
				"wss://c.example": true,
			},
			want: []string{"wss://a.example", "wss://b.example"},
		},
		{
			name:        "author already publishes directly to one topic relay: skip it",
			topicRelays: []string{"wss://a.example", "wss://b.example"},
			directOutbox: map[string]bool{
				"wss://a.example": true,
			},
			want: []string{"wss://b.example"},
		},
		{
			name:        "author publishes directly everywhere: no candidates",
			topicRelays: []string{"wss://a.example", "wss://b.example"},
			directOutbox: map[string]bool{
				"wss://a.example": true,
				"wss://b.example": true,
			},
			want: nil,
		},
		{
			name:         "no topic relays: no candidates",
			topicRelays:  nil,
			directOutbox: map[string]bool{},
			want:         nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := bridgeCandidates(tc.topicRelays, tc.directOutbox)
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("got %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestBridger_ShouldBridge_CooldownAndDedup(t *testing.T) {
	b := newBridger(nil)

	if !b.shouldBridge("author1", "event1", "wss://a.example") {
		t.Fatal("first attempt should be allowed")
	}
	if b.shouldBridge("author1", "event1", "wss://a.example") {
		t.Fatal("same event to same relay immediately after should be blocked by dedup cache")
	}
	if b.shouldBridge("author1", "event2", "wss://a.example") {
		t.Fatal("a different event from the same author to the same relay immediately after should be blocked by the per-(author,relay) cooldown")
	}
	if !b.shouldBridge("author1", "event1", "wss://b.example") {
		t.Fatal("same event to a different relay should be allowed (dedup/cooldown are per-relay)")
	}
	if !b.shouldBridge("author2", "event3", "wss://a.example") {
		t.Fatal("a different author to the same relay should be allowed (cooldown is per-author)")
	}
}

func TestBridger_ShouldBridge_ExpiresAfterTTL(t *testing.T) {
	b := newBridger(nil)
	past := time.Now().Add(-2 * bridgeDedupTTL)

	b.cooldownMu.Lock()
	b.cooldowns["author1|wss://a.example"] = past
	b.cooldownMu.Unlock()
	b.dedupMu.Lock()
	b.dedup["event1|wss://a.example"] = past
	b.dedupMu.Unlock()

	if !b.shouldBridge("author1", "event1", "wss://a.example") {
		t.Fatal("expired cooldown/dedup entries should not block a new bridge attempt")
	}
}
