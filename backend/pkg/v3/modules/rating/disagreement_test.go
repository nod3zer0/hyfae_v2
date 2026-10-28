package rating_test

// Ticket 09 end to end: the friend-split badge beside the agreements
// list. The list itself is byte-for-byte the pre-ticket surface (ADR
// 0009 — asserted here via its existing test, untouched); the badge is
// the new computation beside it: split / consensus / thin, the
// dependence discount over co-rated history, and the (self, rater)
// flavor line.

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// agreementsOn is the op call every badge test shares.
func agreementsOn(t *testing.T, u *user, postID string) rating.FriendAgreementsResponse {
	t.Helper()
	var got rating.FriendAgreementsResponse
	u.handle(t, "rating", "friendAgreements", rating.FriendAgreementsRequest{PostID: postID}, &got)
	if got.Split == nil {
		t.Fatalf("friendAgreements(%s): no split badge at all", postID)
	}
	return got
}

// TestFriendAgreements_SplitBadgeSeparatesConflictFromSilence is the
// ticket's thesis sentence pinned: a pair of trusted friends on
// opposite sides must read SPLIT, exactly where the agreements list
// alone could not tell that from nobody having spoken — which reads
// THIN — while friends on one side read CONSENSUS.
func TestFriendAgreements_SplitBadgeSeparatesConflictFromSilence(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	fay := newUser(t, net)
	guy := newUser(t, net)
	dave := newUser(t, net)

	befriend(t, self, fay)
	befriend(t, self, guy)

	var debate, silence, pileOn post.CreateResponse
	dave.handle(t, "post", "create", post.CreateRequest{Content: "debate", Tags: []string{"golang"}}, &debate)
	dave.handle(t, "post", "create", post.CreateRequest{Content: "silence", Tags: []string{"golang"}}, &silence)
	dave.handle(t, "post", "create", post.CreateRequest{Content: "pile-on", Tags: []string{"golang"}}, &pileOn)

	// Balanced conflict at equal trust: P = 7/10 each (the 0.8-lean
	// override at mass 4) -> b = d = 7/34, u = 10/17 — ratio 1, split.
	fay.handle(t, "rating", "rate", rating.RateRequest{PostID: debate.Note.ID, Agreement: 1, Quality: 0.5}, nil)
	guy.handle(t, "rating", "rate", rating.RateRequest{PostID: debate.Note.ID, Agreement: -1, Quality: 0.5}, nil)
	self.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: fay.pubkey(), Score: 0.8}, nil)
	self.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: guy.pubkey(), Score: 0.8}, nil)

	got := agreementsOn(t, self, debate.Note.ID)
	if got.Split.State != rating.FriendSplitSplit {
		t.Errorf("debate badge = %q, want split (two trusted friends on opposite sides)", got.Split.State)
	}
	if !approxEq(got.Split.Belief, 7.0/34.0) || !approxEq(got.Split.Disbelief, 7.0/34.0) {
		t.Errorf("debate (b, d) = (%v, %v), want (7/34, 7/34)", got.Split.Belief, got.Split.Disbelief)
	}
	if len(got.Agreements) != 2 {
		t.Errorf("the list beside the badge = %d entries, want fay and guy, untouched", len(got.Agreements))
	}

	// Nobody rated: thin — "nobody has spoken yet", not "nobody cares".
	got = agreementsOn(t, self, silence.Note.ID)
	if got.Split.State != rating.FriendSplitThin {
		t.Errorf("silence badge = %q, want thin", got.Split.State)
	}

	// One side only: consensus, the dominant horn clear of balance.
	fay.handle(t, "rating", "rate", rating.RateRequest{PostID: pileOn.Note.ID, Agreement: 1, Quality: 0.5}, nil)
	guy.handle(t, "rating", "rate", rating.RateRequest{PostID: pileOn.Note.ID, Agreement: 1, Quality: 0.5}, nil)
	got = agreementsOn(t, self, pileOn.Note.ID)
	if got.Split.State != rating.FriendSplitConsensus {
		t.Errorf("pile-on badge = %q, want consensus", got.Split.State)
	}
	if !approxEq(got.Split.Belief, 7.0/17.0) {
		t.Errorf("pile-on b = %v, want 7/17 (two full independent voices)", got.Split.Belief)
	}
}

