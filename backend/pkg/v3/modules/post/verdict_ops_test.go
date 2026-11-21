package post_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

// The block-and-report ticket 03 verdict suite: the author block, the
// tag mute, and the per-author tag cross of both tiers. The same
// pin-one-flow rule block_tags_test.go states — each test pins the
// verdict's store half and its gate half together, because the two
// halves are one promise.

// eventFromRaw is block_tags_test.go's helper: the created note's raw
// bytes are the signed event, the exact input the ingest path sees.

// TestPost_BlockAuthorPurgesHeldContentAndGatesFutureIngest pins the
// author block's two halves: blockAuthor deletes what is already
// stored (the author's held posts leave their feeds, comment trees
// included) and the gate keeps new arrivals out, with a tombstone that
// names the author for the rescue dialog.
func TestPost_BlockAuthorPurgesHeldContentAndGatesFutureIngest(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newBlockUser(t, net)
	bob := newBlockUser(t, net)

	var first post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "bob on gardens", Tags: []string{"garden"}}, &first)
	alice.engine.DeliverEvent(eventFromRaw(t, first.Note.Raw))

	var second post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "bob on kitchens", Tags: []string{"kitchen"}}, &second)
	alice.engine.DeliverEvent(eventFromRaw(t, second.Note.Raw))

	// Alice's own post on the same tag: the own-content exception says
	// her verdict never touches her own words.
	var own post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "alice on gardens", Tags: []string{"garden"}}, &own)

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "garden"}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("pre-block feed(garden) %d posts, want 2 (bob's + alice's own)", len(feed.Posts))
	}

	var blocked post.BlockAuthorResponse
	alice.handle(t, "blockAuthor", post.BlockAuthorRequest{Pubkey: bob.id.Signer.Pubkey()}, &blocked)
	if blocked.Purged != 2 {
		t.Fatalf("blockAuthor purged %d notes, want 2 (both bob posts)", blocked.Purged)
	}

	alice.handle(t, "feed", post.FeedRequest{Tag: "garden"}, &feed)
	if len(feed.Posts) != 1 {
		t.Fatalf("post-block feed(garden) %d posts, want 1 (alice's own survives)", len(feed.Posts))
	}
	alice.handle(t, "feed", post.FeedRequest{Tag: "kitchen"}, &feed)
	if len(feed.Posts) != 0 {
		t.Fatalf("post-block feed(kitchen) %d posts, want 0", len(feed.Posts))
	}

	// The gate: bob posts again, alice ingests, nothing is stored and
	// the tombstone names the author.
	var after post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "bob again", Tags: []string{"garden"}}, &after)
	alice.engine.DeliverEvent(eventFromRaw(t, after.Note.Raw))
	alice.handle(t, "feed", post.FeedRequest{Tag: "garden"}, &feed)
	if len(feed.Posts) != 1 {
		t.Fatalf("gated feed(garden) %d posts, want 1", len(feed.Posts))
	}
	var tomb post.TombstoneResponse
	alice.handle(t, "tombstone", post.TombstoneRequest{ID: after.Note.ID}, &tomb)
	if !tomb.Found || tomb.Kind != "author" || tomb.Author != bob.id.Signer.Pubkey() || !tomb.StillBlocked {
		t.Fatalf("tombstone = %+v, want author verdict naming bob", tomb)
	}

	// The blocked list reads back through the op.
	var list post.BlockedAuthorsResponse
	alice.handle(t, "blockedAuthors", post.BlockedAuthorsRequest{}, &list)
	if len(list.Pubkeys) != 1 || list.Pubkeys[0] != bob.id.Signer.Pubkey() {
		t.Fatalf("blockedAuthors = %v, want exactly bob", list.Pubkeys)
	}

	// Unblock clears the verdict and its tombstones; the author starts
	// cold (his old posts stay gone) and new ones store again.
	alice.handle(t, "unblockAuthor", post.UnblockAuthorRequest{Pubkey: bob.id.Signer.Pubkey()}, nil)
	alice.handle(t, "tombstone", post.TombstoneRequest{ID: after.Note.ID}, &tomb)
	if tomb.Found {
		t.Fatalf("tombstone after unblock = %+v, want not-found", tomb)
	}
	var refill post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "bob returns", Tags: []string{"garden"}}, &refill)
	alice.engine.DeliverEvent(eventFromRaw(t, refill.Note.Raw))
	alice.handle(t, "feed", post.FeedRequest{Tag: "garden"}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("post-unblock feed(garden) %d posts, want 2 (own + refill)", len(feed.Posts))
	}
}

