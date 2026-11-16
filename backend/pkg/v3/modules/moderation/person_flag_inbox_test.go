package moderation_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
)

// TestModeration_PersonFlagInboxCarriesEventAnchors pins the decision
// surface's storage contract: a flagPerson row exposes the original event
// id, a 8825 vote on that anchor lands as the viewer's own verdict, and
// re-voting the same anchor replaces the vote rather than stacking one.
func TestModeration_PersonFlagInboxCarriesEventAnchors(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, false, false)
	bob := newUser(t, net, false, false)
	carol := newUser(t, net, false, false)

	bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: carol.pubkey(), Namespace: "ugc", Value: "harassment", Reason: "behavior",
	}, nil)

	var inbox moderation.PersonFlagInboxResponse
	alice.handle(t, "moderation", "personFlagInbox", moderation.PersonFlagInboxRequest{}, &inbox)
	if len(inbox.Items) != 1 {
		t.Fatalf("person-flag inbox = %+v, want the one held flag", inbox.Items)
	}
	item := inbox.Items[0]
	if item.Label.SubjectPubkey != carol.pubkey() || item.Label.LabelerPubkey != bob.pubkey() {
		t.Fatalf("inbox row = %+v, want bob's flag of carol", item)
	}
	if item.Label.EventID == "" {
		t.Fatal("person label has no original event id; person votes cannot anchor")
	}

	var vote moderation.VotePersonResponse
	alice.handle(t, "moderation", "votePerson", moderation.VotePersonRequest{
		LabelEventID: item.Label.EventID, Labeler: bob.pubkey(),
		Namespace: "ugc", Value: "harassment", Agree: true,
	}, &vote)

	var after moderation.PersonFlagInboxResponse
	alice.handle(t, "moderation", "personFlagInbox", moderation.PersonFlagInboxRequest{}, &after)
	if len(after.Items) != 2 {
		t.Fatalf("inbox after vote = %+v, want bob's flag and alice's applied own flag", after.Items)
	}
	var voted *moderation.PersonFlagInboxItem
	for i := range after.Items {
		if after.Items[i].Label.EventID == item.Label.EventID {
			voted = &after.Items[i]
		}
	}
	if voted == nil || voted.ViewerVote == nil || !*voted.ViewerVote {
		t.Fatalf("viewer vote state = %+v, want an agree verdict on the anchored flag", voted)
	}
	var applied bool
	for i := range after.Items {
		row := after.Items[i].Label
		if row.LabelerPubkey == alice.pubkey() && row.SubjectPubkey == carol.pubkey() &&
			row.Value == "harassment" {
			applied = true
		}
	}
	if !applied {
		t.Fatalf("agreed label not applied for the voter: %+v", after.Items)
	}

	alice.handle(t, "moderation", "votePerson", moderation.VotePersonRequest{
		LabelEventID: item.Label.EventID, Labeler: bob.pubkey(),
		Namespace: "ugc", Value: "harassment", Agree: false,
	}, nil)
	alice.handle(t, "moderation", "personFlagInbox", moderation.PersonFlagInboxRequest{}, &after)
	voted = nil
	for i := range after.Items {
		if after.Items[i].Label.EventID == item.Label.EventID {
			voted = &after.Items[i]
		}
	}
	if voted == nil {
		t.Fatal("anchored flag vanished from the inbox after re-voting")
	}
	if voted.ViewerVote == nil || *voted.ViewerVote {
		t.Fatalf("viewer vote after agree->disagree = %+v, want latest-wins false", voted.ViewerVote)
	}
}
