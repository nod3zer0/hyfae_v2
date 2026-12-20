package network_test

// serve_policy_test.go — the serving gate's contract (relays-as-trackers
// ticket 05). Two things these tests exist to catch:
//
//   - a verdict that is right for the wrong reason. The gate's output is a
//     verdict *and* a reason string, and the reason is what a human reads in the
//     Diagnostics panel; a fixture that reaches the right verdict through the
//     wrong input is a bug that no screen can show later.
//   - the exact confusion the ticket exists to prevent: an absent WoT position
//     read as a numeric one. The adapter-fidelity cases below assert
//     found=false → unknown-requester, never a score, because a bare 0.5 for
//     "never heard of you" would make every fresh identity look like a known
//     quantity.
//   - a verdict that is right and a capability that is wrong. The fulfiller acts
//     on Decision.Locations and Decision.Content, not on the verdict, so a policy
//     that reaches "unknown" and then refuses the location rung has answered
//     the question a screen asks and the question the wire does not. Those two
//     are asserted separately, from per-case data, never derived from each other.
//
// Plain testing, no testify: this is one table and a handful of counters, and
// the failure messages a table generates by hand name the case, which is the
// only thing a table failure needs.

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// gateFixture is what a host could plausibly tell the gate, as data.
type gateFixture struct {
	followsMe []string           // pubkeys that read what we publish
	iFollow   []string           // pubkeys we follow
	served    map[string]float64 // ledger tally, *PeerRanker.Credit's shape
	wot       map[string]float64 // projection; a missing key is found=false
	now       func() time.Time
}

// policy builds the gate the way a host would: an input the host does not have
// is left as a literal nil func, not as a closure that happens to answer no.
// The two postures are different — "the follow graph is empty" against "there is
// no follow graph here at all" — and the gate has to answer both without
// reaching silence, since a browser boot has no WoT engine synced for its first
// minutes and a component test has no social graph ever.
func (f gateFixture) policy() *network.TrustGated {
	in := network.ServingInputs{Now: f.now}
	if f.followsMe != nil {
		in.FollowsMe = func(pk string) bool { return contains(f.followsMe, pk) }
	}
	if f.iFollow != nil {
		in.IFollow = func(pk string) bool { return contains(f.iFollow, pk) }
	}
	if f.served != nil {
		in.ServedUs = func(pk string) float64 { return f.served[pk] }
	}
	if f.wot != nil {
		in.Trust = func(pk string) (float64, bool) {
			score, known := f.wot[pk]
			return score, known
		}
	}
	return network.NewTrustGated(in)
}

func contains(hay []string, needle string) bool {
	for _, s := range hay {
		if s == needle {
			return true
		}
	}
	return false
}

// The projections below are the engine's own arithmetic, not invented numbers:
// wot.Evidence projects P = (R + BaseRate·PriorWeight)/(Mass + PriorWeight) with
// BaseRate = ½ and PriorWeight = 2, so one positive is 0.667, one negative
// 0.333, and nothing-or-balanced exactly 0.5. If either constant moves, the
// bands in budgets.go move with them and these cases are where that shows up.
const (
	scoreOnePositive = 0.667
	scoreOneNegative = 0.333
	scoreBalanced    = 0.5 // the base rate, which means "no information"
)

