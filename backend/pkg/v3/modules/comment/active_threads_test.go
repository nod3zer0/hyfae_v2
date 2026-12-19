package comment_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	comment "nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

func TestComment_ActiveThreadsOrdersHeldPostsByRecentComments(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var first, second post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "busy", Tags: []string{"art"}}, &first)
	alice.handle(t, "post", "create", post.CreateRequest{Content: "quieter", Tags: []string{"art"}}, &second)
	agreement, quality := 0.8, 0.5
	for _, target := range []struct {
		root    string
		content string
	}{{first.Note.ID, "one"}, {first.Note.ID, "two"}, {second.Note.ID, "three"}} {
		bob.handle(t, "comment", "create", comment.CreateRequest{
			RootID: target.root, Content: target.content, Agreement: &agreement, Quality: &quality,
		}, &comment.CreateResponse{})
	}

	var active comment.ActiveThreadsResponse
	alice.handle(t, "comment", "activeThreads", comment.ActiveThreadsRequest{Limit: 10}, &active)
	if len(active.Threads) != 2 {
		t.Fatalf("active threads = %d, want two held roots", len(active.Threads))
	}
	if active.Threads[0].Note.ID != first.Note.ID || active.Threads[0].CommentCount != 2 {
		t.Fatalf("first active thread = %+v, want busy root with two comments", active.Threads[0])
	}
	if active.Threads[1].Note.ID != second.Note.ID || active.Threads[1].CommentCount != 1 {
		t.Fatalf("second active thread = %+v, want quieter root with one comment", active.Threads[1])
	}
}
