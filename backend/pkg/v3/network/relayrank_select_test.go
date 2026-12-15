package network

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The read half of relays-as-trackers ticket 03: what the measurement does to
// relay selection. The rule these tests hold is the one the seam was designed
// around — usefulness may break a tie and convict a liar, and may never take
// coverage away. relayrank_test.go fixes the arithmetic; relayrank_backfill_test.go
// fixes where the credit comes from; this file fixes what it changes.

func TestSelectByCoverage_EqualCoverageIsBrokenByMeasuredUsefulness(t *testing.T) {
	view := NewNetworkView()
	// Both relays reach exactly alice, so the set-cover gain is tied and only the
	// tie-break decides. The names are chosen so the *idle* relay wins
	// lexicographically — that is the behaviour this ticket exists to replace, and
	// it doubles as the control below.
	view.SetRelayList("alice", []Relay{relayA("r-a", RelayOutbox), relayA("r-b", RelayOutbox)})
	audience := []string{"alice"}

	require.Equal(t, []string{"r-a"}, endpointIDsFromRelays(view.SelectByCoverageOutbox(audience, 1, nil)),
		"an unwired view keeps the old tie-break: nothing here changes a node that is not measuring")

	rank := NewRelayRanker()
	rank.RecordServed("r-b")
	view.SetRelayPreference(rank.Preference())

	assert.Equal(t, []string{"r-b"}, endpointIDsFromRelays(view.SelectByCoverageOutbox(audience, 1, nil)),
		"a relay that has actually delivered for us wins a relay that merely covers the same person")

	// The seam is a setting, not a ratchet.
	view.SetRelayPreference(nil)
	assert.Equal(t, []string{"r-a"}, endpointIDsFromRelays(view.SelectByCoverageOutbox(audience, 1, nil)),
		"removing the preference restores the old break rather than an arbitrary one")
}

func TestSelectByCoverage_PreferenceCannotBuyCoverage(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("alice", []Relay{relayA("r-loud", RelayOutbox)})
	view.SetRelayList("bob", []Relay{relayA("r-quiet", RelayOutbox)})
	view.SetRelayList("carol", []Relay{relayA("r-quiet", RelayOutbox)})
	// A preference far larger than any credit the ranker could ever hand out, so
	// if the ordering were anywhere but behind the gain this would flip.
	view.SetRelayPreference(func(id string) float64 {
		if id == "r-loud" {
			return 1000
		}
		return 0
	})

	audience := []string{"alice", "bob", "carol"}
	assert.Equal(t, []string{"r-quiet"}, endpointIDsFromRelays(view.SelectByCoverageOutbox(audience, 1, nil)),
		"one slot goes to the relay that reaches two of the three, however much we like the other one")

	// With room for both, the preferred relay still joins: the preference orders,
	// it does not vet. A signal that could exclude is a signal that can silently
	// disconnect a follow.
	assert.Equal(t, []string{"r-quiet", "r-loud"}, endpointIDsFromRelays(view.SelectByCoverageOutbox(audience, 2, nil)))
}