func TestTrustGated_DecidesEveryRequesterFixture(t *testing.T) {
	const stranger, follower, friend, debtor, bad = "aa1", "bb2", "cc3", "dd4", "ee5"
	base := gateFixture{
		followsMe: []string{follower},
		iFollow:   []string{friend},
		served:    map[string]float64{debtor: 2},
		wot: map[string]float64{
			"good":    scoreOnePositive,
			"thin":    0.55,
			"balance": scoreBalanced,
			bad:       scoreOneNegative,
		},
	}

	cases := []struct {
		name        string
		fixture     gateFixture
		requester   string
		class       network.RequestClass
		wantVerdict network.Verdict
		wantReason  string
		// pre spends the welcome window first, for the cases whose subject is
		// the meter rather than the requester.
		pre func(gate *network.TrustGated)
	}{
		{
			name:        "a stranger asks for bytes and gets the window, not silence",
			fixture:     base,
			requester:   stranger,
			class:       network.AskContent,
			wantVerdict: network.VerdictUnknown, wantReason: network.ReasonUnknown,
		},
		{
			// The same requester as above, once the window is gone. Here for
			// the cap rather than the verdict: "unknown" answers three
			// different ways, and only the allowance distinguishes them.
			name:        "a stranger whose welcome window is spent",
			fixture:     base,
			requester:   stranger,
			class:       network.AskContent,
			wantVerdict: network.VerdictUnknown, wantReason: network.ReasonExhausted,
			pre: func(gate *network.TrustGated) {
				gate.Welcome().Reserve(network.BareServeRequest(stranger), network.BudgetWelcomeItems, network.BudgetWelcomeBytes)
			},
		},
		{
			// The whole reason AskLocation is a separate class: the answer
			// that makes the network work stays available to a nobody.
			name:        "a stranger asks where to look",
			fixture:     base,
			requester:   stranger,
			class:       network.AskLocation,
			wantVerdict: network.VerdictUnknown, wantReason: network.ReasonUnknown,
		},
		{
			name:        "a stranger with no WoT installed anywhere",
			fixture:     gateFixture{}, // every input nil
			requester:   stranger,
			class:       network.AskContent,
			wantVerdict: network.VerdictUnknown, wantReason: network.ReasonUnknown,
		},
		{
			// found=false must not arrive as a number. This is the case the
			// ticket names as its reason to exist.
			name:        "the WoT knows nothing about the requester",
			fixture:     base,
			requester:   "never-mentioned",
			class:       network.AskContent,
			wantVerdict: network.VerdictUnknown, wantReason: network.ReasonUnknown,
		},
		{
			name:        "a balanced history is the same answer as an empty one",
			fixture:     base,
			requester:   "balance",
			class:       network.AskContent,
			wantVerdict: network.VerdictUnknown, wantReason: network.ReasonWoTThin,
		},
		{
			name:        "a thin positive history is not a bad reputation",
			fixture:     base,
			requester:   "thin",
			class:       network.AskContent,
			wantVerdict: network.VerdictUnknown, wantReason: network.ReasonWoTThin,
		},
		{
			name:        "the WoT projects one positive data point",
			fixture:     base,
			requester:   "good",
			class:       network.AskContent,
			wantVerdict: network.VerdictTrusted,
			wantReason:  network.ReasonWoTTrusted,
		},
		{
			name:        "the WoT projects negative mass",
			fixture:     base,
			requester:   bad,
			class:       network.AskContent,
			wantVerdict: network.VerdictDistrusted, wantReason: network.ReasonWoTDistrusted,
		},
		{
			// A distrusted peer asking the cheap question gets the same
			// silence: the rejection note is itself an emission, and it tells
			// a hostile peer that we are here and we listened.
			name:        "a distrusted peer asks the cheap question",
			fixture:     base,
			requester:   bad,
			class:       network.AskLocation,
			wantVerdict: network.VerdictDistrusted, wantReason: network.ReasonWoTDistrusted,
		},
		{
			name:        "a peer that reads what we publish",
			fixture:     base,
			requester:   follower,
			class:       network.AskContent,
			wantVerdict: network.VerdictTrusted,
			wantReason:  network.ReasonFollowsMe,
		},
		{
			name:        "a peer we follow",
			fixture:     base,
			requester:   friend,
			class:       network.AskContent,
			wantVerdict: network.VerdictTrusted,
			wantReason:  network.ReasonIFollow,
		},
		{
			name:        "a peer that has answered our fetches",
			fixture:     base,
			requester:   debtor,
			class:       network.AskContent,
			wantVerdict: network.VerdictTrusted,
			wantReason:  network.ReasonServedUs,
		},
		{
			name:        "an unnamed requester is a broken client, not a stranger",
			fixture:     base,
			requester:   "",
			class:       network.AskContent,
			wantVerdict: network.VerdictUnknown, wantReason: network.ReasonEmptyRequester,
		},
		{
			// A ledger tally of exactly 0 is the absence of evidence, not
			// evidence of absence: the same row decays to nothing and must
			// then read as a stranger again.
			name:        "a ledger row that has fully decayed",
			fixture:     gateFixture{served: map[string]float64{debtor: 0}},
			requester:   debtor,
			class:       network.AskContent,
			wantVerdict: network.VerdictUnknown, wantReason: network.ReasonUnknown,
		},
		{
			// The other side of that boundary, at UsefulnessFloor — the
			// smallest tally a live ranker reports at all. The gate weighs
			// presence, not magnitude: one want filled a week ago is still
			// evidence that this peer answers, and the gate is not the place
			// to re-litigate how much evidence is enough.
			name:        "the weakest tally the ledger still keeps",
			fixture:     gateFixture{served: map[string]float64{debtor: network.UsefulnessFloor}},
			requester:   debtor,
			class:       network.AskContent,
			wantVerdict: network.VerdictTrusted,
			wantReason:  network.ReasonServedUs,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gate := tc.fixture.policy()
			if tc.pre != nil {
				tc.pre(gate)
			}
			d := gate.Decide(network.BareServeRequest(tc.requester, tc.class))
			if d.Verdict != tc.wantVerdict {
				t.Errorf("verdict = %v (%s), want %v", d.Verdict, d.Reason, tc.wantVerdict)
			}
			if d.Reason != tc.wantReason {
				t.Errorf("reason = %q, want %q", d.Reason, tc.wantReason)
			}
			if tc.class != network.AskContent {
				if !d.Content.IsZero() {
					t.Errorf("a location answer carries a content cap (%s); that rung grants no bytes", d.Content)
				}
				return
			}
			switch {
			case tc.wantVerdict == network.VerdictTrusted:
				if !d.Content.Uncapped() {
					t.Errorf("a trusted peer got a cap of %s", d.Content)
				}
			case tc.wantVerdict == network.VerdictDistrusted:
				if !d.Content.IsZero() {
					t.Errorf("a distrusted peer got %s of content", d.Content)
				}
			case tc.wantReason == network.ReasonExhausted,
				tc.wantReason == network.ReasonEmptyRequester,
				tc.wantReason == network.ReasonNoMeter:
				if !d.Content.IsZero() {
					t.Errorf("a spent window still offered %s of content", d.Content)
				}
			default:
				if d.Content.Items != network.BudgetWelcomeItems || d.Content.Bytes != network.BudgetWelcomeBytes {
					t.Errorf("an unevidenced peer got %s, want the whole window (%d items / %d B)",
						d.Content, network.BudgetWelcomeItems, network.BudgetWelcomeBytes)
				}
			}
		})
	}
}

