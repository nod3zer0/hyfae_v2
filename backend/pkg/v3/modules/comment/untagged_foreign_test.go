package comment_test

import (
	"context"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/require"

	comment "nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

// untagged_foreign_test.go reproduces the owner-reported interaction
// failures against a foreign (nostr-ingested) UNTAGGED kind-1 note:
// a comment on it, a repost of it, and a quote-of-it — the three
// surfaces the report names. The note is signed by a foreign key and
// published over the wire, so the reader ingests it exactly the way a
// nostr user's post arrives: carry-don't-transcode, Raw persisted.

// seedForeignUntaggedPost signs and publishes an untagged kind-1 note
// authored by alice (foreign to bob) and returns its id.
func seedForeignUntaggedPost(t *testing.T, net *enginetest.FakeNetwork, author *user) string {
	t.Helper()
	evt := nostr.Event{
		PubKey:    author.pubkey(),
		Kind:      post.Kind,
		Content:   "untagged note from a nostr user",
		CreatedAt: nostr.Now(),
	}
	require.NoError(t, author.id.Signer.Sign(&evt))
	require.NoError(t, net.Publish(context.Background(), evt))
	return evt.ID
}

// TestComment_OnUntaggedForeignRoot verifies the comment path: a
// compass-rated comment on an untagged kind-1 root must succeed. The
// root's empty tag set inherits into the comment without a gate; the
// required compass rating is the caller's own stance, not a tag gate.
func TestComment_OnUntaggedForeignRoot(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	rootID := seedForeignUntaggedPost(t, net, alice)

	var created comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{
		RootID:    rootID,
		Content:   "replying to an untagged note",
		Agreement: new(0.8),
		Quality:   new(0.5),
	}, &created)
	require.NotEmpty(t, created.Comment.ID, "a comment on an untagged foreign root must publish")
}

// TestRepost_UntaggedForeignPost verifies the repost path: handleRepost
// embeds the target's Raw in the kind-6 wrapper, and a wire-ingested
// note carries Raw — so a nostr user's untagged post must be
// repostable, and a second repost is the idempotent no-op.
func TestRepost_UntaggedForeignPost(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	rootID := seedForeignUntaggedPost(t, net, alice)

	var first post.RepostResponse
	bob.handle(t, "post", "repost", post.RepostRequest{PostID: rootID}, &first)
	require.True(t, first.Published, "reposting a nostr-ingested untagged post must publish (Raw is persisted)")

	var second post.RepostResponse
	bob.handle(t, "post", "repost", post.RepostRequest{PostID: rootID}, &second)
	require.True(t, second.Published)
	require.Equal(t, first.Repost.RepostEventID, second.Repost.RepostEventID, "second repost must be the idempotent no-op")
}
