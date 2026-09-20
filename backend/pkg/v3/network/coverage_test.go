package network

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// relayA builds a relay with a single WSS address derived from its ID.
func relayA(id string, t RelayType) Relay {
	return Relay{ID: id, Addresses: []Address{{Transport: TransportWSS, Addr: "wss://" + id}}, Type: t}
}

func contact(pubkey string) social.Contact {
	return social.Contact{Node: social.Node{Pubkey: pubkey}}
}

// endpointIDs extracts the relay IDs from a ranked endpoint list, in order.
func endpointIDs(eps []Endpoint) []string {
	out := make([]string, len(eps))
	for i, ep := range eps {
		out[i] = ep.Relay.ID
	}
	return out
}

// ─── tag activity ──────────────────────────────────────────────────────────────

func TestRelaysByTagActivity_RanksByCount(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("owner", []Relay{relayA("r1", RelayOutbox), relayA("r2", RelayOutbox)})
	view.RecordTagActivity("go", "r1")
	view.RecordTagActivity("go", "r1")
	view.RecordTagActivity("go", "r2")

	got := endpointIDsFromRelays(view.RelaysByTagActivity("go", 5))
	assert.Equal(t, []string{"r1", "r2"}, got)

	// max caps the result.
	assert.Len(t, view.RelaysByTagActivity("go", 1), 1)
	// unknown tag -> nothing.
	assert.Empty(t, view.RelaysByTagActivity("rust", 5))
}

func endpointIDsFromRelays(rs []Relay) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.ID
	}
	return out
}

// ─── coverage ────────────────────────────────────────────────────────────────

func TestSelectByCoverage_Greedy(t *testing.T) {
	view := NewNetworkView()
	// f1, f2, f3 all read r1; f4 reads only r2; f1 also reads r3.
	view.SetRelayList("f1", []Relay{relayA("r1", RelayInbox), relayA("r3", RelayInbox)})
	view.SetRelayList("f2", []Relay{relayA("r1", RelayInbox)})
	view.SetRelayList("f3", []Relay{relayA("r1", RelayInbox)})
	view.SetRelayList("f4", []Relay{relayA("r2", RelayInbox)})

	got := endpointIDsFromRelays(view.SelectByCoverage([]string{"f1", "f2", "f3", "f4"}, 2, nil))
	// r1 covers the most (3), then r2 covers the last uncovered member. r3 is
	// redundant and must not be chosen.
	assert.Equal(t, []string{"r1", "r2"}, got)
}

func TestSelectByCoverage_Weighted(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("vip", []Relay{relayA("rA", RelayInbox)})
	view.SetRelayList("x", []Relay{relayA("rB", RelayInbox)})
	view.SetRelayList("y", []Relay{relayA("rB", RelayInbox)})

	weight := func(pk string) float64 {
		if pk == "vip" {
			return 10
		}
		return 1
	}
	// Flat weighting would pick rB (covers 2). Weighted picks rA (the VIP).
	got := endpointIDsFromRelays(view.SelectByCoverage([]string{"vip", "x", "y"}, 1, weight))
	assert.Equal(t, []string{"rA"}, got)
}

func TestSelectByCoverageOutbox_CoversWherePeopleWeFollowPublish(t *testing.T) {
	view := NewNetworkView()
	// alice and bob both publish to r1; carol publishes only to r2.
	view.SetRelayList("alice", []Relay{relayA("r1", RelayOutbox)})
	view.SetRelayList("bob", []Relay{relayA("r1", RelayOutbox)})
	view.SetRelayList("carol", []Relay{relayA("r2", RelayOutbox)})
	// An inbox relay for alice must not count toward outbox coverage.
	view.SetRelayList("alice-inbox-owner", []Relay{relayA("r-inbox-only", RelayInbox)})

	got := endpointIDsFromRelays(view.SelectByCoverageOutbox([]string{"alice", "bob", "carol"}, 2, nil))
	assert.ElementsMatch(t, []string{"r1", "r2"}, got)
}

func TestSelectByCoverageOutbox_EmptyAudienceReturnsNothing(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("alice", []Relay{relayA("r1", RelayOutbox)})
	assert.Empty(t, view.SelectByCoverageOutbox(nil, 5, nil))
}

// ─── pinned relays ──────────────────────────────────────────────────────────────

func TestPinRelay_RoundTripsAndIsIDOrdered(t *testing.T) {
	view := NewNetworkView()
	assert.Empty(t, view.PinnedRelays())

	view.PinRelay(relayA("z-relay", RelayTemp))
	view.PinRelay(relayA("a-relay", RelayTemp))

	got := endpointIDsFromRelays(view.PinnedRelays())
	assert.Equal(t, []string{"a-relay", "z-relay"}, got)
}

func TestUnpinRelay_RemovesFromPinnedSet(t *testing.T) {
	view := NewNetworkView()
	view.PinRelay(relayA("r1", RelayTemp))
	view.UnpinRelay("r1")
	assert.Empty(t, view.PinnedRelays())
}

// ─── GetPublishRelays composition ──────────────────────────────────────────────

func TestGetPublishRelays_PostComposition(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("self", []Relay{relayA("r-out", RelayOutbox)})
	// A follower whose inbox is r-cov.
	view.SetRelayList("fan", []Relay{relayA("r-cov", RelayInbox)})
	// A tag that lives on r-tag (register it so it is dialable).
	view.SetRelayList("owner", []Relay{relayA("r-tag", RelayOutbox)})
	view.RecordTagActivity("go", "r-tag")

	follows := social.NewFollowGraph()
	follows.Follow("fan", "self")

	r := NewRendezvous(view, "self", follows)
	eps := r.GetPublishRelays(Note{Tags: []string{"go"}})
	ids := endpointIDs(eps)

	assert.Contains(t, ids, "r-out", "self outbox always included")
	assert.Contains(t, ids, "r-cov", "follower coverage included")
	assert.Contains(t, ids, "r-tag", "tag-active relay included")
}

