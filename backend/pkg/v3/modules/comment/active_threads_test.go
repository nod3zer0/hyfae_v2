package comment_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	comment "nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestComment_ActiveThreadsIncludesOnlyWatchedPosts(t *testing.T) {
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
	if len(active.Threads) != 0 {
		t.Fatalf("unwatched active threads = %+v, want none", active.Threads)
	}
	if err := alice.store.Retention().SubscribeNoticeInterest(context.Background(), repository.NoticeSubscription{
		Kind: network.WatchScopeThread, Value: second.Note.ID,
	}, 10); err != nil {
		t.Fatalf("watch quieter thread: %v", err)
	}
	alice.handle(t, "comment", "activeThreads", comment.ActiveThreadsRequest{Limit: 1}, &active)
	if len(active.Threads) != 1 || active.Threads[0].Note.ID != second.Note.ID || active.Threads[0].CommentCount != 1 {
		t.Fatalf("watched active threads = %+v, want only the quieter watched root", active.Threads)
	}
}
