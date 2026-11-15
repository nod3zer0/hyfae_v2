package moderation_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

// Original-label vocabulary drives the CW picker's seen categories.
// Three independent flags, including two distinct flaggers about the
// same custom category, must rank that category first without any
// global CW registry or wire-shape expansion.
func TestModeration_CwCategoriesReadsHeldCustomWarnings(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	var root post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{
		Content: "one image", Tags: []string{"biology"},
	}, &root)

	for _, user := range []*user{alice, bob} {
		user.handle(t, "moderation", "flag", moderation.FlagRequest{
			PostID: root.Note.ID, Namespace: "annotation",
			Value: "cw-elephants",
		}, nil)
	}
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: root.Note.ID, Namespace: "annotation", Value: "cw-ducks",
	}, nil)

	var out moderation.CwCategoriesResponse
	alice.handle(t, "moderation", "cwCategories", struct{}{}, &out)
	if len(out.Categories) != 2 {
		t.Fatalf("held cw categories = %+v, want elephants and ducks", out.Categories)
	}
	if out.Categories[0].Value != "cw-elephants" || out.Categories[0].Count != 2 {
		t.Fatalf("first category = %+v, want two distinct elephants flaggers", out.Categories[0])
	}
	if out.Categories[1].Value != "cw-ducks" || out.Categories[1].Count != 1 {
		t.Fatalf("second category = %+v, want one duck flag", out.Categories[1])
	}
}
