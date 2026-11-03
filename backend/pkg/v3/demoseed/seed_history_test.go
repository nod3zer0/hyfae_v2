package demoseed

// The first-person history surface — one op, two screens: the WoT
// history screen renders every row, and the own profile's Corrections
// tab filters to stated disagreement (agreement < 0,
// profile_screen.dart's _CorrectionsTab). The seeded store must feed
// both: the two scripted ratings in full, and exactly the cay row under
// the Corrections filter.

import (
	"strings"
	"testing"
)

func TestSeededHistoryFeedsWoTAndCorrections(t *testing.T) {
	demo, _ := seedAndBoot(t)
	hist := historyOf(t, demo)

	// Three rows: the two stated ratings (art's post endorsed, cay's
	// post dissented) and the implicit-endorsement row the demo's
	// repost of dee's find derived — the provenance the Corrections
	// tab and the history screen both render.
	if len(hist) != 3 {
		t.Fatalf("history rows = %d, want two stated ratings plus the repost-derived one: %+v", len(hist), hist)
	}
	derived := 0
	for _, h := range hist {
		if h.Source == "repost" {
			derived++
			if h.Author != castPubkey(t, "dee") {
				t.Fatalf("the repost-derived row's author = %s, want dee", h.Author)
			}
		}
	}
	if derived != 1 {
		t.Fatalf("repost-derived history rows = %d, want exactly the dee repost", derived)
	}

	// The Corrections tab: disagreement only. The demo dissented from
	// cay's bleach post and endorsed art's straw tek — one row survives
	// the filter, and it names cay's post.
	corrections := 0
	for _, h := range hist {
		if h.Agreement < 0 {
			corrections++
			if h.Author != castPubkey(t, "cay") {
				t.Fatalf("the correction row's author = %s, want cay", h.Author)
			}
			if want := "Bleach-dunk"; !strings.Contains(h.Excerpt, want) {
				t.Fatalf("the correction row's excerpt = %q, want cay's bleach post", h.Excerpt)
			}
		}
	}
	if corrections != 1 {
		t.Fatalf("corrections = %d, want exactly the cay row", corrections)
	}
}