// A canary-wiped relay is a relay that lost bytes we put in its care, so the
// bigger the set-cover it offers, the bigger the bet on the same failure
// recurring. Acceptance 2 says coverage does not buy it back — for either
// direction of the list, since both read the same verdict.
func TestSelectByCoverage_CanaryWipedRelayIsDroppedRegardlessOfCoverage(t *testing.T) {
	for _, tc := range []struct {
		name     string
		kind     RelayType
		selectOn func(v *NetworkView, audience []string, max int) []Relay
	}{
		{"outbox", RelayOutbox, func(v *NetworkView, a []string, max int) []Relay { return v.SelectByCoverageOutbox(a, max, nil) }},
		{"inbox", RelayInbox, func(v *NetworkView, a []string, max int) []Relay { return v.SelectByCoverage(a, max, nil) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := NewNetworkView()
			for _, who := range []string{"alice", "bob", "carol"} {
				view.SetRelayList(who, []Relay{relayA("r-guilty", tc.kind)})
			}
			view.SetRelayList("dan", []Relay{relayA("r-clean", tc.kind)})

			// Control: with no verdict, the relay that covers three of four wins.
			require.Equal(t, []string{"r-guilty", "r-clean"},
				endpointIDsFromRelays(tc.selectOn(view, []string{"alice", "bob", "carol", "dan"}, 2)))

			view.MarkWiped("r-guilty")
			assert.ElementsMatch(t, []string{"r-guilty", "r-clean"},
				endpointIDsFromRelays(tc.selectOn(view, []string{"alice", "bob", "carol", "dan"}, 2)),
				"with no healthy source for three authors, the wiped relay stays as the canary's only recovery path")

			// The verdict is a hypothesis with a canary attached, not a life
			// sentence: the next canary hit puts the coverage back on the table.
			view.ClearWiped("r-guilty")
			assert.Equal(t, []string{"r-guilty", "r-clean"},
				endpointIDsFromRelays(tc.selectOn(view, []string{"alice", "bob", "carol", "dan"}, 2)))

			// Once a healthy relay covers those same authors, however, its
			// coverage wins and the wiped candidate is excluded again.
			for _, who := range []string{"alice", "bob", "carol"} {
				view.SetRelayList(who, []Relay{relayA("r-guilty", tc.kind), relayA("r-clean", tc.kind)})
			}
			view.MarkWiped("r-guilty")
			assert.Equal(t, []string{"r-clean"},
				endpointIDsFromRelays(tc.selectOn(view, []string{"alice", "bob", "carol", "dan"}, 2)),
				"a healthy alternative for the same authors excludes the wiped relay regardless of its former coverage")
		})
	}
}

// A pin is the user's fiat, and it is applied before any coverage plan runs —
// the documented invariant the ticket's test list names. Here the pinned relay
// reaches nobody and the measured relay has the whole preference, so the only
// thing that can put r-pin in the target set is the pin.
func TestConvergence_PinningStillBeatsEveryScore(t *testing.T) {
	follows := social.NewFollowGraph()
	follows.Follow("self", "alice")
	conv, mgr, view := newConvergenceSetup(t, follows, "self")

	view.SetRelayList("alice", []Relay{relayA("r-cover", RelayOutbox)})
	view.PinRelay(relayA("r-pin", RelayTemp))
	rank := NewRelayRanker()
	for i := 0; i < 3; i++ {
		rank.RecordServed("r-cover")
	}
	view.SetRelayPreference(rank.Preference())
	conv.MaxRelays = 1

	conv.converge()

	connected := mgr.ConnectedRelayIDs()
	assert.Contains(t, connected, "r-pin", "a pin is in the target set whatever the measurement says")
	assert.Contains(t, connected, "r-cover", "and coverage still gets its own slot: MaxRelays caps coverage picks, not pins")
	assert.Len(t, connected, 2)
}

// Acceptance 1, at the layer that owns the connection set: when MaxRelays
// forces a choice between two equally-covering relays, the one that has been
// serving us is the one that stays connected.
func TestConvergence_KeepsTheRelayThatServesUsWhenMaxRelaysForcesTheChoice(t *testing.T) {
	follows := social.NewFollowGraph()
	follows.Follow("self", "alice")
	conv, mgr, view := newConvergenceSetup(t, follows, "self")
	view.SetRelayList("alice", []Relay{relayA("r-a", RelayOutbox), relayA("r-b", RelayOutbox)})
	conv.MaxRelays = 1

	conv.converge()
	require.Equal(t, []string{"r-a"}, mgr.ConnectedRelayIDs(),
		"control: with nothing installed, the tie breaks by relay ID and the idle relay wins")

	// Three filled wants over r-b, none over r-a — the difference a user cannot
	// see in the settings screen and feels every time history loads slowly.
	rank := NewRelayRanker()
	for i := 0; i < 3; i++ {
		rank.RecordServed("r-b")
	}
	view.SetRelayPreference(rank.Preference())

	conv.converge()
	assert.Equal(t, []string{"r-b"}, mgr.ConnectedRelayIDs(),
		"the serving relay takes the slot, and the idle one is dropped — same invariant as any other relay leaving the target set")
}
