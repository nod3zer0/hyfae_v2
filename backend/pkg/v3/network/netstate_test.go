package network

// Tests for the coordination snapshot (relays-as-trackers ticket 08): that
// the instrument reports what was recorded (so an assertion and a screen
// cannot drift), that it stays readable when half of it is unwired (a
// diagnostics path must not crash the thing it observes), and — the one that
// earns its keep — that no field in it can hold a payload.

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// payloadFieldNames are the slots a note body, a search query, a media path
// or a decrypted DM could plausibly land in. The snapshot's whole claim to
// being shareable is that it has none of them: pubkeys, relay URLs, counters,
// durations and reason strings only.
//
// What this proves and what it does not: it fails the moment someone adds a
// `Content`, `Snippet`, `Subject`, `MediaURL` to a panel — the realistic
// regression, since the panel is extended by whoever is debugging next. It
// cannot prove a *string* field is never abused (LastError is free text and
// stays that way on purpose: the error behind a dead relay is the answer to
// the support question), so the ban is on the slot, not on the value.
var payloadFieldNames = []string{
	"content", "body", "text", "raw", "data", "payload", "snippet", "preview",
	"subject", "title", "query", "search", "path", "uri", "media", "attachment",
	"message", "note", "post", "secret", "private",
}

func walkFields(t *testing.T, typ reflect.Type, path string, out *[]string) {
	t.Helper()
	switch typ.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
		walkFields(t, typ.Elem(), path+"[]", out)
	case reflect.Struct:
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if !field.IsExported() {
				continue
			}
			name := path + "." + field.Name
			*out = append(*out, name)
			walkFields(t, field.Type, name, out)
		}
	}
}

// payloadViolations applies the banned-name rule to a walked field list,
// skipping documented exceptions (the search-visibility ticket: the
// standing-query rows mirror the user's OWN query back at them — the
// row that answers "what did I ask the network for" cannot exist
// without it, and the row never leaves the node it was asked from).
func payloadViolations(names []string, exempt map[string]bool) []string {
	var out []string
	for _, name := range names {
		if exempt[name] {
			continue
		}
		lower := strings.ToLower(name)
		for _, banned := range payloadFieldNames {
			if lower == banned || strings.HasSuffix(lower, banned) {
				out = append(out, name)
			}
		}
	}
	return out
}

func TestSnapshot_HasNoPayloadShapedField(t *testing.T) {
	var names []string
	walkFields(t, reflect.TypeOf(CoordSnapshot{}), "CoordSnapshot", &names)

	assert.Empty(t, payloadViolations(names, map[string]bool{
		// The standing-query row's Query field is the one deliberate
		// exception (the search-visibility ticket): the user's OWN ask
		// mirrored back at them — the row that answers "what did I ask
		// the network for" cannot exist without it, and the row never
		// leaves the node it was asked from. Every other banned-named
		// slot must stay absent.
		"CoordSnapshot.Reading.Pending.SearchWants[].Query": true,
	}),
		"the snapshot's shareability rests on carrying no payload-shaped slot; SearchWants.Query is the documented exception, nothing else is")

	// The walk itself under test: an empty list here would make the loop
	// above vacuously pass forever, which is the failure mode every
	// reflection guard has.
	assert.Contains(t, names, "CoordSnapshot.Providing.Declined")
	assert.Contains(t, names, "CoordSnapshot.Reading.Relays[].LastError")
	assert.Contains(t, names, "CoordSnapshot.Reading.Pending.SearchWants[].Query",
		"the standing-query rows are part of the walked shape")
	assert.Greater(t, len(names), 20, "the walk stopped early; a new panel would slip past the guard")
}