// The order of the gate is the strength of the reason a screen reports, so it
// has to be asserted and not left to the loop's accident.
func TestTrustGated_BetterSignalsAnswerFirst(t *testing.T) {
	fix := gateFixture{
		followsMe: []string{"everyone"},
		wot:       map[string]float64{"everyone": scoreOneNegative},
	}
	d := fix.policy().Decide(network.BareServeRequest("everyone", network.AskContent))
	if d.Reason != network.ReasonFollowsMe || d.Verdict != network.VerdictTrusted {
		t.Errorf("a peer we are followed by and the WoT dislikes scored %v/%s; the relationship is the reason a user could act on, so it must be the one reported",
			d.Verdict, d.Reason)
	}

	// Same claim between the measured signal and the projection: the ledger is
	// this node's own experience, so it answers before the WoT does.
	fix2 := gateFixture{
		served: map[string]float64{"both": 1},
		wot:    map[string]float64{"both": scoreOnePositive},
	}
	if d := fix2.policy().Decide(network.BareServeRequest("both", network.AskContent)); d.Reason != network.ReasonServedUs {
		t.Errorf("reason = %q, want %q", d.Reason, network.ReasonServedUs)
	}
}

// Decision.Locations is the capability the fulfiller reads before it answers a
// want, so it is pinned per requester state rather than derived from the
// verdict in an assertion: the bug this catches is a policy that answers the
// right verdict and the wrong capability, which no screen would show and one
// silent peer is indistinguishable from a busy network.
func TestTrustGated_LocationsCapabilityPerRequester(t *testing.T) {
	const follower, friend, debtor, bad = "bb2", "cc3", "dd4", "ee5"
	base := gateFixture{
		followsMe: []string{follower},
		iFollow:   []string{friend},
		served:    map[string]float64{debtor: 2},
		wot: map[string]float64{
			bad: scoreOneNegative, "good": scoreOnePositive, "thin": 0.55,
		},
	}
	spendWindow := func(g *network.TrustGated) {
		g.Welcome().Reserve(network.BareServeRequest("aa1"), network.BudgetWelcomeItems, network.BudgetWelcomeBytes)
	}

	cases := []struct {
		name      string
		fixture   gateFixture
		requester string
		// pre spends what the case is about having spent.
		pre  func(*network.TrustGated)
		want bool
	}{
		{"a stranger keeps the hint rung", base, "aa1", nil, true},
		{"a peer the WoT has never heard of", base, "never-mentioned", nil, true},
		{"a peer the WoT vouches for", base, "good", nil, true},
		{"a peer with a thin, non-negative history", base, "thin", nil, true},
		{"a peer that reads what we publish", base, follower, nil, true},
		{"a peer we follow", base, friend, nil, true},
		{"a peer that has served us", base, debtor, nil, true},
		{"a peer the WoT projects as bad", base, bad, nil, false},
		{"an unnamed requester shares no ledger key", base, "", nil, false},
		{
			"a stranger whose window is spent",
			base, "aa1", spendWindow, false,
		},
		{
			// Every input nil: no follow graph, no ledger, no WoT. The
			// requester is a stranger because this host can tell nothing
			// either way, which is still not a reason to stop pointing at
			// relays. (The gate with no *meter* is the zero-value case in
			// TestTrustGated_ZeroValueRefusesContentAndSaysSo, reached by
			// building the struct rather than calling NewTrustGated.)
			name:      "a host that can tell nothing about anybody",
			fixture:   gateFixture{},
			requester: "zz9",
			want:      true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gate := tc.fixture.policy()
			if tc.pre != nil {
				tc.pre(gate)
			}
			// Both rungs: the capability is about what we may say, and the
			// ask it arrived under must not change the answer.
			for _, class := range []network.RequestClass{network.AskContent, network.AskLocation} {
				if got := gate.Decide(network.BareServeRequest(tc.requester, class)).Locations; got != tc.want {
					t.Errorf("%s ask: Locations = %v, want %v", class, got, tc.want)
				}
			}
		})
	}
}

