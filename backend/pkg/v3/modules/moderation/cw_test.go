package moderation_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	moderation "nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// cw_test.go pins the CW rework's two halves the owner called broken:
// a CUSTOM warning (cw-<any category>) blurs exactly like the starter
// set, and the viewer's own blur selection (moderation.cwSettings)
// un-blurs the categories they chose — per-viewer, never global.

// feedIds reads the tag feed through the real path so the blur verdict
// is exercised where it acts.
func feedIds(t *testing.T, viewer *user, tag string) []string {
	t.Helper()
	var feed post.FeedResponse
	viewer.handle(t, "post", "feed", post.FeedRequest{Tag: tag}, &feed)
	ids := make([]string, 0, len(feed.Posts))
	for _, p := range feed.Posts {
		ids = append(ids, p.Note.ID)
	}
	return ids
}

// blurredOf reads the feed the blur verdict actually acts on: the
// PostWithEngagement.Blurred card flag (ADR 0030's render verdict),
// so the test exercises the exact path the viewer's screen sees.
func blurredOf(t *testing.T, viewer *user, tag, postID string) bool {
	t.Helper()
	var feed post.FeedResponse
	viewer.handle(t, "post", "feed", post.FeedRequest{Tag: tag}, &feed)
	for _, p := range feed.Posts {
		if p.Note.ID == postID {
			return p.Blurred
		}
	}
	t.Fatalf("post %s missing from feed", postID)
	return false
}

func TestCw_CustomCategoryBlursLikeStarterSet(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

	// Alice trusts bob, whose flag carries a category outside every
	// starter list: cw-epilepsy — the custom-CW mechanism is just the
	// open vocabulary plus the blur consult treating every category
	// alike.
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: created.Note.ID, Namespace: "ugc", Value: "cw-epilepsy", Reason: "flashing",
	}, nil)

	if !blurredOf(t, alice, "golang", created.Note.ID) {
		t.Fatal("a trusted flagger's custom cw-<category> warning did not blur the post")
	}
}

func TestCw_ViewersBlurSelectionUnblursChosenCategory(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)

	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

	// Bob's warning applies for both alice and carol (both trust him)…
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	carol.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: created.Note.ID, Namespace: "ugc", Value: "cw-food", Reason: "unappetizing",
	}, nil)

	// …but alice chose not to blur food, and carol did not.
	alice.handle(t, "moderation", "cwSettings.set", moderation.CwSettingsRequest{
		Unblurred: []string{"food"},
	}, nil)

	if blurredOf(t, alice, "golang", created.Note.ID) {
		t.Fatal("the viewer's cwSettings selection did not un-blur their chosen category")
	}
	if !blurredOf(t, carol, "golang", created.Note.ID) {
		t.Fatal("another viewer's selection changed carol's blur — the choice must be per-viewer")
	}
}

func TestCw_SelectionRoundsTripsAndNormalizes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)

	var set moderation.CwSettingsResponse
	alice.handle(t, "moderation", "cwSettings.set", moderation.CwSettingsRequest{
		Unblurred: []string{"  Food ", "GORE", "food", ""},
	}, &set)
	if len(set.Unblurred) != 2 || set.Unblurred[0] != "food" || set.Unblurred[1] != "gore" {
		t.Fatalf("normalized selection = %v, want [food gore]", set.Unblurred)
	}

	var got moderation.CwSettingsResponse
	alice.handle(t, "moderation", "cwSettings.get", struct{}{}, &got)
	if len(got.Unblurred) != 2 || got.Unblurred[0] != "food" || got.Unblurred[1] != "gore" {
		t.Fatalf("round trip = %v, want [food gore]", got.Unblurred)
	}
}

func TestCw_UnsetSettingBlursEverything(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: created.Note.ID, Namespace: "ugc", Value: "cw-violence", Reason: "",
	}, nil)

	// No cwSettings row exists for alice: the default (blur every
	// applied warning) stands — the pre-rework behavior, byte for byte.
	if !blurredOf(t, alice, "golang", created.Note.ID) {
		t.Fatal("absent selection must default to blurring (pre-rework behavior)")
	}
}
