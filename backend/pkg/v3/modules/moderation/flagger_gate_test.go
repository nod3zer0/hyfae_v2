// The flagger-influence gate tests (moderation-ux ticket 05): an
// excluded flagger's labels weigh zero at every read, the per-tag
// scope respects the post's primary tag, and the switch is reversible
// without touching held labels or vote history.
package moderation_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// excludeFlagger is the op's thin wrapper: the gate's whole write
// surface, so each test reads as the scenario it exercises.
func excludeFlagger(t *testing.T, u *user, labeler, tag string, excluded bool) moderation.SetFlaggerExclusionResponse {
	t.Helper()
	var resp moderation.SetFlaggerExclusionResponse
	u.handle(t, "moderation", "setFlaggerExclusion", moderation.SetFlaggerExclusionRequest{
		Labeler: labeler, Tag: tag, Excluded: excluded,
	}, &resp)
	return resp
}

// trustFully makes the viewer's manual trust read carry full belief for
// one person, the cheapest way to put a flagger on the trusted side of
// every split.
func trustFully(t *testing.T, u *user, person string) {
	t.Helper()
	var resp rating.SetTrustResponse
	u.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: person, Score: 1}, &resp)
}

// flagPost has u flag one post.
func flagPost(t *testing.T, u *user, postID, value string) {
	t.Helper()
	var resp moderation.FlagResponse
	u.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: postID, Namespace: "ugc", Value: value, Reason: "test",
	}, &resp)
	if !resp.Published {
		t.Fatalf("flag = %+v, want published", resp)
	}
}

// labelerRow finds one labeler's row in a postLabels split half.
func labelerRow(rows []moderation.TrustedLabel, labeler string) *moderation.TrustedLabel {
	for i := range rows {
		if rows[i].LabelerPubkey == labeler {
			return &rows[i]
		}
	}
	return nil
}

func readPostLabels(t *testing.T, u *user, postID string) moderation.PostLabelsResponse {
	t.Helper()
	var resp moderation.PostLabelsResponse
	u.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: postID}, &resp)
	return resp
}

// TestFlaggerExclusionGate_PostSplit is the core contract: a trusted
// flagger's spam flag reads trusted with real weight; after the
// everywhere switch flips, the same held label reads untrusted with
// zero weight; flipping back restores the pre-exclusion read. Held
// labels and the vote record are untouched facts either way.
func TestFlaggerExclusionGate_PostSplit(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true) // the viewer
	bob := newUser(t, net, true, true)   // the flagger
	carol := newUser(t, net, true, true) // the flagged post's author

	trustFully(t, alice, bob.pubkey())

	var created post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	flagPost(t, bob, created.Note.ID, "spam")

	before := readPostLabels(t, alice, created.Note.ID)
	row := labelerRow(before.Trusted, bob.pubkey())
	if row == nil || row.Weight <= 0 {
		t.Fatalf("pre-exclusion trusted rows = %+v, want bob trusted with weight", before.Trusted)
	}

	// Everywhere off: bob's label stays visible, but weighs nothing and
	// sits on the untrusted side.
	resp := excludeFlagger(t, alice, bob.pubkey(), "", true)
	if len(resp.Tags) != 1 || resp.Tags[0] != "" {
		t.Fatalf("exclusion tags = %v, want [\"\"]", resp.Tags)
	}
	during := readPostLabels(t, alice, created.Note.ID)
	if row := labelerRow(during.Trusted, bob.pubkey()); row != nil {
		t.Fatalf("post-exclusion trusted = %+v, want bob absent from trusted", during.Trusted)
	}
	row = labelerRow(during.Untrusted, bob.pubkey())
	if row == nil || row.Weight != 0 {
		t.Fatalf("post-exclusion untrusted = %+v, want bob present with zero weight", during.Untrusted)
	}

	// Back on: the next read is the pre-exclusion read again.
	resp = excludeFlagger(t, alice, bob.pubkey(), "", false)
	if len(resp.Tags) != 0 {
		t.Fatalf("exclusion tags after clear = %v, want none", resp.Tags)
	}
	after := readPostLabels(t, alice, created.Note.ID)
	if row := labelerRow(after.Trusted, bob.pubkey()); row == nil || row.Weight <= 0 {
		t.Fatalf("re-enabled trusted = %+v, want bob trusted with weight again", after.Trusted)
	}
}

