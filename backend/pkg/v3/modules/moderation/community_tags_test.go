package moderation_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

func TestModeration_CommunityTagsTrustProvenanceAndBatch(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice, counted := newCountedMediaUser(t, net)
	bob := newUser(t, net, true, false)
	carol := newUser(t, net, true, false)
	stranger := newUser(t, net, true, false)
	iris := newUser(t, net, true, false) // bob's disagreeing pair partner (the gate)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: iris.pubkey(), Score: 0.9}, nil)

	var tagged, ordinary post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{
		Content: "language diagram", Tags: []string{"programming"},
	}, &tagged)
	carol.handle(t, "post", "create", post.CreateRequest{
		Content: "second diagram", Tags: []string{"programming"},
	}, &ordinary)
	seedDisagreeingPair(t, net, bob, iris)
	iris.handle(t, "moderation", "tagPost", moderation.TagPostRequest{
		PostID: tagged.Note.ID, Tag: "rust",
	}, nil)
	bob.handle(t, "moderation", "tagPost", moderation.TagPostRequest{
		PostID: tagged.Note.ID, Tag: " Rust ",
	}, nil)
	iris.handle(t, "moderation", "tagPost", moderation.TagPostRequest{
		PostID: ordinary.Note.ID, Tag: "go",
	}, nil)
	bob.handle(t, "moderation", "tagPost", moderation.TagPostRequest{
		PostID: ordinary.Note.ID, Tag: "Go",
	}, nil)
	stranger.handle(t, "moderation", "tagPost", moderation.TagPostRequest{
		PostID: tagged.Note.ID, Tag: "ignored",
	}, nil)

	wire := net.OfKind(moderation.KindLabel)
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
	if counted.labelBatchCalls != 1 || counted.lastLabelPostIDSize != 2 {
		t.Fatalf("community tag reads = %d for %d posts, want one over two", counted.labelBatchCalls, counted.lastLabelPostIDSize)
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
	// Both taggers are trusted and the pair cleared the cross-camp
	// gate; the map keeps one contributor per tag (the read order
	// between the two same-second tags is the store's), so the
	// provenance assertion is "a trusted tagger, never the stranger".
	got := byID[tagged.Note.ID].CommunityTags
	if len(got) != 1 || got[0].Tag != "rust" ||
		(got[0].AddedBy != bob.pubkey() && got[0].AddedBy != iris.pubkey()) {
		t.Fatalf("trusted community tags = %+v, want rust attributed to a trusted tagger", got)
	}
	other := byID[ordinary.Note.ID].CommunityTags
	if len(other) != 1 || other[0].Tag != "go" ||
		(other[0].AddedBy != bob.pubkey() && other[0].AddedBy != iris.pubkey()) {
		t.Fatalf("second post's batched tags = %+v, want go attributed to bob", other)
	}

	var direct post.GetResponse
	alice.handle(t, "post", "get", post.GetRequest{PostID: tagged.Note.ID}, &direct)
	if len(direct.Post.CommunityTags) != 1 || direct.Post.CommunityTags[0].Tag != "rust" {
		t.Fatalf("post.get community tags = %+v, want rust", direct.Post.CommunityTags)
	}
}
