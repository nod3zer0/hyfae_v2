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

func TestGetOptimalRelays_TemporaryFallbackJoinsReadPlan(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("holder", []Relay{relayA("r-fallback", RelayTemp)})
	view.SetTemporary("r-fallback", true)

	r := NewRendezvous(view, "self", social.NewFollowGraph())
	ids := endpointIDs(r.GetOptimalRelays(Filter{GraphScoped: true}))
	assert.Contains(t, ids, "r-fallback",
		"the live fallback carries subscriptions, not only outbound publishes")
}

func TestGetPublishRelays_DegradedOwnOutboxRemainsRecoveryTarget(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	home := relayA("r-home", RelayOutbox)
	view.SetRelayList("self", []Relay{home})
	fallback := relayA("r-fallback", RelayTemp)
	view.SetRelayList("holder", []Relay{fallback})
	view.SetTemporary(fallback.ID, true)
	view.SetDegraded(home.ID, true)

	r := NewRendezvous(view, "self", social.NewFollowGraph())
	ids := endpointIDs(r.GetPublishRelays(Note{Kind: KindTextNote}))
	require.NotEmpty(t, ids)
	assert.Equal(t, fallback.ID, ids[0], "the healthy fallback stays preferred")
	assert.Contains(t, ids, home.ID, "the first post after recovery still retries the author's own outbox")
}

