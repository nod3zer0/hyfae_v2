package demoseed

// Two ticket-08 surfaces the first browser pass found empty:
//
//  1. Names — cards rendered pubkey prefixes because the cast's names
//     lived only in comments; profile.set's kind-0 is what federates
//     them. The pin reads each name back through profile.get on the
//     demo engine, the same op the people surfaces use, so a name
//     here means a name on the card.
//  2. The friends feed's author set — follow.list is what the
//     twitter_friends_feed_provider passes as post.feed's authors; the
//     demo follows four personas (art, fay since day -14, dee and cay
//     since ticket 08), never gus: the spam card staying OUT of the
//     curated feed is the personalization showcase.

import (
	"context"
	"encoding/json"
	"testing"
)

func TestSeededProfilesCarryNamesAndFollows(t *testing.T) {
	demo, _ := seedAndBoot(t)

	wantNames := map[string]string{
		"demo": "Demo Explorer",
		"art":  "Ari Tiller",
		"bee":  "Bea Moran",
		"cay":  "Cato Moss",
		"dee":  "Dana Field",
		"elm":  "Eli Stone",
		"fay":  "Faye Calder",
		"gus":  "Gus Barr",
		"hal":  "Henri Vale",
		"ivy":  "Iris Fen",
		"jo":   "June Park",
		"kit":  "Kit Rowan",
		"liv":  "Liv Hart",
		"noa":  "Noa Brooks",
		"ren":  "Ren Ellis",
	}
	for who, want := range wantNames {
		payload, err := json.Marshal(map[string]any{"pubkey": castPubkey(t, who)})
		if err != nil {
			t.Fatal(err)
		}
		out, err := demo.eng.Handle(context.Background(), "profile", "get", payload)
		if err != nil {
			t.Fatalf("profile.get %s: %v", who, err)
		}
		var resp struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(out, &resp); err != nil {
			t.Fatalf("read profile.get %s: %v", who, err)
		}
		if resp.Name != want {
			t.Fatalf("%s renders %q, want %q — the kind-0 name did not federate to the demo store", who, resp.Name, want)
		}
	}

	// The friends feed's author set: follow.list names exactly the four
	// curated personas, and gus is not among them.
	out, err := demo.eng.Handle(context.Background(), "follow", "list", []byte(`{}`))
	if err != nil {
		t.Fatalf("follow.list: %v", err)
	}
	var resp struct {
		Pubkeys []string `json:"pubkeys"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("read follow.list: %v", err)
	}
	followed := map[string]bool{}
	for _, pk := range resp.Pubkeys {
		followed[pk] = true
	}
	for _, who := range []string{"art", "fay", "dee", "cay"} {
		if !followed[castPubkey(t, who)] {
			t.Fatalf("follow.list = %v, missing %s — the friends feed loses their cards", resp.Pubkeys, who)
		}
	}
	if followed[castPubkey(t, "gus")] {
		t.Fatal("follow.list contains gus: the spam card belongs to All, not the curated feed")
	}
	if len(resp.Pubkeys) != 4 {
		t.Fatalf("follow.list = %v, want exactly the four curated personas", resp.Pubkeys)
	}
}
