package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// failoverSetup wires a Failover service over a recordingDialer-backed
// ConnectionManager with a pinned clock, the same shape the ranker's tests
// use: the clock pointer is returned so a test advances it explicitly
// instead of sleeping.
func failoverSetup(t *testing.T) (*Failover, *NetworkView, *ConnectionManager, *recordingDialer, *time.Time) {
	t.Helper()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	dialer := &recordingDialer{transport: TransportWSS}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)

	clock := refNow
	f := NewFailover(mgr, view, "self")
	f.now = func() time.Time { return clock }
	// The view's own clock rides the same test clock: the demotion
	// windows the migration writes are compared against the view's now,
	// and a service whose clock says last month must not have its
	// windows discarded as already expired.
	view.now = func() time.Time { return clock }
	view.SetDialWatcher(f)
	return f, view, mgr, dialer, &clock
}

// peerList seeds one peer's kind:10002 into the view, the way ingest
// does: the list entry carries the relay's claim, the registry the
// address the dialer can resolve.
func seedPeerList(view *NetworkView, peer string, relays ...Relay) {
	view.SetRelayList(peer, relays)
}

func TestFailover_TwoFailuresInsideWindowMarkDegraded(t *testing.T) {
	f, view, _, _, _ := failoverSetup(t)
	kicks := 0
	f.SetKick(func() { kicks++ })

	f.NoteDial("r-dead", assertErr("dial refused"))
	h := view.Health("r-dead")
	assert.False(t, h.Degraded, "one failure is a blip, not a verdict")

	f.NoteDial("r-dead", assertErr("dial refused"))
	h = view.Health("r-dead")
	assert.True(t, h.Degraded, "two failures in the window is the trigger")
	assert.False(t, h.DegradedAt.IsZero())
	assert.Equal(t, 1, kicks, "the kick fires on the transition into degraded, once")

	// A relay that keeps failing does not fire a pass per dial.
	f.NoteDial("r-dead", assertErr("dial refused"))
	assert.Equal(t, 1, kicks, "degradation already reported; further failures stay quiet")
}

func TestFailover_DegradedTransitionReplansStandingSubscriptions(t *testing.T) {
	f, view, _, _, _ := failoverSetup(t)
	replans := 0
	f.SetOnDegraded(func() { replans++ })

	f.NoteDial("r-dead", assertErr("dial refused"))
	f.NoteDial("r-dead", assertErr("dial refused"))
	assert.Equal(t, 1, replans, "the degraded verdict refreshes the standing read plan")
	f.NoteDial("r-dead", assertErr("dial refused"))
	assert.Equal(t, 1, replans, "continued failures do not rebuild the pump per dial")

	view.RecordDial(Endpoint{Relay: Relay{ID: "r-dead"}}, nil)
	f.NoteDial("r-dead", assertErr("dial refused"))
	f.NoteDial("r-dead", assertErr("dial refused"))
	assert.Equal(t, 2, replans, "a fresh degradation after recovery re-plans again")
}

func TestFailover_FailuresOutsideWindowDoNotAccumulate(t *testing.T) {
	f, view, _, _, clock := failoverSetup(t)
	f.NoteDial("r-flaky", assertErr("dial refused"))
	*clock = clock.Add(FailoverFailureWindow + time.Second)
	f.NoteDial("r-flaky", assertErr("dial refused"))
	assert.False(t, view.Health("r-flaky").Degraded,
		"two failures a window apart are two unrelated blips, not a burst")
}

func TestFailover_StreamEndsAreNotDialFailures(t *testing.T) {
	f, view, _, _, _ := failoverSetup(t)
	// A relay whose subscription streams keep closing (the sim's localrelay
	// hubs do it routinely) must not degrade out of every plan: the stream
	// end is liveness's signal with its own ladder, and the connection that
	// carried it dialed fine.
	for i := 0; i < FailoverFailureThreshold+2; i++ {
		f.NoteDial("r-streamy", subStreamEnd)
	}
	assert.False(t, view.Health("r-streamy").Degraded,
		"stream ends are not dial failures, however many close")
}

