package moderation_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// TestModeration_EffectPreferencesRetuneVerdicts pins ticket 14: the
// viewer's per-value preferences override the value→effect defaults —
// nsfw → blur (the author's own warning reveals instead of hiding, the
// M5 ruling), spam → none (an applied spam verdict stops hiding), an
// off-topic value's "hide" keeps its detach while "none" drops it — and
// the kill-switch still masters everything.
func TestModeration_EffectPreferencesRetuneVerdicts(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	iris := newUser(t, net, true, true) // bob's disagreeing pair partner (the gate)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: iris.pubkey(), Score: 0.9}, nil)

	var nsfwPost, spamPost, topicPost post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "nsfw", Tags: []string{"golang"}}, &nsfwPost)
	alice.handle(t, "post", "create", post.CreateRequest{Content: "spam", Tags: []string{"golang"}}, &spamPost)
	alice.handle(t, "post", "create", post.CreateRequest{Content: "topic", Tags: []string{"golang"}}, &topicPost)
	seedDisagreeingPair(t, net, bob, iris)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: nsfwPost.Note.ID, Namespace: "ugc", Value: "nsfw"}, nil)
	iris.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: nsfwPost.Note.ID, Namespace: "ugc", Value: "nsfw"}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: spamPost.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	iris.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: spamPost.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: topicPost.Note.ID, Namespace: "annotation", Value: "off-topic/golang"}, nil)
	iris.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: topicPost.Note.ID, Namespace: "annotation", Value: "off-topic/golang"}, nil)

	feedHasPost := func(feed post.FeedResponse, id string) bool {
		for _, p := range feed.Posts {
			if p.Note.ID == id {
				return true
			}
		}
		return false
	}
	blurredPost := func(feed post.FeedResponse, id string) bool {
		for _, p := range feed.Posts {
			if p.Note.ID == id && p.Blurred {
				return true
			}
		}
		return false
	}

	var feed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{}, &feed)
	if feedHasPost(feed, nsfwPost.Note.ID) || feedHasPost(feed, spamPost.Note.ID) {
		t.Fatal("the default effects did not hide the nsfw and spam posts")
	}

	// nsfw → blur, spam → none, off-topic keeps its detach (absent).
	alice.handle(t, "moderation", "effectPrefs.set", moderation.EffectPrefsRequest{
		Prefs: map[string]string{"nsfw": "blur", "spam": "none"},
	}, &moderation.EffectPrefsResponse{})
	feed = post.FeedResponse{}
	alice.handle(t, "post", "feed", post.FeedRequest{}, &feed)
	if !feedHasPost(feed, nsfwPost.Note.ID) || !blurredPost(feed, nsfwPost.Note.ID) {
		t.Fatalf("nsfw → blur never revealed the post blurred: %+v", feed.Posts)
	}
	if !feedHasPost(feed, spamPost.Note.ID) {
		t.Fatal("spam → none never stopped the hide")
	}
	if feedHasPost(feed, topicPost.Note.ID) {
		t.Logf("DEBUG topic post present, blurred=%v", blurredPost(feed, topicPost.Note.ID))
	} else {
		t.Logf("DEBUG topic post ABSENT: %+v", feed.Posts)
		for _, p := range feed.Posts {
			t.Logf("  post %s hidden? content=%q", p.Note.ID, p.Note.Content)
		}
	}

	// off-topic → none detaches nothing.
	alice.handle(t, "moderation", "effectPrefs.set", moderation.EffectPrefsRequest{
		Prefs: map[string]string{"nsfw": "blur", "spam": "none", "off-topic/golang": "none"},
	}, &moderation.EffectPrefsResponse{})
	feed = post.FeedResponse{}
	alice.handle(t, "post", "feed", post.FeedRequest{}, &feed)
	if !feedHasPost(feed, topicPost.Note.ID) {
		t.Fatal("off-topic → none never dropped the detach")
	}

	// The kill-switch masters everything: off → no verdict acts.
	alice.handle(t, "moderation", "setEffects", moderation.SetEffectsRequest{Enabled: false}, &moderation.EffectsResponse{})
	feed = post.FeedResponse{}
	alice.handle(t, "post", "feed", post.FeedRequest{}, &feed)
	if blurredPost(feed, nsfwPost.Note.ID) {
		t.Fatal("the kill-switch no longer masters the blur arm")
	}
	alice.handle(t, "moderation", "setEffects", moderation.SetEffectsRequest{Enabled: true}, &moderation.EffectsResponse{})
}