// TestPost_MuteTagKeepsHeldRowsAndRefusesArrivals pins the tag mute's
// reading-tier promise: held rows stay stored (a direct get still
// answers) but leave the feed; arrivals carrying the tag are refused
// without a tombstone; an unmute is not lossy — the held row returns.
func TestPost_MuteTagKeepsHeldRowsAndRefusesArrivals(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newBlockUser(t, net)
	bob := newBlockUser(t, net)

	var held post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "bob on politics", Tags: []string{"politics"}}, &held)
	alice.engine.DeliverEvent(eventFromRaw(t, held.Note.Raw))

	var own post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "alice on politics", Tags: []string{"politics"}}, &own)

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "politics"}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("pre-mute feed(politics) %d posts, want 2", len(feed.Posts))
	}

	alice.handle(t, "muteTag", post.MuteTagRequest{Tag: "politics"}, nil)

	// Held rows stay stored: the direct read still answers, while the
	// feed excludes everything carrying the tag — including alice's
	// own? No: her own words are the standing exception.
	var got post.GetResponse
	alice.handle(t, "get", post.GetRequest{PostID: held.Note.ID}, &got)
	if got.Post.Note.ID != held.Note.ID {
		t.Fatalf("muted-tag note vanished from storage: %+v", got)
	}
	alice.handle(t, "feed", post.FeedRequest{Tag: "politics"}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != own.Note.ID {
		t.Fatalf("muted feed(politics) = %d posts, want only alice's own", len(feed.Posts))
	}

	// Arrivals are refused without a tombstone: a mute is not a topic
	// verdict, the rescue dialog has nothing to say about it.
	var refused post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "bob on politics again", Tags: []string{"politics"}}, &refused)
	alice.engine.DeliverEvent(eventFromRaw(t, refused.Note.Raw))
	alice.handle(t, "tombstone", post.TombstoneRequest{ID: refused.Note.ID}, &post.TombstoneResponse{})
	var tomb post.TombstoneResponse
	alice.handle(t, "tombstone", post.TombstoneRequest{ID: refused.Note.ID}, &tomb)
	if tomb.Found {
		t.Fatalf("muted-tag arrival wrote a tombstone: %+v", tomb)
	}

	// The unmute is not lossy: the held row was never deleted.
	alice.handle(t, "unmuteTag", post.UnmuteTagRequest{Tag: "politics"}, nil)
	alice.handle(t, "feed", post.FeedRequest{Tag: "politics"}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("post-unmute feed(politics) %d posts, want 2 (held row returned)", len(feed.Posts))
	}
}

// TestPost_BlockTagFromScopesToTheCross pins the cross block's scope:
// the verdict deletes only that author's notes carrying that tag, the
// gate refuses only that cross, and everyone else's posts on the tag
// survive untouched.
func TestPost_BlockTagFromScopesToTheCross(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newBlockUser(t, net)
	bob := newBlockUser(t, net)
	carol := newBlockUser(t, net)

	var bobs post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "bob gardens", Tags: []string{"garden"}}, &bobs)
	alice.engine.DeliverEvent(eventFromRaw(t, bobs.Note.Raw))

	var carols post.CreateResponse
	carol.handle(t, "create", post.CreateRequest{Content: "carol gardens", Tags: []string{"garden"}}, &carols)
	alice.engine.DeliverEvent(eventFromRaw(t, carols.Note.Raw))

	var purged post.AuthorTagResponse
	alice.handle(t, "blockTagFrom", post.AuthorTagRequest{
		Pubkey: bob.id.Signer.Pubkey(),
		Tag:    "garden",
	}, &purged)
	if purged.Purged != 1 {
		t.Fatalf("blockTagFrom purged %d notes, want 1 (bob's only)", purged.Purged)
	}

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "garden"}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != carols.Note.ID {
		t.Fatalf("post-block feed(garden) = %d posts, want carol's only", len(feed.Posts))
	}

	// The gate refuses the cross only: bob's new garden post is kept
	// out, carol's next one stores.
	var bobs2 post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "bob gardens more", Tags: []string{"garden"}}, &bobs2)
	alice.engine.DeliverEvent(eventFromRaw(t, bobs2.Note.Raw))
	var carols2 post.CreateResponse
	carol.handle(t, "create", post.CreateRequest{Content: "carol gardens more", Tags: []string{"garden"}}, &carols2)
	alice.engine.DeliverEvent(eventFromRaw(t, carols2.Note.Raw))
	alice.handle(t, "feed", post.FeedRequest{Tag: "garden"}, &feed)
	foundCarol := false
	for _, p := range feed.Posts {
		if p.Note.ID == carols2.Note.ID {
			foundCarol = true
		}
		if p.Note.ID == bobs2.Note.ID {
			t.Fatalf("gated cross leaked: %s stored", bobs2.Note.ID)
		}
	}
	if !foundCarol {
		t.Fatal("carol's new garden post missing after cross block")
	}

	// The tombstone names the cross.
	var tomb post.TombstoneResponse
	alice.handle(t, "tombstone", post.TombstoneRequest{ID: bobs2.Note.ID}, &tomb)
	if !tomb.Found || tomb.Kind != "author_tag" || tomb.Tag != "garden" || tomb.Author != bob.id.Signer.Pubkey() {
		t.Fatalf("tombstone = %+v, want author_tag naming bob and garden", tomb)
	}

	// Unblock is scoped to the cross: carol's verdicts were never
	// touched and bob's other tags were never touched.
	alice.handle(t, "unblockTagFrom", post.AuthorTagRequest{
		Pubkey: bob.id.Signer.Pubkey(),
		Tag:    "garden",
	}, nil)
	var refill post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "bob gardens again", Tags: []string{"garden"}}, &refill)
	alice.engine.DeliverEvent(eventFromRaw(t, refill.Note.Raw))
	alice.handle(t, "feed", post.FeedRequest{Tag: "garden"}, &feed)
	foundBob := false
	for _, p := range feed.Posts {
		if p.Note.ID == refill.Note.ID {
			foundBob = true
		}
	}
	if !foundBob {
		t.Fatal("bob's refill missing after cross unblock")
	}
}