func TestFailover_SuccessClearsDegradedAndStreak(t *testing.T) {
	f, view, _, _, _ := failoverSetup(t)
	kicks := 0
	f.SetKick(func() { kicks++ })

	f.NoteDial("r-recovering", assertErr("dial refused"))
	f.NoteDial("r-recovering", assertErr("dial refused"))
	assert.True(t, view.Health("r-recovering").Degraded)

	// A successful dial is the disproof: the view's mark clears (via
	// RecordDial, the same path a real success takes) and the streak
	// resets, so the next single failure is a blip again.
	view.RecordDial(Endpoint{Relay: Relay{ID: "r-recovering"}}, nil)
	assert.False(t, view.Health("r-recovering").Degraded,
		"a working dial is the disproof of the degraded verdict")
	f.NoteDial("r-recovering", assertErr("dial refused"))
	assert.False(t, view.Health("r-recovering").Degraded,
		"one failure after recovery is not a second degradation")
	assert.Equal(t, 1, kicks, "no second transition, no second kick")

	// And the transition record re-arms: a second burst after recovery is
	// its own degradation with its own kick, not a swallowed repeat.
	f.NoteDial("r-recovering", assertErr("dial refused"))
	assert.True(t, view.Health("r-recovering").Degraded,
		"the second burst after recovery degrades again")
	assert.Equal(t, 2, kicks, "each transition into degraded kicks once")
}

func TestFailover_ProbeDialsUnconnectedPeerRoutes(t *testing.T) {
	f, view, mgr, dialer, _ := failoverSetup(t)
	seedPeerList(view, "alice", relayA("r-fresh", RelayOutbox))
	seedPeerList(view, "bob", relayA("r-busy", RelayOutbox), relayA("r-off", RelayOutbox))

	// Connected, user-disabled and degraded relays are what the probe is
	// NOT for: r-busy is already carried, r-off is the user's verdict,
	// r-dead is what we are failing over FROM.
	require.NoError(t, mgr.Connect(relayA("r-busy", RelayOutbox)))
	view.SetUserDisabled("r-off", true)
	view.SetDegraded("r-dead", true)
	seedPeerList(view, "carol", relayA("r-dead", RelayOutbox))

	// The dialer keeps every conn it ever handed out, so the assertion is
	// on what the PROBE added, not on the setup connect's record.
	before := make(map[string]bool, len(dialer.conns))
	for addr := range dialer.conns {
		before[addr] = true
	}

	f.probe()

	dialed := map[string]bool{}
	for addr := range dialer.conns {
		if !before[addr] {
			dialed[addr] = true
		}
	}
	assert.True(t, dialed["wss://r-fresh"], "an unconnected learned route is exactly what the probe dials")
	assert.False(t, dialed["wss://r-busy"], "a connected relay needs no probe")
	assert.False(t, dialed["wss://r-off"], "the user's off-verdict outranks the probe")
	assert.False(t, dialed["wss://r-dead"], "a degraded relay is the failure source, not a probe target")
}

func TestFailover_ProbeCapsAtBudget(t *testing.T) {
	f, view, _, dialer, _ := failoverSetup(t)
	var peers []Relay
	for i := 0; i < BudgetFailoverProbeCandidates+3; i++ {
		peers = append(peers, relayA("r-probe-"+string(rune('a'+i)), RelayOutbox))
	}
	seedPeerList(view, "peer", peers...)

	f.probe()
	assert.Len(t, dialer.conns, BudgetFailoverProbeCandidates,
		"one pass dials at most the budget, the next minute probes the rest")
}

