// The flagger management read tests (moderation-ux ticket 06): the
// roster's cross-kind grouping and acting counts, the detail view's
// per-flag effect annotation and viewer-vote record, and the gate's
// read-side presence in both.
package moderation_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

// TestFlaggerRosterAndDetail walks one relationship through its whole
// surface: trusted flags land in the roster with acting counts, the
// detail view annotates every flag with what it did, a cast vote shows
// up in both, and the exclusion switch zeroes the acting state without
// hiding a single held flag.
func TestFlaggerRosterAndDetail(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true) // the viewer
	bob := newUser(t, net, true, true)   // the flagger
	carol := newUser(t, net, true, true) // the flagged author

	trustFully(t, alice, bob.pubkey())

	var goPost, rustPost post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "go post", Tags: []string{"golang"}}, &goPost)
	carol.handle(t, "post", "create", post.CreateRequest{Content: "rust post", Tags: []string{"rust"}}, &rustPost)
	flagPost(t, bob, goPost.Note.ID, "spam")
	flagPost(t, bob, rustPost.Note.ID, "spam")
	// The cross-camp gate (ticket 03): bob's lone flags are one camp's
	// word to alice, so they top out at prompt on their own. Alice's
	// own flags on the same posts are her own voice — the gate's
	// own-voice leg — and put both rows in the applied tier for her,
	// which is what the roster's acting counts count.
	flagPost(t, alice, goPost.Note.ID, "spam")
	flagPost(t, alice, rustPost.Note.ID, "spam")

	var personFlag moderation.FlagPersonResponse
	bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: carol.pubkey(), Namespace: "ugc", Value: "harassment", Reason: "test",
	}, &personFlag)

	var roster moderation.FlaggerRosterResponse
	alice.handle(t, "moderation", "flaggerRoster", moderation.FlaggerRosterRequest{}, &roster)
	var bobRow *moderation.FlaggerRosterItem
	for i := range roster.Items {
		if roster.Items[i].LabelerPubkey == bob.pubkey() {
			bobRow = &roster.Items[i]
		}
		if roster.Items[i].LabelerPubkey == alice.pubkey() {
			t.Fatal("roster must never list the viewer's own labels")
		}
	}
	if bobRow == nil {
		t.Fatalf("roster = %+v, want bob", roster.Items)
	}
	if bobRow.PostFlags.Held != 2 || bobRow.PostFlags.Trusted != 2 {
		t.Fatalf("post counts = %+v, want held 2 trusted 2", bobRow.PostFlags)
	}
	if bobRow.PersonFlags.Held != 1 || bobRow.PersonFlags.Trusted != 1 {
		t.Fatalf("person counts = %+v, want held 1 trusted 1", bobRow.PersonFlags)
	}
	// Both spam rows act: the fully-trusted flag carries its tally past
	// the apply cut, and alice's own flags on the same posts (the
	// gate's own-voice leg, ticket 03) open the applied tier for her —
	// which is exactly what the roster's acting counts read.
	if bobRow.ActingPostFlags != 2 {
		t.Fatalf("actingPostFlags = %d, want 2", bobRow.ActingPostFlags)
	}

	var detail moderation.FlaggerDetailResponse
	alice.handle(t, "moderation", "flaggerDetail", moderation.FlaggerDetailRequest{Labeler: bob.pubkey()}, &detail)
	if len(detail.Flags) != 3 {
		t.Fatalf("detail flags = %+v, want 3 (two posts, one person)", detail.Flags)
	}
	postFlags := 0
	personFlags := 0
	for _, f := range detail.Flags {
		switch f.Kind {
		case "post":
			postFlags++
			if !f.Acting || f.Effect != "hide" || f.Weight <= 0 {
				t.Fatalf("post flag = %+v, want acting hide with weight", f)
			}
		case "person":
			personFlags++
			if !f.Acting || f.Effect != "badge" {
				t.Fatalf("person flag = %+v, want acting badge", f)
			}
			if f.TargetID != carol.pubkey() {
				t.Fatalf("person flag target = %q, want carol", f.TargetID)
			}
		default:
			t.Fatalf("unexpected kind %q", f.Kind)
		}
	}
	if postFlags != 2 || personFlags != 1 {
		t.Fatalf("kind counts = %d post / %d person, want 2/1", postFlags, personFlags)
	}
	for _, f := range detail.Flags {
		if f.ViewerVote != nil {
			t.Fatalf("flag %+v has a vote before any was cast", f)
		}
	}

	// The vote: one agree on the person flag. It rides the original
	// label event, shows up in the detail's own-vote column, and moves
	// the flagging-trust axis off zero.
	var voted moderation.VotePersonResponse
	alice.handle(t, "moderation", "votePerson", moderation.VotePersonRequest{
		LabelEventID: personFlag.Label.EventID,
		Labeler:      bob.pubkey(),
		Namespace:    "ugc",
		Value:        "harassment",
		Agree:        true,
	}, &voted)
	if detailFlagTrust(t, alice, bob.pubkey()) <= 0 {
		t.Fatal("flag axis trust should be positive after an agree vote")
	}
	alice.handle(t, "moderation", "flaggerDetail", moderation.FlaggerDetailRequest{Labeler: bob.pubkey()}, &detail)
	personRow := personFlagRow(t, detail, carol.pubkey())
	if personRow.ViewerVote == nil || !*personRow.ViewerVote {
		t.Fatalf("person flag = %+v, want viewer vote agree", personRow)
	}

	// The switch: everywhere off. Every acting state zeroes, every held
	// flag stays listed, and the rows say "excluded".
	excludeFlagger(t, alice, bob.pubkey(), "", true)
	alice.handle(t, "moderation", "flaggerRoster", moderation.FlaggerRosterRequest{}, &roster)
	bobRow = nil
	for i := range roster.Items {
		if roster.Items[i].LabelerPubkey == bob.pubkey() {
			bobRow = &roster.Items[i]
		}
	}
	if bobRow == nil {
		t.Fatalf("roster after exclusion = %+v, want bob still listed", roster.Items)
	}
	if len(bobRow.ExcludedTags) != 1 || bobRow.ExcludedTags[0] != "" {
		t.Fatalf("excluded tags = %v, want [\"\"]", bobRow.ExcludedTags)
	}
	if bobRow.ActingPostFlags != 0 || bobRow.PostFlags.Trusted != 0 || bobRow.PersonFlags.Trusted != 0 {
		t.Fatalf("excluded counts = %+v, want zero trusted and zero acting", bobRow)
	}
	if bobRow.PostFlags.Held != 2 || bobRow.PersonFlags.Held != 1 {
		t.Fatalf("excluded held counts = %+v, want 2/1 (held is a fact, not a verdict)", bobRow)
	}
	alice.handle(t, "moderation", "flaggerDetail", moderation.FlaggerDetailRequest{Labeler: bob.pubkey()}, &detail)
	for _, f := range detail.Flags {
		if f.Effect != "excluded" || f.Acting || f.Weight != 0 {
			t.Fatalf("excluded flag = %+v, want inert excluded row", f)
		}
	}
}

// detailFlagTrust reads the flag axis straight off the roster.
func detailFlagTrust(t *testing.T, u *user, labeler string) float64 {
	t.Helper()
	var roster moderation.FlaggerRosterResponse
	u.handle(t, "moderation", "flaggerRoster", moderation.FlaggerRosterRequest{}, &roster)
	for _, row := range roster.Items {
		if row.LabelerPubkey == labeler {
			return row.FlagTrust
		}
	}
	return 0
}

// personFlagRow finds the person-kind flag targeting subject and fails
// the test when absent.
func personFlagRow(t *testing.T, detail moderation.FlaggerDetailResponse, subject string) moderation.FlaggerDetailFlag {
	t.Helper()
	for _, f := range detail.Flags {
		if f.Kind == "person" && f.TargetID == subject {
			return f
		}
	}
	t.Fatalf("detail = %+v, want a person flag targeting %q", detail.Flags, subject)
	return moderation.FlaggerDetailFlag{}
}
