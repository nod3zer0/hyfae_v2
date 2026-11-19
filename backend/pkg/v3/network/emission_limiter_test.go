package network_test

import (
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// TestEmissionLimiter_TrustedIsUncapped proves a trusted sender is never
// metered, however many events it emits.
func TestEmissionLimiter_TrustedIsUncapped(t *testing.T) {
	l := network.NewEmissionLimiter(func() time.Time { return time.Unix(0, 0) })
	for i := 0; i < network.EmissionBudgetSocialSignal*5; i++ {
		if !l.Allow("alice", 8801, network.VerdictTrusted, network.EmissionBudgetSocialSignal) {
			t.Fatalf("trusted sender denied on attempt %d, want always allowed", i)
		}
	}
}

// TestEmissionLimiter_DistrustedIsNeverAllowed proves a distrusted sender
// is refused on the very first attempt, regardless of the limit supplied.
func TestEmissionLimiter_DistrustedIsNeverAllowed(t *testing.T) {
	l := network.NewEmissionLimiter(func() time.Time { return time.Unix(0, 0) })
	if l.Allow("mallory", 8801, network.VerdictDistrusted, 1000) {
		t.Fatal("distrusted sender allowed, want never allowed")
	}
}

// TestEmissionLimiter_UnknownIsCappedAtTheNamedConstant proves an
// unknown-trust sender is allowed exactly up to the named budget and
// denied the next attempt within the same window — the ratchet
// budgets_test.go's sibling tests already hold other constants to.
func TestEmissionLimiter_UnknownIsCappedAtTheNamedConstant(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l := network.NewEmissionLimiter(func() time.Time { return now })
	for i := 0; i < network.EmissionBudgetSocialSignal; i++ {
		if !l.Allow("stranger", 8801, network.VerdictUnknown, network.EmissionBudgetSocialSignal) {
			t.Fatalf("unknown sender denied on attempt %d (< budget %d), want allowed", i, network.EmissionBudgetSocialSignal)
		}
	}
	if l.Allow("stranger", 8801, network.VerdictUnknown, network.EmissionBudgetSocialSignal) {
		t.Fatalf("unknown sender allowed past the budget (%d), want denied", network.EmissionBudgetSocialSignal)
	}
}

// TestEmissionLimiter_KeyedPerPubkeyAndKind proves the budget is per
// (pubkey, kind): exhausting one sender's budget on one kind must not
// affect a different sender, or the same sender on a different kind —
// the whole point of keying by both, not either alone.
func TestEmissionLimiter_KeyedPerPubkeyAndKind(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l := network.NewEmissionLimiter(func() time.Time { return now })
	for i := 0; i < network.EmissionBudgetSocialSignal; i++ {
		l.Allow("stranger", 8801, network.VerdictUnknown, network.EmissionBudgetSocialSignal)
	}
	if !l.Allow("stranger", 8802, network.VerdictUnknown, network.EmissionBudgetSocialSignal) {
		t.Fatal("a different kind from the same exhausted sender was denied, want its own independent budget")
	}
	if !l.Allow("someone-else", 8801, network.VerdictUnknown, network.EmissionBudgetSocialSignal) {
		t.Fatal("a different sender on the same kind was denied, want its own independent budget")
	}
}

// TestEmissionLimiter_WindowResets proves a sender denied inside one
// window is allowed again once EmissionWindow has fully elapsed — the
// sliding-window shape, not a permanent ban.
func TestEmissionLimiter_WindowResets(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l := network.NewEmissionLimiter(func() time.Time { return now })
	for i := 0; i < network.EmissionBudgetSocialSignal; i++ {
		l.Allow("stranger", 8801, network.VerdictUnknown, network.EmissionBudgetSocialSignal)
	}
	if l.Allow("stranger", 8801, network.VerdictUnknown, network.EmissionBudgetSocialSignal) {
		t.Fatal("sender allowed before the window elapsed, want denied")
	}
	now = now.Add(network.EmissionWindow)
	if !l.Allow("stranger", 8801, network.VerdictUnknown, network.EmissionBudgetSocialSignal) {
		t.Fatal("sender still denied after a full EmissionWindow elapsed, want allowed again")
	}
}

// TestEmissionLimiter_EmptyPubkeyNeverAllowedWhenUnknown proves there is
// no free pass for an unnamed sender — the same "unknown, not a free
// pass" posture ServePolicy takes for an empty requester.
func TestEmissionLimiter_EmptyPubkeyNeverAllowedWhenUnknown(t *testing.T) {
	l := network.NewEmissionLimiter(func() time.Time { return time.Unix(0, 0) })
	if l.Allow("", 8801, network.VerdictUnknown, 1000) {
		t.Fatal("empty pubkey allowed, want denied regardless of budget")
	}
}

// TestClassifyTrust_MatchesServePolicyThresholds pins ClassifyTrust to
// the same ServingTrustLine/ServingDistrustLine bands TrustGated.Decide
// uses internally, so the two callers cannot drift to different
// thresholds for what "trusted" means.
func TestClassifyTrust_MatchesServePolicyThresholds(t *testing.T) {
	cases := []struct {
		name  string
		score float64
		known bool
		want  network.Verdict
	}{
		{"unknown: no evidence", 0, false, network.VerdictUnknown},
		{"known but thin/balanced", 0.5, true, network.VerdictUnknown},
		{"known and trusted", network.ServingTrustLine, true, network.VerdictTrusted},
		{"known and distrusted", network.ServingDistrustLine - 0.01, true, network.VerdictDistrusted},
		{"known, just below distrust line is still thin", network.ServingDistrustLine, true, network.VerdictUnknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := network.ClassifyTrust(c.score, c.known); got != c.want {
				t.Fatalf("ClassifyTrust(%v, %v) = %v, want %v", c.score, c.known, got, c.want)
			}
		})
	}
}

