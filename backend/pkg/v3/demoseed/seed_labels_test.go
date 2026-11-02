package demoseed

// The moderation surface: both label tiers (applied on the disputed
// post, prompt on the spam post), the person label on the spammer.

import (
	"context"
	"encoding/json"
	"testing"
)

func TestSeededLabelsSpanTiersAndPersonFlags(t *testing.T) {
	demo, _ := seedAndBoot(t)
	rows := feedOf(t, demo)

	postIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		postIDs = append(postIDs, r.ID)
	}
	payload, err := json.Marshal(map[string]any{"postIds": postIDs})
	if err != nil {
		t.Fatal(err)
	}
	out, err := demo.eng.Handle(context.Background(), "moderation", "postLabelsBatch", payload)
	if err != nil {
		t.Fatalf("moderation.postLabelsBatch: %v", err)
	}
	var resp struct {
		Posts []struct {
			Applied []struct {
				Value string `json:"value"`
			} `json:"applied"`
			Prompt []struct {
				Value string `json:"value"`
			} `json:"prompt"`
		} `json:"posts"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("read postLabelsBatch: %v", err)
	}

	applied, prompt := map[string]bool{}, map[string]bool{}
	for _, p := range resp.Posts {
		for _, l := range p.Applied {
			applied[l.Value] = true
		}
		for _, l := range p.Prompt {
			prompt[l.Value] = true
		}
	}

	// cay's bleach post: the demo's own misinformation flag is the
	// trusted carrier that pushes the tally over the apply cut - the
	// acting tier (blur/badge, no reader prompt needed).
	if !applied["misinformation"] {
		t.Fatalf("applied tiers = %v, want misinformation on cay's post", applied)
	}
	// gus's spam: two untrusted flaggers clear the prompt floor - the
	// interactive tier the reader is asked to weigh.
	if !prompt["spam"] {
		t.Fatalf("prompt tiers = %v, want spam on gus's post", prompt)
	}

	// The person label: gus's profile badge, read through personFlags
	// so the viewer-trust split is the one the app renders.
	gus := castPubkey(t, "gus")
	payload, err = json.Marshal(map[string]any{"pubkey": gus})
	if err != nil {
		t.Fatal(err)
	}
	out, err = demo.eng.Handle(context.Background(), "moderation", "personFlags", payload)
	if err != nil {
		t.Fatalf("moderation.personFlags: %v", err)
	}
	var pf struct {
		Untrusted []struct {
			Value string `json:"value"`
		} `json:"untrusted"`
	}
	if err := json.Unmarshal(out, &pf); err != nil {
		t.Fatalf("read personFlags: %v", err)
	}
	found := false
	for _, l := range pf.Untrusted {
		if l.Value == "spammer" {
			found = true
		}
	}
	if !found {
		t.Fatalf("gus person labels (untrusted) = %+v, want the spammer badge", pf.Untrusted)
	}
}