// TestFlaggerExclusionGate_PerTagScope pins the granular half: a
// tag-scoped switch gates only the posts whose primary tag matches;
// the everywhere scope shadows every tag.
func TestFlaggerExclusionGate_PerTagScope(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)

	trustFully(t, alice, bob.pubkey())

	var goPost, rustPost post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "go post", Tags: []string{"golang"}}, &goPost)
	carol.handle(t, "post", "create", post.CreateRequest{Content: "rust post", Tags: []string{"rust"}}, &rustPost)
	flagPost(t, bob, goPost.Note.ID, "spam")
	flagPost(t, bob, rustPost.Note.ID, "spam")

	excludeFlagger(t, alice, bob.pubkey(), "golang", true)

	if row := labelerRow(readPostLabels(t, alice, goPost.Note.ID).Untrusted, bob.pubkey()); row == nil {
		t.Fatal("golang post: want bob's flag untrusted inside the excluded tag")
	}
	if row := labelerRow(readPostLabels(t, alice, rustPost.Note.ID).Trusted, bob.pubkey()); row == nil {
		t.Fatal("rust post: want bob's flag still trusted outside the excluded tag")
	}

	// The everywhere scope shadows the tag scope: one switch, both tags.
	excludeFlagger(t, alice, bob.pubkey(), "", true)
	if row := labelerRow(readPostLabels(t, alice, rustPost.Note.ID).Untrusted, bob.pubkey()); row == nil {
		t.Fatal("rust post: want everywhere exclusion to shadow the tag scope")
	}

	// Clearing the everywhere scope leaves the tag scope standing.
	excludeFlagger(t, alice, bob.pubkey(), "", false)
	if row := labelerRow(readPostLabels(t, alice, rustPost.Note.ID).Trusted, bob.pubkey()); row == nil {
		t.Fatal("rust post: want bob trusted again after the everywhere clear")
	}
	if row := labelerRow(readPostLabels(t, alice, goPost.Note.ID).Untrusted, bob.pubkey()); row == nil {
		t.Fatal("golang post: want the tag scope to outlive the everywhere clear")
	}
}

// TestFlaggerExclusionGate_PersonAndMediaSplits pins the two
// no-tally gate points: an excluded flagger's person label drops off
// the personFlags trusted side (the profile badge it feeds) and their
// media label drops off the mediaFlags trusted side (the per-attachment
// render effect it feeds). Neither has a topical domain, so only the
// everywhere scope can gate them.
func TestFlaggerExclusionGate_PersonAndMediaSplits(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)

	trustFully(t, alice, bob.pubkey())

	var personFlag moderation.FlagPersonResponse
	bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: carol.pubkey(), Namespace: "ugc", Value: "harassment",
	}, &personFlag)

	const hash = "b945c31fb450c943beea9c9bcc4c1d4eb945c31fb450c943beea9c9bcc4c1d4e"
	var mediaFlag moderation.FlagMediaResponse
	bob.handle(t, "moderation", "flagMedia", moderation.FlagMediaRequest{
		SHA256: hash, Namespace: "ugc", Value: "nsfw",
	}, &mediaFlag)

	personSplit := func() *moderation.TrustedPersonLabel {
		var view moderation.PersonFlagsResponse
		alice.handle(t, "moderation", "personFlags", moderation.PersonFlagsRequest{Pubkey: carol.pubkey()}, &view)
		for i := range view.Trusted {
			if view.Trusted[i].LabelerPubkey == bob.pubkey() {
				return &view.Trusted[i]
			}
		}
		return nil
	}
	mediaSplit := func() *moderation.TrustedMediaLabel {
		var view moderation.MediaFlagsResponse
		alice.handle(t, "moderation", "mediaFlags", moderation.MediaFlagsRequest{SHA256: hash}, &view)
		for i := range view.Trusted {
			if view.Trusted[i].LabelerPubkey == bob.pubkey() {
				return &view.Trusted[i]
			}
		}
		return nil
	}

	if personSplit() == nil {
		t.Fatal("pre-exclusion person split: want bob's flag trusted")
	}
	if mediaSplit() == nil {
		t.Fatal("pre-exclusion media split: want bob's flag trusted")
	}

	excludeFlagger(t, alice, bob.pubkey(), "", true)
	if personSplit() != nil {
		t.Fatal("excluded flagger's person label must leave the trusted side")
	}
	if mediaSplit() != nil {
		t.Fatal("excluded flagger's media label must leave the trusted side")
	}

	// The inbox still lists the flag — a decision surface, not an
	// archive — and its row says the flagger is switched off.
	var inbox moderation.PersonFlagInboxResponse
	alice.handle(t, "moderation", "personFlagInbox", moderation.PersonFlagInboxRequest{}, &inbox)
	found := false
	for _, item := range inbox.Items {
		if item.Label.LabelerPubkey == bob.pubkey() {
			found = true
			if !item.Excluded {
				t.Fatalf("inbox row = %+v, want excluded true", item)
			}
		}
	}
	if !found {
		t.Fatal("inbox lost the excluded flagger's row entirely")
	}
}

