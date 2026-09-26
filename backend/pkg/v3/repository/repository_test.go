package repository

import (
	"encoding/json"
	"testing"
)

// TestDomainStructs_MarshalCamelCaseJSON guards against a real regression:
// Friendship, Rating, TagDispute, WikiRevision and WikiMergeRequest used to
// have no json tags at all, so they marshaled with Go's default PascalCase
// field names instead of the camelCase convention every other type in this
// API (including these five's own wrapper types, e.g.
// friendship.RequestResponse) already follows.
func TestDomainStructs_MarshalCamelCaseJSON(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want string
	}{
		{
			"Friendship",
			Friendship{PeerPubkey: "peer", Direction: FriendshipOutgoing, Status: FriendshipPending, UpdatedAt: 1},
			`{"peerPubkey":"peer","direction":"outgoing","status":"pending","updatedAt":1}`,
		},
		{
			"Rating",
			Rating{PostID: "post", RaterPubkey: "rater", AuthorPubkey: "author", Agreement: 0.5, Quality: 0.75, CreatedAt: 2},
			`{"postId":"post","raterPubkey":"rater","authorPubkey":"author","agreement":0.5,"quality":0.75,"createdAt":2,"source":"","sourceEventId":""}`,
		},
		{
			"TagDispute",
			TagDispute{PostID: "post", Tag: "tag", DisputerPubkey: "disputer", Status: DisputePending, CreatedAt: 3},
			`{"postId":"post","tag":"tag","disputerPubkey":"disputer","status":"pending","createdAt":3}`,
		},
		{
			"WikiRevision",
			WikiRevision{ID: "id", DTag: "dtag", Title: "title", Content: "content", Tags: []string{"t"}, AuthorPubkey: "author", CreatedAt: 4, ForkOf: "fork", RawEvent: []byte("{}")},
			`{"id":"id","dTag":"dtag","title":"title","content":"content","tags":["t"],"authorPubkey":"author","createdAt":4,"forkOf":"fork","rawEvent":"e30="}`,
		},
		{
			"WikiMergeRequest",
			WikiMergeRequest{ID: "id", TargetAuthorPubkey: "target", TargetDTag: "dtag", BaseRevisionID: "base", ProposedRevisionID: "proposed", Message: "msg", ProposerPubkey: "proposer", CreatedAt: 5},
			`{"id":"id","targetAuthorPubkey":"target","targetDTag":"dtag","baseRevisionId":"base","proposedRevisionId":"proposed","message":"msg","proposerPubkey":"proposer","createdAt":5}`,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := json.Marshal(c.v)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			if string(got) != c.want {
				t.Fatalf("Marshal(%s) = %s, want %s", c.name, got, c.want)
			}
		})
	}
}
