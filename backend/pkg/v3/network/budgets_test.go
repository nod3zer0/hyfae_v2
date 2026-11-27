package network_test

// The ratchet's binding assertions (relays-as-trackers ticket 07). budgets.go
// states the rule — every emission rate is an exported symbol a protocol
// change must edit deliberately — and this file is its teeth for bindings no
// other test already reads: a constructor default that drifted back to a
// literal would leave every mechanism test green while the audit point in
// budgets.go stopped meaning anything.
//
// Bindings already pinned elsewhere on purpose, and where:
//   - the marker cap's MECHANISM (the third deliverer backs off):
//     TestFulfiller_ServeRecorderSilentWhenCapped in fulfiller_test.go,
//     which reads the field rather than any constant, as a mechanism test
//     should.
//   - the coverage cap's MECHANISM (a graph-scoped plan fans out to at most
//     the cap plus the pin): graphscope_test.go, which reads
//     BudgetCoverageRelays for its bound, so the cap moving moves the
//     expectation with it.
//   - the tag cap (BudgetTagRelays) has no constructor to bind — every path
//     reads the symbol inline — so its single reader IS the mechanism:
//     TestGetPublishRelays_CapsTagFanOutAtTheBudget in coverage_test.go cuts
//     a five-hub tag at exactly the symbol.
//
// What none of these can prove is the number at scale: that is the sim-run
// half of ticket 07, which asserts the counters CoordSnapshot exports rather
// than re-counting here.

