package post_test

import (
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	enginetest "nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// Objects feature module tests (.scratch/objects/spec.md): compose-time
// r-tag stamping, the trendingObjects census op, the object feed slice,
// and the block verdict's strike.

// Create extracts the body's absolute URLs, light-normalizes them, and
// stamps them as r tags — deduped, with non-URL text never guessed into
// a link.
func TestObjects_CreateStampsRTags(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{
		Content: "read https://EXAMPLE.com:443 and https://example.com/ and maybe example.com/b",
		Tags:    []string{"links"},
	}, &created)

	var evt nostr.Event
	if err := json.Unmarshal(created.Note.Raw, &evt); err != nil {
		t.Fatalf("unmarshal raw event: %v", err)
	}
	var rTags []string
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "r" {
			rTags = append(rTags, tag[1])
		}
	}
	want := []string{"https://example.com"}
	if len(rTags) != 1 || rTags[0] != want[0] {
		t.Fatalf("r tags = %v, want %v", rTags, want)
	}
	if len(created.Note.URLs) != 1 {
		t.Fatalf("note URLs = %v, want %v", created.Note.URLs, want)
	}
}

// The census counts link and media objects busiest-first, and the block
// verdict flags the row; the object feed slice returns the carriers and
// empties under the block.
func TestObjects_CensusSliceBlock(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var first, second post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{
		Content: "see https://example.com/a", Tags: []string{"links"},
	}, &first)
	alice.handle(t, "create", post.CreateRequest{
		Content: "again https://example.com/a plus https://other.example/b", Tags: []string{"links"},
	}, &second)

	var census post.TrendingObjectsResponse
	alice.handle(t, "trendingObjects", post.TrendingObjectsRequest{}, &census)
	if len(census.Objects) != 2 {
		t.Fatalf("census = %+v, want two link rows", census.Objects)
	}
	if census.Objects[0].Ref.Value != "https://example.com/a" || census.Objects[0].Count != 2 {
		t.Fatalf("census head = %+v, want example.com/a x2", census.Objects[0])
	}

	// The object feed slice: any-of union. Both created in the same
	// second, so the newest-first order's id tiebreak decides which
	// leads — assert the union's membership, not the tiebreak.
	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{
		Objects: []repository.ObjectRef{{Kind: "url", Value: "https://example.com/a"}},
	}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("object slice = %d posts, want both carriers", len(feed.Posts))
	}
	seen := map[string]bool{}
	for _, p := range feed.Posts {
		seen[p.Note.ID] = true
	}
	if !seen[first.Note.ID] || !seen[second.Note.ID] {
		t.Fatalf("object slice missing a carrier: %v", seen)
	}
	// A slice refuses to compose with other filters — the honest
	// contract, not a silent narrowing.
	payload, err := json.Marshal(post.FeedRequest{
		Objects: []repository.ObjectRef{{Kind: "url", Value: "https://example.com/a"}},
		Tag:     "links",
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if _, err := alice.engine.Handle(t.Context(), "post", "feed", payload); err == nil {
		t.Fatal("object+tag combination must be rejected, got none")
	}

	// Blocking the object strikes its census row and empties its slice;
	// the posts themselves stay held.
	alice.handle(t, "blockObject", post.BlockObjectRequest{Kind: "url", Value: "https://example.com/a"}, &struct{}{})
	census = post.TrendingObjectsResponse{}
	alice.handle(t, "trendingObjects", post.TrendingObjectsRequest{}, &census)
	for _, row := range census.Objects {
		if row.Ref.Value == "https://example.com/a" && !row.Blocked {
			t.Fatalf("blocked object not flagged in census: %+v", row)
		}
		if row.Ref.Value == "https://example.com/a" && row.Count != 2 {
			t.Fatalf("blocked object's count changed: %+v", row)
		}
	}
	feed = post.FeedResponse{}
	alice.handle(t, "feed", post.FeedRequest{
		Objects: []repository.ObjectRef{{Kind: "url", Value: "https://example.com/a"}},
	}, &feed)
	if len(feed.Posts) != 0 {
		t.Fatalf("blocked object's slice = %+v, want empty", feed.Posts)
	}
	var blocked post.BlockedObjectsResponse
	alice.handle(t, "blockedObjects", struct{}{}, &blocked)
	if len(blocked.Objects) != 1 || blocked.Objects[0].Ref.Value != "https://example.com/a" {
		t.Fatalf("blocked list = %+v, want the one verdict", blocked.Objects)
	}

	// Unblock restores both, losslessly.
	alice.handle(t, "unblockObject", post.UnblockObjectRequest{Kind: "url", Value: "https://example.com/a"}, &struct{}{})
	feed = post.FeedResponse{}
	alice.handle(t, "feed", post.FeedRequest{
		Objects: []repository.ObjectRef{{Kind: "url", Value: "https://example.com/a"}},
	}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("slice after unblock = %+v, want both posts", feed.Posts)
	}
}