// TestPost_MuteTagFromScopesToTheCross pins the cross mute: the held
// row of exactly that (author, tag) leaves the feed and returns with
// the unmute, everyone else's rows on the tag never move.
func TestPost_MuteTagFromScopesToTheCross(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newBlockUser(t, net)
	bob := newBlockUser(t, net)
	carol := newBlockUser(t, net)

	var bobs post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "bob on mycology", Tags: []string{"mycology"}}, &bobs)
	alice.engine.DeliverEvent(eventFromRaw(t, bobs.Note.Raw))

	var carols post.CreateResponse
	carol.handle(t, "create", post.CreateRequest{Content: "carol on mycology", Tags: []string{"mycology"}}, &carols)
	alice.engine.DeliverEvent(eventFromRaw(t, carols.Note.Raw))

	alice.handle(t, "muteTagFrom", post.AuthorTagRequest{
		Pubkey: bob.id.Signer.Pubkey(),
		Tag:    "mycology",
	}, nil)

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "mycology"}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != carols.Note.ID {
		t.Fatalf("muted cross feed = %d posts, want carol's only", len(feed.Posts))
	}

	// Held row stayed stored (mute never deletes).
	var got post.GetResponse
	alice.handle(t, "get", post.GetRequest{PostID: bobs.Note.ID}, &got)
	if got.Post.Note.ID != bobs.Note.ID {
		t.Fatalf("muted cross note vanished from storage: %+v", got)
	}

	// The verdict reads back through the list op with its tier.
	var verdicts post.AuthorTagVerdictsResponse
	alice.handle(t, "authorTagVerdicts", post.AuthorTagVerdictsRequest{}, &verdicts)
	if len(verdicts.Verdicts) != 1 ||
		verdicts.Verdicts[0].Verdict != "mute" ||
		verdicts.Verdicts[0].AuthorPubkey != bob.id.Signer.Pubkey() ||
		verdicts.Verdicts[0].Tag != "mycology" {
		t.Fatalf("authorTagVerdicts = %+v, want bob/mycology mute", verdicts.Verdicts)
	}

	// Unmute returns the held row: the mute deleted nothing.
	alice.handle(t, "unmuteTagFrom", post.AuthorTagRequest{
		Pubkey: bob.id.Signer.Pubkey(),
		Tag:    "mycology",
	}, nil)
	alice.handle(t, "feed", post.FeedRequest{Tag: "mycology"}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("post-unmute feed = %d posts, want 2", len(feed.Posts))
	}
}

// TestPost_VerdictsRefuseSelfTargets pins the self-exception on the
// ops, not just the gate: one's own posts are never the collateral of
// one's own verdict, and the ops refuse to arm one against self.
func TestPost_VerdictsRefuseSelfTargets(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newBlockUser(t, net)
	self := alice.id.Signer.Pubkey()

	var err error
	err = alice.handleErr(t, "blockAuthor", post.BlockAuthorRequest{Pubkey: self}, &post.BlockAuthorResponse{})
	if err == nil {
		t.Fatal("blockAuthor(self) answered ok")
	}
	err = alice.handleErr(t, "muteTagFrom", post.AuthorTagRequest{Pubkey: self, Tag: "garden"}, &post.AuthorTagResponse{})
	if err == nil {
		t.Fatal("muteTagFrom(self) answered ok")
	}
}