// TestFriendAgreements_DependenceDiscountMakesClonesCountOnce pins the
// dis() discount end to end: two friends who never disagree across
// their co-rated history praise like ~one voice, not like two — the
// b pins are exact (91/311 with the discount vs 7/27 solo vs 7/17 for
// an independent pair).
func TestFriendAgreements_DependenceDiscountMakesClonesCountOnce(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	fay := newUser(t, net)
	guy := newUser(t, net)
	dave := newUser(t, net)

	befriend(t, self, fay)
	befriend(t, self, guy)

	// Eight co-rated seed posts, always the same side: the pair is a
	// clone pair. (n=9 with the target below, c=0 -> weight 2/11.)
	for _, seed := range []string{"s1", "s2", "s3", "s4", "s5", "s6", "s7", "s8"} {
		var created post.CreateResponse
		dave.handle(t, "post", "create", post.CreateRequest{Content: seed, Tags: []string{"golang"}}, &created)
		fay.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Agreement: 1, Quality: 0.5}, nil)
		guy.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Agreement: 1, Quality: 0.5}, nil)
	}

	var target, solo post.CreateResponse
	dave.handle(t, "post", "create", post.CreateRequest{Content: "together", Tags: []string{"golang"}}, &target)
	dave.handle(t, "post", "create", post.CreateRequest{Content: "solo", Tags: []string{"golang"}}, &solo)

	fay.handle(t, "rating", "rate", rating.RateRequest{PostID: target.Note.ID, Agreement: 1, Quality: 0.5}, nil)
	guy.handle(t, "rating", "rate", rating.RateRequest{PostID: target.Note.ID, Agreement: 1, Quality: 0.5}, nil)
	fay.handle(t, "rating", "rate", rating.RateRequest{PostID: solo.Note.ID, Agreement: 1, Quality: 0.5}, nil)

	self.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: fay.pubkey(), Score: 0.8}, nil)
	self.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: guy.pubkey(), Score: 0.8}, nil)

	pair := agreementsOn(t, self, target.Note.ID)
	soloBadge := agreementsOn(t, self, solo.Note.ID)
	if !approxEq(soloBadge.Split.Belief, 7.0/27.0) {
		t.Fatalf("solo voice b = %v, want 7/27 (one trusted voice)", soloBadge.Split.Belief)
	}
	if !approxEq(pair.Split.Belief, 91.0/311.0) {
		t.Errorf("clone pair b = %v, want 91/311 ~= 0.2926 — like ~one voice (0.2593), not two (7/17 = 0.4118)", pair.Split.Belief)
	}
}

// TestFriendAgreements_UsualDissenterGetsNamed is the (self, rater)
// leg pinned: a friend whose co-rated history with self is mostly
// DISAGREEMENT but who lands on self's side here is surfaced as the
// badge's flavor line — display only, never into the fusion's weights
// (trust values are deliberately unconstrained in this test: the
// flavor must not depend on them).
func TestFriendAgreements_UsualDissenterGetsNamed(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	guy := newUser(t, net)
	hera := newUser(t, net)
	dave := newUser(t, net)

	befriend(t, self, guy)
	befriend(t, self, hera)

	// Guy usually disagrees with self: 8 co-rated posts, 7 conflicts.
	// Hera co-rated nothing before — below the floor, she is no one's
	// usual anything.
	seeds := []string{"s1", "s2", "s3", "s4", "s5", "s6", "s7", "s8"}
	for i, seed := range seeds {
		var created post.CreateResponse
		dave.handle(t, "post", "create", post.CreateRequest{Content: seed, Tags: []string{"golang"}}, &created)
		self.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Agreement: 1, Quality: 0.5}, nil)
		opposite := 1.0
		if i < 7 {
			opposite = -1
		}
		guy.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Agreement: opposite, Quality: 0.5}, nil)
	}

	// On the target both friends land on self's side (+1): guy is the
	// usual dissenter who approves; hera has no track record.
	var target post.CreateResponse
	dave.handle(t, "post", "create", post.CreateRequest{Content: "target", Tags: []string{"golang"}}, &target)
	guy.handle(t, "rating", "rate", rating.RateRequest{PostID: target.Note.ID, Agreement: 1, Quality: 0.5}, nil)
	hera.handle(t, "rating", "rate", rating.RateRequest{PostID: target.Note.ID, Agreement: 1, Quality: 0.5}, nil)
	self.handle(t, "rating", "rate", rating.RateRequest{PostID: target.Note.ID, Agreement: 1, Quality: 0.5}, nil)

	got := agreementsOn(t, self, target.Note.ID)
	if len(got.Split.DissentersApproving) != 1 || got.Split.DissentersApproving[0] != guy.pubkey() {
		t.Errorf("dissenters approving = %v, want exactly guy (hera is below the co-rating floor)", got.Split.DissentersApproving)
	}

	// And the same dissenter on the OTHER side earns nothing.
	var other post.CreateResponse
	dave.handle(t, "post", "create", post.CreateRequest{Content: "other", Tags: []string{"golang"}}, &other)
	guy.handle(t, "rating", "rate", rating.RateRequest{PostID: other.Note.ID, Agreement: -1, Quality: 0.5}, nil)
	self.handle(t, "rating", "rate", rating.RateRequest{PostID: other.Note.ID, Agreement: 1, Quality: 0.5}, nil)
	got = agreementsOn(t, self, other.Note.ID)
	if len(got.Split.DissentersApproving) != 0 {
		t.Errorf("dissenter on self's opposite side surfaced %v, want none", got.Split.DissentersApproving)
	}
}