func TestFailover_FallbackLadderPrefersPeerListsThenTopicThenBootstrap(t *testing.T) {
	f, view, _, _, _ := failoverSetup(t)
	seedPeerList(view, "alice", relayA("r-peer", RelayOutbox))
	view.RecordTagActivity("go", "r-topic")
	view.SetDiscoveredRelays("go", []Relay{relayA("r-topic", RelayOutbox)})

	// Peer list first: the strongest learned evidence leads the ordered
	// candidate list. Later rungs trail it and are only dialed if the
	// peer route fails to connect (the caller stops at the first answer).
	got := f.FallbackCandidates(map[string]struct{}{})
	require.NotEmpty(t, got)
	assert.Equal(t, "r-peer", got[0].ID, "fresh peer lists come before topic signals")

	// With the peer route excluded, the topic signal leads.
	got = f.FallbackCandidates(map[string]struct{}{"r-peer": {}})
	require.NotEmpty(t, got)
	assert.Equal(t, "r-topic", got[0].ID, "topic signals are the second rung")

	// With both learned sources excluded, bootstrap is what is left — and
	// it appears only then.
	got = f.FallbackCandidates(map[string]struct{}{"r-peer": {}, "r-topic": {}})
	require.NotEmpty(t, got)
	for _, r := range got {
		assert.Contains(t, bootstrapIDs(), r.ID,
			"what remains after the learned sources is the bootstrap set")
	}
}

func TestFailover_FallbackLadderSkipsDisabled(t *testing.T) {
	f, view, _, _, _ := failoverSetup(t)
	seedPeerList(view, "alice", relayA("r-blocked", RelayOutbox))
	view.SetUserDisabled("r-blocked", true)

	got := f.FallbackCandidates(map[string]struct{}{})
	for _, r := range got {
		assert.NotEqual(t, "r-blocked", r.ID,
			"the user's block removes a relay from every source, the ladder included")
	}
}

func TestFailover_ProfileBudgets(t *testing.T) {
	f, _, _, _, _ := failoverSetup(t)
	assert.Equal(t, BudgetForegroundRelays, f.RelayBudget())
	assert.Equal(t, BudgetCoverageRelays, BudgetForegroundRelays,
		"the foreground budget is the coverage plane's own number, not a second one")

	f.SetProfile(ProfileBackground)
	assert.Equal(t, BudgetBackgroundRelays, f.RelayBudget())

	// The topic caps move with the profile too: background admits one
	// topic-signal relay where foreground admits two.
	f2, view, _, _, _ := failoverSetup(t)
	f2.SetProfile(ProfileBackground)
	view.SetDiscoveredRelays("go", []Relay{
		relayA("r-topic-1", RelayOutbox),
		relayA("r-topic-2", RelayOutbox),
	})
	got := f2.FallbackCandidates(map[string]struct{}{"r-peer": {}, "r-peer-2": {}})
	topicCount := 0
	for _, r := range got {
		if r.ID == "r-topic-1" || r.ID == "r-topic-2" {
			topicCount++
		}
	}
	assert.LessOrEqual(t, topicCount, BudgetTopicBackgroundRelays,
		"the background posture admits one topic-signal relay, not the crowd")
}

func TestFailover_RouteScoreHealthDominates(t *testing.T) {
	f, view, _, _, clock := failoverSetup(t)

	// A live relay with terrible latency must outrank a dead one with a
	// perfect freshness story: health owns 80 of the 100 points.
	view.RecordDial(Endpoint{Relay: Relay{ID: "r-live-slow"}}, nil)
	view.RecordLatency("r-live-slow", 1500)
	view.RecordDial(Endpoint{Relay: Relay{ID: "r-dead-fresh"}}, assertErr("refused"))
	// r-dead-fresh "answered" long ago, so its freshness is high while
	// its latest dial failed.
	view.liveness["r-dead-fresh"] = RelayHealth{
		Alive: false, LastSeen: *clock, LastAlive: clock.Add(-time.Minute),
	}

	assert.Greater(t, f.routeScore("r-live-slow"), f.routeScore("r-dead-fresh"),
		"health dominates: a live relay outranks a dead one at any freshness")

	// Participation is a tie-breaker: two equally healthy relays separate
	// only on the 5% term.
	f.SetParticipation(func(relayID string) float64 {
		if relayID == "r-live-slow" {
			return 1
		}
		return 0
	})
	assert.Greater(t, f.routeScore("r-live-slow"), f.routeScore("r-dead-fresh"))
}

func TestFailover_NeverProbedIsNeutral(t *testing.T) {
	f, _, _, _, _ := failoverSetup(t)
	// A relay the node has never dialled scores 0.5 on health — unknown
	// is not dead — so a fresh learned route is probed before a relay
	// that failed.
	live := f.routeScore("r-unknown")
	assert.InDelta(t, routeRankHealthWeight*0.5+routeRankParticipationWeight*0.5, live, 1e-9,
		"no health evidence and no participation is the neutral midpoint")
}

