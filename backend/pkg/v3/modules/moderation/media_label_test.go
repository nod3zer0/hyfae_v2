package moderation_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/labels"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
)

const testMediaHash = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestModeration_FlagMediaOpAndWireContract(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, false, false)
	for name, req := range map[string]moderation.FlagMediaRequest{
		"empty":       {Namespace: "annotation", Value: "nsfw"},
		"short":       {SHA256: "abc", Namespace: "annotation", Value: "nsfw"},
		"non hex":     {SHA256: strings.Repeat("z", 64), Namespace: "annotation", Value: "nsfw"},
		"invalid ns":  {SHA256: testMediaHash, Namespace: "bogus", Value: "nsfw"},
		"empty value": {SHA256: testMediaHash, Namespace: "annotation"},
	} {
		if _, err := alice.engine.Handle(context.Background(), "moderation", "flagMedia", mustMarshal(t, req)); err == nil {
			t.Fatalf("%s request should fail", name)
		}
	}

	var response moderation.FlagMediaResponse
	alice.handle(t, "moderation", "flagMedia", moderation.FlagMediaRequest{
		SHA256: strings.ToUpper(testMediaHash), Namespace: "annotation", Value: "cw-gore", Reason: "warning",
	}, &response)
	if !response.Published || response.Label.SHA256 != testMediaHash {
		t.Fatalf("flagMedia response = %+v, want published normalized hash", response)
	}
	events := net.OfKind(moderation.KindLabel)
	if len(events) != 1 {
		t.Fatalf("kind:1985 events = %d, want 1", len(events))
	}
	evt := events[0]
	if evt.Tags.GetFirst([]string{"e"}) != nil || evt.Tags.GetFirst([]string{"p"}) != nil {
		t.Fatalf("media label leaked another target: %v", evt.Tags)
	}
	x := evt.Tags.GetFirst([]string{"x"})
	if x == nil || (*x)[1] != testMediaHash || evt.PubKey != alice.pubkey() {
		t.Fatalf("media wire shape = %+v", evt)
	}
	var flags moderation.MediaFlagsResponse
	alice.handle(t, "moderation", "mediaFlags", moderation.MediaFlagsRequest{SHA256: testMediaHash}, &flags)
	if len(flags.Trusted) != 1 || flags.Trusted[0].FlaggerTrust != 1 || len(flags.Untrusted) != 0 {
		t.Fatalf("own media flag split = %+v, want one trusted row", flags)
	}
}

func TestModeration_MediaForeignIngestAndLastTargetRouting(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, false)
	bob := newUser(t, net, true, false)

	foreign := labels.BuildForMedia(bob.pubkey(), testMediaHash, "annotation", "nsfw", "foreign", time.Unix(1000, 0))
	if err := bob.id.Signer.Sign(&foreign); err != nil {
		t.Fatal(err)
	}
	alice.engine.DeliverEvent(&foreign)
	var flags moderation.MediaFlagsResponse
	alice.handle(t, "moderation", "mediaFlags", moderation.MediaFlagsRequest{SHA256: testMediaHash}, &flags)
	if len(flags.Trusted) != 0 || len(flags.Untrusted) != 1 {
		t.Fatalf("foreign media labels = %+v, want one untrusted row", flags)
	}

	// Every permutation leaves exactly one newly stored label. Distinct values
	// prevent the per-key upsert from hiding a double-routed event.
	targetTags := []nostr.Tag{{"e", "post"}, {"p", alice.pubkey()}, {"x", testMediaHash}}
	orders := [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}
	counts := func() [3]int {
		var media moderation.MediaFlagsResponse
		alice.handle(t, "moderation", "mediaFlags", moderation.MediaFlagsRequest{SHA256: testMediaHash}, &media)
		var people moderation.PersonFlagsResponse
		alice.handle(t, "moderation", "personFlags", moderation.PersonFlagsRequest{Pubkey: alice.pubkey()}, &people)
		var posts moderation.PostLabelsResponse
		alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: "post"}, &posts)
		return [3]int{
			len(posts.Trusted) + len(posts.Untrusted),
			len(people.Trusted) + len(people.Untrusted),
			len(media.Trusted) + len(media.Untrusted),
		}
	}
	for i, order := range orders {
		before := counts()
		evt := nostr.Event{PubKey: bob.pubkey(), Kind: labels.Kind, CreatedAt: nostr.Timestamp(2000 + i)}
		for _, index := range order {
			evt.Tags = append(evt.Tags, targetTags[index])
		}
		evt.Tags = append(evt.Tags, nostr.Tag{"L", "ugc"}, nostr.Tag{"l", "spam-" + string(rune('a'+i)), "ugc"})
		if err := bob.id.Signer.Sign(&evt); err != nil {
			t.Fatal(err)
		}
		alice.engine.DeliverEvent(&evt)
		after := counts()
		added := 0
		for target, last := range []bool{order[2] == 0, order[2] == 1, order[2] == 2} {
			delta := after[target] - before[target]
			if last && delta != 1 || !last && delta != 0 {
				t.Fatalf("order %v: route deltas = %v, want only final target", order, after)
			}
			added += delta
		}
		if added != 1 {
			t.Fatalf("order %v: stored %d labels, want exactly one", order, added)
		}
	}
}
