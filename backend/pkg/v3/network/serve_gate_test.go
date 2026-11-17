package network

// serve_gate_test.go — the gate where it is installed (relays-as-trackers
// ticket 05). serve_policy_test.go asks the policy what it would decide; these
// ask the Fulfiller what it actually put on the wire, because the ticket's
// acceptance is written in emissions and in snapshot rows: no bytes to a
// stranger, a referral instead, silence to a peer that earned it, a stranger's
// ask truncated to the welcome window, and a decline that names which of those
// happened.
//
// Two doctrines are measured here rather than asserted on a returned bool:
//
//   - doctrine 2 (clients answer correctly): every case reads the recording
//     dialer *and* the snapshot, so the instrument cannot drift from the
//     behaviour it is supposed to report.
//   - doctrine 3 (this cannot overwhelm the network): the truncation cases bound
//     real delivered bytes against the symbols in budgets.go, and the sweep case
//     repeats the ask the way a requester's gap-fill does — fresh handle each
//     time — because a budget that holds for one request only is not a budget.
//
// The requester in every case is contact("requester"), whose pubkey is that
// string (see coverage_test.go), which is also the key the gate's inputs and the
// welcome window are written under.

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// serveScript is what a host's four serving inputs could say, as data. A nil
// field is the host not having that input at all — the posture ServingInputs
// documents as "this host cannot tell me", which the gate answers as
// unevidenced rather than as unworthy.
type serveScript struct {
	followsMe []string
	iFollow   []string
	served    map[string]float64
	// wot is the projection per pubkey; an absent key is found=false, which is
	// the distinction the whole ticket exists to keep.
	wot map[string]float64
	now func() time.Time
}

// gateOn is the composition root's whole serving install in one call: the policy
// onto the fulfiller, and the meter that same policy spends from onto the
// snapshot recorder. It takes the recorder for that reason — a host that wires
// one half and not the other has a gate whose declines no panel can explain,
// which is a bug worth a helper that cannot express it. It returns the meter for
// the cases that need to spend a window by hand.
//
// An empty script is the stranger fixture; naming "requester" in one of the
// relationship fields is the known-peer fixture.
func gateOn(t *testing.T, f *Fulfiller, state *NetState, script serveScript) *WelcomeAllowance {
	t.Helper()
	in := ServingInputs{Now: script.now}
	if script.followsMe != nil {
		in.FollowsMe = func(pk string) bool { return containsStr(script.followsMe, pk) }
	}
	if script.iFollow != nil {
		in.IFollow = func(pk string) bool { return containsStr(script.iFollow, pk) }
	}
	if script.served != nil {
		in.ServedUs = func(pk string) float64 { return script.served[pk] }
	}
	if script.wot != nil {
		in.Trust = func(pk string) (float64, bool) {
			score, known := script.wot[pk]
			return score, known
		}
	}
	gate := NewTrustGated(in)
	f.SetServing(gate, gate.Welcome())
	state.SetWelcomeMeter(gate.Welcome())
	return gate.Welcome()
}

// fillStore replaces the fulfiller's store with one holding n notes of the given
// byte size each, authored by "author" so an author-shaped want names something
// real. Replacing rather than extending is deliberate: fulfillerSetup's store is
// bounded at eight, and a truncation test that silently lost its oldest note to
// eviction would measure the eviction instead of the budget.
func fillStore(f *Fulfiller, n, size int) {
	store := NewNoteStore(0)
	body := strings.Repeat("x", size)
	for i := 0; i < n; i++ {
		store.Put(Note{
			ID:      gateNoteID(i),
			Kind:    1,
			Author:  contact("author"),
			Content: body,
			Raw:     []byte(body),
		})
	}
	f.store = store
}

func gateNoteID(i int) string { return fmt.Sprintf("g%d", i) }

// gateNoteIDs is ids 0..n-1, in the order a requester would ask for them.
func gateNoteIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = gateNoteID(i)
	}
	return ids
}

// fetchAsking is a fetch for the named ids, seen on req-relay under the given
// handle. Handles vary per ask because the fulfiller damps a repeated content
// set (claimFetch) and a sweep that reused one handle would be declined for a
// reason that has nothing to do with the gate.
func fetchAsking(handle string, ids ...string) Note {
	req := FetchRequest{IDs: ids}.ToNote(contact("requester"))
	req.ID = handle
	req.SeenOn = []string{"req-relay"}
	return req
}