func TestNetState_CountersAreTheSingleSource(t *testing.T) {
	state := NewNetState(nil, nil)

	for i := 0; i < 3; i++ {
		state.RecordEmitted("discovery")
	}
	state.RecordEmitted("fetch")
	// The kind this tree added last (ticket 04d). It is in this table rather than
	// its own test because the recorder's documented rule is that an unknown kind
	// string is DROPPED — so the guard that a new kind reached the screen is
	// exactly "the tally the snapshot reports moved".
	state.RecordReceived("discovery")
	state.RecordReceived("relayList")
	state.RecordAnswered("have")
	state.RecordDeclined("not-followed")
	state.RecordDeclined("not-followed")
	state.RecordDeclined("")
	state.RecordServed("peer-a", 4)
	state.RecordServed("peer-a", 1)
	state.RecordServed("peer-b", 2)
	state.RecordSearch("name", 0)
	state.RecordSearch("name", 2)
	state.RecordSearch("dtag", 0)

	snap := state.Snapshot(context.Background())

	assert.Equal(t, RequestCounts{Discovery: 3, Fetch: 1}, snap.Counters.Emitted,
		"what we sent is what was recorded, nothing else")
	assert.Equal(t, RequestCounts{Discovery: 1, RelayLists: 1}, snap.Providing.WantsReceived)
	assert.Equal(t, RequestCounts{Have: 1}, snap.Providing.Answered)
	assert.Equal(t, map[string]int{"not-followed": 2, "unspecified": 1}, snap.Providing.Declined,
		"an unlabelled refusal is counted under its own key rather than dropped")
	assert.Equal(t, 7, snap.Providing.ServedItems)
	assert.Equal(t, 2, snap.Providing.ServedPeers)
	assert.Equal(t, map[string]int{"peer-a": 5, "peer-b": 2}, snap.Providing.ServedTo)
	assert.Equal(t, 2, snap.Providing.NameSearches)
	assert.Equal(t, 1, snap.Providing.NameSearchHits, "a search that answered empty is not a hit")
	assert.Equal(t, 1, snap.Providing.DTagSearches)
	assert.Zero(t, snap.Providing.DTagSearchHits)
}

// An unwired recorder is the normal posture for a unit test standing one
// component, and a nil one is what a partially-built node hands a component:
// both must count nothing and break nothing.
func TestNetState_NilAndUnwiredAreReadable(t *testing.T) {
	var nilState *NetState
	assert.Equal(t, CoordSnapshot{}.Reading, nilState.Snapshot(context.Background()).Reading,
		"a nil recorder answers empty rather than panicking")

	empty := NewNetState(nil, nil)
	snap := empty.Snapshot(context.Background())
	assert.Nil(t, snap.Reading.Relays)
	assert.Equal(t, PendingReadout{}, snap.Reading.Pending)
	assert.Zero(t, snap.Indexing.NodeRelayRows)
	assert.False(t, snap.Indexing.OwnList.Published)
	assert.Equal(t, -1.0, snap.Indexing.NewestListAgeSeconds, "unknown staleness is not zero seconds")

	// The recorder methods on a nil receiver: how an unwired Fulfiller calls in.
	nilState.RecordDeclined("whatever")
	nilState.RecordServed("peer", 1)
	nilState.SetOwnRelayList([]string{"wss://x"}, time.Now())
}

func TestNetState_OwnRelayListAndIndexReader(t *testing.T) {
	state := NewNetState(nil, nil)
	stamped := time.Now().Add(-90 * time.Second)
	state.SetOwnRelayList([]string{"wss://write.example"}, stamped)

	state.SetIndexReader(indexReaderFunc(func(ctx context.Context, now time.Time) (IndexingPanel, error) {
		return IndexingPanel{NodeRelayRows: 12, NodeRelayHolders: 4, NewestListAgeSeconds: 60, HeldAuthors: 7}, nil
	}))

	snap := state.Snapshot(context.Background())
	assert.Equal(t, 12, snap.Indexing.NodeRelayRows)
	assert.Equal(t, 4, snap.Indexing.NodeRelayHolders)
	assert.Equal(t, 7, snap.Indexing.HeldAuthors)
	require.True(t, snap.Indexing.OwnList.Published)
	assert.Equal(t, []string{"wss://write.example"}, snap.Indexing.OwnList.Relays)
	assert.True(t, snap.Indexing.OwnList.PublishedAt.Equal(stamped))

	// A failing store read leaves the live panels intact: half a snapshot
	// still answers "are we connected to anything".
	state.SetIndexReader(indexReaderFunc(func(ctx context.Context, now time.Time) (IndexingPanel, error) {
		return IndexingPanel{}, assert.AnError
	}))
	snap = state.Snapshot(context.Background())
	assert.Zero(t, snap.Indexing.NodeRelayRows)
	assert.True(t, snap.Indexing.OwnList.Published, "our own published list is not the store's to lose")
}

