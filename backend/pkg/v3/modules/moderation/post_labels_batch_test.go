package moderation_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// TestModeration_PostLabelsBatchMatchesSingle pins the batch read's
// contract: one call over many posts classifies each exactly as the
// single-post postLabels would (same tiers, same tallies), an unknown
// post id is empty tiers rather than a batch failure, and an empty
// request is an empty answer.
func TestModeration_PostLabelsBatchMatchesSingle(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)

	var one, two post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "first", Tags: []string{"golang"}}, &one)
	alice.handle(t, "post", "create", post.CreateRequest{Content: "second", Tags: []string{"golang"}}, &two)

	// Alice trusts bob; carol stays a stranger. Ticket-05 note: the
	// lone-flag apply anchor is the 0.9 override under fusion (P = 0.6
	// at the apply cut — see TestModeration_WeightedTallyTiers); at the
	// old 0.8 the same history would only prompt.
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)

	// Both posts carry a trusted flag; the first also carries a
	// stranger's, which must not reach the applied tier. The cross-camp
	// gate (ticket 03) holds bob's lone flags at prompt, so alice's
	// agree verdict on the first post's flag is the own-voice leg that
	// puts that row in the applied tier — the parity check then covers
	// an applied row, a prompt row, and an empty post.
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: one.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	carol.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: one.Note.ID, Namespace: "ugc", Value: "misinformation"}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: two.Note.ID, Namespace: "ugc", Value: "nsfw"}, nil)
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{
		PostID: one.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true,
	}, nil)

	var batch moderation.PostLabelsBatchResponse
	alice.handle(t, "moderation", "postLabelsBatch",
		moderation.PostLabelsBatchRequest{PostIDs: []string{one.Note.ID, "does-not-exist", two.Note.ID}}, &batch)
	if len(batch.Posts) != 3 {
		t.Fatalf("batch = %d items, want 3", len(batch.Posts))
	}
	if batch.Posts[0].PostID != one.Note.ID || batch.Posts[2].PostID != two.Note.ID {
		t.Fatalf("batch order = [%s, %s, %s], want request order", batch.Posts[0].PostID, batch.Posts[1].PostID, batch.Posts[2].PostID)
	}
	if batch.Posts[1].Err != "" || len(batch.Posts[1].Applied) != 0 || len(batch.Posts[1].Prompt) != 0 {
		t.Fatalf("unknown post = err %q, applied %+v, prompt %+v; want empty tiers, no error",
			batch.Posts[1].Err, batch.Posts[1].Applied, batch.Posts[1].Prompt)
	}
	if batch.Posts[0].Err != "" || batch.Posts[2].Err != "" {
		t.Fatalf("readable posts errored: %+v", batch.Posts)
	}
	if len(batch.Posts[0].Applied) != 1 || batch.Posts[0].Applied[0].Value != "spam" {
		t.Fatalf("first post applied = %+v, want only the trusted spam flag", batch.Posts[0].Applied)
	}

	// Every post's tiers must equal the single call's — including the
	// unknown one, which the single op also classifies as empty.
	for i := range batch.Posts {
		var single moderation.PostLabelsResponse
		alice.handle(t, "moderation", "postLabels",
			moderation.PostLabelsRequest{PostID: batch.Posts[i].PostID}, &single)
		assertSameTiers(t, "applied", single.Applied, batch.Posts[i].Applied)
		assertSameTiers(t, "prompt", single.Prompt, batch.Posts[i].Prompt)
	}

	var empty moderation.PostLabelsBatchResponse
	alice.handle(t, "moderation", "postLabelsBatch", moderation.PostLabelsBatchRequest{}, &empty)
	if len(empty.Posts) != 0 {
		t.Fatalf("empty request = %d items, want 0", len(empty.Posts))
	}
}

func TestModeration_FeedSkipsPerPostVerdictReadsWithoutEvidence(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice, counted := newCountedMediaUser(t, net)
	bob := newUser(t, net, true, true)
	for _, content := range []string{"first", "second", "third"} {
		var created post.CreateResponse
		bob.handle(t, "post", "create", post.CreateRequest{Content: content, Tags: []string{"golang"}}, &created)
	}

	counted.labelBatchCalls = 0
	counted.flagVoteBatchCalls = 0
	counted.singlePostLabelCalls = 0
	counted.singleFlagVoteCalls = 0
	counted.labelSuppressionCalls = 0
	var feed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Posts) != 3 {
		t.Fatalf("feed = %d posts, want all three unflagged posts", len(feed.Posts))
	}
	if counted.labelBatchCalls != 2 || counted.flagVoteBatchCalls != 1 {
		t.Fatalf("evidence batches: labels=%d votes=%d, want community-tag and verdict label batches plus one vote batch", counted.labelBatchCalls, counted.flagVoteBatchCalls)
	}
	if counted.singlePostLabelCalls != 0 || counted.singleFlagVoteCalls != 0 || counted.labelSuppressionCalls != 0 {
		t.Fatalf("per-post reads without evidence: labels=%d votes=%d suppressions=%d, want zero",
			counted.singlePostLabelCalls, counted.singleFlagVoteCalls, counted.labelSuppressionCalls)
	}
}

// assertSameTiers compares two tier lists as (namespace, value) sets
// with identical tallies and flag counts — the batch's item order is
// the request's, but each tier list's internal order is map iteration
// and never part of the contract.
func assertSameTiers(t *testing.T, name string, want, got []moderation.AppliedLabel) {
	t.Helper()
	if len(want) != len(got) {
		t.Fatalf("%s tiers: single = %+v, batch = %+v (lengths differ)", name, want, got)
	}
	byKey := map[string]moderation.AppliedLabel{}
	for _, l := range want {
		byKey[l.Namespace+"/"+l.Value] = l
	}
	for _, l := range got {
		w, ok := byKey[l.Namespace+"/"+l.Value]
		if !ok {
			t.Fatalf("%s tiers: batch has %s/%s, single does not", name, l.Namespace, l.Value)
		}
		if w.Tally != l.Tally || w.FlagCount != l.FlagCount {
			t.Fatalf("%s tier %s/%s: single = tally %f, %d flags; batch = tally %f, %d flags",
				name, l.Namespace, l.Value, w.Tally, w.FlagCount, l.Tally, l.FlagCount)
		}
	}
}
