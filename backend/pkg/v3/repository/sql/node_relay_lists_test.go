package sql_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func relayInbox(id string) repository.AdvertisedRelay {
	return repository.AdvertisedRelay{RelayID: id, Role: repository.RelayListRoleInbox}
}

func relayOutbox(id string) repository.AdvertisedRelay {
	return repository.AdvertisedRelay{RelayID: id, Role: repository.RelayListRoleOutbox}
}

// TestNodeRelayListRepo_ReplaceAllRoundTrip pins the wholesale-
// replacement contract: a newer edition replaces the pubkey's whole
// advertised list (dropped relays vanish), the follow repo's shape.
func TestNodeRelayListRepo_ReplaceAllRoundTrip(t *testing.T) {
	r := newFollowStore(t).NodeRelayLists()
	ctx := context.Background()

	require.NoError(t, r.ReplaceAll(ctx, "alice",
		[]repository.AdvertisedRelay{relayInbox("wss://a.example"), relayOutbox("wss://b.example")}, 100))
	relays, err := r.List(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, []repository.AdvertisedRelay{
		relayInbox("wss://a.example"),
		relayOutbox("wss://b.example"),
	}, relays)

	// A newer edition drops the outbox and adds another inbox — that
	// is what a kind 10002 replacement is.
	require.NoError(t, r.ReplaceAll(ctx, "alice",
		[]repository.AdvertisedRelay{relayInbox("wss://a.example"), relayInbox("wss://c.example")}, 200))
	relays, err = r.List(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, []repository.AdvertisedRelay{
		relayInbox("wss://a.example"),
		relayInbox("wss://c.example"),
	}, relays)
}

// TestNodeRelayListRepo_StaleEditionIsRejected proves the timestamp
// guard: a replayed older edition cannot resurrect a relay a newer
// one removed.
func TestNodeRelayListRepo_StaleEditionIsRejected(t *testing.T) {
	r := newFollowStore(t).NodeRelayLists()
	ctx := context.Background()

	require.NoError(t, r.ReplaceAll(ctx, "alice",
		[]repository.AdvertisedRelay{relayInbox("wss://a.example")}, 200))
	// A late replay of an older edition that still carried the
	// outbox the newer one dropped.
	require.NoError(t, r.ReplaceAll(ctx, "alice",
		[]repository.AdvertisedRelay{relayInbox("wss://a.example"), relayOutbox("wss://b.example")}, 100))

	relays, err := r.List(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, []repository.AdvertisedRelay{relayInbox("wss://a.example")}, relays)
}

// TestNodeRelayListRepo_EmptyEditionWins: an edition that empties the
// list must take effect (the version anchor keeps the high-water mark
// so the emptiness is not reverted by a stale replay) — the
// follow_lists anchor reasoning, verbatim.
func TestNodeRelayListRepo_EmptyEditionWins(t *testing.T) {
	r := newFollowStore(t).NodeRelayLists()
	ctx := context.Background()

	require.NoError(t, r.ReplaceAll(ctx, "alice",
		[]repository.AdvertisedRelay{relayInbox("wss://a.example")}, 200))
	require.NoError(t, r.ReplaceAll(ctx, "alice", nil, 300))

	relays, err := r.List(ctx, "alice")
	require.NoError(t, err)
	assert.Empty(t, relays)

	// The stale replay of the pre-emptying edition cannot resurrect it.
	require.NoError(t, r.ReplaceAll(ctx, "alice",
		[]repository.AdvertisedRelay{relayInbox("wss://a.example")}, 250))
	relays, err = r.List(ctx, "alice")
	require.NoError(t, err)
	assert.Empty(t, relays)
}

// TestNodeRelayListRepo_ListAllAndHolders pins the map's two reads:
// the Provision seed (every row, per pubkey) and the relay-node
// membership (who advertises one relay, with the role each gave it).
func TestNodeRelayListRepo_ListAllAndHolders(t *testing.T) {
	r := newFollowStore(t).NodeRelayLists()
	ctx := context.Background()

	require.NoError(t, r.ReplaceAll(ctx, "alice",
		[]repository.AdvertisedRelay{relayInbox("wss://shared.example"), relayOutbox("wss://b.example")}, 100))
	require.NoError(t, r.ReplaceAll(ctx, "bob",
		[]repository.AdvertisedRelay{
			{RelayID: "wss://shared.example", Role: repository.RelayListRoleBoth},
		}, 100))

	all, err := r.ListAll(ctx)
	require.NoError(t, err)
	require.Len(t, all, 3) // alice: shared+b, bob: shared

	holders, err := r.Holders(ctx, "wss://shared.example")
	require.NoError(t, err)
	assert.ElementsMatch(t, []repository.RelayListHoldersRow{
		{Pubkey: "alice", Role: repository.RelayListRoleInbox},
		{Pubkey: "bob", Role: repository.RelayListRoleBoth},
	}, holders)
}