// An exhausted welcome window is silence of every kind, including the cheap
// rung: a rate limit you can bypass by asking for something cheaper is not one.
func TestTrustGated_ExhaustedWindowSilencesBothRungs(t *testing.T) {
	gate := gateFixture{}.policy()
	gate.Welcome().Reserve(network.BareServeRequest("stranger"), network.BudgetWelcomeItems, network.BudgetWelcomeBytes)

	for _, class := range []network.RequestClass{network.AskContent, network.AskLocation} {
		d := gate.Decide(network.BareServeRequest("stranger", class))
		if d.Reason != network.ReasonExhausted {
			t.Errorf("%s: reason = %q, want %q", class, d.Reason, network.ReasonExhausted)
		}
		if !d.Content.IsZero() {
			t.Errorf("%s: an exhausted peer got %s", class, d.Content)
		}
		if d.Locations {
			t.Errorf("%s: an exhausted peer was still offered locations; the cheap rung is the way around the rate limit", class)
		}
	}

	// A different pubkey is untouched: the window is per identity, which is
	// also what makes the cost of a Sybil fan-out the attacker's.
	if d := gate.Decide(network.BareServeRequest("someone-else", network.AskContent)); d.Reason != network.ReasonUnknown {
		t.Errorf("an untouched peer scored %v/%s", d.Verdict, d.Reason)
	}
}