// payload returns the notes published to addr that are content: neither a
// coordination answer nor a claim marker. Doctrine 3 is about bytes handed over,
// and a marker is a fixed-size event no budget is spent on.
func payload(t *testing.T, dialer *recordingDialer, addr string) []Note {
	t.Helper()
	var out []Note
	for _, n := range dialer.published(addr) {
		switch n.Kind {
		case KindWantList, KindFulfillmentMarker, KindHave, KindFetchRequest, KindFetchReject, KindReferral:
			continue
		}
		out = append(out, n)
	}
	return out
}

func payloadBytes(notes []Note) int64 {
	var total int64
	for _, n := range notes {
		total += int64(len(n.Raw))
	}
	return total
}

func idsOfNotes(notes []Note) []string {
	out := make([]string, len(notes))
	for i, n := range notes {
		out[i] = n.ID
	}
	return out
}

// TestServeGate_KnownPeerIsServedExactlyAsBefore is the migration half of the
// acceptance: a peer with a day-one relationship — it follows us, so the follow
// graph answers with no history at all — must see no difference at either rung.
// Same Have announcement, same verbatim delivery, no cap, nothing declined.
func TestServeGate_KnownPeerIsServedExactlyAsBefore(t *testing.T) {
	f, dialer, state := referralSetup(t, nil)
	gateOn(t, f, state, serveScript{followsMe: []string{"requester"}})

	require.True(t, f.OnDiscovery(discoveryRequest()), "an inventory is an answer")
	require.True(t, f.OnFetch(fetchRequest(nil)), "and so is the content")

	sent := dialer.published("req-relay")
	var haves int
	for _, n := range sent {
		if n.Kind == KindHave {
			haves++
		}
	}
	assert.Equal(t, 1, haves, "the announcement a trusted peer always got")
	got := payload(t, dialer, "req-relay")
	require.Len(t, got, 1)
	assert.Equal(t, "n1", got[0].ID)
	assert.Equal(t, []byte("signed-n1"), got[0].Raw, "verbatim, as it was before the gate")

	snap := state.Snapshot(context.Background())
	assert.Equal(t, 1, snap.Providing.Answered.Have)
	assert.Equal(t, 1, snap.Providing.ServedItems, "uncapped: the one note asked for, the one note served")
	assert.Empty(t, snap.Providing.Declined, "nothing was refused, so nothing is recorded")
	assert.Empty(t, snap.Providing.Welcome, "no window opened for a peer that did not need one")
}

// TestServeGate_StrangerKeepsTheReferralButNotTheInventory is the ticket's first
// acceptance line: the want is not answered with an announcement of what we hold
// — but it is not silence either, because the referral is the answer that makes
// the network work and it names only authors the requester itself asked for.
func TestServeGate_StrangerKeepsTheReferralButNotTheInventory(t *testing.T) {
	// The directory knows "author" — the same pubkey whose note is in the store,
	// so this is "we hold it and will not list it" rather than a genuine miss.
	f, dialer, state := referralSetup(t, map[string]knownList{
		"author": {relays: []string{"wss://r1"}, age: time.Hour},
	})
	gateOn(t, f, state, serveScript{}) // every input installed, nothing to report

	require.True(t, f.OnDiscovery(authorWant("R", "author")), "a location is still an answer")

	hints := referrals(t, dialer, "req-relay")
	require.Len(t, hints, 1, "the referral survives the gate")
	assert.Equal(t, "author", hints[0].Author)
	for _, n := range dialer.published("req-relay") {
		assert.NotEqual(t, KindHave, n.Kind, "no inventory for a peer with no evidence behind it")
	}

	snap := state.Snapshot(context.Background())
	assert.Zero(t, snap.Providing.Answered.Have, "the panel agrees no ids were announced")
	assert.Equal(t, 1, snap.Providing.Answered.Referrals)
	assert.Empty(t, snap.Providing.Declined, "referring is an answer, not a decline")
}

