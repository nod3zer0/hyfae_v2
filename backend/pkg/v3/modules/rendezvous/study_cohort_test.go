package rendezvous_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func TestStudyCohortCapsRecentPostsButKeepsTotalCounts(t *testing.T) {
	env, id, store := watermarkSetup(t)
	self := id.Signer.Pubkey()
	for i := range 105 {
		require.NoError(t, store.Notes().Save(context.Background(), network.Note{
			ID: fmt.Sprintf("post-%03d", i), Author: social.Contact{Node: social.NewNode(self, "")},
			Kind: network.KindTextNote, Content: "bounded study post", Tags: []string{"study"},
			Timestamp: time.Unix(int64(1700000000+i), 0),
		}))
	}
	response := invoke(t, env.e, "studyCohort", struct{}{})
	var snapshot rendezvous.StudyCohortSnapshot
	require.NoError(t, json.Unmarshal(response, &snapshot))
	require.Len(t, snapshot.Posts, 100)
	require.Equal(t, 105, snapshot.PostCounts["1"])
	require.Equal(t, "post-104", snapshot.Posts[0].ID)
	require.Equal(t, "post-005", snapshot.Posts[99].ID)
}

func TestStudyCohortIncludesNameFollowPostAndRelayOrigin(t *testing.T) {
	env, id, store := watermarkSetup(t)
	self := id.Signer.Pubkey()
	require.NoError(t, store.Nodes().Save(context.Background(), social.Node{
		Pubkey: self, Name: "Alice Test", Description: "Named cohort profile",
	}))
	other := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	env.h.follows.Follow(self, other)
	postID := "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	require.NoError(t, store.Notes().Save(context.Background(), network.Note{
		ID: postID, Author: social.Contact{Node: social.NewNode(self, "")},
		Kind: network.KindTextNote, Content: "Hello named cohort",
		Tags: []string{"hyfae", "garden"}, Timestamp: time.Unix(1700000001, 0),
	}))
	require.NoError(t, store.Notes().SaveOrigins(context.Background(), postID, []string{"wss://relay.example"}))

	response := invoke(t, env.e, "studyCohort", struct{}{})
	var snapshot rendezvous.StudyCohortSnapshot
	require.NoError(t, json.Unmarshal(response, &snapshot))
	require.Equal(t, "Alice Test", snapshot.Self.Name)
	require.Equal(t, self, snapshot.Self.Pubkey)
	require.Len(t, snapshot.Follows, 1)
	require.Equal(t, other, snapshot.Follows[0].To)
	require.Len(t, snapshot.Posts, 1)
	require.Equal(t, "Hello named cohort", snapshot.Posts[0].Text)
	require.ElementsMatch(t, []string{"hyfae", "garden"}, snapshot.Posts[0].Tags)
	require.Equal(t, []string{"wss://relay.example"}, snapshot.Posts[0].SeenOn)
	require.Equal(t, 1, snapshot.PostCounts["1"])
}
