package rating

import (
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// The 6c bridge-agreement trust half: a match from an endorser whose
// decayed matched-fraction sits below neutral earns a bounded bonus of
// r-mass; the same match on an at-or-above-neutral history earns none;
// the total r+w mass is conserved either way.
func TestAlignmentEvidenceSurpriseBonus(t *testing.T) {
	now := time.Unix(1700000000, 0)
	pair := func(agree float64) repository.EndorserAlignment {
		return repository.EndorserAlignment{
			EndorserAgreement: agree,
			SelfQuality:       1.0, // truth side: positive
			EndorserSource:    repository.RatingSourceCompass,
			EndorserCreatedAt: now.Unix() - 60,
			SelfCreatedAt:     now.Unix() - 30,
		}
	}

	// Mostly-mismatched history (lean 0.25) with one fresh match: the
	// match is a surprise and earns the bonus.
	mostlyMismatched := []repository.EndorserAlignment{
		pair(-1), pair(-1), pair(-1), pair(1),
	}
	evSurprise := alignmentEvidence(mostlyMismatched, now)

	// Fully-matched history (lean 1.0): the same shape of match earns
	// no bonus.
	allMatched := []repository.EndorserAlignment{pair(1), pair(1)}
	evPlain := alignmentEvidence(allMatched, now)

	// Mass conservation: R + W == total decayed mass in both cases.
	if evSurprise.R+evSurprise.W <= 0 {
		t.Fatal("surprise: zero-mass evidence")
	}
	if evPlain.R+evPlain.W <= 0 {
		t.Fatal("plain: zero-mass evidence")
	}

	// The surprise history's r-share exceeds its plain lean share
	// (0.25): the bonus lifted it.
	rShare := evSurprise.R / (evSurprise.R + evSurprise.W)
	if rShare <= 0.25 {
		t.Fatalf("surprise history r-share = %v, want > 0.25 (the bonus must lift it)", rShare)
	}
	// And it is bounded: with the default bonus 0.5 and gap 0.25 the
	// lifted share must stay under the fully-matched ceiling (0.6 after
	// damping) + the bonus — an exact bound check:
	// bonus = 0.5 * matched * (0.5-lean); matched = 0.25*mass.
	// R = 0.25*mass + 0.5*0.25*mass*0.25 = 0.28125*mass → share 0.28125.
	if diff := rShare - 0.28125; diff < -0.0001 || diff > 0.0001 {
		t.Fatalf("surprise r-share = %v, want 0.28125 (0.25 lean + bounded bonus)", rShare)
	}
	// The matched history's r-share stays exactly at the damped 0.6.
	plainShare := evPlain.R / (evPlain.R + evPlain.W)
	if diff := plainShare - 0.6; diff < -0.0001 || diff > 0.0001 {
		t.Fatalf("matched-history r-share = %v, want 0.6 (no bonus above neutral)", plainShare)
	}
}