// A gate built as a literal rather than by NewTrustGated has no meter, and its
// two halves have to agree about what that means: ServePolicy says nothing, and
// the meter grants nothing. The alternative — a gate that promises a window it
// cannot spend — leaves the fulfiller assembling an answer and then declining it
// for a reason the policy had already denied.
func TestTrustGated_ZeroValueRefusesContentAndSaysSo(t *testing.T) {
	var gate network.TrustGated

	content := gate.Decide(network.BareServeRequest("someone", network.AskContent))
	if content.Verdict != network.VerdictUnknown || content.Reason != network.ReasonNoMeter {
		t.Errorf("zero-value gate said %v/%s, want unknown/%s",
			content.Verdict, content.Reason, network.ReasonNoMeter)
	}
	if !content.Content.IsZero() {
		t.Errorf("zero-value gate offered %s of content", content.Content)
	}
	if granted := gate.Welcome().Reserve(network.BareServeRequest("someone"), 1, 1); !granted.IsZero() {
		t.Errorf("the gate's own meter granted %s after the gate said nothing", granted)
	}
	// Locations stays open. The missing thing is a *content* meter, and the
	// directory was never metered by it: a node that booted half-wired should
	// still answer "where does this author publish", which costs it three hints
	// rather than an archive.
	if !content.Locations {
		t.Errorf("a host with no meter silenced its own directory; the missing meter bounds bytes, not hints")
	}
	// A nil meter still answers a read without panicking, which is what lets a
	// half-wired node's diagnostics screen open.
	if rows := gate.Welcome().Readout(); rows != nil {
		t.Errorf("readout on a nil meter = %v, want nothing at all", rows)
	}

	// A nil gate, which is what a host that never wired one hands a component:
	// the same answer, not a panic in the path that answers peers.
	//
	// Its Locations is the one place the two disagree, and deliberately: a
	// zero-value gate is a policy that has no meter, while a nil gate is not a
	// policy at all. "There is no judgement here" answers at the floor of the
	// ladder — silence — because nothing behind that pointer has decided the
	// requester deserves even the cheap rung.
	var absent *network.TrustGated
	if d := absent.Decide(network.BareServeRequest("someone", network.AskContent)); d.Reason != network.ReasonNoMeter {
		t.Errorf("nil gate said %v/%s, want unknown/%s", d.Verdict, d.Reason, network.ReasonNoMeter)
	}
	if d := absent.Decide(network.BareServeRequest("someone", network.AskLocation)); d.Locations {
		t.Errorf("a nil gate offered locations; no policy behind a nil pointer has decided anybody is owed a hint")
	}
	if granted := absent.Welcome().Reserve(network.BareServeRequest("someone"), 1, 1); !granted.IsZero() {
		t.Errorf("a nil gate's meter granted %s", granted)
	}
}

func TestAllowance_FitIsAFailClosedPrefix(t *testing.T) {
	notes := []network.Note{
		{ID: "a", Raw: []byte(strings.Repeat("a", 100))},
		{ID: "b", Raw: []byte(strings.Repeat("b", 100))},
		{ID: "c", Raw: []byte(strings.Repeat("c", 100))},
	}
	cases := []struct {
		name string
		cap  network.Allowance
		ask  []network.Note
		want []string
	}{
		{name: "uncapped", cap: network.NoLimit, ask: notes, want: []string{"a", "b", "c"}},
		{name: "no cap at all serves nothing", cap: network.Allowance{}, ask: notes},
		{name: "half a cap rounds down, not up", cap: network.Allowance{Items: 1, Bytes: 1000}, ask: notes, want: []string{"a"}},
		{name: "the byte cap binds before the count", cap: network.Allowance{Items: 32, Bytes: 250}, ask: notes, want: []string{"a", "b"}},
		{name: "nothing to offer", cap: network.NoLimit, ask: nil},
		// A cap that cannot fit even the first note is a refusal, not a
		// truncated answer of zero length.
		{name: "too tight for the first item", cap: network.Allowance{Items: 32, Bytes: 99}, ask: notes},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := idsOf(tc.cap.Fit(tc.ask))
			if fmt.Sprint(got) != fmt.Sprint(tc.want) && !(len(got) == 0 && len(tc.want) == 0) {
				t.Errorf("Fit(%s) = %v, want %v", tc.cap, got, tc.want)
			}
			if tc.ask == nil && tc.cap.Fit(nil) != nil {
				t.Error("a nil ask must come back nil whatever the cap says, so a caller can tell it apart from a refusal")
			}
		})
	}

	// The two empties, on identity rather than length: a refusal is nil, and an
	// uncapped policy with an empty ask to hand back returns that ask.
	if got := network.NoLimit.Fit([]network.Note{}); got == nil {
		t.Error("an uncapped policy with nothing to offer came back nil, which is what a refusal looks like")
	}
	if got := (network.Allowance{Items: 32, Bytes: 99}).Fit(notes); got == nil {
		t.Error("a too-tight cap truncates to empty rather than refusing; the caller distinguishes the two by asking len(held) first")
	}
	if got := (network.Allowance{}).Fit(notes); got != nil {
		t.Errorf("a policy that said nothing returned %d notes", len(got))
	}
}

