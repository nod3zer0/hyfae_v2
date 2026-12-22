package moderation_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	moderation "nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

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

func blurredOf(t *testing.T, viewer *user, tag, postID string) bool {
	t.Helper()
	var feed post.FeedResponse
	viewer.handle(t, "post", "feed", post.FeedRequest{Tag: tag}, &feed)
	for _, p := range feed.Posts {
		if p.Note.ID == postID {
			return p.Blurred
		}
	}
	return false
}

func TestCw_UnsetSettingShowsEverything(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "cw-violence"}, nil)

	if blurredOf(t, alice, "golang", created.Note.ID) {
		t.Fatal("an unconfigured category must use the default show action")
	}
}

func TestCw_ExplicitActionsStayPerViewer(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)

	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	for _, viewer := range []*user{alice, carol} {
		viewer.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	}
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "cw-gore"}, nil)
	alice.handle(t, "moderation", "cwSettings.set", moderation.CwSettingsRequest{
		Default: "show", Actions: map[string]string{"gore": "blur"},
	}, nil)

	if !blurredOf(t, alice, "golang", created.Note.ID) {
		t.Fatal("the explicit blur action did not blur the post")
	}
	if blurredOf(t, carol, "golang", created.Note.ID) {
		t.Fatal("one viewer's blur action changed another viewer's feed")
	}
}

func TestCw_SettingsNormalizeAndSynonymsResolve(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var set moderation.CwSettingsResponse
	alice.handle(t, "moderation", "cwSettings.set", moderation.CwSettingsRequest{
		Default:  "blur",
		Actions:  map[string]string{" Food ": "show", "GORE": "hide"},
		Synonyms: map[string]string{" Strobe ": " Flashing ", "strobes": "strobe"},
	}, &set)
	if set.Default != "blur" || set.Actions["food"] != "show" || set.Actions["gore"] != "hide" {
		t.Fatalf("normalized actions = %+v", set)
	}
	if set.Synonyms["strobe"] != "flashing" || set.Synonyms["strobes"] != "strobe" {
		t.Fatalf("normalized synonyms = %+v", set.Synonyms)
	}

	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "flashing video", Tags: []string{"golang"}}, &created)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "annotation", Value: "cw-strobes"}, nil)
	// strobes -> strobe -> flashing; the default blur applies to the chain.
	if !blurredOf(t, alice, "golang", created.Note.ID) {
		t.Fatal("a synonym chain did not inherit the canonical warning action")
	}
}

func TestCw_NativeWarningsUseActionsAndSynonyms(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{
		Content: "author marked", Tags: []string{"golang"}, ContentWarnings: []string{"strobe"},
	}, &created)
	alice.handle(t, "moderation", "cwSettings.set", moderation.CwSettingsRequest{
		Default: "show", Actions: map[string]string{"flashing": "blur"},
		Synonyms: map[string]string{"strobe": "flashing"},
	}, nil)
	if !blurredOf(t, alice, "golang", created.Note.ID) {
		t.Fatal("the author's NIP-36 warning did not inherit its synonym's blur action")
	}

	alice.handle(t, "moderation", "cwSettings.set", moderation.CwSettingsRequest{
		Default: "hide", Actions: map[string]string{}, Synonyms: map[string]string{},
	}, nil)
	for _, id := range feedIds(t, alice, "golang") {
		if id == created.Note.ID {
			t.Fatal("a native warning with the default hide action stayed in the feed")
		}
	}
}

func TestCw_AuthoredWarningUsesSameDefault(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{
		Content: "my warning", Tags: []string{"golang"}, ContentWarnings: []string{"flashing"},
	}, &created)
	if blurredOf(t, alice, "golang", created.Note.ID) {
		t.Fatal("default show changed solely because the viewer authored the warning")
	}
	alice.handle(t, "moderation", "cwSettings.set", moderation.CwSettingsRequest{Default: "blur"}, nil)
	if !blurredOf(t, alice, "golang", created.Note.ID) {
		t.Fatal("the authored warning did not follow the new default blur action")
	}
}