// TestServeGate_StrangerNameSearchIsADirectoryAnswer pins the user-search
// exception: a name-search want is a small public-index answer, not an
// inventory of held content. An unknown requester still gets it; the gate
// keeps expensive inventory behind a relationship, not the directory.
func TestServeGate_StrangerNameSearchIsADirectoryAnswer(t *testing.T) {
	f, dialer, state := referralSetup(t, nil)
	gateOn(t, f, state, serveScript{}) // no relationship, no WoT opinion
	f.SetNameSearcher(func(query string, limit int) []string {
		require.Equal(t, "alice", query)
		return []string{"kind0-alice"}
	})

	req := WantList{Handle: "R", Query: "alice", Kinds: []int{0}}.ToNote(contact("requester"))
	req.SeenOn = []string{"req-relay"}
	require.True(t, f.OnDiscovery(req), "the name index answers an unknown requester")

	sent := dialer.published("req-relay")
	require.Len(t, sent, 1)
	have, ok := ParseHave(sent[0])
	require.True(t, ok)
	require.Equal(t, []string{"kind0-alice"}, have.IDs)

	snap := state.Snapshot(context.Background())
	assert.Equal(t, 1, snap.Providing.Answered.Have)
	assert.Equal(t, 1, snap.Providing.NameSearches)
	assert.Equal(t, 1, snap.Providing.NameSearchHits)
	assert.Empty(t, snap.Providing.Declined)
}

// TestServeGate_RefusedAskNamesTheGate is the same request with nowhere to
// refer. The decline has to say the gate refused, not that we hold nothing: that
// is the difference between "my peer is empty" and "my peer is gated", and the
// only way the new gate shows up on a screen at all.
func TestServeGate_RefusedAskNamesTheGate(t *testing.T) {
	f, dialer, state := referralSetup(t, nil) // no directory: nothing to refer to
	gateOn(t, f, state, serveScript{})

	assert.False(t, f.OnDiscovery(authorWant("R", "author")))
	assert.Empty(t, dialer.published("req-relay"), "a decline emits nothing at all")

	snap := state.Snapshot(context.Background())
	assert.Equal(t, 1, snap.Providing.Declined[ReasonUnknown],
		"the reason is the policy's own string, not a label this file invented")
}

// TestServeGate_DistrustedRequesterGetsSilence covers both rungs at once and
// counts every kind of emission: a FetchReject is an answer, and answering a
// peer we believe to be hostile tells it that we are here and that its request
// reached someone.
func TestServeGate_DistrustedRequesterGetsSilence(t *testing.T) {
	f, dialer, state := referralSetup(t, map[string]knownList{
		"author": {relays: []string{"wss://r1"}, age: time.Hour},
	})
	// One negative projection — the engine's own arithmetic (serve_policy_test.go
	// spells it out), below the base rate, so a bad report rather than an absent
	// one.
	gateOn(t, f, state, serveScript{wot: map[string]float64{"requester": 0.333}})

	assert.False(t, f.OnDiscovery(authorWant("R", "author")))
	assert.False(t, f.OnFetch(fetchRequest(nil)))

	assert.Empty(t, dialer.published("req-relay"),
		"no content, no referral, no marker and above all no reject")

	snap := state.Snapshot(context.Background())
	assert.Equal(t, 2, snap.Providing.Declined[ReasonWoTDistrusted],
		"unknown and distrusted are different keys; the first is absent here")
	assert.NotContains(t, snap.Providing.Declined, ReasonUnknown)
	assert.Zero(t, snap.Counters.Emitted.Have+snap.Counters.Emitted.Marker+
		snap.Counters.Emitted.Reject+snap.Counters.Emitted.Referrals,
		"the emission panel shows the same silence the dialer did")
}