import (
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// TestFulfiller_MaxFulfillersReadsTheDeliveryBudget pins the marker cap's
// production default the same way, at the constructor itself: the suite's
// Fulfiller fixtures are white-box (package network), and borrowing one
// would move the binding an indirection away from the literal it guards.
func TestFulfiller_MaxFulfillersReadsTheDeliveryBudget(t *testing.T) {
	view := network.NewNetworkView()
	mgr := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	f := network.NewFulfiller(mgr, network.NewNoteStore(1),
		social.Contact{Node: social.NewNode("self", "")}, nil, 0)
	if f.MaxFulfillers != network.BudgetDirectDeliveriesPerFetch {
		t.Fatalf("NewFulfiller MaxFulfillers = %d, want the budget %d — "+
			"the delivery cap is the ratchet's number, never a constructor literal",
			f.MaxFulfillers, network.BudgetDirectDeliveriesPerFetch)
	}
}

// TestConvergence_MaxRelaysReadsTheCoverageBudget pins the bounded
// connection set's default: MaxRelays is how many relays convergence keeps
// open to hold an audience covered, and if the constructor re-acquired a
// literal, relay.go's three planning call sites could follow it and the
// symbol in budgets.go would say one number while the plane ran another.
// The mechanism half (the planned read fans out to at most the cap plus the
// pin) lives in graphscope_test.go and reads the same symbol.
func TestConvergence_MaxRelaysReadsTheCoverageBudget(t *testing.T) {
	view := network.NewNetworkView()
	mgr := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	c := network.NewConvergence(mgr, view, "self", nil)
	if c.MaxRelays != network.BudgetCoverageRelays {
		t.Fatalf("NewConvergence MaxRelays = %d, want budget %d — "+
			"the coverage cap is ratchet's number, never constructor literal",
			c.MaxRelays, network.BudgetCoverageRelays)
	}
}

// TestFailover_ForegroundBudgetIsTheCoverageBudget pins the profiles'
// relationship (relays-as-trackers ticket 03): the foreground budget is
// the coverage plane's own symbol, not a second four, so the two can
// never drift; the background number is its own ratchet row. The probe
// cap reads the foreground budget too, which is why it is bound by the
// same equality rather than a second constant.
func TestFailover_ForegroundBudgetIsTheCoverageBudget(t *testing.T) {
	if network.BudgetForegroundRelays != network.BudgetCoverageRelays {
		t.Fatalf("BudgetForegroundRelays = %d, want the coverage budget %d — "+
			"the profiles move the same dial, never two numbers that disagree",
			network.BudgetForegroundRelays, network.BudgetCoverageRelays)
	}
	if network.BudgetFailoverProbeCandidates != network.BudgetForegroundRelays {
		t.Fatalf("BudgetFailoverProbeCandidates = %d, want the foreground budget %d — "+
			"probing is joining at the same cap, not a separate quota",
			network.BudgetFailoverProbeCandidates, network.BudgetForegroundRelays)
	}
}

// TestBudgets_PresenceFreshnessDiscipline pins the forwarding family's
// freshness arithmetic: a presence edition stays credible through several
// missed republishes (freshness window well past the cadence — one slow
// relay retry must not strip a forwarder of its claims), and the emission
// budget carries at least two full windows of the honest cadence (12/hr at
// the five-minute cadence), so a node can never be locked out of its own
// liveness by its own honest traffic.
func TestBudgets_PresenceFreshnessDiscipline(t *testing.T) {
	if network.PresenceFreshnessWindow <= 2*network.PresenceRepublishCadence {
		t.Fatalf("PresenceFreshnessWindow = %v, want well past 2× the republish cadence %v — "+
			"freshness must survive missed republishes, not race them",
			network.PresenceFreshnessWindow, network.PresenceRepublishCadence)
	}
	honestPerHour := int(time.Hour / network.PresenceRepublishCadence)
	if network.EmissionBudgetPresence < 2*honestPerHour {
		t.Fatalf("EmissionBudgetPresence = %d, want at least two windows of the honest %d/hr — "+
			"liveness is not flood traffic and must not trip its own cap",
			network.EmissionBudgetPresence, honestPerHour)
	}
}

// TestBudgets_AckTierIsTighterThanNoticeTier pins the forwarding family's
// tier assignment: a subscription ack is one assertion per subscriber per
// subject (coordination-signal scale), while claims and notices ride the
// social-signal tier — state changes and collapsed bursts, not per-post
// fan-out. If the tiers ever invert, the family's emission seams and this
// comment are lying about which traffic is cheaper.
func TestBudgets_AckTierIsTighterThanNoticeTier(t *testing.T) {
	if network.EmissionBudgetCoordinationSignal >= network.EmissionBudgetSocialSignal {
		t.Fatalf("EmissionBudgetCoordinationSignal = %d, want below EmissionBudgetSocialSignal %d — "+
			"acks are rarer than notices by construction",
			network.EmissionBudgetCoordinationSignal, network.EmissionBudgetSocialSignal)
	}
}

// TestBudgets_BackgroundAdmitPacer pins the background ingest pacer's
// numbers: the dispatch sink's rate limiter is the resource-management
// contract the 2026-11-24 live-relay measurement bought (a fresh
// account's backfill drove the pipeline at 70-106% of a core). The
// symbols are the contract's text — a constructor literal beside them
// would say one number and run another.
func TestBudgets_BackgroundAdmitPacer(t *testing.T) {
	if network.BudgetBackgroundAdmitPerSecond <= 0 || network.BudgetBackgroundAdmitPerSecond >= 60 {
		t.Fatalf("BudgetBackgroundAdmitPerSecond = %d, want a small positive rate (the pacer's whole point is a cheap background)", network.BudgetBackgroundAdmitPerSecond)
	}
	if network.BudgetBackgroundAdmitBurst < network.BudgetBackgroundAdmitPerSecond {
		t.Fatalf("BudgetBackgroundAdmitBurst = %d, want at least one second's worth of burst", network.BudgetBackgroundAdmitBurst)
	}
	limiter := rate.NewLimiter(rate.Limit(network.BudgetBackgroundAdmitPerSecond), network.BudgetBackgroundAdmitBurst)
	if limiter.Burst() != network.BudgetBackgroundAdmitBurst {
		t.Fatalf("pacer burst = %d, want %d", limiter.Burst(), network.BudgetBackgroundAdmitBurst)
	}
}

// TestBudgets_NoticeAuditIsLowRateAndPastEveryFreshnessCycle pins the
// notice audit's two tunables (post-notice forwarding ticket 02). The
// sampling rate stays a low-rate minority: the audit's cost is the
// subscriber's own resolve of the sampled post, so the honest case must
// stay a background afterthought, while the randomness is what keeps a
// planted fake from scheduling around the checks. The TTL must span
// several presence editions: an honest post has had every freshness cycle
// the forwarding family runs to arrive before unresolvable may read as
// fake, and inside one freshness cycle an offline relay is not a liar.
func TestBudgets_NoticeAuditIsLowRateAndPastEveryFreshnessCycle(t *testing.T) {
	if network.NoticeAuditSamplingRate <= 0 || network.NoticeAuditSamplingRate > 0.1 {
		t.Fatalf("NoticeAuditSamplingRate = %v, want a low-rate minority in (0, 0.1] — "+
			"the spec's ~5%% default; above this the audit stops being a background re-check",
			network.NoticeAuditSamplingRate)
	}
	if network.NoticeAuditTTL <= network.PresenceFreshnessWindow {
		t.Fatalf("NoticeAuditTTL = %v, want well past the presence freshness window %v — "+
			"unresolvable must not read as fake inside one freshness cycle",
			network.NoticeAuditTTL, network.PresenceFreshnessWindow)
	}
}

// TestBudgets_NegotiationLoopShape pins the renegotiation loop's two
// numbers (post-notice forwarding ticket 05). K=2 is the redundancy the
// whole family is built around — one deliverer, one redundancy, exactly
// the shape BudgetDirectDeliveriesPerFetch pins for content. The
// renegotiation window is pinned to the presence freshness window — the
// family's one freshness clock — so an uncovered subject re-advertises at
// most twice per hour and never tighter than the window a claimant's
// presence needs to prove it alive; each republication burns
// EmissionBudgetDiscovery at every responder, which is why the window is
// a floor the ledger's own updated_at enforces.
func TestBudgets_NegotiationLoopShape(t *testing.T) {
	if network.NoticeDesignatedForwarders != 2 {
		t.Fatalf("NoticeDesignatedForwarders = %d, want 2 — the K the design table set, one deliverer and one redundancy", network.NoticeDesignatedForwarders)
	}
	if network.RenegotiationWindow < network.PresenceFreshnessWindow {
		t.Fatalf("RenegotiationWindow = %v, want at least the presence freshness window %v — "+
			"renegotiation must never run tighter than the family's freshness clock",
			network.RenegotiationWindow, network.PresenceFreshnessWindow)
	}
}

// TestBudgetTrustShareCellsPerEvent_FitsTheMeasuredFloor measures the
// derivation instead of trusting it (trust-share-slices ticket 01): a
// worst-case kind-8803 payload — the full cell budget at the most
// expensive cell the wire format can produce (128-byte tag, worst
// float64 rendering on both counts, 11-digit stamp, 64-hex target) —
// must fit inside the usable slice of the smallest measured relay
// ceiling with the 25% headroom the constant's derivation names. The
// 512-byte envelope is the Nostr event wrapper around the content
// (id/pubkey/sig/created_at/kind/tags). If a future cell field grows or
// the app starts minting tags longer than the 128-byte allowance, this
// test fails before any relay silently drops the share.
func TestBudgetTrustShareCellsPerEvent_FitsTheMeasuredFloor(t *testing.T) {
	cell := `{"tag":"` + strings.Repeat("t", 128) +
		`","target":"` + strings.Repeat("a", 64) +
		`","r":0.30000000000000004,"w":1.8000000000000003,"stamp":1764100000}`
	cells := make([]string, 0, network.BudgetTrustShareCellsPerEvent)
	for range network.BudgetTrustShareCellsPerEvent {
		cells = append(cells, cell)
	}
	content := "[" + strings.Join(cells, ",") + "]"
	usable := network.MeasuredRelayMaxMessageLength * 3 / 4
	if len(content)+512 > usable {
		t.Fatalf("worst-case 8803 payload = %d bytes + 512 envelope > %d usable — "+
			"BudgetTrustShareCellsPerEvent no longer fits the measured floor; "+
			"re-derive the cap from MeasuredRelayMaxMessageLength",
			len(content), usable)
	}
}

// TestBudgets_TrustPruneBackstopOutlivesStaleness pins the two clocks'
// relationship (trust-share-slices spec §2): the GC backstop must be far
// longer than the stale window, because ordinary staleness (a sender
// whose table the receiver has not refreshed in a day) must never prune
// anything — only a sender silent for the backstop horizon loses cells
// without a complete pass.
func TestBudgets_TrustPruneBackstopOutlivesStaleness(t *testing.T) {
	if network.TrustCellGCDays*24*time.Hour <= network.TrustStaleWindow {
		t.Fatalf("TrustCellGCDays (%dd) must outlive TrustStaleWindow (%v) — "+
			"staleness prunes nothing, silence prunes",
			network.TrustCellGCDays, network.TrustStaleWindow)
	}
}
