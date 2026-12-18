package rendezvous_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func TestStudySnapshotGroupsRelationshipAndActivityCounts(t *testing.T) {
	we, id, store := watermarkSetup(t)
	ctx := context.Background()
	self := id.Signer.Pubkey()

	require.NoError(t, store.Follows().ReplaceAll(ctx, self, []string{"alice"}, 100))
	require.NoError(t, store.Follows().ReplaceAll(ctx, "alice", []string{"bob"}, 100))
	we.h.follows.Follow(self, "alice")
	we.h.follows.Follow("alice", "bob")
	we.h.follows.Follow("carol", "alice")

	for _, note := range []network.Note{
		{ID: "alice-post-1", Kind: network.KindTextNote, Timestamp: time.Unix(100, 0), Author: social.Contact{Node: social.NewNode("alice", "")}},
		{ID: "alice-post-2", Kind: network.KindTextNote, Timestamp: time.Unix(101, 0), Author: social.Contact{Node: social.NewNode("alice", "")}},
		{ID: "alice-reply", Kind: network.KindComment, Timestamp: time.Unix(102, 0), Author: social.Contact{Node: social.NewNode("alice", "")}},
		{ID: "bob-post", Kind: network.KindTextNote, Timestamp: time.Unix(103, 0), Author: social.Contact{Node: social.NewNode("bob", "")}},
	} {
		require.NoError(t, store.Notes().Save(ctx, note))
	}

	raw := invoke(t, we.e, "studySnapshot", struct{}{})
	var resp rendezvous.StudySnapshotResponse
	require.NoError(t, json.Unmarshal(raw, &resp))
	require.Len(t, resp.People, 2)
	byPubkey := make(map[string]rendezvous.StudyPerson, len(resp.People))
	for _, person := range resp.People {
		byPubkey[person.Pubkey] = person
	}
	alice := byPubkey["alice"]
	assert.Equal(t, 1, alice.Following)
	assert.Equal(t, 2, alice.Followers)
	assert.Equal(t, 2, alice.Posts)
	assert.Equal(t, 1, alice.Replies)
	assert.True(t, alice.Followed)

	bob := byPubkey["bob"]
	assert.Equal(t, 0, bob.Following)
	assert.Equal(t, 1, bob.Followers)
	assert.Equal(t, 1, bob.Posts)
	assert.Equal(t, 0, bob.Replies)

	// This is the pre-pseudonymization local read: keys exist so the
	// reporter can alias them, while names and note bodies never do.
	assert.NotContains(t, string(raw), "alice-post-1")
	assert.NotContains(t, string(raw), `"name"`)
}