// TestServeGate_ByteCapTruncatesRatherThanRefuses is the byte half of the
// welcome allowance: a stranger asking for eight notes a quarter-window each
// gets the prefix that fits, in the order it asked, and the window then reads as
// spent — on both rungs.
//
// The sizes are derived from the budget symbols rather than written out, so
// moving BudgetWelcomeBytes moves this test with it instead of quietly turning
// it into a second copy of the item-cap case.
func TestServeGate_ByteCapTruncatesRatherThanRefuses(t *testing.T) {
	f, dialer, state := referralSetup(t, nil)
	gateOn(t, f, state, serveScript{})
	var served [][]string
	f.SetServeRecorder(func(_ string, ids []string) { served = append(served, ids) })

	const asked = 8
	fillStore(f, asked, int(BudgetWelcomeBytes/4))

	require.True(t, f.OnFetch(fetchAsking("R", gateNoteIDs(asked)...)),
		"part of the ask is still an answer")

	got := payload(t, dialer, "req-relay")
	require.Len(t, got, 4, "a quarter of the window per note, so four notes")
	assert.LessOrEqual(t, payloadBytes(got), int64(BudgetWelcomeBytes), "the byte cap is the cap")
	assert.Equal(t, gateNoteIDs(4), idsOfNotes(got), "the prefix, in the order it was asked")
	require.Len(t, served, 1)
	assert.Equal(t, gateNoteIDs(4), served[0], "the ledger names only what actually went out")

	// The same stranger again: the window is per pubkey and now spent, and the
	// cheaper question is closed with it — a rate limit with a cheaper door in it
	// is not one.
	assert.False(t, f.OnFetch(fetchAsking("R2", gateNoteID(7))))
	assert.False(t, f.OnDiscovery(authorWant("R3", "author")))

	snap := state.Snapshot(context.Background())
	assert.Equal(t, 2, snap.Providing.Declined[ReasonExhausted], "both rungs, one reason")
	assert.Equal(t, 2, snap.Providing.WantsReceived.Fetch)
	assert.Equal(t, 1, snap.Providing.WantsReceived.Discovery)

	require.Len(t, snap.Providing.Welcome, 1, "the window the decline cites is on the panel")
	row := snap.Providing.Welcome[0]
	assert.Equal(t, "requester", row.Pubkey)
	assert.Equal(t, payloadBytes(got), row.BytesUsed,
		"charged for the bytes delivered, not for the bytes reserved")
	assert.Equal(t, len(got), row.ItemsUsed)
	assert.Equal(t, BudgetWelcomeWindow, row.WindowEndsAt.Sub(row.WindowOpens),
		"the window the screen reports is the one the meter enforces")
}

// TestServeGate_ItemCapTruncatesLargeAsks is the allowance's other half, which
// exists because the byte cap cannot see it: an ask for a flood of small notes
// moves almost nothing per item, so only a count bounds it.
func TestServeGate_ItemCapTruncatesLargeAsks(t *testing.T) {
	f, dialer, state := referralSetup(t, nil)
	gateOn(t, f, state, serveScript{})

	const asked = BudgetWelcomeItems + 8
	fillStore(f, asked, 64)

	require.True(t, f.OnFetch(fetchAsking("R", gateNoteIDs(asked)...)))

	got := payload(t, dialer, "req-relay")
	assert.Len(t, got, BudgetWelcomeItems, "the count binds where the bytes do not")
	assert.Less(t, payloadBytes(got), int64(BudgetWelcomeBytes),
		"and this is the request shape that proves the byte cap is not the only one needed")
}

// TestServeGate_SpentWindowIsSilenceOnBothRungs starts from the spent window
// rather than reaching it through a delivery, so the two rungs are compared with
// nothing else different about the fixture.
func TestServeGate_SpentWindowIsSilenceOnBothRungs(t *testing.T) {
	f, dialer, state := referralSetup(t, map[string]knownList{
		"author": {relays: []string{"wss://r1"}, age: time.Hour},
	})
	meter := gateOn(t, f, state, serveScript{})
	meter.Reserve("requester", BudgetWelcomeItems, BudgetWelcomeBytes)

	assert.False(t, f.OnFetch(fetchRequest(nil)))
	assert.False(t, f.OnDiscovery(authorWant("R2", "author")))
	assert.Empty(t, dialer.published("req-relay"), "not even the referral")

	snap := state.Snapshot(context.Background())
	assert.Equal(t, 2, snap.Providing.Declined[ReasonExhausted])
	assert.NotContains(t, snap.Providing.Declined, ReasonWoTDistrusted,
		"a rate limit is not a bad reputation; the panel must not imply one")
}

