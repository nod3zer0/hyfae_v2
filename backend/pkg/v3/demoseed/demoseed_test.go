package demoseed

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// bootDemo reopens the seeded slot as a fresh engine — the app's boot
// path in miniature: same mnemonic, same directory, a new engine
// with no in-memory state. Whatever the asserts see, the store holds,
// not some leftover from the seed run's engine.
func bootDemo(t *testing.T, dir string) *persona {
	t.Helper()
	p, err := bootPersona(demoName, castEntries()[0].mnemonic, dir, &enginetest.FakeNetwork{})
	if err != nil {
		t.Fatalf("reopen seeded slot: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		p.close(ctx)
	})
	return p
}

// trustBreakdown reads rating.trustBreakdown off a booted persona for
// one person under one tag.
func trustBreakdown(t *testing.T, p *persona, person string) map[string]any {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"person": person, "tags": []string{"cultivation"}})
	if err != nil {
		t.Fatalf("marshal trustBreakdown request: %v", err)
	}
	out, err := p.eng.Handle(context.Background(), "rating", "trustBreakdown", payload)
	if err != nil {
		t.Fatalf("rating.trustBreakdown: %v", err)
	}
	var resp struct {
		Tags map[string]struct {
			Explained bool             `json:"explained"`
			OwnR      float64          `json:"ownR"`
			OwnW      float64          `json:"ownW"`
			Peers     []map[string]any `json:"peers"`
			FusedR    float64          `json:"fusedR"`
			FusedW    float64          `json:"fusedW"`
		} `json:"tags"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("unmarshal trustBreakdown response: %v", err)
	}
	tag, ok := resp.Tags["cultivation"]
	if !ok {
		t.Fatalf("no cultivation tag in trustBreakdown response: %s", out)
	}
	return map[string]any{
		"explained": tag.Explained,
		"ownR":      tag.OwnR,
		"ownW":      tag.OwnW,
		"peers":     tag.Peers,
		"fusedR":    tag.FusedR,
		"fusedW":    tag.FusedW,
	}
}

// The seed leaves a store a fresh boot reads back: the trust fan-in
// behind the showcase post survives engine shutdown — own evidence,
// the friend's discounted report, the follow-only rater's discounted
// report. This is the whole mechanic ticket 01 exists to stand up;
// ticket 02's fuller script must keep it green.
func TestSeededStoreReopensWithTrustFanIn(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	slotDir := filepath.Join(root, "691146de")
	workDir := filepath.Join(root, "work")
	if err := os.MkdirAll(slotDir, 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := Seed(ctx, Options{SlotDir: slotDir, WorkDir: workDir})
	if err != nil {
		t.Fatalf("Seed: %v", err)
	}
	if res.Counters["peerShareSenders"] != 4 {
		t.Fatalf("peerShareSenders = %d, want 4 (art, dee, fay, and cay since ticket 08's follow)", res.Counters["peerShareSenders"])
	}

	// The clock contract: the app process must find production values
	// after a seed — the next hy_init provisions SetNow from the same
	// package var.
	if rating.Now().IsZero() {
		t.Fatal("rating.Now is nil after Seed")
	}

	// A fresh engine over the seeded store, and the fan-in read the
	// app would perform.
	demo := bootDemo(t, slotDir)
	if demo.pubkey() != res.Pubkey {
		t.Fatalf("reopened identity pubkey %s != seeded %s", demo.pubkey(), res.Pubkey)
	}
	art := artPubkey(t)
	row := trustBreakdown(t, demo, art)

	if row["explained"] != true {
		t.Fatalf("cultivation tag not explained: %+v", row)
	}
	if row["ownW"].(float64) <= 0 {
		t.Fatalf("own evidence absent (ownW = %v) — the demo rated art's post", row["ownW"])
	}
	peers := row["peers"].([]map[string]any)
	if len(peers) < 2 {
		t.Fatalf("peers = %d, want at least dee and fay: %+v", len(peers), peers)
	}
	friendSeen, followSeen := false, false
	for _, p := range peers {
		pub, _ := p["pubkey"].(string)
		friend, _ := p["friend"].(bool)
		discountedW, _ := p["discountedW"].(float64)
		if discountedW <= 0 {
			t.Fatalf("peer %s muted (discountedW = %v) — the setTrust gate should admit them: %+v", pub, discountedW, p)
		}
		if friend {
			friendSeen = true
		} else {
			followSeen = true
		}
	}
	if !friendSeen || !followSeen {
		t.Fatalf("fan-in missing a leg: friend=%v followee=%v — both must report so the map shows both edge kinds", friendSeen, followSeen)
	}
}

// artPubkey is the pinned cast key for Ari Tiller.
func artPubkey(t *testing.T) string {
	t.Helper()
	for _, e := range castEntries() {
		if e.name == "art" {
			p, err := bootPersona(e.name, e.mnemonic, t.TempDir(), &enginetest.FakeNetwork{})
			if err != nil {
				t.Fatalf("boot art for pubkey: %v", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			p.close(ctx)
			return p.pubkey()
		}
	}
	t.Fatal("cast has no art")
	return ""
}