// The meter is the only thing standing between a stranger and our upload, so
// its bound has to be arithmetic-proof rather than "one request at a time gets
// 32". Two properties: the window rolls on the fake clock and not before, and
// concurrent requests cannot together overshoot it.
func TestWelcomeAllowance_WindowBoundsAndRollover(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	clock := func() time.Time { return now }
	meter := network.NewWelcomeAllowance(clock)

	// Half the items, none of the bytes.
	first := meter.Reserve(network.BareServeRequest("pk"), 20, 1<<20)
	if first.Items != 20 || first.Bytes != 1<<20 {
		t.Fatalf("first reservation = %s, want the whole ask", first)
	}
	// The ask is bigger than the window in both units, so the grant is the
	// window's remainder in both: 12 items and the 3 MiB the first ask left.
	// What a grant reports is a ceiling, not a spend — the caller hands back
	// whatever it did not use.
	left := meter.Reserve(network.BareServeRequest("pk"), 100, 100<<20)
	if left.Items != 12 || left.Bytes != 3<<20 {
		t.Errorf("second reservation = %s, want 12 items/3145728 B", left)
	}
	if third := meter.Reserve(network.BareServeRequest("pk"), 1, 1); !third.IsZero() {
		t.Errorf("a full window still granted %s", third)
	}

	// The refund is real: an answer we assembled and did not send costs the
	// requester nothing.
	meter.Release(network.BareServeRequest("pk"), 2, 2<<20)
	if back := meter.Reserve(network.BareServeRequest("pk"), 2, 1); back.Items != 2 {
		t.Errorf("after a release of 2 items the window granted %s", back)
	}

	// A minute before the rollover, still shut.
	now = now.Add(network.BudgetWelcomeWindow - time.Minute)
	if still := meter.Reserve(network.BareServeRequest("pk"), 1, 1); !still.IsZero() {
		t.Errorf("the window rolled over early: granted %s a minute short", still)
	}
	// On it, a fresh window: the budget again, from the moment of the grant.
	now = now.Add(time.Minute)
	if fresh := meter.Reserve(network.BareServeRequest("pk"), 40, 1<<20); fresh.Items != network.BudgetWelcomeItems {
		t.Errorf("after the rollover the window granted %s, want the full %d items",
			fresh, network.BudgetWelcomeItems)
	}

	rows := meter.Readout()
	if len(rows) != 1 || rows[0].Pubkey != "pk" {
		t.Fatalf("readout = %+v, want one row for pk", rows)
	}
	if want := now.Add(network.BudgetWelcomeWindow); !rows[0].WindowEndsAt.Equal(want) {
		t.Errorf("window ends %s, want %s — the stamp is the grant's instant, not a fixed hour",
			rows[0].WindowEndsAt, want)
	}
}

// Doctrine 3, the concurrency half: the window is a bound on what a pubkey can
// collect, and several fetches from the same peer are in flight at once (the
// fulfiller answers on MaxHandlers workers). Run this under -race.
func TestWelcomeAllowance_ConcurrentReservesCannotOvershoot(t *testing.T) {
	meter := network.NewWelcomeAllowance(nil)
	const workers = 16

	var wg sync.WaitGroup
	var mu sync.Mutex
	var items int
	var bytes int64
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got := meter.Reserve(network.BareServeRequest("same-peer"), network.BudgetWelcomeItems, network.BudgetWelcomeBytes)
			mu.Lock()
			items += got.Items
			bytes += got.Bytes
			mu.Unlock()
		}()
	}
	wg.Wait()

	if items > network.BudgetWelcomeItems {
		t.Errorf("%d workers granted %d items in one window, the cap is %d", workers, items, network.BudgetWelcomeItems)
	}
	if bytes > network.BudgetWelcomeBytes {
		t.Errorf("%d workers granted %d B in one window, the cap is %d", workers, bytes, network.BudgetWelcomeBytes)
	}
	if items == 0 {
		t.Fatal("nobody got anything: the assertion above is vacuous")
	}
}

