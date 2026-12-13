package moderation_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"

	"github.com/stretchr/testify/require"
)

// The comment thread's read-side moderation (comment-thread-curation.md)
// pinned at the wire: flag a comment → hidden for the trusting viewer in
// the flags sort; badge-only values stay badges; a chorus of sock-puppet
// flags fuses like post flags.
func TestCommentFlags_FlagsSortHidesForTheTrustingViewer(t *testing.T) {
	net := enginetest.NewRecordingNet()
	newModules := func() map[string]module.ModuleInfo {
		return map[string]module.ModuleInfo{
			"moderation": (&moderation.Moderation{}).HyfaeModule(),
			"post":       (&post.Post{}).HyfaeModule(),
			"comment":    (&comment.Comment{}).HyfaeModule(),
			"rating":     (&rating.Rating{}).HyfaeModule(),
		}
	}
	alice := newUserModules(t, net, newModules())
	bob := newUserModules(t, net, newModules())
	carol := newUserModules(t, net, newModules())

	var root post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "the thread's root", Tags: []string{"golang"}}, &root)

	var first comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{
		RootID: root.Note.ID, Content: "a spammy reply", Agreement: new(0.5), Quality: new(0.5),
	}, &first)
	var second comment.CreateResponse
	carol.handle(t, "comment", "create", comment.CreateRequest{
		RootID: root.Note.ID, Content: "a fine reply", Agreement: new(0.5), Quality: new(0.5),
	}, &second)

	// Two flaggers (alice + carol) flag bob's reply as spam.
	var ok moderation.FlagResponse
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: first.Comment.ID, Namespace: "ugc", Value: "spam",
	}, &ok)
	carol.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: first.Comment.ID, Namespace: "ugc", Value: "spam",
	}, &ok)

	// A badge-only value (an annotation nobody applied) stays a badge:
	// the comment stays in the thread.
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: second.Comment.ID, Namespace: "annotation", Value: "unsourced",
	}, &ok)

	var list comment.ListResponse
	alice.handle(t, "comment", "list", comment.ListRequest{RootID: root.Note.ID, Sort: "flags"}, &list)
	require.Equal(t, 1, list.Hidden, "bob's spam-flagged reply hides for the trusting viewer")
	for _, c := range list.Comments {
		require.NotEqual(t, first.Comment.ID, c.ID, "the applied tier hides the comment from the thread")
	}
	found := false
	for _, c := range list.Comments {
		if c.ID == second.Comment.ID {
			found = true
		}
	}
	require.True(t, found, "the badge-only reply stays in the thread")

	var recency comment.ListResponse
	alice.handle(t, "comment", "list", comment.ListRequest{RootID: root.Note.ID}, &recency)
	require.Equal(t, 1, recency.Hidden, "moderation is not opt-in to the flags sort: recency filters too")
	for _, c := range recency.Comments {
		require.NotEqual(t, first.Comment.ID, c.ID, "the applied reply is hidden under recency as well")
	}
}
