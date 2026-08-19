package friendship_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/friendship"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

func TestShareTrustData_NoErrorWithoutRelay(t *testing.T) {
	db := setupDB(t)
	me := newTestSigner(t)
	friend := newTestSigner(t)

	require.NoError(t, db.Q.InsertNode(context.Background(), "subject-a"))
	require.NoError(t, db.Q.UpsertTrustEvaluation(context.Background(), dbgen.UpsertTrustEvaluationParams{
		ID:         "eval-1",
		SubjectPub: "subject-a",
		Tag:        "tech",
		Weight:     0.9,
		Source:     "manual",
	}))

	err := friendship.ShareTrustData(context.Background(), db, nil, me, friend.Pubkey())
	assert.NoError(t, err)
}

func TestShareTrustData_DeliversToFriend(t *testing.T) {
	me := newTestSigner(t)
	friendDB := setupDB(t)
	friend := newTestSigner(t)

	// friend must already consider `me` an accepted friend, or the trust
	// share is dropped as untrusted (see handleIncomingTrustShare).
	require.NoError(t, friendDB.Q.InsertFriendRequest(context.Background(), dbgen.InsertFriendRequestParams{
		CounterpartPub: me.Pubkey(),
		Direction:      "received",
		Status:         "accepted",
	}))

	content, _ := json.Marshal(map[string]interface{}{
		"type": "trust_share",
		"evaluations": []map[string]interface{}{
			{"subjectPub": "subject-a", "tag": "tech", "weight": 0.9},
		},
	})
	rumor := nostr.Event{
		Kind:      friendship.KindTrustShare,
		PubKey:    me.Pubkey(),
		Content:   string(content),
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"p", friend.Pubkey()}},
	}
	gw := giftWrapFrom(t, me, friend.Pubkey(), rumor)

	err := friendship.HandleIncomingGiftWrap(context.Background(), friendDB, friend, gw, nil)
	require.NoError(t, err)

	trust, err := friendDB.Q.GetFriendTrustByFriend(context.Background(), me.Pubkey())
	require.NoError(t, err)
	require.Len(t, trust, 1)
	assert.Equal(t, "subject-a", trust[0].SubjectPub)
	assert.Equal(t, "tech", trust[0].Tag)
	assert.Equal(t, 0.9, trust[0].Weight)
}

func TestShareTrustData_IgnoredFromNonFriend(t *testing.T) {
	me := newTestSigner(t)
	friendDB := setupDB(t)
	friend := newTestSigner(t)
	// No friend request recorded for `me` at all.

	content, _ := json.Marshal(map[string]interface{}{
		"type": "trust_share",
		"evaluations": []map[string]interface{}{
			{"subjectPub": "subject-a", "tag": "tech", "weight": 0.9},
		},
	})
	rumor := nostr.Event{
		Kind:      friendship.KindTrustShare,
		PubKey:    me.Pubkey(),
		Content:   string(content),
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"p", friend.Pubkey()}},
	}
	gw := giftWrapFrom(t, me, friend.Pubkey(), rumor)

	err := friendship.HandleIncomingGiftWrap(context.Background(), friendDB, friend, gw, nil)
	require.NoError(t, err)

	trust, err := friendDB.Q.GetFriendTrustByFriend(context.Background(), me.Pubkey())
	require.NoError(t, err)
	assert.Empty(t, trust)
}

func TestShareTrustUpdate_NoFriendsIsNoOp(t *testing.T) {
	db := setupDB(t)
	me := newTestSigner(t)

	err := friendship.ShareTrustUpdate(context.Background(), db, nil, me, "subject-a", "tech", 0.7)
	assert.NoError(t, err)
}

func TestShareTrustUpdate_WithFriendsNoError(t *testing.T) {
	db := setupDB(t)
	me := newTestSigner(t)
	friend := newTestSigner(t)

	require.NoError(t, db.Q.InsertFriendRequest(context.Background(), dbgen.InsertFriendRequestParams{
		CounterpartPub: friend.Pubkey(),
		Direction:      "sent",
		Status:         "accepted",
	}))

	err := friendship.ShareTrustUpdate(context.Background(), db, nil, me, "subject-a", "tech", 0.7)
	assert.NoError(t, err)
}