// bootstrapIDs names the bootstrap set for the ladder's last-rung assert.
func bootstrapIDs() []string {
	out := make([]string, 0, len(DefaultBootstrapRelays))
	for _, r := range DefaultBootstrapRelays {
		out = append(out, r.ID)
	}
	return out
}

// ─── automatic advertisement (relays-as-trackers ticket 04) ───────────────────

func TestFailover_PromotesTemporaryAfterThreeUses(t *testing.T) {
	f, view, mgr, dialer, clock := failoverSetup(t)
	promotions := 0
	f.SetOnPromoted(func() { promotions++ })
	seedPeerList(view, "alice", relayA("r-fallback", RelayOutbox))

	// The candidate must first be a fallback: the ladder connected it
	// during a whole-plan failure and marked it temporary.
	view.SetTemporary("r-fallback", true)
	// Each use is a fresh dial: a pooled connection short-circuits dial()
	// and records nothing, so the test disconnects between uses the way a
	// relay dropping and re-answering would.
	use := func() {
		require.NoError(t, mgr.Connect(relayA("r-fallback", RelayOutbox)))
		require.NoError(t, mgr.Disconnect("r-fallback"))
	}
	use()
	assert.Len(t, f.StableAutomatic(), 0, "one use is not a stable route")

	use()
	assert.Len(t, f.StableAutomatic(), 0, "two uses are still not three")

	use()
	stable := f.StableAutomatic()
	require.Len(t, stable, 1, "three successful uses inside the window promote")
	assert.Equal(t, "r-fallback", stable[0].RelayID)
	assert.False(t, view.IsTemporary("r-fallback"),
		"a promoted relay is an advertised route, not a fallback anymore")
	require.Eventually(t, func() bool { return promotions == 1 },
		time.Second, 5*time.Millisecond, "the promotion fires the edition hook")

	// The role is the one actually used: the node published nothing and
	// holds no subscription there, so the claim is NIP-65's unmarked both.
	assert.Equal(t, RelayUnknown, stable[0].Role)

	_ = dialer
	_ = clock
}

func TestFailover_PromotionWindowExpires(t *testing.T) {
	f, view, mgr, _, clock := failoverSetup(t)
	seedPeerList(view, "alice", relayA("r-slow-earner", RelayOutbox))
	view.SetTemporary("r-slow-earner", true)

	_ = mgr.Connect(relayA("r-slow-earner", RelayOutbox))
	_ = mgr.Connect(relayA("r-slow-earner", RelayOutbox))
	*clock = clock.Add(PromotionWindow + time.Second)
	_ = mgr.Connect(relayA("r-slow-earner", RelayOutbox))

	assert.Len(t, f.StableAutomatic(), 0,
		"uses outside the window do not accumulate toward promotion")
}

func TestFailover_StableSetCapsAtTwoEvictingOldest(t *testing.T) {
	f, view, mgr, _, _ := failoverSetup(t)
	seedPeerList(view, "alice",
		relayA("r-first", RelayOutbox), relayA("r-second", RelayOutbox), relayA("r-third", RelayOutbox))
	earn := func(id string) {
		view.SetTemporary(id, true)
		for i := 0; i < PromotionUseThreshold; i++ {
			require.NoError(t, mgr.Connect(relayA(id, RelayOutbox)))
			require.NoError(t, mgr.Disconnect(id))
		}
	}
	earn("r-first")
	earn("r-second")
	earn("r-third")
	stable := f.StableAutomatic()
	require.Len(t, stable, BudgetAutomaticAdvertisedRelays)
	assert.Equal(t, "r-second", stable[0].RelayID, "the oldest promotion is evicted first")
	assert.Equal(t, "r-third", stable[1].RelayID)
}

