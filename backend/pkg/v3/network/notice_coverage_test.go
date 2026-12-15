package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// noticeTrustFixture is the covered-set gate's stand-in: a controllable
// clock for presence freshness and a pubkey→score reader for the
// fn:notifications axis the composition root will adapt.
type noticeTrustFixture struct {
	view  *NetworkView
	now   time.Time
	trust map[string]float64
}

func newNoticeTrustFixture(t *testing.T) *noticeTrustFixture {
	t.Helper()
	f := &noticeTrustFixture{
		view:  NewNetworkView(),
		now:   time.Unix(1_800_000_000, 0),
		trust: make(map[string]float64),
	}
	f.view.now = func() time.Time { return f.now }
	f.view.SetNoticeTrustReader(func(pk string) float64 { return f.trust[pk] })
	return f
}

func (f *noticeTrustFixture) seedClaimant(t *testing.T, claimant, outboxRelay string) {
	t.Helper()
	f.view.SetRelayList(claimant, []Relay{relayA(outboxRelay, RelayOutbox)})
	f.trust[claimant] = ServingTrustLine // exactly at the adoption gate
	require.True(t, f.view.RecordPresence(Presence{From: claimant, Relays: []string{outboxRelay}}),
		"fixture presence must record (budget is fresh)")
	require.True(t, f.view.RecordForwarderClaim(ForwarderClaim{
		From: claimant, SubjectType: ClaimSubjectAuthor, SubjectID: "pk-author",
	}), "fixture claim must record")
}

func TestNoticeCoverage_TwoFreshTrustedClaimsCoverAnAuthor(t *testing.T) {
	f := newNoticeTrustFixture(t)
	f.view.SetRelayList("pk-author", []Relay{
		relayA("r-author", RelayOutbox),
	})
	f.seedClaimant(t, "fwd-a", "r-author")
	f.seedClaimant(t, "fwd-b", "r-author")

	coverage := f.view.NoticeCoverage(f.now)
	subject := NoticeSubject{Type: ClaimSubjectAuthor, ID: "pk-author"}
	require.Contains(t, coverage, subject, "two fresh trusted claims with a passing cross-check cover the author")
	assert.Equal(t, []string{"r-author", "r-author"}, relayIDsOf(coverage[subject]),
		"the notice leg dials both claimants' outbox relays")

	authors := f.view.NoticeCoveredAuthors(f.now)
	assert.Contains(t, authors, "pk-author")
	assert.Empty(t, f.view.NoticeCoveredTags(f.now))
	assert.Empty(t, f.view.NoticeCoveredThreads(f.now))
}

func TestNoticeCoverage_K2MeansTwo(t *testing.T) {
	f := newNoticeTrustFixture(t)
	f.view.SetRelayList("pk-author", []Relay{relayA("r-author", RelayOutbox)})
	f.seedClaimant(t, "fwd-a", "r-author")

	assert.NotContains(t, f.view.NoticeCoverage(f.now),
		(NoticeSubject{Type: ClaimSubjectAuthor, ID: "pk-author"}),
		"one forwarder is no coverage — the second is the redundancy the plan trims against")
}

func TestNoticeCoverage_StalePresenceAgesClaimsOut(t *testing.T) {
	f := newNoticeTrustFixture(t)
	f.view.SetRelayList("pk-author", []Relay{relayA("r-author", RelayOutbox)})
	f.seedClaimant(t, "fwd-a", "r-author")
	f.seedClaimant(t, "fwd-b", "r-author")
	subject := NoticeSubject{Type: ClaimSubjectAuthor, ID: "pk-author"}
	require.Contains(t, f.view.NoticeCoverage(f.now), subject)

	// past the freshness window: presence editions are gone, and the
	// claims borrow their liveness from presence, so coverage closes
	// without any retraction or reaper
	f.now = f.now.Add(PresenceFreshnessWindow + time.Minute)
	assert.NotContains(t, f.view.NoticeCoverage(f.now), subject)
	assert.Empty(t, f.view.NoticeCoveredAuthors(f.now))
}

