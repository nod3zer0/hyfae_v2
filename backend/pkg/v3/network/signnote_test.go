package network

import (
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// testSigner is the identity.Signer shape this package consumes without
// importing identity (the SignerOfEvents split).
type testSigner struct{ priv string }

func (s testSigner) Sign(evt *nostr.Event) error {
	return evt.Sign(s.priv)
}

// TestSignNoteWireShape pins the three properties the coordination wire
// depends on: the signed Raw verifies under the author's own key (so a
// khatru relay accepts it), the Note.ID becomes the event id (so
// SeenOn-scoped reads and Fulfill correlation address the right event),
// decodeSignedEvent checks the same ID and signature a relay checks before
// accepting a coordination event.
func decodeSignedEvent(id string, data []byte) (nostr.Event, bool) {
	var evt nostr.Event
	if err := json.Unmarshal(data, &evt); err != nil {
		return nostr.Event{}, false
	}
	if evt.ID != id || !evt.CheckID() {
		return nostr.Event{}, false
	}
	ok, err := evt.CheckSignature()
	return evt, err == nil && ok
}

func TestSignNoteWireShape(t *testing.T) {
	priv := nostr.GeneratePrivateKey()
	pub, err := nostr.GetPublicKey(priv)
	if err != nil {
		t.Fatalf("GetPublicKey: %v", err)
	}
	author := social.Contact{Node: social.NewNode(pub, "")}

	note := WantList{Handle: "h1", Kinds: []int{21000}}.ToNote(author)
	signed, err := SignNote(testSigner{priv}, note)
	if err != nil {
		t.Fatalf("SignNote: %v", err)
	}
	if len(signed.Raw) == 0 {
		t.Fatal("signed note carries no Raw — the dialer would refuse it again")
	}
	if signed.ID == "" {
		t.Fatal("signed note carries no ID")
	}
	evt, ok := decodeSignedEvent(signed.ID, signed.Raw)
	if !ok {
		t.Fatalf("round trip through the ingestion gate failed for %s", signed.Raw)
	}
	if evt.Kind != KindWantList || evt.PubKey != pub {
		t.Fatalf("wire fields drifted: kind=%d pub=%s", evt.Kind, evt.PubKey)
	}

	// The d-tag survives, so a d-tag want stays addressable as such.
	dn := WantList{Handle: "h2", DTag: "wiki:page", Kinds: []int{8818}}.ToNote(author)
	dn.DTag = "wiki:page"
	dt, err := SignNote(testSigner{priv}, dn)
	if err != nil {
		t.Fatalf("SignNote d-tag: %v", err)
	}
	var dtEvt nostr.Event
	if err := json.Unmarshal(dt.Raw, &dtEvt); err != nil {
		t.Fatalf("unmarshal d-tag raw: %v", err)
	}
	hasD := false
	for _, tag := range dtEvt.Tags {
		if len(tag) == 2 && tag[0] == "d" && tag[1] == "wiki:page" {
			hasD = true
		}
	}
	if !hasD {
		t.Fatalf("d tag lost from signed event: %v", dtEvt.Tags)
	}
}

func TestSignNoteNilSigner(t *testing.T) {
	author := social.Contact{Node: social.NewNode("aa", "")}
	if _, err := SignNote(nil, WantList{}.ToNote(author)); err == nil {
		t.Fatal("nil signer must fail loudly, not emit an undeliverable note")
	}
}