func TestFailover_PromotedRoleFollowsActualUse(t *testing.T) {
	f, view, mgr, _, _ := failoverSetup(t)
	seedPeerList(view, "alice", relayA("r-writer", RelayOutbox))
	view.SetTemporary("r-writer", true)

	// Publishing to the relay is outbox evidence — the role the edition
	// names is the one the node is actually using.
	view.RecordPublishTarget("r-writer", "note-1", refNow)
	for i := 0; i < PromotionUseThreshold; i++ {
		require.NoError(t, mgr.Connect(relayA("r-writer", RelayOutbox)))
		require.NoError(t, mgr.Disconnect("r-writer"))
	}

	assert.Equal(t, RelayOutbox, f.StableAutomatic()[0].Role,
		"a relay carrying our publishes advertises as an outbox")
}

func TestFailover_DemotesAdvertisedRelayOnDegradation(t *testing.T) {
	f, view, mgr, _, _ := failoverSetup(t)
	// Our own advertised relay (the view's self list) degrades while a
	// stable-automatic replacement exists: that is the migration trigger.
	view.SetRelayList("self", []Relay{relayA("r-home", RelayOutbox)})
	seedPeerList(view, "alice", relayA("r-fallback", RelayOutbox))
	view.SetTemporary("r-fallback", true)
	for i := 0; i < PromotionUseThreshold; i++ {
		require.NoError(t, mgr.Connect(relayA("r-fallback", RelayOutbox)))
		require.NoError(t, mgr.Disconnect("r-fallback"))
	}
	require.Len(t, f.StableAutomatic(), 1)

	migrations := 0
	f.SetOnMigration(func(oldRelayID string, replacement Relay, role RelayType) {
		migrations++
		assert.Equal(t, "r-home", oldRelayID)
		assert.Equal(t, "r-fallback", replacement.ID)
	})

	// Two dials inside the window degrade the home relay.
	f.NoteDial("r-home", assertErr("dial refused"))
	f.NoteDial("r-home", assertErr("dial refused"))

	assert.True(t, view.IsDemoted("r-home"), "the failing advertised relay is demoted")
	assert.Equal(t, 1, migrations, "the migration event names old and replacement")
	assert.False(t, view.IsDemoted("r-fallback"), "the replacement is not demoted")
}

func TestFailover_NoMigrationWithoutStableReplacement(t *testing.T) {
	f, view, _, _, _ := failoverSetup(t)
	view.SetRelayList("self", []Relay{relayA("r-home", RelayOutbox)})
	migrations := 0
	f.SetOnMigration(func(string, Relay, RelayType) { migrations++ })

	f.NoteDial("r-home", assertErr("dial refused"))
	f.NoteDial("r-home", assertErr("dial refused"))

	assert.True(t, view.Health("r-home").Degraded)
	assert.False(t, view.IsDemoted("r-home"),
		"repeated failure without a stable replacement degrades, it does not migrate")
	assert.Equal(t, 0, migrations)
}

func TestFailover_RollbackWhenReplacementFails(t *testing.T) {
	f, view, mgr, _, _ := failoverSetup(t)
	view.SetRelayList("self", []Relay{relayA("r-home", RelayOutbox)})
	seedPeerList(view, "alice", relayA("r-fallback", RelayOutbox))
	view.SetTemporary("r-fallback", true)
	for i := 0; i < PromotionUseThreshold; i++ {
		require.NoError(t, mgr.Connect(relayA("r-fallback", RelayOutbox)))
		require.NoError(t, mgr.Disconnect("r-fallback"))
	}
	f.NoteDial("r-home", assertErr("dial refused"))
	f.NoteDial("r-home", assertErr("dial refused"))
	require.True(t, view.IsDemoted("r-home"))

	// The replacement then fails while the old relay answers: the
	// migration rolls back — the replacement leaves the edition and goes
	// back to temporary, the old relay's demotion clears, and the edition
	// hook fires for the republish.
	view.RecordDial(Endpoint{Relay: Relay{ID: "r-home"}}, nil)
	f.NoteDial("r-fallback", assertErr("dial refused"))
	f.NoteDial("r-fallback", assertErr("dial refused"))

	assert.False(t, view.IsDemoted("r-home"), "the old route is restored while it works")
	assert.False(t, f.stableRouteOf("r-fallback", f.StableAutomatic()),
		"the failing replacement left the advertised set")
	assert.True(t, view.IsTemporary("r-fallback"),
		"the rolled-back candidate can re-earn promotion the same way")
}