func TestNoticeCoverage_TrustGateFailsClosed(t *testing.T) {
	f := newNoticeTrustFixture(t)
	f.view.SetRelayList("pk-author", []Relay{relayA("r-author", RelayOutbox)})
	f.seedClaimant(t, "fwd-a", "r-author")
	f.seedClaimant(t, "fwd-b", "r-author")

	f.trust["fwd-b"] = ServingTrustLine - 0.01
	assert.NotContains(t, f.view.NoticeCoverage(f.now),
		(NoticeSubject{Type: ClaimSubjectAuthor, ID: "pk-author"}),
		"a claimant below the adoption gate does not count toward coverage")

	// no reader at all: nothing is ever adoptable
	b2 := &noticeTrustFixture{view: NewNetworkView(), now: f.now, trust: map[string]float64{}}
	b2.view.now = func() time.Time { return b2.now }
	// fixture installs no reader — fail-closed
	b2.view.SetRelayList("pk-author", []Relay{relayA("r-author", RelayOutbox)})
	b2.seedClaimant(t, "fwd-a", "r-author")
	b2.seedClaimant(t, "fwd-b", "r-author")
	assert.Empty(t, b2.view.NoticeCoverage(b2.now),
		"nil trust reader is fail-closed: no verdicts, no coverage")
}

func TestNoticeCoverage_PresenceCrossCheck(t *testing.T) {
	f := newNoticeTrustFixture(t)
	f.view.SetRelayList("pk-author", []Relay{relayA("r-author", RelayOutbox)})
	// both claimants claim the author but hold relays that never see
	// the author's outbox — the cross-check fails them both
	f.view.SetRelayList("fwd-a", []Relay{relayA("r-elsewhere", RelayOutbox)})
	f.view.SetRelayList("fwd-b", []Relay{relayA("r-elsewhere", RelayOutbox)})
	for _, claimant := range []string{"fwd-a", "fwd-b"} {
		f.trust[claimant] = ServingTrustLine
		require.True(t, f.view.RecordPresence(Presence{From: claimant, Relays: []string{"r-elsewhere"}}))
		require.True(t, f.view.RecordForwarderClaim(ForwarderClaim{
			From: claimant, SubjectType: ClaimSubjectAuthor, SubjectID: "pk-author",
		}))
	}
	assert.Empty(t, f.view.NoticeCoverage(f.now),
		"a claimant connected nowhere near the subject's outbox cannot forward what it cannot see")

	// thread subjects skip the cross-check on purpose
	for _, claimant := range []string{"fwd-a", "fwd-b"} {
		require.True(t, f.view.RecordForwarderClaim(ForwarderClaim{
			From: claimant, SubjectType: ClaimSubjectThread, SubjectID: "root-1",
		}))
	}
	assert.Contains(t, f.view.NoticeCoverage(f.now),
		(NoticeSubject{Type: ClaimSubjectThread, ID: "root-1"}),
		"thread participants ingest replies through the thread's own relays — no single set to cross-check")
}

func TestNoticeCoverage_TagCrossCheckResolvesViaActivityAndSignals(t *testing.T) {
	f := newNoticeTrustFixture(t)
	// the tag's outbox evidence: observed activity on r-tag, adopted
	// signal on r-signal
	f.view.RecordTagActivity("mycology", "r-tag")
	f.view.SetDiscoveredRelays("mycology", []Relay{relayA("r-signal", RelayOutbox)})

	seed := func(claimant, relay string) {
		f.view.SetRelayList(claimant, []Relay{relayA(relay, RelayOutbox)})
		f.trust[claimant] = ServingTrustLine
		require.True(t, f.view.RecordPresence(Presence{From: claimant, Relays: []string{relay}}))
		require.True(t, f.view.RecordForwarderClaim(ForwarderClaim{
			From: claimant, SubjectType: ClaimSubjectTag, SubjectID: "mycology",
		}))
	}
	seed("fwd-a", "r-tag")
	seed("fwd-b", "r-signal")
	coverage := f.view.NoticeCoverage(f.now)
	subject := NoticeSubject{Type: ClaimSubjectTag, ID: "mycology"}
	require.Contains(t, coverage, subject,
		"claimants holding either activity-evidenced or signal-adopted tag relays pass the cross-check")
	assert.ElementsMatch(t, []string{"r-tag", "r-signal"}, relayIDsOf(coverage[subject]))
}