// TestNodeRelayListRepo_ListVersion is the age half of what a referral
// has to prove: List says which relays an author advertised, this says
// how long ago they said it. The case worth a test is the emptied list —
// reading MAX(updated_at) over the rows would report "never" for an
// author who most recently said "nowhere", and the anchor is what keeps
// the date without the rows.
func TestNodeRelayListRepo_ListVersion(t *testing.T) {
	r := newFollowStore(t).NodeRelayLists()
	ctx := context.Background()

	fresh, err := r.ListVersion(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, int64(0), fresh, "nothing ever stored is not the same fact as stored at the epoch")

	require.NoError(t, r.ReplaceAll(ctx, "alice",
		[]repository.AdvertisedRelay{relayOutbox("wss://a.example")}, 200))
	stored, err := r.ListVersion(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, int64(200), stored)

	// A rejected stale replay moves nothing: the guard in ReplaceAll and
	// this read agree about which edition is current.
	require.NoError(t, r.ReplaceAll(ctx, "alice",
		[]repository.AdvertisedRelay{relayOutbox("wss://old.example")}, 100))
	stored, err = r.ListVersion(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, int64(200), stored)

	require.NoError(t, r.ReplaceAll(ctx, "alice", nil, 300))
	emptied, err := r.ListVersion(ctx, "alice")
	require.NoError(t, err)
	rows, err := r.List(ctx, "alice")
	require.NoError(t, err)
	assert.Empty(t, rows)
	assert.Equal(t, int64(300), emptied,
		"an emptied list keeps the date it was emptied, so its age is still knowable")
}

// TestRatingRepo_AvgAgreementByAuthor pins the network map's agreement
// axis: self's own compass ratings averaged per author, derived rows
// excluded (a repost's agreement is the wire's lean, not a stated
// value), authors never rated absent from the map.
func TestRatingRepo_AvgAgreementByAuthor(t *testing.T) {
	s := newFollowStore(t)
	r := s.Ratings()
	ctx := context.Background()

	// Two compass ratings of alice's posts (+1, -0.5 -> avg 0.25), one
	// of bob's (-1), and a derived repost row of carol's that must not
	// count. Notes are seeded first: ratings FK to notes(id).
	require.NoError(t, s.Notes().Save(ctx, testNoteByAuthor("p1", "alice", 1)))
	require.NoError(t, s.Notes().Save(ctx, testNoteByAuthor("p2", "alice", 2)))
	require.NoError(t, s.Notes().Save(ctx, testNoteByAuthor("p3", "bob", 3)))
	require.NoError(t, s.Notes().Save(ctx, testNoteByAuthor("p4", "carol", 4)))
	seed := []repository.Rating{
		{PostID: "p1", RaterPubkey: "self", AuthorPubkey: "alice", Agreement: 1, Quality: 1, CreatedAt: 1, Source: "compass"},
		{PostID: "p2", RaterPubkey: "self", AuthorPubkey: "alice", Agreement: -0.5, Quality: 1, CreatedAt: 2, Source: "compass"},
		{PostID: "p3", RaterPubkey: "self", AuthorPubkey: "bob", Agreement: -1, Quality: 1, CreatedAt: 3, Source: "compass"},
		{PostID: "p4", RaterPubkey: "self", AuthorPubkey: "carol", Agreement: 1, Quality: 1, CreatedAt: 4, Source: "repost", SourceEventID: "evt4"},
	}
	for _, rt := range seed {
		require.NoError(t, r.Save(ctx, rt))
	}

	avg, err := r.AvgAgreementByAuthor(ctx, "self")
	require.NoError(t, err)
	assert.InDelta(t, 0.25, avg["alice"], 1e-9)
	assert.InDelta(t, -1.0, avg["bob"], 1e-9)
	assert.NotContains(t, avg, "carol")
}
