package noticetrust_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	noticetrust "nod3zer0/hyfae-v2/backend/pkg/v3/modules/noticetrust"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/retention"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// storedPostResolver supplies the sibling seam with posts that are already
// ingested, the resolverHost found=true contract. It deliberately has no
// network fallback: the unit surface tests exercise request/dedup behavior.
type storedPostResolver struct {
	store   *sqlstore.SQLStore
	missing chan<- string
}

func (r storedPostResolver) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return r }}
}

func (r storedPostResolver) ResolvePost(ctx context.Context, author, postID string) (network.Note, bool, error) {
	note, err := r.store.Notes().Get(ctx, postID)
	if err != nil {
		if r.missing != nil {
			r.missing <- postID
		}
		return network.Note{}, false, nil
	}
	return note, true, nil
}

// TestNoticeTrust_SurfacesSubscribedSubjectNotices joins the durable
// retention-interest source to asynchronous resolution through real module
// sibling lookup. Pointer receipt alone must not notify; locally ingested
// matching content is what completes the interaction.
func TestNoticeTrust_SurfacesSubscribedSubjectNotices(t *testing.T) {
	id, err := identity.Generate()
	require.NoError(t, err)
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	notifier := &module.MemoryNotifier{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"noticetrust": (&noticetrust.NoticeTrust{}).HyfaeModule(),
		"retention":   (&retention.Retention{}).HyfaeModule(),
		"relayhost":   storedPostResolver{store: store}.HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithStore(store),
		engine.WithPublisher(enginetest.NewRecordingNet()),
		engine.WithNotifier(notifier),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })

	handle := func(mod, op string, req any) json.RawMessage {
		t.Helper()
		payload, err := json.Marshal(req)
		require.NoError(t, err)
		out, err := e.Handle(context.Background(), mod, op, payload)
		require.NoError(t, err)
		return out
	}

	// subscribe: person-notice on alice, tag notice on mycology
	handle("retention", "subscription.set", map[string]any{
		"subject": "person", "value": "pk-alice",
	})
	handle("retention", "subscription.set", map[string]any{
		"subject": "tag", "value": "mycology",
	})
	for _, post := range []network.Note{
		{ID: "p1", Kind: 1, Author: social.Contact{Node: social.NewNode("pk-alice", "")}, Content: "already local"},
		{ID: "p2", Kind: 1, Author: social.Contact{Node: social.NewNode("pk-stranger", "")}, Content: "also local", Timestamp: time.Now()},
	} {
		require.NoError(t, store.Notes().Save(context.Background(), post))
	}

	deliver := func(signer *identity.Identity, notice network.PostNotice) {
		t.Helper()
		note := notice.ToNote(social.Contact{Node: social.NewNode(signer.Signer.Pubkey(), "")})
		signed, err := network.SignNote(signer.Signer, note)
		require.NoError(t, err)
		var evt nostr.Event
		require.NoError(t, json.Unmarshal(signed.Raw, &evt))
		e.DeliverEvent(&evt)
	}

	bob, err := identity.Generate()
	require.NoError(t, err)

	// a notice for the subscribed person surfaces once
	deliver(bob, network.PostNotice{From: bob.Signer.Pubkey(), Author: "pk-alice", PostID: "p1"})
	// a notice whose tag hint matches the subscribed tag surfaces
	deliver(bob, network.PostNotice{From: bob.Signer.Pubkey(), Author: "pk-stranger",
		PostID: "p2", Tags: []string{"art", "mycology"}})
	// a notice outside the subscriptions surfaces nothing
	deliver(bob, network.PostNotice{From: bob.Signer.Pubkey(), Author: "pk-nobody",
		PostID: "p3", Tags: []string{"art"}})

	// the notifier is async relative to DeliverEvent? No — module
	// handlers run synchronously in DeliverEvent's path, but the
	// subscription legs drain through the pump; poll briefly for the
	// two expected notifications.
	assert.Eventually(t, func() bool {
		count := 0
		for _, n := range notifier.All() {
			if n.Type == "notice.post" {
				count++
			}
		}
		return count == 2
	}, 2*time.Second, 10*time.Millisecond, "two subscribed-subject notices surfaced, the third did not")

	matched := 0
	for _, n := range notifier.All() {
		if n.Type != "notice.post" {
			continue
		}
		matched++
		assert.Equal(t, id.Signer.Pubkey(), n.For, "the notification concerns the subscriber")
		payload, ok := n.Payload.(map[string]any)
		require.True(t, ok)
		author, _ := payload["author"].(string)
		assert.Contains(t, []string{"pk-alice", "pk-stranger"}, author,
			"only subscribed subjects surface")
	}
	assert.Equal(t, 2, matched)
}

