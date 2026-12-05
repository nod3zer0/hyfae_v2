package moderation_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// The community tag's rating leg (the owner's unification ask): an
// applied community tag is rateable like any other tag — a rating of a
// post whose ONLY tag is community-applied still credits the author's
// trust under it, and the credited set rides the same per-viewer cut
// the feed's amber chips render.
func TestRating_RatingACreditsCommunityTagTrust(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	// Alice trusts bob enough that his sole proposal clears the apply
	// cut (the own-voice leg of the gate: the viewer's own proposal
	// also works, but a second labeler exercises the trusted path).
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{
		Content: "sketch diagram",
		Tags:    []string{"art"},
	}, &created)
	bob.handle(t, "moderation", "tagPost", moderation.TagPostRequest{
		PostID: created.Note.ID, Tag: "diagrams",
	}, nil)
	// Alice's own voice on the tag (the gate's own-voice leg — a lone
	// trusted labeler's word tops out at prompt on an established
	// target; the viewer's own proposal applies outright).
	alice.handle(t, "moderation", "tagPost", moderation.TagPostRequest{
		PostID: created.Note.ID, Tag: "diagrams",
	}, nil)

	// Sanity: the applied tag really is in alice's per-viewer cut (the
	// same derivation CommunityTagContributors renders for the feed).
	var labels moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{
		PostID: created.Note.ID,
	}, &labels)
	found := false
	for _, row := range labels.Applied {
		if row.Namespace == "annotation" && row.Value == "tag/diagrams" {
			found = true
		}
	}
	if !found {
		t.Fatalf("postLabels applied = %+v, want an applied annotation:tag/diagrams label", labels.Applied)
	}

	// Alice rates the post. The credited set is {art, diagrams} — the
	// author tag plus the community tag — so the rating credits trust
	// under BOTH.
	var rated rating.RateResponse
	alice.handle(t, "rating", "rate", rating.RateRequest{
		PostID:  created.Note.ID,
		Quality: 0.8,
	}, &rated)
	if _, ok := rated.UpdatedTrust["diagrams"]; !ok {
		t.Fatalf("UpdatedTrust = %+v, want a diagrams entry (the community tag is credited)", rated.UpdatedTrust)
	}
	if _, ok := rated.UpdatedTrust["art"]; !ok {
		t.Fatalf("UpdatedTrust = %+v, want the author tag still credited", rated.UpdatedTrust)
	}
	for tag := range rated.UpdatedTrust {
		if tag == "general" {
			t.Fatalf("UpdatedTrust = %+v, no general fallback should leak", rated.UpdatedTrust)
		}
	}
}
