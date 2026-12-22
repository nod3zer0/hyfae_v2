package rendezvous_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/require"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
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

func TestStudyCohortIncludesCalendarAndRepostDetails(t *testing.T) {
	env, id, store := watermarkSetup(t)
	ctx := context.Background()
	self := id.Signer.Pubkey()
	other := strings.Repeat("b", 64)
	postID := strings.Repeat("c", 64)
	eventID := strings.Repeat("d", 64)
	post := nostr.Event{ID: postID, PubKey: other, Kind: 1, Content: "Relay target", CreatedAt: 5}
	require.NoError(t, store.Notes().Save(ctx, network.NoteFromEvent(post)))
	calendar := nostr.Event{
		ID: eventID, PubKey: self, Kind: 31923, Content: "Meet at the relay garden", CreatedAt: 10,
		Tags: nostr.Tags{{"d", "garden"}, {"title", "Relay gardening"}, {"location", "Prague"},
			{"start", "1800000100"}, {"end", "1800003700"}, {"t", "hyfae-study"}},
	}
	require.NoError(t, store.Notes().Save(ctx, network.NoteFromEvent(calendar)))
	require.NoError(t, store.Reposts().Save(ctx, repository.Repost{
		PostID: postID, ReposterPubkey: self, RepostEventID: strings.Repeat("e", 64), CreatedAt: 30,
	}))
	require.NoError(t, store.Reposts().Save(ctx, repository.Repost{
		PostID: eventID, ReposterPubkey: self, RepostEventID: strings.Repeat("f", 64), CreatedAt: 20,
	}))
	require.NoError(t, store.Notes().SaveOrigins(ctx, strings.Repeat("e", 64), []string{"wss://relay.example"}))

	response := invoke(t, env.e, "studyCohort", struct{}{})
	var snapshot rendezvous.StudyCohortSnapshot
	require.NoError(t, json.Unmarshal(response, &snapshot))
	require.Len(t, snapshot.Posts, 3)
	require.Equal(t, 1, snapshot.PostCounts["6"])
	require.Equal(t, 1, snapshot.PostCounts["16"])
	require.Equal(t, 1, snapshot.PostCounts["31923"])

	boost := snapshot.Posts[0]
	require.Equal(t, 6, boost.Kind)
	require.Equal(t, self, boost.Author)
	require.Equal(t, "Relay target", boost.Text)
	require.Equal(t, postID, boost.TargetID)
	require.Equal(t, other, boost.TargetAuthor)
	require.Equal(t, []string{"wss://relay.example"}, boost.SeenOn)

	eventBoost := snapshot.Posts[1]
	require.Equal(t, 16, eventBoost.Kind)
	require.Equal(t, eventID, eventBoost.TargetID)
	require.Equal(t, "Relay gardening", eventBoost.Title)
	require.Equal(t, "Prague", eventBoost.Location)
	require.Equal(t, int64(1800000100), eventBoost.Start)
	require.Equal(t, int64(1800003700), eventBoost.End)
	require.Equal(t, "Relay gardening", snapshot.Posts[2].Title)
}