func TestSelectByCoverageOutbox_WipedRelayIsLastResort(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("alice", []Relay{relayA("r-wiped", RelayOutbox)})
	view.SetRelayList("bob", []Relay{relayA("r-healthy", RelayOutbox)})
	view.MarkWiped("r-wiped")

	// The healthy relay cannot cover alice, so the recovery pass must admit
	// the wiped one instead of removing the only path that can clear it.
	got := endpointIDsFromRelays(view.SelectByCoverageOutbox([]string{"alice", "bob"}, 4, nil))
	assert.ElementsMatch(t, []string{"r-wiped", "r-healthy"}, got)

	// Once a healthy relay covers the same person, the first pass covers
	// everyone and the wiped candidate is never admitted.
	view.SetRelayList("alice", []Relay{
		relayA("r-wiped", RelayOutbox), relayA("r-healthy", RelayOutbox),
	})
	got = endpointIDsFromRelays(view.SelectByCoverageOutbox([]string{"alice", "bob"}, 4, nil))
	assert.NotContains(t, got, "r-wiped")
	assert.Contains(t, got, "r-healthy")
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

// ─── relay-list ingest vs. the registry (issue 09) ─────────────────────────────
//
// A kind-10002 names relay IDs and roles; it carries no address, and an address
// is the only thing that makes a relay dialable. These tests pin the two rules
// that keep one from erasing the other: the ingest folds into the registry
// instead of overwriting it, and the role reads resolve back through it. They sit
// here rather than in a file of their own because they are about the same relay
// set the pin and coverage tests above already exercise — from the other writer's
// side.

func TestSetRelayList_KeepsTheAddressTheRegistryKnows(t *testing.T) {
	view := NewNetworkView()
	view.PinRelay(relayA("r-pin", RelayOutbox))

	// The shape the wire actually hands us: an ID and a role, nothing else
	// (rendezvous.ingestRelayList builds exactly this).
	view.SetRelayList("lena", []Relay{{ID: "r-pin", Type: RelayOutbox}})

	known, ok := view.RelayByID("r-pin")
	require.True(t, ok)
	require.NotEmpty(t, known.Addresses,
		"a peer's bare claim must not delete the address our own pin recorded")
	assert.Equal(t, "wss://r-pin", known.Addresses[0].Addr)

	// The peer's list has to resolve too — that list is what feeds the planner.
	out := view.OutboxRelays("lena")
	require.Len(t, out, 1)
	assert.NotEmpty(t, out[0].Addresses,
		"a relay OutboxRelays hands the planner with no address is a relay it will drop")
}

// The measured failure of issue 09, kept as a regression: a pinned relay that a
// peer's list also names used to vanish from the author leg of the read plan.
func TestGetOptimalRelays_AuthorLegSurvivesABarePeerList(t *testing.T) {
	view := NewNetworkView()
	view.PinRelay(relayA("r-pin", RelayOutbox))
	view.SetRelayList("lena", []Relay{{ID: "r-pin", Type: RelayOutbox}})

	r := NewRendezvous(view, "self", nil)
	ids := endpointIDs(r.GetOptimalRelays(Filter{Authors: []string{"lena"}}))

	assert.Equal(t, []string{"r-pin"}, ids)
}

func TestRankEndpoints_BareCopyDoesNotShadowTheDialableOne(t *testing.T) {
	view := NewNetworkView()
	r := NewRendezvous(view, "self", nil)

	// The same ID twice, the unresolvable copy first — the shape ticket 01's
	// self-seed produced. Deduping must happen between relays that made it into
	// the plan, not at the first mention of an ID.
	eps := r.rankEndpoints([]Relay{
		{ID: "r-x", Type: RelayOutbox},
		relayA("r-x", RelayOutbox),
	})
	assert.Equal(t, []string{"r-x"}, endpointIDs(eps), "the endpoint survives, once")
}

func TestSetRelayList_PinnedTypeOutranksAPeersClaim(t *testing.T) {
	view := NewNetworkView()
	view.PinRelay(relayA("r-pin", RelayOutbox))

	// The peer advertises the relay as a read relay. Their list says what THEY do
	// there, and that half is preserved below; what it cannot do is reclassify
	// into our own registry a relay the user has already classified.
	view.SetRelayList("lena", []Relay{{ID: "r-pin", Type: RelayInbox}})

	known, ok := view.RelayByID("r-pin")
	require.True(t, ok)
	assert.Equal(t, RelayOutbox, known.Type)
	assert.Equal(t, RelayOutbox, view.PinnedRelays()[0].Type)

	// The peer's own role survives in the peer's list: one relay can be one
	// author's outbox and another's inbox, which is why the role is stored
	// per-pubkey and not only in the registry.
	assert.Equal(t, []string{"r-pin"}, endpointIDsFromRelays(view.InboxRelays("lena")))
	assert.Empty(t, view.OutboxRelays("lena"))
}

func TestSetRelayList_UnknownRoleKeepsOurOwnClassification(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("owner", []Relay{relayA("r-home", RelayOutbox)})

	// An advertised "both" degrades to RelayUnknown on the way in (the network
	// layer has no both bucket). No role is the absence of a claim, not a claim of
	// "unknown": folding must not roll our own classification back to zero.
	view.SetRelayList("lena", []Relay{{ID: "r-home"}})

	known, ok := view.RelayByID("r-home")
	require.True(t, ok)
	assert.Equal(t, RelayOutbox, known.Type)
	assert.NotEmpty(t, known.Addresses)
}

func TestSetRelayList_NoAddressIsInventedAndALaterOneIsUsed(t *testing.T) {
	view := NewNetworkView()
	// Known only from a 10002: never pinned, never dialled.
	view.SetRelayList("lena", []Relay{{ID: "r-heard", Type: RelayOutbox}})

	out := view.OutboxRelays("lena")
	require.Len(t, out, 1)
	assert.Empty(t, out[0].Addresses, "no transport is synthesised from an ID")

	r := NewRendezvous(view, "self", nil)
	assert.Empty(t, r.GetOptimalRelays(Filter{Authors: []string{"lena"}}),
		"an unresolvable relay is not a plan — it is a relay to dial once we can")

	// The address arriving AFTER the list is the case a write-time merge would
	// miss: the user adds the relay in settings some time after learning that a
	// friend publishes there, and the list we stored never changes again.
	view.PinRelay(Relay{
		ID:        "r-heard",
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r-heard"}},
		Type:      RelayOutbox,
	})
	assert.Equal(t, []string{"r-heard"},
		endpointIDs(r.GetOptimalRelays(Filter{Authors: []string{"lena"}})),
		"the same stored list becomes usable the moment the registry learns the address")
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

// Ticket 07's ratchet: one tag earns the budget of hubs per plan, however
// wide the tag's reach — the binding exists because relay.go used to carry
// this number as maxTagRelays, a const nothing read, and the symbol move
// (BudgetTagRelays) is honest only while a test cuts at it. Five hubs with
// strictly descending activity means the cut is at the symbol, not at a
// tie-break that could launder a +1 drift.
func TestGetPublishRelays_CapsTagFanOutAtTheBudget(t *testing.T) {
	view := NewNetworkView()
	for i, id := range []string{"r-t0", "r-t1", "r-t2", "r-t3", "r-t4"} {
		view.SetRelayList("owner"+string(rune('0'+i)), []Relay{relayA(id, RelayOutbox)})
		for n := i; n < 5; n++ { // r-t0: 5 sightings … r-t4: 1
			view.RecordTagActivity("go", id)
		}
	}

	r := NewRendezvous(view, "self", nil)
	ids := endpointIDs(r.GetPublishRelays(Note{Tags: []string{"go"}}))

	assert.Len(t, ids, BudgetTagRelays,
		"a tag-active-on-five-hubs note fans out to the budget, not the reach")
	assert.Equal(t, []string{"r-t0", "r-t1"}, ids,
		"activity ranks the cut: the two most-seen hubs win the budget")
}

// Relays-as-trackers ticket 04's first sentence — "use temporary relays
// before advertising them" — carried into the write plane: the failover's
// fallback set joins the publish plan for every kind, so a node whose
// outbox hub just died writes to the route its ears actually ride instead
// of aiming every word at a hub that stopped answering. The fallback folds
// through the registry (the address a dial recorded) exactly like the
// capable-peer candidates; a fallback the registry never saw stays out,
// and the plan drops it again on its own the moment the set does.
func TestGetPublishRelays_CarriesTemporaryFallbacks(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("self", []Relay{relayA("r-out", RelayOutbox)})
	// The fallback: learned through a peer's list (so the registry holds
	// its address), then claimed by the failover service.
	view.SetRelayList("friend", []Relay{relayA("r-fallback", RelayOutbox)})
	view.SetTemporary("r-fallback", true)

	r := NewRendezvous(view, "self", nil)
	ids := endpointIDs(r.GetPublishRelays(Note{Kind: KindTextNote, Tags: []string{"go"}}))

	assert.Contains(t, ids, "r-out", "the dead outbox stays in the plan: its recovery is still the goal")
	assert.Contains(t, ids, "r-fallback",
		"the temporary fallback carries the write — use before advertise")

	// The address-less shape the wire produces: a fallback whose relay
	// list arrived over the wire names no transports, and the plan's rank
	// drops what it cannot dial — unless the registry's folded copy (the
	// address a dial recorded) backs it. Here the registry knows nothing
	// of the fallback beyond the claim, so the plan keeps the folded
	// entry only when an address exists; an address-less fallback is
	// skipped rather than published into the void.
	view2 := NewNetworkView()
	view2.SetRelayList("self", []Relay{relayA("r-out", RelayOutbox)})
	view2.SetRelayList("friend", []Relay{Relay{ID: "r-bare", Type: RelayOutbox}})
	view2.SetTemporary("r-bare", true)

	r2 := NewRendezvous(view2, "self", nil)
	assert.NotContains(t, endpointIDs(r2.GetPublishRelays(Note{Kind: KindTextNote})), "r-bare",
		"an address-less fallback is skipped, not published into the void")

	// The set's own lifecycle ends the dual-write: a fallback that is no
	// longer temporary leaves the plan without any caller change.
	view.SetTemporary("r-fallback", false)
	assert.NotContains(t, endpointIDs(r.GetPublishRelays(Note{Kind: KindTextNote})), "r-fallback",
		"the plan drops the fallback when the failover set does")
}

// The edition's own audience: a relay list reaches the hubs of the
// people self follows, so the followed authors learn where the new
// follower listens and the coverage legs on both sides stay sighted.
// Content notes don't get the leg — their audience never needed it.
func TestGetPublishRelays_EditionReachesFollowedOutboxes(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("self", []Relay{relayA("r-out", RelayOutbox)})
	view.SetRelayList("author-a", []Relay{relayA("r-a", RelayOutbox)})
	view.SetRelayList("author-b", []Relay{relayA("r-b", RelayOutbox)})
	// A follower's list rides along; the typed coverage keeps the
	// follower's own outbox turf out of the author's publish plan — the
	// follower pulls the edition from the hubs their own plan reaches
	// (the follow-churn pin: a read-side replan never widens the
	// author's fan-out).
	view.SetRelayList("fan", []Relay{relayA("r-fan", RelayOutbox)})

	follows := social.NewFollowGraph()
	follows.Follow("self", "author-a")
	follows.Follow("self", "author-b")
	follows.Follow("fan", "self")

	r := NewRendezvous(view, "self", follows)
	ids := endpointIDs(r.GetPublishRelays(Note{Kind: KindRelayList}))

	assert.Contains(t, ids, "r-out", "the edition always rides the outbox")
	assert.Contains(t, ids, "r-a", "the edition reaches followed author A's hub")
	assert.Contains(t, ids, "r-b", "the edition reaches followed author B's hub")
	assert.NotContains(t, ids, "r-fan",
		"the follower's outbox is the follower's turf: the author doesn't spray there")

	// A content note on the same view: no follows' outboxes.
	contentIDs := endpointIDs(r.GetPublishRelays(Note{Kind: KindTextNote}))
	assert.NotContains(t, contentIDs, "r-a", "content notes don't gain the edition's audience leg")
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

func TestRankEndpoints_TrustedCongestionExcludesCrowded(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("self", []Relay{relayA("rA", RelayOutbox), relayA("rB", RelayOutbox)})

	// No oracle => all notices trusted. rA reported crowded.
	require.True(t, view.RecordCongestion(CongestionNotice{
		From: "peer", CrowdedRelay: "rA", SuggestedRelay: "rB",
	}))

	r := NewRendezvous(view, "self", nil)
	ids := endpointIDs(r.GetPublishRelays(Note{}))
	assert.Equal(t, []string{"rB"}, ids, "the shared planner excludes a crowded relay while rB remains usable")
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
