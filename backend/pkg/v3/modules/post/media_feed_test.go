package post_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestPost_FeedHasMediaComposesWithAuthorTagAndObjectScopes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	var text post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "text only", Tags: []string{"art"}}, &text)
	media := network.MediaAttachment{URL: "https://img.example/panel.jpg", CID: "bafypanel", SHA256: "abababababababababababababababababababababababababababababababab", MIMEType: "image/jpeg"}
	var picture post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "panel", Tags: []string{"art"}, Media: []network.MediaAttachment{media}}, &picture)
	if attribution, ok := alice.store.Media().(repository.MediaAttributionRepository); ok {
		if err := attribution.RecordMediaAttachments(t.Context(), []repository.MediaAttachmentEvidence{{
			ReferenceID: picture.Note.ID, SHA256: media.SHA256, Author: alice.pubkey(), CreatedAt: picture.Note.Timestamp.Unix(),
		}}); err != nil {
			t.Fatal(err)
		}
	}

	for name, req := range map[string]post.FeedRequest{
		"tag":    {Tag: "art", HasMedia: true},
		"author": {Authors: []string{alice.pubkey()}, HasMedia: true},
		"object": {Objects: []repository.ObjectRef{{Kind: "sha256", Value: "abababababababababababababababababababababababababababababababab"}}, HasMedia: true},
	} {
		var feed post.FeedResponse
		alice.handle(t, "feed", req, &feed)
		if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != picture.Note.ID {
			t.Fatalf("%s media feed = %+v, want only the attachment post", name, feed.Posts)
		}
	}
	var all post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "art"}, &all)
	if len(all.Posts) != 2 {
		t.Fatalf("unfiltered tag feed = %d posts, want both", len(all.Posts))
	}
}