// TestEmissionLimiter_AllowAggregateBoundsTheNodeWideWindow proves the
// aggregate half of the ingest gate (the sweep's security M4, ticket 05
// of the sweep-fix batch): unknown senders with per-sender room are
// still refused once the node-wide window for their kind is exhausted,
// trusted senders never consume it, and the window resets after
// EmissionWindow — the botnet ceiling the per-sender math cannot give.
func TestEmissionLimiter_AllowAggregateBoundsTheNodeWideWindow(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l := network.NewEmissionLimiter(func() time.Time { return now })

	// BudgetAggregateIngest slots consumed by distinct senders, each with
	// a fresh per-sender window: the per-sender gate passes every one of
	// them, and the aggregate is what refuses.
	perSender := network.EmissionBudgetSocialSignal / 5
	for i := range network.BudgetAggregateIngest {
		sender := "sybil" + string(rune('a'+i%26)) + string(rune('a'+i/26))
		if !l.Allow(sender, 1111, network.VerdictUnknown, perSender) {
			t.Fatalf("sender %s refused by its own window on aggregate attempt %d", sender, i)
		}
		if !l.AllowAggregate(1111, network.VerdictUnknown, network.BudgetAggregateIngest) {
			t.Fatalf("aggregate refused on attempt %d (< budget %d), want allowed", i+1, network.BudgetAggregateIngest)
		}
	}
	// One more unknown sender: per-sender window is fresh, aggregate is not.
	if !l.Allow("fresh", 1111, network.VerdictUnknown, perSender) {
		t.Fatalf("fresh sender refused by its own window; want allowed")
	}
	if l.AllowAggregate(1111, network.VerdictUnknown, network.BudgetAggregateIngest) {
		t.Fatal("aggregate allowed past its node-wide budget")
	}
	// Trusted traffic does not consume the aggregate: it passes while the
	// aggregate window is exhausted.
	if !l.AllowAggregate(1111, network.VerdictTrusted, network.BudgetAggregateIngest) {
		t.Fatal("aggregate refused a trusted sender; want uncapped")
	}
	// A different kind has its own node-wide window.
	if !l.AllowAggregate(1985, network.VerdictUnknown, network.BudgetAggregateIngest) {
		t.Fatal("aggregate refused a different kind; want a fresh window per kind")
	}
	// The window resets after EmissionWindow.
	now = now.Add(network.EmissionWindow + time.Minute)
	if !l.AllowAggregate(1111, network.VerdictUnknown, network.BudgetAggregateIngest) {
		t.Fatal("aggregate did not reset after EmissionWindow")
	}
	// Distrusted senders are never allowed.
	if l.AllowAggregate(1111, network.VerdictDistrusted, network.BudgetAggregateIngest) {
		t.Fatal("aggregate allowed a distrusted sender")
	}
}