// Ticket 35: day-zero — no outbox list, no followers, no tag history — a
// post's publish plan would be empty and the note stored-but-never-sent.
// A manually pinned relay fills that gap: pins join the publish plan.
func TestGetPublishRelays_PinnedRelaysFillEmptyDayZeroPlan(t *testing.T) {
	view := NewNetworkView()
	pinned := Relay{
		ID:        "r-pin",
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://pin.test"}},
	}
	view.PinRelay(pinned)

	r := NewRendezvous(view, "self", nil)
	ids := endpointIDs(r.GetPublishRelays(Note{Tags: []string{"go"}}))

	assert.Contains(t, ids, "r-pin", "a pinned relay keeps a day-zero post's plan non-empty")
}

func TestGetPublishRelays_ReplyUsesParentSeenOnAndRecipientInbox(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("self", []Relay{relayA("r-out", RelayOutbox)})
	view.SetRelayList("bob", []Relay{relayA("r-bob-inbox", RelayInbox)})
	// Register the home relay so the hint resolves to a dialable endpoint.
	view.SetRelayList("home-owner", []Relay{relayA("r-home", RelayOutbox)})

	parent := Note{ID: "p1", Author: contact("bob"), SeenOn: []string{"r-home"}}
	reply := NewReply(parent, contact("self"), "re")

	r := NewRendezvous(view, "self", nil)
	ids := endpointIDs(r.GetPublishRelays(reply))

	assert.Contains(t, ids, "r-out")
	assert.Contains(t, ids, "r-bob-inbox", "reply reaches the author it answers")
	assert.Contains(t, ids, "r-home", "reply goes back to where the parent was seen")
}

func TestNewReply_CopiesSeenOnIntoHints(t *testing.T) {
	parent := Note{ID: "p1", Author: contact("bob"), SeenOn: []string{"rX", "rY"}}
	reply := NewReply(parent, contact("self"), "re")

	require.NotNil(t, reply.ReplyTo)
	assert.Equal(t, "p1", reply.ReplyTo.ID)
	assert.Equal(t, "p1", reply.ReplyTo.Root)
	assert.Equal(t, "bob", reply.ReplyTo.Author)
	assert.Equal(t, []string{"rX", "rY"}, reply.ReplyTo.RelayHints)
}

// ─── ranking ────────────────────────────────────────────────────────────────

func TestRankEndpoints_HealthOrdering(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("self", []Relay{
		relayA("r-alive", RelayOutbox),
		relayA("r-unknown", RelayOutbox),
		relayA("r-dead", RelayOutbox),
	})
	view.RecordDial(Endpoint{Relay: Relay{ID: "r-alive"}}, nil)
	view.RecordDial(Endpoint{Relay: Relay{ID: "r-dead"}}, assertErr("down"))

	r := NewRendezvous(view, "self", nil)
	ids := endpointIDs(r.GetPublishRelays(Note{}))
	assert.Equal(t, []string{"r-alive", "r-unknown", "r-dead"}, ids)
}

func TestRankEndpoints_TrustedCongestionDemotesCrowded(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("self", []Relay{relayA("rA", RelayOutbox), relayA("rB", RelayOutbox)})

	// No oracle => all notices trusted. rA reported crowded.
	require.True(t, view.RecordCongestion(CongestionNotice{
		From: "peer", CrowdedRelay: "rA", SuggestedRelay: "rB",
	}))

	r := NewRendezvous(view, "self", nil)
	ids := endpointIDs(r.GetPublishRelays(Note{}))
	assert.Equal(t, []string{"rB", "rA"}, ids, "crowded relay sinks below the uncrowded one")
}

func TestRecordCongestion_UntrustedIgnored(t *testing.T) {
	view := NewNetworkView()
	view.SetTrustOracle(oracle{"griefer": 0.1}, 0.5)

	ok := view.RecordCongestion(CongestionNotice{From: "griefer", CrowdedRelay: "rA", SuggestedRelay: "rB"})
	assert.False(t, ok, "below-threshold sender is gated")
	assert.Zero(t, view.CongestionPenalty("rA"))
}

// ─── migration ────────────────────────────────────────────────────────────────

func TestRecordMigration_TrustedRewritesRelayList(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("bob", []Relay{relayA("r-old", RelayOutbox)})

	ok := view.RecordMigration(RelayMigration{
		From: "bob", OldRelay: "r-old", NewRelay: "r-new",
		Type: RelayOutbox, Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r-new"}},
	})
	require.True(t, ok)

	ids := endpointIDsFromRelays(view.OutboxRelays("bob"))
	assert.Equal(t, []string{"r-new"}, ids)
}

func TestRecordMigration_UntrustedIsNoOp(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("bob", []Relay{relayA("r-old", RelayOutbox)})
	view.SetTrustOracle(oracle{"bob": 0.0}, 0.5)

	ok := view.RecordMigration(RelayMigration{From: "bob", OldRelay: "r-old", NewRelay: "r-new", Type: RelayOutbox})
	assert.False(t, ok)
	assert.Equal(t, []string{"r-old"}, endpointIDsFromRelays(view.OutboxRelays("bob")))
}

// ─── test doubles ──────────────────────────────────────────────────────────────

type oracle map[string]float64

func (o oracle) Trust(pubkey string) float64 { return o[pubkey] }

type stringErr string

func (e stringErr) Error() string { return string(e) }
func assertErr(s string) error    { return stringErr(s) }
