package demoseed

// The first-person history surface — one op, two screens: the WoT
// history screen renders every row, and the own profile's Corrections
// tab filters to stated disagreement (agreement < 0,
// profile_screen.dart's _CorrectionsTab). The seeded store must feed
// both: the scripted ratings in full, and exactly the cay row under
// the Corrections filter.

import (
	"strings"
	"testing"
)

func TestSeededHistoryFeedsWoTAndCorrections(t *testing.T) {
	demo, _ := seedAndBoot(t)
	hist := historyOf(t, demo)

	// The prior nine rows plus the demo's explicit compass evaluation required
	// by its ordinary comment on jo's everyday post. That is an independent
	// stated vote; the single repost-derived row must remain distinguishable.
	if len(hist) != 10 {
		t.Fatalf("history rows = %d, want the prior nine plus the required comment vote: %+v", len(hist), hist)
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
	// cay's cookie post and endorsed art's proving shelf — one row survives
	// the filter, and it names cay's post.
	corrections := 0
	for _, h := range hist {
		if h.Agreement < 0 {
			corrections++
			if h.Author != castPubkey(t, "cay") {
				t.Fatalf("the correction row's author = %s, want cay", h.Author)
			}
			if want := "skip chilling cookie dough"; !strings.Contains(h.Excerpt, want) {
				t.Fatalf("the correction row's excerpt = %q, want cay's cookie post", h.Excerpt)
			}
		}
	}
	if corrections != 1 {
		t.Fatalf("corrections = %d, want exactly the cay row", corrections)
	}
}
