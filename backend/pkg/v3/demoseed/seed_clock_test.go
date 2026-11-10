package demoseed

// The clock contract, both halves:
//
//  1. The stepped rating clock wrote real ages into the store — a
//     rating committed on story-day -10 carries a stamp ten days back,
//     and under one read clock that older row's decayed mass is
//     provably lighter than an identical fresh row's (same lean: decay
//     moves mass, never lean — wot.Decayed's own rule). This is what
//     makes the demo's trust surfaces show day-age variety while the
//     post timestamps honestly read "today".
//  2. Seed restored the process-wide clock and debounce before
//     returning: hy_demo_seed runs inside the app, and the next
//     hy_init provisions SetNow from the same package var — a leaked
//     stepped clock would freeze every later account's decay.
//
// The fresh row is rated by the test itself, through the booted demo
// engine's own op, rather than added to the scenario: ticket 02's
// counter table stays pinned, and the clock test owns its setup.

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

func TestSeededClockAgesRowsAndRestoresItself(t *testing.T) {
	prodDebounce := rating.TrustShareDebounce
	root := t.TempDir()
	slotDir := filepath.Join(root, "slot")
	if err := os.MkdirAll(slotDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Seed(context.Background(), Options{SlotDir: slotDir, WorkDir: filepath.Join(root, "work")}); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	// Half 2 first, at the moment of return: the production clock is
	// back. A leaked stepped clock is whole days off — five minutes of
	// slack is three orders of magnitude below what a leak looks like.
	if skew := time.Since(rating.Now()); skew > 5*time.Minute || skew < -5*time.Minute {
		t.Fatalf("rating.Now is %s off the wall clock after Seed — the next hy_init would provision a stepped clock", skew)
	}
	if rating.TrustShareDebounce != 2*time.Second {
		t.Fatalf("rating.TrustShareDebounce = %s after Seed, want the production 2s", rating.TrustShareDebounce)
	}

	// Silence the share broadcast for the boot under test: the fresh
	// rating below would arm a 2s production debounce that fires after
	// the test's engine is closed. Run reads the var once at startup,
	// so rebinding before boot is the documented seam.
	rating.TrustShareDebounce = time.Hour
	t.Cleanup(func() { rating.TrustShareDebounce = prodDebounce })
	demo := bootDemo(t, slotDir)

	// The fresh row: the same compass position the scenario gave the
	// day -10 rating of art's post (quality 0.9, agreement 0.8), cast
	// now on gus's spam post — same lean, same mass units, age zero.
	// gus is the one cast member the scenario has the demo never rate
	// (the flag story ignores compass cells), so its history stays
	// pure for the exact-lean comparison below; every other author
	// carries scenario ratings whose mass would blend in. The post is
	// picked by its tag, not author order: the trust-ordered feed
	// promises nothing about an author's card order.
	rows := feedOf(t, demo)
	gusPub := castPubkey(t, "gus")
	fresh := historyOf(t, demo) // before the test's own rate
	spamPost := ""
	for _, r := range rows {
		if r.Author != gusPub {
			continue
		}
		for _, tag := range r.Tags {
			if tag == "foraging" {
				spamPost = r.ID
			}
		}
	}
	if spamPost == "" {
		t.Fatal("feed has no foraging post by gus")
	}
	ratePayload, err := json.Marshal(map[string]any{
		"postId": spamPost, "quality": 0.9, "agreement": 0.8,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := demo.eng.Handle(context.Background(), "rating", "rate", ratePayload); err != nil {
		t.Fatalf("rating.rate (the fresh row): %v", err)
	}

	// The stamps, read back through the same history the Corrections
	// tab and WoT history screen render: the old rows sit ten story
	// days back, the fresh one just now. The old row is the showcase
	// rating — tag-scoped because ticket 07 gave art a second post.
	after := historyOf(t, demo)
	var oldRow, freshRow historyItem
	for _, h := range after {
		if h.PostID == postByTag(t, rows, "art", "cultivation").ID {
			oldRow = h
		}
		if h.PostID == spamPost {
			freshRow = h
		}
	}
	if oldRow.PostID == "" || freshRow.PostID == "" {
		t.Fatalf("history is missing the rows under comparison: %+v", after)
	}
	if len(fresh) < 2 {
		t.Fatalf("history held %d rows before the fresh rating, want the scripted ones", len(fresh))
	}
	oldAge := time.Since(time.Unix(oldRow.CreatedAt, 0))
	freshAge := time.Since(time.Unix(freshRow.CreatedAt, 0))
	if oldAge < 9*24*time.Hour || oldAge > 11*24*time.Hour {
		t.Fatalf("the day -10 rating's stamp is %s old, want ten days (give or take a midnight)", oldAge)
	}
	if freshAge > time.Minute {
		t.Fatalf("the fresh rating's stamp is %s old, want just now", freshAge)
	}

	// The masses, under the one read clock the booted engine carries:
	// same lean, lighter mass for the older row.
	oldCell := breakdownTag(t, demo, castPubkey(t, "art"), "cultivation")
	newCell := breakdownTag(t, demo, gusPub, "foraging")
	if oldCell["explained"] != true || newCell["explained"] != true {
		t.Fatalf("a cell under comparison is unexplained: art/cultivation=%v gus/foraging=%v",
			oldCell["explained"], newCell["explained"])
	}
	oldR, oldW := oldCell["ownR"].(float64), oldCell["ownW"].(float64)
	newR, newW := newCell["ownR"].(float64), newCell["ownW"].(float64)
	oldMass, newMass := oldR+oldW, newR+newW
	if oldMass >= newMass {
		t.Fatalf("the 10-day-old row did not decay below the fresh one: old mass=%v (R=%v, W=%v), fresh mass=%v (R=%v, W=%v)",
			oldMass, oldR, oldW, newMass, newR, newW)
	}
	// Same lean: decay relaxes toward the vacuous opinion without ever
	// flipping the stated side. Both rows were cast at quality 0.9, so
	// R/(R+W) must agree — the mass difference is age and nothing else.
	oldLean, newLean := oldR/(oldR+oldW), newR/(newR+newW)
	if math.Abs(oldLean-newLean) > 1e-9 {
		t.Fatalf("the two rows disagree in lean (%v vs %v) — the comparison is not pure decay", oldLean, newLean)
	}
}