func TestNoticeCoverage_RetractionRemovesClaimant(t *testing.T) {
	f := newNoticeTrustFixture(t)
	f.view.SetRelayList("pk-author", []Relay{relayA("r-author", RelayOutbox)})
	f.seedClaimant(t, "fwd-a", "r-author")
	f.seedClaimant(t, "fwd-b", "r-author")
	subject := NoticeSubject{Type: ClaimSubjectAuthor, ID: "pk-author"}
	require.Contains(t, f.view.NoticeCoverage(f.now), subject)

	require.True(t, f.view.RecordForwarderClaim(ForwarderClaim{
		From: "fwd-a", SubjectType: ClaimSubjectAuthor, SubjectID: "pk-author", Retracted: true,
	}))
	assert.NotContains(t, f.view.NoticeCoverage(f.now), subject,
		"the retracted edition supersedes the claimant's live claim; one claimant remains, coverage closes")
}

func TestNoticeCoverage_PresenceEmissionBudgetGatesFlood(t *testing.T) {
	f := newNoticeTrustFixture(t)
	for range EmissionBudgetPresence {
		require.True(t, f.view.RecordPresence(Presence{From: "flood", Relays: []string{"wss://r"}}),
			"the budget admits honest-cadence presence within the window")
	}
	assert.False(t, f.view.RecordPresence(Presence{From: "flood", Relays: []string{"wss://r"}}),
		"beyond the window's budget the flood is refused")
}

// relayIDsOf projects a relay slice to IDs for assertions.
func relayIDsOf(relays []Relay) []string {
	ids := make([]string, 0, len(relays))
	for _, r := range relays {
		ids = append(ids, r.ID)
	}
	return ids
}

// ─── ticket 12: the ack-backed half of the gate ─────────────────────────────

// ackSubject is the author subject the ack tests share.
func ackSubject() NoticeSubject {
	return NoticeSubject{Type: ClaimSubjectAuthor, ID: "pk-author"}
}

// seedAckClaimant records one ack-backed claimant: trust at the line, an
// outbox relay list (the kind-10002 the subscriber's view learned — the
// notice REQ leg dials claimant outboxes), and the ack. Deliberately NO
// presence and NO claim: the ack is the whole qualification.
func (f *noticeTrustFixture) seedAckClaimant(t *testing.T, claimant string) {
	t.Helper()
	f.view.SetRelayList(claimant, []Relay{relayA("r-author", RelayOutbox)})
	f.trust[claimant] = ServingTrustLine
	f.view.RecordNoticeAck(ackSubject(), claimant, f.now)
}

func TestNoticeCoverage_AckBackedClaimantQualifiesWithoutPresence(t *testing.T) {
	f := newNoticeTrustFixture(t)
	f.view.SetRelayList("pk-author", []Relay{relayA("r-author", RelayOutbox)})
	// The wire-claim claimant: presence, cross-check, claim — the whole
	// anchor chain.
	f.seedClaimant(t, "fwd-a", "r-author")
	// The ack-backed claimant: NO presence edition, NO claim — the
	// subscriber demand-picked it and the ack says so.
	f.seedAckClaimant(t, "fwd-b")

	subject := ackSubject()
	assert.Contains(t, f.view.NoticeCoverage(f.now), subject,
		"one wire-claim claimant plus one ack-backed claimant is the K=2 redundancy")
	assert.Equal(t, []string{"fwd-a", "fwd-b"}, f.view.NoticeClaimants(f.now)[subject],
		"the merged set keeps the wire-claim claimant first (it delivered), pubkey determinism otherwise")
}

func TestNoticeCoverage_UntrustedAckDoesNotQualify(t *testing.T) {
	f := newNoticeTrustFixture(t)
	f.trust["fwd-b"] = ServingTrustLine - 0.01
	f.view.SetRelayList("fwd-b", []Relay{relayA("r-author", RelayOutbox)})
	f.view.RecordNoticeAck(ackSubject(), "fwd-b", f.now)
	f.seedAckClaimant(t, "fwd-c")

	assert.NotContains(t, f.view.NoticeCoverage(f.now), ackSubject(),
		"one trusted ack is one claimant, not coverage — and an untrusted ack counts for nothing")
	assert.Empty(t, f.view.NoticeClaimants(f.now)[ackSubject()],
		"the subject is not covered at all: one trusted claimant is short of K, the untrusted one absent")
}