// TestServeGate_FailedDeliveryRefundsTheWindow is the meter's other half: a
// booking is for bytes that left, and a send that failed at every endpoint handed
// over nothing, so it must cost the requester nothing either. Without the refund
// a relay outage would spend every stranger's window for nothing.
func TestServeGate_FailedDeliveryRefundsTheWindow(t *testing.T) {
	f, dialer, state := referralSetup(t, nil)
	meter := gateOn(t, f, state, serveScript{})
	var served [][]string
	f.SetServeRecorder(func(_ string, ids []string) { served = append(served, ids) })

	fillStore(f, 4, int(BudgetWelcomeBytes/4))
	dialer.refuse = true

	assert.False(t, f.OnFetch(fetchAsking("R", gateNoteIDs(4)...)))
	assert.Empty(t, served, "a failed delivery is not contribution")

	rows := meter.Readout()
	require.Len(t, rows, 1, "the window exists; it is empty, not absent")
	assert.Zero(t, rows[0].BytesUsed, "the booking came back")
	assert.Zero(t, rows[0].ItemsUsed)

	snap := state.Snapshot(context.Background())
	assert.Equal(t, 1, snap.Providing.Declined["delivery-failed"])
	assert.Zero(t, snap.Providing.ServedItems)
}

// TestServeGate_SweepCannotOutrunTheWindow is doctrine 3 at the seam: a
// requester repeating the ask the way a gap-fill does — new handle, new event
// id, overlapping content — gets the window in total, not per attempt.
//
// The asks overlap deliberately (a sweep re-asks what it has not been given), so
// the meter is the only thing that could bound the total: the handle claim does
// not fire on a fresh handle, and claimFetch does not fire on a different id set.
func TestServeGate_SweepCannotOutrunTheWindow(t *testing.T) {
	f, dialer, state := referralSetup(t, nil)
	gateOn(t, f, state, serveScript{})

	const rounds, width = 6, 6
	const size = int(BudgetWelcomeBytes / 8)
	fillStore(f, rounds*width, size)

	for round := 0; round < rounds; round++ {
		ids := make([]string, 0, width)
		for i := round; i < round+width; i++ {
			ids = append(ids, gateNoteID(i))
		}
		f.OnFetch(fetchAsking(fmt.Sprintf("H%d", round), ids...))
	}

	got := payload(t, dialer, "req-relay")
	assert.NotEmpty(t, got, "the gate is a limit, not a wall; empty here would be its own bug")
	assert.LessOrEqual(t, payloadBytes(got), int64(BudgetWelcomeBytes),
		"one window's worth of bytes across the whole sweep, whatever the requester's handle discipline")
	assert.LessOrEqual(t, len(got), BudgetWelcomeItems)
	assert.Less(t, len(got), rounds*width,
		"the sweep asked for more than one window holds; if this ever delivers everything, the cap is off")

	snap := state.Snapshot(context.Background())
	assert.Equal(t, len(got), snap.Providing.ServedItems,
		"the count on the panel is the count on the wire")
}

// TestServeGate_NoPolicyKeepsTheLegacyReason is the escape hatch's contract:
// with no policy installed the node behaves and reports exactly as it did before
// this ticket, decline string included — un-migrated hosts and the existing
// snapshot assertions already read "trust-gate", and a node that has migrated is
// supposed to be visible as the absence of it.
func TestServeGate_NoPolicyKeepsTheLegacyReason(t *testing.T) {
	below, _, view := fulfillerSetup(t, oracle{"requester": 0.1}, 0.5)
	state := NewNetState(view, nil)
	below.SetCoordRecorder(state)

	assert.False(t, below.OnDiscovery(discoveryRequest()), "the legacy threshold still refuses")
	assert.False(t, below.OnFetch(fetchRequest(nil)))

	snap := state.Snapshot(context.Background())
	assert.Equal(t, 2, snap.Providing.Declined[ReasonTrustGate])
	assert.NotContains(t, snap.Providing.Declined, ReasonUnknown,
		"a node with no policy must not look like it is running the new gate")
	assert.Nil(t, snap.Providing.Welcome, "no meter, so no rows — not rows of zeros")

	// And this binary's pre-ticket posture — nil oracle, serve everyone — is
	// untouched by any of the above: both rungs answer, nothing declined.
	open, dialer, stateOpen := referralSetup(t, nil)
	require.True(t, open.OnDiscovery(discoveryRequest()))
	require.True(t, open.OnFetch(fetchRequest(nil)))
	assert.Len(t, payload(t, dialer, "req-relay"), 1)

	snapOpen := stateOpen.Snapshot(context.Background())
	assert.Empty(t, snapOpen.Providing.Declined)
	assert.Equal(t, 1, snapOpen.Providing.ServedItems)
}
