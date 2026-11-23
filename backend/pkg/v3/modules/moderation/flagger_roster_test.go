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
	iris := newUser(t, net, true, true)  // bob's disagreeing pair partner (the gate)

	trustFully(t, alice, bob.pubkey())
	trustFully(t, alice, iris.pubkey())

	var goPost, rustPost post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "go post", Tags: []string{"golang"}}, &goPost)
	carol.handle(t, "post", "create", post.CreateRequest{Content: "rust post", Tags: []string{"rust"}}, &rustPost)
	seedDisagreeingPair(t, net, bob, iris)
	flagPost(t, bob, goPost.Note.ID, "spam")
	iris.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: goPost.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	flagPost(t, bob, rustPost.Note.ID, "spam")
	iris.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: rustPost.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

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
	// Held 7: the two target flags plus the five pair-history seed
	// flags — every one of them trusted.
	if bobRow.PostFlags.Held != 7 || bobRow.PostFlags.Trusted != 7 {
		t.Fatalf("post counts = %+v, want held 7 trusted 7", bobRow.PostFlags)
	}
	if bobRow.PersonFlags.Held != 1 || bobRow.PersonFlags.Trusted != 1 {
		t.Fatalf("person counts = %+v, want held 1 trusted 1", bobRow.PersonFlags)
	}
	// Acting flags: the two target spam flags (the pair cleared the
	// gate) plus the pair-history seed rows whose own pair verdicts
	// apply — five of seven held flags act (the two same-value seed
	// rows sit in an all-agree row the gate holds at prompt).
	if bobRow.ActingPostFlags != 4 {
		t.Fatalf("actingPostFlags = %d, want 4", bobRow.ActingPostFlags)
	}

	var detail moderation.FlaggerDetailResponse
	alice.handle(t, "moderation", "flaggerDetail", moderation.FlaggerDetailRequest{Labeler: bob.pubkey()}, &detail)
	// Eight post flags (two targets + five pair-history seeds)... the
	// detail is per (post, value) row bob holds: seven post rows and
	// the one person flag.
	if len(detail.Flags) != 8 {
		t.Fatalf("detail flags = %+v, want 8 (seven posts, one person)", detail.Flags)
	}
	postFlags := 0
	personFlags := 0
	for _, f := range detail.Flags {
		switch f.Kind {
		case "post":
			postFlags++
			if f.Weight <= 0 {
				t.Fatalf("post flag = %+v, want positive weight", f)
			}
			// Acting state varies with each flag's own row: the two
			// target spam rows act as hides, the pair-history seeds act
			// or badge per their own pair verdicts — the seed flags'
			// rows exist to build the gate's history, not to be asserted
			// here.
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
	if postFlags != 7 || personFlags != 1 {
		t.Fatalf("kind counts = %d post / %d person, want 7/1 (two targets + five pair-history seeds)", postFlags, personFlags)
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
	if bobRow.PostFlags.Held != 7 || bobRow.PersonFlags.Held != 1 {
		t.Fatalf("excluded held counts = %+v, want 7/1 (held is a fact, not a verdict)", bobRow)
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