func TestNoticeCoverage_AckAgesOutWithoutReack(t *testing.T) {
	f := newNoticeTrustFixture(t)
	f.seedAckClaimant(t, "fwd-a")
	f.seedAckClaimant(t, "fwd-b")
	require.Contains(t, f.view.NoticeCoverage(f.now), ackSubject())

	// No re-ack and no presence: the ack's own receipt time is the
	// freshness anchor, and one window later the record is gone.
	f.now = f.now.Add(PresenceFreshnessWindow + time.Minute)
	assert.NotContains(t, f.view.NoticeCoverage(f.now), ackSubject(),
		"the ack-backed record ages out with the family's one freshness clock")
}

func TestNoticeCoverage_AckFreshnessIsReceiptTimeOnly(t *testing.T) {
	f := newNoticeTrustFixture(t)
	f.trust["fwd-a"] = ServingTrustLine
	f.view.SetRelayList("fwd-a", []Relay{relayA("r-author", RelayOutbox)})
	base := f.now
	f.view.RecordNoticeAck(ackSubject(), "fwd-a", base)
	// The claimant's presence flows at the family's cadence while the
	// ack sits still — the ack-backed claimant stays qualified: the
	// subscriber's own receipt is the evidence, not the subscriber's
	// view of the claimant's presence (the control plan may have dropped
	// the claimant's hub; the ack arrived through the p-tag route).
	require.True(t, f.view.RecordPresence(Presence{From: "fwd-a", Relays: []string{"wss://r-author"}}),
		"fixture presence must record (budget is fresh)")
	f.now = base.Add(PresenceFreshnessWindow * 9 / 10)
	require.True(t, f.view.RecordPresence(Presence{From: "fwd-a", Relays: []string{"wss://r-author"}}),
		"the republished edition must record")
	// One window past the ack's receipt: the renegotiation publishes a
	// fresh want → the claimant re-acks → the ack freshness refreshes.
	// The re-ack is the mechanism that keeps the ack-backed claimant
	// qualified across windows — the subscriber's own receipt, refreshed
	// by the negotiation loop's own rotation.
	f.now = base.Add(PresenceFreshnessWindow + PresenceFreshnessWindow/5)
	f.view.RecordNoticeAck(ackSubject(), "fwd-a", f.now)
	// A second ack-backed claimant keeps the pair covered while the
	// first rides its refreshed ack receipt.
	f.seedAckClaimant(t, "fwd-b")
	assert.Contains(t, f.view.NoticeCoverage(f.now), ackSubject(),
		"the renegotiation's re-ack refreshes the freshness — the claimant stays qualified")
}

func TestNoticeCoverage_AckRefreshDoesNotForceReplan(t *testing.T) {
	f := newNoticeTrustFixture(t)
	f.trust["fwd-a"] = ServingTrustLine
	changes := make(chan struct{}, 8)
	f.view.SetOnNoticeAcksChanged(func() { changes <- struct{}{} })
	base := f.now
	subject := ackSubject()

	f.view.RecordNoticeAck(subject, "fwd-a", base)
	require.Eventually(t, func() bool { return len(changes) == 1 }, time.Second, 5*time.Millisecond,
		"a new claimant replans the notice leg")

	f.view.RecordNoticeAck(subject, "fwd-a", base)
	f.view.RecordNoticeAck(subject, "fwd-a", base.Add(time.Second))
	f.view.RecordNoticeAck(subject, "fwd-a", base.Add(-time.Second))
	assert.Never(t, func() bool { return len(changes) > 1 }, 100*time.Millisecond, 5*time.Millisecond,
		"duplicate, routine-refresh and stale editions do not tear down the live notice leg")
	ages := f.view.NoticeAckAges(subject, base.Add(2*time.Second))
	assert.Equal(t, time.Second, ages["fwd-a"], "the late older edition cannot regress freshness")

	f.now = base.Add(AckFreshnessWindow + time.Second)
	f.view.RecordNoticeAck(subject, "fwd-a", f.now)
	require.Eventually(t, func() bool { return len(changes) == 2 }, time.Second, 5*time.Millisecond,
		"a re-ack that revives expired evidence does replan")
}