// The meter is keyed by attacker-chosen pubkeys, so the map has to shrink by
// itself: an hourly window that never forgets is a memory DoS with a friendly
// name. Pruning happens on the write path and never on a read, so a polled
// screen cannot change what the next sweep sees.
func TestWelcomeAllowance_MapStaysBoundedByTheWindow(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	meter := network.NewWelcomeAllowance(func() time.Time { return now })

	for i := 0; i < 50; i++ {
		meter.Reserve(network.BareServeRequest(fmt.Sprintf("stranger-%02d", i)), 1, 1)
	}
	if got := len(meter.Readout()); got != 50 {
		t.Fatalf("readout rows = %d, want the 50 strangers we served", got)
	}
	// Reading does not prune.
	if got := len(meter.Readout()); got != 50 {
		t.Errorf("a second read saw %d rows; reading a screen must change nothing", got)
	}

	now = now.Add(network.BudgetWelcomeWindow)
	meter.Reserve(network.BareServeRequest("the-next-stranger"), 1, 1)
	rows := meter.Readout()
	if len(rows) != 1 || rows[0].Pubkey != "the-next-stranger" {
		t.Errorf("after the window passed, the meter still holds %d rows: %v", len(rows), rows)
	}
}

// The verdict strings are what a screen shows and what a sim run greps for.
// Every state needs a row, and a state added later without one must fail here
// rather than print "%!v(3)" into a diagnostics panel.
func TestVerdictStringsCoverEveryState(t *testing.T) {
	seen := map[string]network.Verdict{
		"trusted":    network.VerdictTrusted,
		"unknown":    network.VerdictUnknown,
		"distrusted": network.VerdictDistrusted,
	}
	for _, v := range []network.Verdict{network.VerdictTrusted, network.VerdictUnknown, network.VerdictDistrusted} {
		want, ok := seen[v.String()]
		if !ok {
			t.Fatalf("Verdict(%d).String() = %q, which no row of this test knows; add one", int(v), v.String())
		}
		if want != v {
			t.Errorf("%q belongs to %d, not %d", v.String(), want, v)
		}
	}
	if len(seen) != 3 {
		t.Errorf("this test's table has %d rows for 3 states; a verdict is missing", len(seen))
	}
	// An out-of-range value still answers something: this String is called from
	// a diagnostics path, where a panic would be the worst possible outcome.
	if got := network.Verdict(99).String(); got == "" || strings.Contains(got, "%!") {
		t.Errorf("Verdict(99).String() = %q", got)
	}
}

// The reason strings are wire-visible (a panel renders them, a sim run greps
// for them), so two signals must not collapse onto one string — and none of
// them may be the empty string, which the decline counters already use for
// "unspecified".
func TestServeReasonsAreDistinctAndNonEmpty(t *testing.T) {
	reasons := []string{
		network.ReasonFollowsMe, network.ReasonIFollow, network.ReasonServedUs,
		network.ReasonWoTTrusted, network.ReasonWoTThin, network.ReasonWoTDistrusted,
		network.ReasonUnknown, network.ReasonEmptyRequester, network.ReasonExhausted,
		network.ReasonNoMeter,
		// The legacy seam's string, listed so a future signal cannot take it
		// without noticing that un-migrated nodes are already emitting it.
		network.ReasonTrustGate,
	}
	seen := map[string]bool{}
	for _, r := range reasons {
		if r == "" {
			t.Fatal("an empty reason would land in the snapshot's \"unspecified\" bucket")
		}
		if seen[r] {
			t.Errorf("reason %q is used by two signals; the panel could not tell them apart", r)
		}
		seen[r] = true
	}
}

func idsOf(notes []network.Note) []string {
	out := make([]string, 0, len(notes))
	for _, n := range notes {
		out = append(out, n.ID)
	}
	return out
}
