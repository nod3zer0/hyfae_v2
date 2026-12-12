package moderation_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	moderation "nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// person_block_test.go pins the owner's "flag that blocks users for
// people who agree with the flag": a strongly trusted flagger's person
// harassment flag removes the flagged author from the trusting
// viewer's feed pages; a stranger's identical flag does nothing; a
// non-acting value stays a badge; the viewer themselves is never
// blocked.

// blockPage runs one feed-shaped read through the post module so the
// person-flag leg is exercised exactly where it acts (the author seam
// the feed pass consults), not just on the moderation method.
func blockPage(t *testing.T, viewer *user, tag string) []string {
	t.Helper()
	var feed post.FeedResponse
	viewer.handle(t, "post", "feed", post.FeedRequest{Tag: tag}, &feed)
	ids := make([]string, 0, len(feed.Posts))
	for _, p := range feed.Posts {
		ids = append(ids, p.Note.ID)
	}
	return ids
}

func TestPersonFlag_TrustedHarassmentFlagBlocksForTrustingViewer(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)

	// Carol posts; bob (whom alice strongly trusts) flags carol as a
	// harasser — the person-level verdict.
	var carolPost post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "carol's post", Tags: []string{"golang"}}, &carolPost)
	// Alice's own post stays visible: the flagged leg never removes
	// the viewer's own content.
	var alicePost post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "alice's post", Tags: []string{"golang"}}, &alicePost)

	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: carol.pubkey(), Namespace: "ugc", Value: "harassment", Reason: "pile-on",
	}, nil)

	ids := blockPage(t, alice, "golang")
	if len(ids) != 1 || ids[0] != alicePost.Note.ID {
		t.Fatalf("after a strongly trusted friend's harassment flag, feed = %v, want only alice's own post (carol blocked, alice kept)", ids)
	}
}

func TestPersonFlag_FeedBatchesPersonLabelReads(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice, counted := newCountedMediaUser(t, net)
	bob := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)

	for _, content := range []string{"bob one", "bob two"} {
		var created post.CreateResponse
		bob.handle(t, "post", "create", post.CreateRequest{Content: content, Tags: []string{"golang"}}, &created)
	}
	var carolPost post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "carol", Tags: []string{"golang"}}, &carolPost)
	alice.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: bob.pubkey(), Namespace: "ugc", Value: "harassment",
	}, nil)

	counted.personBatchCalls = 0
	counted.singlePersonLabelCalls = 0
	ids := blockPage(t, alice, "golang")
	if len(ids) != 1 || ids[0] != carolPost.Note.ID {
		t.Fatalf("feed = %v, want carol's post only", ids)
	}
	if counted.personBatchCalls != 1 || counted.lastPersonSubjectCount != 2 || counted.singlePersonLabelCalls != 0 {
		t.Fatalf("person label reads: batches=%d subjects=%d singles=%d, want one two-subject batch and no singles",
			counted.personBatchCalls, counted.lastPersonSubjectCount, counted.singlePersonLabelCalls)
	}
}

func TestPersonFlag_StrangerFlagBlocksNobody(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)

	var carolPost post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "carol's post", Tags: []string{"golang"}}, &carolPost)

	// Dan is a stranger to alice: his identical flag does nothing.
	dan := newUser(t, net, true, true)
	dan.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: carol.pubkey(), Namespace: "ugc", Value: "harassment", Reason: "i dislike carol",
	}, nil)

	ids := blockPage(t, alice, "golang")
	if len(ids) != 1 || ids[0] != carolPost.Note.ID {
		t.Fatalf("a stranger's flag changed alice's feed: %v, want carol still visible (consensus outside the graph never outranks this node's own reading)", ids)
	}
}

func TestPersonFlag_NonActingValueStaysBadge(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)

	var carolPost post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "carol's post", Tags: []string{"golang"}}, &carolPost)

	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	// "well-sourced" is not in the acting set: whatever the tally, it
	// stays a badge and never blocks a person.
	bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: carol.pubkey(), Namespace: "ugc", Value: "well-sourced", Reason: "no acting effect",
	}, nil)

	ids := blockPage(t, alice, "golang")
	if len(ids) != 1 || ids[0] != carolPost.Note.ID {
		t.Fatalf("a non-acting person-label value blocked a person: %v", ids)
	}
}

// TestPersonFlag_ViewersOwnFlagActsOutright: the viewer's own person
// flag needs no corroboration — their reading of their own feed is
// the one verdict that never waits for consensus.
func TestPersonFlag_ViewersOwnFlagActsOutright(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)

	var carolPost post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "carol's post", Tags: []string{"golang"}}, &carolPost)
	var alicePost post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "alice's post", Tags: []string{"golang"}}, &alicePost)

	alice.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: carol.pubkey(), Namespace: "ugc", Value: "spam", Reason: "obvious bot ring",
	}, nil)

	ids := blockPage(t, alice, "golang")
	if len(ids) != 1 || ids[0] != alicePost.Note.ID {
		t.Fatalf("the viewer's own person flag did not act outright: %v", ids)
	}
}

// TestPersonFlag_NonePrefDemotesToBadge pins the person half of the
// "What verdicts do" panel (the owner's report: the panel showed only
// spam/nsfw while person values acted invisibly): a viewer who sets
// harassment=none demotes an applied harassment verdict to a badge —
// the flagged author stays in the feed, the evidence stays visible,
// nothing acts. The default (no pref row) keeps the acting behavior.
func TestPersonFlag_NonePrefDemotesToBadge(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)

	var carolPost post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "carol's post", Tags: []string{"golang"}}, &carolPost)
	var alicePost post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "alice's post", Tags: []string{"golang"}}, &alicePost)

	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: carol.pubkey(), Namespace: "ugc", Value: "harassment", Reason: "pile-on",
	}, nil)

	// Default (no pref row): the acting behavior — carol is out of
	// alice's feed.
	ids := blockPage(t, alice, "golang")
	if len(ids) != 1 || ids[0] != alicePost.Note.ID {
		t.Fatalf("default acting behavior lost: %v, want carol hidden", ids)
	}

	// The panel's dial: harassment=none. blockPage returns VISIBLE ids,
	// so the demoted behavior means carol's post IS back in the feed.
	alice.handle(t, "moderation", "effectPrefs.set", moderation.EffectPrefsRequest{
		Prefs: map[string]string{"harassment": "none"},
	}, nil)

	ids = blockPage(t, alice, "golang")
	visible := false
	for _, id := range ids {
		if id == carolPost.Note.ID {
			visible = true
		}
	}
	if !visible {
		t.Fatalf("harassment=none did not demote the verdict: %v, want carol visible as a badge-only row", ids)
	}

	// The dial is reversible: removing the pref restores acting — carol
	// leaves the feed again.
	alice.handle(t, "moderation", "effectPrefs.set", moderation.EffectPrefsRequest{
		Prefs: map[string]string{},
	}, nil)
	ids = blockPage(t, alice, "golang")
	visible = false
	for _, id := range ids {
		if id == carolPost.Note.ID {
			visible = true
		}
	}
	if visible {
		t.Fatalf("clearing the pref did not restore acting: %v, want carol hidden again", ids)
	}
}
