package moderation_test

import (
	"fmt"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/labels"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

func TestModeration_CommunityTagsTrustProvenanceAndBatch(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice, counted := newCountedMediaUser(t, net)
	bob := newUser(t, net, true, false)
	carol := newUser(t, net, true, false)
	dave := newUser(t, net, true, false)
	stranger := newUser(t, net, true, false)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	// Dave is the second camp: trusted less than bob (so the strongest-
	// contributor attribution stays bob's), and carrying a co-tagging
	// history with bob whose pair stats say they habitually propose
	// different tags — the cross-camp gate's (ticket 03) dissenting
	// pair, without which one camp's tag word would top out at prompt
	// and no community tag would render at all.
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: dave.pubkey(), Score: 0.8}, nil)
	for i := range 6 {
		var history post.CreateResponse
		carol.handle(t, "post", "create", post.CreateRequest{
			Content: fmt.Sprintf("history diagram %d %s", i, time.Now().Format("150405.000000000")),
			Tags:    []string{"history"},
		}, &history)
		bob.handle(t, "moderation", "tagPost", moderation.TagPostRequest{PostID: history.Note.ID, Tag: "rust"}, nil)
		dave.handle(t, "moderation", "tagPost", moderation.TagPostRequest{PostID: history.Note.ID, Tag: "go"}, nil)
	}

	var tagged, ordinary post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{
		Content: "language diagram", Tags: []string{"programming"},
	}, &tagged)
	carol.handle(t, "post", "create", post.CreateRequest{
		Content: "second diagram", Tags: []string{"programming"},
	}, &ordinary)
	bob.handle(t, "moderation", "tagPost", moderation.TagPostRequest{
		PostID: tagged.Note.ID, Tag: " Rust ",
	}, nil)
	dave.handle(t, "moderation", "tagPost", moderation.TagPostRequest{
		PostID: tagged.Note.ID, Tag: "Rust",
	}, nil)
	bob.handle(t, "moderation", "tagPost", moderation.TagPostRequest{
		PostID: ordinary.Note.ID, Tag: "Go",
	}, nil)
	dave.handle(t, "moderation", "tagPost", moderation.TagPostRequest{
		PostID: ordinary.Note.ID, Tag: "Go",
	}, nil)
	stranger.handle(t, "moderation", "tagPost", moderation.TagPostRequest{
		PostID: tagged.Note.ID, Tag: "ignored",
	}, nil)

	wire := net.OfKind(labels.Kind)
	var found bool
	for _, event := range wire {
		if event.PubKey != bob.pubkey() {
			continue
		}
		if event.Tags.Find("l").Value() == "tag/rust" && event.Tags.Find("e").Value() == tagged.Note.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("tagPost did not publish an e-targeted annotation:tag/rust label")
	}

	counted.labelBatchCalls = 0
	var feed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "programming"}, &feed)
	if counted.labelBatchCalls != 2 || counted.lastLabelPostIDSize != 2 {
		t.Fatalf("community-tag and verdict evidence batches = %d for %d posts, want two bounded batches", counted.labelBatchCalls, counted.lastLabelPostIDSize)
	}
	byID := map[string]post.PostWithEngagement{}
	for _, row := range feed.Posts {
		byID[row.Note.ID] = row
		for _, authorTag := range row.Note.Tags {
			if authorTag == "rust" || authorTag == "go" || authorTag == "ignored" {
				t.Fatalf("community tag contaminated author's tags: %v", row.Note.Tags)
			}
		}
	}
	got := byID[tagged.Note.ID].CommunityTags
	if len(got) != 1 || got[0].Tag != "rust" || got[0].AddedBy != bob.pubkey() {
		t.Fatalf("trusted community tags = %+v, want only rust attributed to bob", got)
	}
	other := byID[ordinary.Note.ID].CommunityTags
	if len(other) != 1 || other[0].Tag != "go" || other[0].AddedBy != bob.pubkey() {
		t.Fatalf("second post's batched tags = %+v, want go attributed to bob", other)
	}

	var direct post.GetResponse
	alice.handle(t, "post", "get", post.GetRequest{PostID: tagged.Note.ID}, &direct)
	if len(direct.Post.CommunityTags) != 1 || direct.Post.CommunityTags[0].Tag != "rust" {
		t.Fatalf("post.get community tags = %+v, want rust", direct.Post.CommunityTags)
	}
}
