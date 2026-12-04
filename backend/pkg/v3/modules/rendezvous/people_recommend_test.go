package rendezvous_test

import (
	"context"
	"encoding/json"
	"testing"

	"time"

	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// people_recommend_test.go pins the trust-context enrichment of the
// people.recommend read: each suggested person carries (a) how many of
// the reader's follows also follow them (Mutuals), (b) how many of the
// reader's own vouches also vouch them (Vouches), (c) the reader's
// overall-axis standing for them (Trust), and (d) whether the reader
// themselves vouches them (VouchedByViewer).

func peopleRecommend(t *testing.T, e interface {
	Handle(ctx context.Context, moduleID, op string, payload []byte) ([]byte, error)
}) rendezvous.PeopleRecommendResponse {
	t.Helper()
	out, err := e.Handle(context.Background(), "rendezvous", "people.recommend", nil)
	require.NoError(t, err)
	var resp rendezvous.PeopleRecommendResponse
	require.NoError(t, json.Unmarshal(out, &resp))
	return resp
}

func seedRecommendEvidence(t *testing.T, store repository.Store, now int64) {
	t.Helper()
	recordActivity(t, store, "mycology", "alice-key", network.TagActivityKindPeer, 10, now)
}

// peopleRecommendSetup is contributionSetup with a test-owned follow
// graph the test can seed directly (the module builds its co-follow
// evidence from the relayhost's graph, not from any store row).
func peopleRecommendSetup(t *testing.T) (*engine.Engine, string, repository.Store, *social.FollowGraph) {
	t.Helper()
	id, err := identity.Generate()
	require.NoError(t, err)
	self := id.Signer.Pubkey()

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, self, nil), view)
	conn.RegisterDialer(fakeDialer{})
	follows := social.NewFollowGraph()
	pub := &recordingPublisher{}
	queue := network.NewDeliveryQueueFunc(pub.publish)
	h := &host{view: view, conn: conn, follows: follows, queue: queue, pub: pub}
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost":  h.HyfaeModule(),
		"rendezvous": (&rendezvous.Rendezvous{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithStore(store),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	return e, self, store, follows
}

func TestPeopleRecommend_TrustContextEnrichment(t *testing.T) {
	e, self, store, graph := peopleRecommendSetup(t)

	// alice: a mutual of a friend, vouched by one of the reader's vouches,
	// trusted by the engine. bob: mutual only, no vouch, unrated.
	graph.Follow(self, "friend-key")
	graph.Follow("friend-key", "alice-key")
	graph.Follow("friend-key", "bob-key")
	graph.Follow(self, "vouching-friend")
	graph.Follow("vouching-friend", "alice-key")
	require.NoError(t, store.Vouches().UpsertVouchList(t.Context(), self, []string{"vouching-friend"}, 1))
	require.NoError(t, store.Vouches().UpsertVouchList(t.Context(), "vouching-friend", []string{"alice-key"}, 1))
	require.NoError(t, store.WoT().SaveSelfRating(t.Context(), "", "alice-key", wot.FromLean(4.2, wot.OverrideMass), time.Now()))

	seedRecommendEvidence(t, store, time.Now().Unix())

	resp := peopleRecommend(t, e)
	byPubkey := map[string]rendezvous.ActivePerson{}
	for _, p := range resp.People {
		byPubkey[p.Pubkey] = p
	}
	alice, ok := byPubkey["alice-key"]
	require.True(t, ok)
	require.Equal(t, 2, alice.Mutuals)
	require.Equal(t, 1, alice.Vouches, "exactly one of the reader's vouches also vouches alice")
	require.False(t, alice.VouchedByViewer, "only vouching-friend vouches alice; the reader does not directly")
	require.NotNil(t, alice.Trust)
	require.Greater(t, *alice.Trust, 0.0, "an evidenced standing rides the response")

	bob, ok := byPubkey["bob-key"]
	require.True(t, ok)
	require.Equal(t, 1, bob.Mutuals)
	require.Equal(t, 0, bob.Vouches)
	require.False(t, bob.VouchedByViewer)
	require.Nil(t, bob.Trust, "unevidenced standing is honest: nil, never 0 masquerading as a rating")
}

func TestPeopleRecommend_VouchedByViewerWhenNotVouchChain(t *testing.T) {
	e, self, store, graph := peopleRecommendSetup(t)

	// The reader themselves vouches carol directly, no intermediate.
	graph.Follow(self, "friend-key")
	graph.Follow("friend-key", "carol-key")
	require.NoError(t, store.Vouches().UpsertVouchList(t.Context(), self, []string{"carol-key"}, 1))

	recordActivity(t, store, "mycology", "carol-key", network.TagActivityKindPeer, 5, time.Now().Unix())

	resp := peopleRecommend(t, e)
	var carol *rendezvous.ActivePerson
	for i := range resp.People {
		if resp.People[i].Pubkey == "carol-key" {
			carol = &resp.People[i]
		}
	}
	require.NotNil(t, carol)
	require.True(t, carol.VouchedByViewer)
	require.Equal(t, 0, carol.Vouches, "the reader's own vouch is not counted again via the chain")
}