func TestNoticeTrust_NoticeBeforeContentStaysPending(t *testing.T) {
	viewer, err := identity.Generate()
	require.NoError(t, err)
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	missing := make(chan string, 1)
	resolver := storedPostResolver{store: store, missing: missing}
	notifier := &module.MemoryNotifier{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"noticetrust": (&noticetrust.NoticeTrust{}).HyfaeModule(),
		"retention":   (&retention.Retention{}).HyfaeModule(),
		"relayhost":   resolver.HyfaeModule(),
	},
		engine.WithSigner(viewer.Signer),
		engine.WithStore(store),
		engine.WithPublisher(enginetest.NewRecordingNet()),
		engine.WithNotifier(notifier),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })

	alice, err := identity.Generate()
	require.NoError(t, err)
	subscription, err := json.Marshal(map[string]any{"subject": "person", "value": alice.Signer.Pubkey()})
	require.NoError(t, err)
	_, err = e.Handle(context.Background(), "retention", "subscription.set", subscription)
	require.NoError(t, err)

	// Construct the signed post without delivering it. The notice reaches the
	// subscriber first and its initial local resolution returns empty.
	post, err := network.SignNote(alice.Signer, network.Note{
		Kind: 1, Author: social.Contact{Node: social.NewNode(alice.Signer.Pubkey(), "")},
		Content: "notice arrives before content", Timestamp: time.Now(),
	})
	require.NoError(t, err)
	bob, err := identity.Generate()
	require.NoError(t, err)
	notice, err := network.SignNote(bob.Signer, (network.PostNotice{
		From: bob.Signer.Pubkey(), Author: alice.Signer.Pubkey(), PostID: post.ID,
	}).ToNote(social.Contact{Node: social.NewNode(bob.Signer.Pubkey(), "")}))
	require.NoError(t, err)
	var noticeEvent nostr.Event
	require.NoError(t, json.Unmarshal(notice.Raw, &noticeEvent))
	e.DeliverEvent(&noticeEvent)
	select {
	case got := <-missing:
		require.Equal(t, post.ID, got)
	case <-time.After(2 * time.Second):
		t.Fatal("initial notice resolution did not run")
	}
	// Let the empty result finish its waiter bookkeeping before content lands.
	time.Sleep(20 * time.Millisecond)

	var postEvent nostr.Event
	require.NoError(t, json.Unmarshal(post.Raw, &postEvent))
	require.NoError(t, store.Notes().Save(context.Background(), network.NoteFromEvent(postEvent)))
	e.DeliverEvent(&postEvent)
	assert.Eventually(t, func() bool {
		for _, n := range notifier.All() {
			if n.Type == "notice.post" {
				return true
			}
		}
		return false
	}, 2*time.Second, 10*time.Millisecond,
		"an inconclusive empty resolution must remain retryable when content arrives")

	e.DeliverEvent(&noticeEvent)
	time.Sleep(20 * time.Millisecond)
	count := 0
	for _, n := range notifier.All() {
		if n.Type == "notice.post" {
			count++
		}
	}
	assert.Equal(t, 1, count, "post-arrival retry and replay notify once")
}