func TestNoticeCoverage_DeliveryCountOrdersSeedsFirst(t *testing.T) {
	f := newNoticeTrustFixture(t)
	f.seedAckClaimant(t, "fwd-seed")
	f.seedAckClaimant(t, "fwd-leech")
	// The viewer actually got served by fwd-seed; the leech delivered
	// nothing. Pubkey order alone would put the leech first.
	f.view.RecordNoticeDelivery("fwd-seed")
	f.view.RecordNoticeDelivery("fwd-seed")

	claimants := f.view.NoticeClaimants(f.now)[ackSubject()]
	require.Len(t, claimants, 2)
	assert.Equal(t, "fwd-seed", claimants[0],
		"the co-deliverer sorts first — the seeds serve first, the leeches last")
	assert.Equal(t, "fwd-leech", claimants[1])

	// The counter rides the claim set: a pubkey that lost its last
	// evidence keeps no counter. The prune runs on the gate's own reads,
	// so read the gate first.
	f.now = f.now.Add(PresenceFreshnessWindow + time.Minute)
	assert.NotContains(t, f.view.NoticeCoverage(f.now), ackSubject(),
		"the aged-out acks closed the covered set")
	assert.Equal(t, 0, f.view.NoticeDeliveryCount("fwd-seed"),
		"the aged-out claimant's counter is pruned with its evidence")
}

func TestNoticeCoverage_TrustPenaltyExpiresHysteresisUnderPolling(t *testing.T) {
	f := newNoticeTrustFixture(t)
	f.view.SetRelayList("pk-author", []Relay{relayA("r-author", RelayOutbox)})
	f.seedClaimant(t, "fwd-a", "r-author")
	f.seedClaimant(t, "fwd-b", "r-author")
	subject := NoticeSubject{Type: ClaimSubjectAuthor, ID: "pk-author"}
	require.Len(t, f.view.NoticeClaimants(f.now)[subject], 2)

	f.trust["fwd-b"] = ServingTrustLine - 0.01
	step := RenegotiationWindow / 4
	for elapsed := step; elapsed <= 2*RenegotiationWindow; elapsed += step {
		f.now = f.now.Add(step)
		got := f.view.NoticeClaimants(f.now)[subject]
		if elapsed < RenegotiationWindow {
			require.Len(t, got, 2, "the last-good set bridges the renegotiation window")
			continue
		}
		require.Empty(t, got,
			"polling the held set must not refresh its grace after a trust penalty")
	}
}

func TestNoticeCoverage_HysteresisHoldsThroughTheDip(t *testing.T) {
	f := newNoticeTrustFixture(t)
	f.view.SetRelayList("pk-author", []Relay{relayA("r-author", RelayOutbox)})
	f.seedClaimant(t, "fwd-a", "r-author")
	f.seedClaimant(t, "fwd-b", "r-author")
	subject := NoticeSubject{Type: ClaimSubjectAuthor, ID: "pk-author"}
	require.Contains(t, f.view.NoticeCoverage(f.now), subject)

	// one claimant's presence blips (a replan-storm gap): the live
	// qualifying count dips to one, but the hysteresis hold keeps the
	// covered set closed through the grace window — the plan must not
	// flap on a timing gap
	f.view.RecordPresence(Presence{From: "fwd-b", Relays: []string{"wss://nowhere"}})
	assert.Contains(t, f.view.NoticeCoverage(f.now), subject,
		"the hold bridges a presence blip within the grace window")

	// past the window the set opens honestly (the renegotiation decides)
	f.now = f.now.Add(RenegotiationWindow + time.Minute)
	assert.NotContains(t, f.view.NoticeCoverage(f.now), subject,
		"past the grace window the set opens and the renegotiation decides")
}
