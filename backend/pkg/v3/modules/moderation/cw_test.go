package moderation_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	moderation "nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// cw_test.go pins the CW blur consult's direction the owner set
// (2026-12-05): blur is a DECISION — a category the viewer never spoke
// about shows unblurred, an explicit demotion (the settings tile's
// un-check) blurs, and a cw-* label the viewer AUTHORS on their own
// post auto-activates the category as showing (their declaration, not
// an attack) unless they already recorded a preference for it. The
// consult stays per-viewer, never global.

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

func TestCw_UnsetSettingShowsEverything(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: created.Note.ID, Namespace: "ugc", Value: "cw-violence", Reason: "",
	}, nil)

	// No cwSettings row exists for alice: the flipped default SHOWS —
	// blur is a decision, not a default that ambushes. The label still
	// applies (the badge shows it); only the blur does not.
	if blurredOf(t, alice, "golang", created.Note.ID) {
		t.Fatal("absent selection must not blur: the flipped default shows")
	}
}

func TestCw_ExplicitDemotionBlurs(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: created.Note.ID, Namespace: "ugc", Value: "cw-gore", Reason: "",
	}, nil)

	// Alice demoted gore explicitly (the settings tile's un-check path
	// — the blur list rides the same set op): the warning blurs.
	alice.handle(t, "moderation", "cwSettings.set", moderation.CwSettingsRequest{
		Blur: []string{"gore"},
	}, nil)

	if !blurredOf(t, alice, "golang", created.Note.ID) {
		t.Fatal("the recorded blur demotion did not blur the post")
	}

	// A viewer who never demoted it keeps showing it.
	var untouched post.FeedResponse
	carol := newUser(t, net, true, true)
	carol.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	carol.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &untouched)
	for _, p := range untouched.Posts {
		if p.Note.ID == created.Note.ID && p.Blurred {
			t.Fatal("a viewer without the demotion saw the post blurred — the choice must be per-viewer")
		}
	}
}

func TestCw_SelectionRoundsTripsAndNormalizes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)

	var set moderation.CwSettingsResponse
	alice.handle(t, "moderation", "cwSettings.set", moderation.CwSettingsRequest{
		Unblurred: []string{"  Food ", "GORE"},
		Blur:      []string{"SPIDERS", "food"},
	}, &set)
	// 'food' rode both lists: the demotion wins and it is dropped from
	// the showing list — the two lists never disagree about a category.
	if len(set.Unblurred) != 1 || set.Unblurred[0] != "gore" {
		t.Fatalf("normalized showing = %v, want [gore]", set.Unblurred)
	}
	if len(set.Blur) != 2 || set.Blur[0] != "food" || set.Blur[1] != "spiders" {
		t.Fatalf("normalized blur = %v, want [food spiders]", set.Blur)
	}

	var got moderation.CwSettingsResponse
	alice.handle(t, "moderation", "cwSettings.get", struct{}{}, &got)
	if len(got.Unblurred) != 1 || got.Unblurred[0] != "gore" {
		t.Fatalf("round trip showing = %v, want [gore]", got.Unblurred)
	}
	if len(got.Blur) != 2 || got.Blur[0] != "food" || got.Blur[1] != "spiders" {
		t.Fatalf("round trip blur = %v, want [food spiders]", got.Blur)
	}
}

func TestCw_AuthoredWarningAutoActivatesCategory(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "my flashing post", Tags: []string{"golang"}}, &created)

	// Alice authors the warning herself: the category auto-activates
	// as SHOWING — her own declaration is information, and her reader
	// must not blur on it behind her back.
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: created.Note.ID, Namespace: "ugc", Value: "cw-flashing", Reason: "",
	}, nil)
	if blurredOf(t, alice, "golang", created.Note.ID) {
		t.Fatal("the author's own cw warning blurred their own view before any recorded preference")
	}

	// The settings read answers the auto-activation: flashing is in
	// the showing set without the viewer ever opening settings.
	var got moderation.CwSettingsResponse
	alice.handle(t, "moderation", "cwSettings.get", struct{}{}, &got)
	found := false
	for _, cat := range got.Unblurred {
		if cat == "flashing" {
			found = true
		}
	}
	if !found {
		t.Fatalf("authored cw category flashing not auto-activated: showing = %v", got.Unblurred)
	}

	// A recorded preference wins: a category alice demoted earlier
	// stays demoted even when she later self-labels with it.
	var second post.CreateResponse
	alice.handle(t, "moderation", "cwSettings.set", moderation.CwSettingsRequest{
		Blur: []string{"strobe"},
	}, nil)
	_ = second
	alice.handle(t, "post", "create", post.CreateRequest{Content: "another flashing post", Tags: []string{"golang"}}, &second)
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: second.Note.ID, Namespace: "ugc", Value: "cw-strobe", Reason: "",
	}, nil)
	var after moderation.CwSettingsResponse
	alice.handle(t, "moderation", "cwSettings.get", struct{}{}, &after)
	for _, cat := range after.Blur {
		if cat == "strobe" {
			return // the demotion survived the self-label
		}
	}
	t.Fatalf("the recorded demotion was reversed by the self-label: blur = %v", after.Blur)
}