// TestFlaggerExclusionGate_GatesAuthorSelfLabelToo pins the last
// influence leg: an author's own-content claim applies without trust,
// but it is still one of the author's moderation acts — after the
// switch flips, their self-label stops applying for this viewer and
// comes back on re-enable.
func TestFlaggerExclusionGate_GatesAuthorSelfLabelToo(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "own work", Tags: []string{"art"}}, &created)
	flagPost(t, bob, created.Note.ID, "nsfw") // the poster self-label exemption

	applied := func() bool {
		view := readPostLabels(t, alice, created.Note.ID)
		for _, a := range view.Applied {
			if a.Value == "nsfw" {
				return true
			}
		}
		return false
	}
	if !applied() {
		t.Fatal("pre-exclusion: want the author's self-label applying")
	}

	excludeFlagger(t, alice, bob.pubkey(), "", true)
	if applied() {
		t.Fatal("post-exclusion: the excluded author's self-label must stop applying")
	}

	excludeFlagger(t, alice, bob.pubkey(), "", false)
	if !applied() {
		t.Fatal("re-enabled: want the self-label applying again")
	}
}

// TestFlaggerExclusionGate_OpContract pins the op's edges: self is a
// loud error, scopes accumulate and reconcile in the response, and
// clearing an absent scope is a successful no-op.
func TestFlaggerExclusionGate_OpContract(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	payload := mustMarshal(t, moderation.SetFlaggerExclusionRequest{Labeler: alice.pubkey(), Tag: "", Excluded: true})
	if _, err := alice.engine.Handle(context.Background(), "moderation", "setFlaggerExclusion", payload); err == nil {
		t.Fatal("self-exclusion should be rejected")
	}

	// Scopes accumulate; an idempotent re-write changes nothing.
	excludeFlagger(t, alice, bob.pubkey(), "rust", true)
	resp := excludeFlagger(t, alice, bob.pubkey(), "rust", true)
	if len(resp.Tags) != 1 || resp.Tags[0] != "rust" {
		t.Fatalf("tags after re-exclude = %v, want [rust]", resp.Tags)
	}
	// Everywhere sorts first when both scopes stand.
	excludeFlagger(t, alice, bob.pubkey(), "", true)
	resp = excludeFlagger(t, alice, bob.pubkey(), "rust", true)
	if len(resp.Tags) != 2 || resp.Tags[0] != "" || resp.Tags[1] != "rust" {
		t.Fatalf("tags = %v, want [\"\", rust] (everywhere first)", resp.Tags)
	}
	// Clearing an absent scope is not an error.
	resp = excludeFlagger(t, alice, bob.pubkey(), "golang", false)
	if len(resp.Tags) != 2 {
		t.Fatalf("tags after clearing absent scope = %v, want unchanged", resp.Tags)
	}
}

// TestFlaggerExclusionGate_GatesVoterAlignment pins ticket 09's "votes
// included" half on scoreVoterAlignment's two explicit branches: an
// excluded voter's comparison scores no judgment evidence, whether the
// excluded person votes after the viewer's own verdict (foreign branch)
// or before it (self branch). The vote row itself persists either way —
// the gate stops the voice, not the fact — and applyVote's flagger-side
// gate is pinned elsewhere; this is the voter-comparison half.
func TestFlaggerExclusionGate_GatesVoterAlignment(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true) // the viewer
	bob := newUser(t, net, true, true)   // the flagger
	carol := newUser(t, net, true, true) // the excluded voter

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	trustFully(t, alice, bob.pubkey())
	flagPost(t, bob, created.Note.ID, "spam")

	// Foreign branch: carol is already excluded when her vote arrives,
	// and the viewer has voted, so the comparison runs — and must score
	// nothing for the excluded voter.
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{
		PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true,
	}, nil)
	excludeFlagger(t, alice, carol.pubkey(), "", true)
	carol.handle(t, "moderation", "vote", moderation.VoteRequest{
		PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true,
	}, nil)

	assertNoCarolAxes := func(stage string) {
		t.Helper()
		v := selfVector(t, alice)
		for _, axis := range []string{"flag", "flag:spam", "flag:tag/golang"} {
			if _, ok := v[axis][carol.pubkey()]; ok {
				t.Fatalf("%s: excluded voter carol accrued comparison evidence on axis %q: %+v", stage, axis, v[axis])
			}
		}
	}
	assertNoCarolAxes("foreign branch")

	// Self branch: the viewer votes again, now against carol's
	// (excluded) earlier row — the comparison must still score nothing.
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{
		PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true,
	}, nil)
	assertNoCarolAxes("self branch")
}
