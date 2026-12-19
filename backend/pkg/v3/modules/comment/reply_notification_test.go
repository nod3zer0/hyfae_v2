package comment_test

import (
	"context"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	comment "nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

func TestComment_NestedIngestNotifiesParentAuthorNotRootAgain(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	var root post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "root", Tags: []string{"art"}}, &root)
	var parent comment.CreateResponse
	agreement, quality := 0.8, 0.5
	bob.handle(t, "comment", "create", comment.CreateRequest{
		RootID: root.Note.ID, Content: "parent", Agreement: &agreement, Quality: &quality,
	}, &parent)

	notifier := &module.MemoryNotifier{}
	ctx := module.Context{Context: context.Background(), Store: alice.store, Notify: notifier}
	handle := (&comment.Comment{}).Subscriptions()[0].Handle
	evt := &nostr.Event{
		ID: "carol-nested-reply", PubKey: "carol", Kind: comment.Kind, Content: "answering bob",
		Tags: nostr.Tags{{"E", root.Note.ID}, {"e", parent.Comment.ID}, {"p", bob.pubkey()}},
	}
	if err := handle(ctx, evt); err != nil {
		t.Fatal(err)
	}
	notifications := notifier.All()
	if len(notifications) != 1 {
		t.Fatalf("notifications = %d, want only bob's direct-reply alert", len(notifications))
	}
	if notifications[0].Type != "post.replyReceived" || notifications[0].For != bob.pubkey() {
		t.Fatalf("notification = %+v, want post.replyReceived for bob", notifications[0])
	}

	selfReply := &nostr.Event{
		ID: "bob-self-reply", PubKey: bob.pubkey(), Kind: comment.Kind, Content: "own follow-up",
		Tags: nostr.Tags{{"E", root.Note.ID}, {"e", parent.Comment.ID}, {"p", bob.pubkey()}},
	}
	if err := handle(ctx, selfReply); err != nil {
		t.Fatal(err)
	}
	if len(notifier.All()) != 1 {
		t.Fatal("a commenter replying to their own comment must not notify themselves")
	}
}