func TestBackfill_PendingIsOrderedAndReadOnly(t *testing.T) {
	older := time.Now().Add(-3 * time.Minute)
	newer := time.Now().Add(-time.Minute)
	b := &Backfill{
		wanted:          map[string]time.Time{"a": older, "b": newer},
		fetches:         map[string]*fetchState{"h1": {ids: []string{"x"}}},
		pendingIDs:      map[string]time.Time{"new": newer, "old": older},
		pendingProfiles: map[string]time.Time{"peer": newer},
		pendingReplies:  map[string]replyWait{"root1": {requestedAt: newer}},
		closedWants:     map[string]closedWant{"h1": {dTag: "article-1", author: "alice", requestedAt: older}},
		now:             time.Now,
	}

	first := b.Pending()
	assert.Equal(t, 2, first.WantedIDs)
	assert.Equal(t, 1, first.InFlightFetches)
	require.Len(t, first.OnDemandIDs, 2)
	assert.Equal(t, "old", first.OnDemandIDs[0].ID, "oldest first, so the export reads as a queue")
	assert.Equal(t, []RequestReadout{{ID: "peer", RequestedAt: newer}}, first.OnDemandProfiles)
	assert.Equal(t, []RequestReadout{{ID: "root1", RequestedAt: newer}}, first.OnDemandReplies)
	require.Len(t, first.WantedIDList, 2, "the automatic side is itemized too (ticket 14), not just counted")
	assert.Equal(t, "a", first.WantedIDList[0].ID, "oldest first, same as the on-demand lists")
	assert.Equal(t, []RequestReadout{{ID: "article-1", RequestedAt: older}}, first.ClosedDiscoveryWants)

	// Reading clears nothing — a polled screen must not change what the next
	// sweep chases, which is what separates this from IsPending.
	assert.Equal(t, first, b.Pending())

	var none *Backfill
	assert.Equal(t, PendingReadout{}, none.Pending())
}

func TestBackfill_CancelOnDemandRemovesOnlyTheNamedEntry(t *testing.T) {
	b := &Backfill{
		pendingIDs:      map[string]time.Time{"keep": {}, "drop": {}},
		pendingProfiles: map[string]time.Time{"keep": {}, "drop": {}},
		pendingReplies:  map[string]replyWait{"keep": {}, "drop": {}},
	}

	b.CancelOnDemandID("drop")
	b.CancelOnDemandProfile("drop")
	b.CancelOnDemandReplies("drop")

	assert.Equal(t, map[string]time.Time{"keep": {}}, b.pendingIDs)
	assert.Equal(t, map[string]time.Time{"keep": {}}, b.pendingProfiles)
	assert.Equal(t, map[string]replyWait{"keep": {}}, b.pendingReplies)

	// Cancelling something already gone is a no-op, not a panic — the
	// screen and the backend can race (satisfied vs. user tapped cancel)
	// and both outcomes must land safely.
	assert.NotPanics(t, func() {
		b.CancelOnDemandID("drop")
		b.CancelOnDemandProfile("never-existed")
		b.CancelOnDemandReplies("never-existed")
	})

	var none *Backfill
	assert.NotPanics(t, func() {
		none.CancelOnDemandID("x")
		none.CancelOnDemandProfile("x")
		none.CancelOnDemandReplies("x")
	})
}

