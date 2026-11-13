package rendezvous_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// people_test.go pins the people-in-tag read (people-discovery ticket
// 01): serves outrank posts, activity decays by the half-life, the WoT
// prior lifts a trusted peer above an equally-active unknown, self is
// excluded, and an unknown tag is honestly empty.

func recordActivity(t *testing.T, store repository.Store, tag, subject, kind string, observations int, lastSeen int64) {
	t.Helper()
	require.NoError(t, store.TagActivity().RecordTagActivity(context.Background(),
		network.TagActivityEntry{Tag: tag, Subject: subject, Kind: kind,
			Observations: observations, LastSeen: lastSeen}))
}

func peopleInTag(t *testing.T, e interface {
	Handle(ctx context.Context, moduleID, op string, payload []byte) ([]byte, error)
}, tag string) rendezvous.PeopleInTagResponse {
	t.Helper()
	raw, err := json.Marshal(rendezvous.PeopleInTagRequest{Tag: tag})
	require.NoError(t, err)
	out, err := e.Handle(context.Background(), "rendezvous", "people.activeInTag", raw)
	require.NoError(t, err, "people.activeInTag(%s)", tag)
	var resp rendezvous.PeopleInTagResponse
	require.NoError(t, json.Unmarshal(out, &resp))
	return resp
}

func TestPeopleInTag_RanksServesDecayAndPrior(t *testing.T) {
	e, id, store := contributionSetup(t)
	now := time.Now().Unix()
	old := time.Now().Add(-3 * network.PeopleActivityHalfLife).Unix()

	// A trusted peer with the same posting weight as an unknown one —
	// the WoT prior must lift them above.
	require.NoError(t, store.WoT().SaveSelfRating(context.Background(), "", "dave-key",
		wot.FromLean(1.0, wot.OverrideMass), time.Now()))

	recordActivity(t, store, "mycology", "alice-key", network.TagActivityKindPeer, 10, now)
	recordActivity(t, store, "mycology", "bob-key", network.TagActivityKindPeerServe, 3, now)
	recordActivity(t, store, "mycology", "carol-key", network.TagActivityKindPeer, 10, old)
	recordActivity(t, store, "mycology", "dave-key", network.TagActivityKindPeer, 10, now)
	recordActivity(t, store, "mycology", id.Signer.Pubkey(), network.TagActivityKindPeer, 99, now)
	recordActivity(t, store, "other-tag", "alice-key", network.TagActivityKindPeer, 50, now)

	resp := peopleInTag(t, e, "mycology")
	require.Len(t, resp.People, 4, "self excluded, other-tag evidence ignored")

	dave, bob, alice, carol := resp.People[0], resp.People[1], resp.People[2], resp.People[3]
	require.Equal(t, "dave-key", dave.Pubkey, "trusted peer with equal activity tops the list")
	require.Equal(t, "bob-key", bob.Pubkey, "3 serves (15 weighted) outrank 10 posts")
	require.True(t, bob.Serves, "serve evidence is named in the response")
	require.Equal(t, "alice-key", alice.Pubkey)
	require.False(t, alice.Serves)
	require.Equal(t, "carol-key", carol.Pubkey, "three half-lives of decay sink the equal poster")
	require.Greater(t, dave.Score, alice.Score, "the prior multiplies, not replaces, activity")
	require.Greater(t, bob.Score, alice.Score)
	require.Greater(t, alice.Score, carol.Score)
}

func TestPeopleInTag_UnknownTagIsHonestEmpty(t *testing.T) {
	e, _, _ := contributionSetup(t)

	resp := peopleInTag(t, e, "tag-nobody-knows")
	require.Empty(t, resp.People, "a cold tag reports nobody rather than guessing")
}
