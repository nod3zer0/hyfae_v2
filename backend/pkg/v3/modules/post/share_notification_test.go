package post_test

import (
	"context"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

func TestPost_QuoteAndRepostIngestNotifyOriginalAuthorOnce(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	var original post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "original", Tags: []string{"art"}}, &original)

	t.Run("quote", func(t *testing.T) {
		notifier := &module.MemoryNotifier{}
		ctx := module.Context{Context: context.Background(), Store: alice.store, Notify: notifier}
		evt := nostr.Event{
			PubKey: bob.pubkey(), Kind: post.Kind, Content: "my commentary", CreatedAt: nostr.Now(),
			Tags: nostr.Tags{{"t", "art"}, {"q", original.Note.ID}},
		}
		if err := bob.id.Signer.Sign(&evt); err != nil {
			t.Fatal(err)
		}
		handle := (&post.Post{}).Subscriptions()[0].Handle
		for range 2 {
			if err := handle(ctx, &evt); err != nil {
				t.Fatal(err)
			}
		}
		notifications := notifier.All()
		if len(notifications) != 1 || notifications[0].Type != "post.quoted" || notifications[0].For != alice.pubkey() {
			t.Fatalf("quote notifications = %+v, want one post.quoted for alice", notifications)
		}
	})

	t.Run("repost", func(t *testing.T) {
		notifier := &module.MemoryNotifier{}
		ctx := module.Context{Context: context.Background(), Store: alice.store, Notify: notifier}
		evt := nostr.Event{
			PubKey: bob.pubkey(), Kind: post.KindRepost, CreatedAt: nostr.Now(),
			Tags: nostr.Tags{{"e", original.Note.ID}, {"p", alice.pubkey()}},
		}
		if err := bob.id.Signer.Sign(&evt); err != nil {
			t.Fatal(err)
		}
		var handle func(module.Context, *nostr.Event) error
		for _, subscription := range (&post.Post{}).Subscriptions() {
			if subscription.Name == "reposts" {
				handle = subscription.Handle
			}
		}
		for range 2 {
			if err := handle(ctx, &evt); err != nil {
				t.Fatal(err)
			}
		}
		notifications := notifier.All()
		if len(notifications) != 1 || notifications[0].Type != "post.reposted" || notifications[0].For != alice.pubkey() {
			t.Fatalf("repost notifications = %+v, want one post.reposted for alice", notifications)
		}
	})
}
