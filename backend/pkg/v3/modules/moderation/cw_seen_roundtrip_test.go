package moderation_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	moderation "nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

// TestCwSeen_PersonLabelCountsToo pins the xvd-session fix: the CW
// picker's seen list counts cw-* values from BOTH tables — a CW added
// through the person-report path (flagPerson writes person_labels) must
// appear in moderation.cwCategories exactly like one added through a
// post report (post_labels). The owner's report "after I added a content
// warning it wasn't added to the ones" was the picker reading only the
// post table while the addition rode the person one.
func TestCwSeen_PersonLabelCountsToo(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	var carolPost post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "carol's post", Tags: []string{"golang"}}, &carolPost)

	// A person flag carrying a cw-* value (the person-report path).
	alice.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: "c4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708",
		Namespace: "annotation", Value: "cw-test-category", Reason: "test",
	}, nil)

	var resp moderation.CwCategoriesResponse
	alice.handle(t, "moderation", "cwCategories", struct{}{}, &resp)
	found := false
	for _, c := range resp.Categories {
		if c.Value == "cw-test-category" {
			found = true
		}
	}
	if !found {
		t.Fatalf("cwCategories = %+v, want the person-label cw value present", resp)
	}

	// A post-label cw value is counted too — both tables, one list.
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: carolPost.Note.ID, Namespace: "annotation", Value: "cw-post-added", Reason: "test",
	}, nil)
	alice.handle(t, "moderation", "cwCategories", struct{}{}, &resp)
	postFound := false
	for _, c := range resp.Categories {
		if c.Value == "cw-post-added" {
			postFound = true
		}
	}
	if !postFound {
		t.Fatalf("cwCategories = %+v, want the post-label cw value present", resp)
	}
}
