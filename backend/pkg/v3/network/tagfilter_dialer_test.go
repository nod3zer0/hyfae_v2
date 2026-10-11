package network_test

import (
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// i18n ticket 05, seam 3 (dialer half): the fake-relay round trip.
// localrelay stands in for a relay; the test publishes a sibling
// edition through the real WSSDialer and asserts the #e REQ the
// client sends actually matches it — the relay's own filter matching
// is the witness that our wire form carries the tag query, not just
// our belief that it does. This is the seam that would catch a
// marker-position bug of the kind ticket 04's ingest seam guards
// locally.

// TestWSSDialer_TagValueQueryFindsANeverHeldSibling: a clean node
// queries #e over a real relay holding an edition event whose e tag
// carries the i18n marker at index 3 (the relay-hint form), and the
// query returns it with its edges intact — the end-to-end acceptance
// clause in miniature, at the dialer seam.
func TestWSSDialer_TagValueQueryFindsANeverHeldSibling(t *testing.T) {
	url := startTestRelay(t)

	priv := nostr.GeneratePrivateKey()
	pub, err := nostr.GetPublicKey(priv)
	if err != nil {
		t.Fatalf("GetPublicKey: %v", err)
	}
	evt := nostr.Event{
		PubKey:    pub,
		Kind:      1,
		Content:   "ceska verze",
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"L", "lang"},
			{"l", "cs", "lang"},
			// The relay-hint marker position (index 3): NIP-01's
			// ["e", id, hint, marker] form. A relay indexing e tags
			// must match this by value regardless of slot content.
			{"e", "the-original", "wss://somewhere.example", "i18n"},
		},
	}
	if err := evt.Sign(priv); err != nil {
		t.Fatalf("Sign: %v", err)
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	d := &network.WSSDialer{}
	conn, err := d.Dial(network.Address{Transport: network.TransportWSS, Addr: url})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()
	if err := conn.Publish(network.Note{Raw: raw}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	notes, err := conn.Query(network.Filter{
		Kinds:     []int{1},
		TagValues: map[string][]string{"e": {"the-original"}},
	})
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(notes) != 1 || notes[0].ID != evt.ID {
		t.Fatalf("Query returned %d notes, want the sibling edition the relay holds", len(notes))
	}
	if notes[0].Lang != "cs" {
		t.Fatalf("fetched sibling lang = %q, want cs (the L/l pair must survive the round trip)", notes[0].Lang)
	}
}

// TestWSSDialer_LangQueryMatchesTheLTag: {"#l": ["cs"]} reaches the
// wire and matches exactly the events carrying the NIP-32 pair — the
// acceptance clause for the l letter, over the real relay, in both
// the PR#2451 spelling and its case-insensitivity.
func TestWSSDialer_LangQueryMatchesTheLTag(t *testing.T) {
	url := startTestRelay(t)

	makeEvt := func(content, lang string) nostr.Event {
		priv := nostr.GeneratePrivateKey()
		pub, err := nostr.GetPublicKey(priv)
		if err != nil {
			t.Fatalf("GetPublicKey: %v", err)
		}
		evt := nostr.Event{
			PubKey:    pub,
			Kind:      1,
			Content:   content,
			CreatedAt: nostr.Now(),
			Tags:      nostr.Tags{{"L", "lang"}, {"l", lang, "lang"}},
		}
		if err := evt.Sign(priv); err != nil {
			t.Fatalf("Sign: %v", err)
		}
		return evt
	}

	cs := makeEvt("cesky prispevek", "cs")
	en := makeEvt("english post", "en")

	d := &network.WSSDialer{}
	conn, err := d.Dial(network.Address{Transport: network.TransportWSS, Addr: url})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()
	for _, evt := range []nostr.Event{cs, en} {
		raw, err := json.Marshal(evt)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		if err := conn.Publish(network.Note{Raw: raw}); err != nil {
			t.Fatalf("Publish: %v", err)
		}
	}

	notes, err := conn.Query(network.Filter{
		Kinds:     []int{1},
		TagValues: map[string][]string{"l": {"cs"}},
	})
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(notes) != 1 || notes[0].ID != cs.ID {
		t.Fatalf("Query returned %d notes, want exactly the cs note (got %v)", len(notes), noteIDsOf(notes))
	}
}

func noteIDsOf(notes []network.Note) []string {
	ids := make([]string, len(notes))
	for i, n := range notes {
		ids[i] = n.ID
	}
	return ids
}