// TestSnapshot_RecordsWhatTheFulfillerDecided is the drift guard the ticket
// names, at the smallest honest size: drive the real decision path and assert
// the snapshot says what the code just decided — including *which* reason,
// since a panel that counts refusals without saying why answers none of the
// questions it exists for.
func TestSnapshot_RecordsWhatTheFulfillerDecided(t *testing.T) {
	const (
		stranger = "bb000000000000000000000000000000000000000000000000000000000000000"
		friend   = "cc000000000000000000000000000000000000000000000000000000000000000"
	)
	contact := func(pk string) social.Contact {
		return social.Contact{Node: social.Node{Pubkey: pk}}
	}
	state := NewNetState(nil, nil)
	f := NewFulfiller(nil, nil, contact("aa"))
	f.SetCoordRecorder(state)

	// Below the trust line: received, and declined with the reason the code
	// returned rather than a generic "no".
	require.False(t, f.OnDiscovery(WantList{Handle: "h1", Query: "alice"}.ToNote(contact(stranger))))
	snap := state.Snapshot(context.Background())
	assert.Equal(t, RequestCounts{Discovery: 1}, snap.Providing.WantsReceived,
		"a request we saw was still a request we saw")
	// The trust gate no longer declines the want plane; the stranger's
	// name-search want reaches the index seam and is declined there for
	// the honest reason: no name index installed.
	assert.Equal(t, map[string]int{"no-name-index": 1}, snap.Providing.Declined)

	// A trusted peer, but this node has no name index installed: a different
	// reason. The two must not collapse into one bucket, or the panel cannot
	// tell "we do not trust them" from "we cannot answer this kind of want".
	require.False(t, f.OnDiscovery(WantList{Handle: "h2", Query: "bob"}.ToNote(contact(friend))))
	snap = state.Snapshot(context.Background())
	assert.Equal(t, RequestCounts{Discovery: 2}, snap.Providing.WantsReceived)
	assert.Equal(t, map[string]int{"no-name-index": 2}, snap.Providing.Declined)
	assert.Zero(t, snap.Counters.Emitted.Discovery, "nothing left this node in either case")

	// Unwired is the same code path with no recorder installed: the same
	// answers, no counting, no panic — the reason the field defaults to
	// (*NetState)(nil) instead of a nil interface.
	quiet := NewFulfiller(nil, nil, contact("aa"))
	assert.False(t, quiet.OnDiscovery(WantList{Handle: "h3", Query: "alice"}.ToNote(contact(stranger))),
		"still false: no name index installed is the decline now")
}

// indexReaderFunc adapts a closure to IndexReader for these tests.
type indexReaderFunc func(ctx context.Context, now time.Time) (IndexingPanel, error)

func (f indexReaderFunc) ReadIndexing(ctx context.Context, now time.Time) (IndexingPanel, error) {
	return f(ctx, now)
}

// The relay rows carry the credit the coverage selection compares, so a
// screenshot of net.state can show what this node measured about each relay
// (relays-as-trackers ticket 03). One row per relay the view knows, credit from
// the ranker the composition root installed on both consumers.
func TestNetState_RelayRowsCarryMeasuredUsefulness(t *testing.T) {
	view := NewNetworkView()
	// Liveness records, which is what the panel lists: a relay this node has
	// dialed at least once.
	for i, id := range []string{"r-good", "r-idle"} {
		relayType := RelayOutbox
		if i == 1 {
			relayType = RelayTemp
		}
		relay := relayA(id, relayType)
		view.PinRelay(relay)
		view.RecordDial(Endpoint{Relay: relay}, nil)
	}
	view.SetDemoted("r-good", time.Now().Add(time.Hour))
	state := NewNetState(view, nil)

	rank := NewRelayRanker()
	rank.now = func() time.Time { return refNow }
	rank.RecordServed("r-good")
	state.SetRelayRanker(rank)

	rows := map[string]RelayReadout{}
	for _, r := range state.Snapshot(context.Background()).Reading.Relays {
		rows[r.ID] = r
	}
	require.Len(t, rows, 2, "one row per relay the view knows, whatever the ranker thinks")
	assert.Positive(t, rows["r-good"].Usefulness)
	assert.Equal(t, "outbox", rows["r-good"].RelayType)
	assert.True(t, rows["r-good"].Demoted)
	assert.Equal(t, "temp", rows["r-idle"].RelayType)
	assert.False(t, rows["r-idle"].Demoted)
	assert.Zero(t, rows["r-idle"].Usefulness, "unevidenced is not the same as disfavoured, and the panel must not imply it is")

	// Unwired: the column exists and reads zero, rather than the rows going
	// missing on a host that is not measuring.
	plain := NewNetState(view, nil)
	for _, r := range plain.Snapshot(context.Background()).Reading.Relays {
		assert.Zero(t, r.Usefulness)
	}
}
