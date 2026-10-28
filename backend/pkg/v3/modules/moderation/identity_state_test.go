// The identity-state tests (key-custody ticket 04, ADR 0041): the alarm's
// wire shape and its self-signature rule, the fact that the flagged key
// cannot lower its own flag, the migration claim readable from both ends,
// and the attestation tally's weightings — including the two signers whose
// attestations are worth zero by construction.
package moderation_test

import (
	"context"
	"strings"
	"testing"

	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/labels"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/dm"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// TestModeration_DeclareCompromisedAlarm pins the alarm's two halves at once:
// what goes on the wire (a p-targeted kind:1985 in the annotation namespace,
// never an e tag) and what the viewer derives from holding it.
func TestModeration_DeclareCompromisedAlarm(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, false, false)

	var resp moderation.DeclareCompromisedResponse
	alice.handle(t, "moderation", "declareCompromised",
		moderation.DeclareCompromisedRequest{Reason: "my laptop was stolen"}, &resp)
	if !resp.Published {
		t.Fatal("declareCompromised should report published on a working network")
	}
	if resp.Label.SubjectPubkey != alice.pubkey() || resp.Label.LabelerPubkey != alice.pubkey() {
		t.Fatalf("alarm = %+v, want signed by the key it is about", resp.Label)
	}

	events := net.OfKind(moderation.KindLabel)
	if len(events) != 1 {
		t.Fatalf("kind:1985 events = %d, want 1", len(events))
	}
	evt := events[0]
	if p := evt.Tags.GetFirst([]string{"p"}); p == nil || (*p)[1] != alice.pubkey() {
		t.Fatalf("alarm carries no self p tag: %v", evt.Tags)
	}
	if evt.Tags.GetFirst([]string{"e"}) != nil {
		t.Fatalf("a person label must not carry an e tag: %v", evt.Tags)
	}
	if got := labels.Parse(evt); got.Value != moderation.ValueKeyCompromised || got.Namespace != labels.NamespaceAnnotation {
		t.Fatalf("parsed alarm = %+v, want the %s value in the %s namespace",
			got, moderation.ValueKeyCompromised, labels.NamespaceAnnotation)
	}

	var status moderation.IdentityStatusResponse
	alice.handle(t, "moderation", "identityStatus", moderation.IdentityStatusRequest{Pubkey: alice.pubkey()}, &status)
	if !status.Compromised {
		t.Fatalf("status after the alarm = %+v, want compromised", status)
	}
	// The empty slices are empty rather than null: a Dart screen reading this
	// should not have to distinguish "no claims" from "field missing".
	if status.Continues == nil || status.SucceededBy == nil {
		t.Fatalf("status slices = %+v, want empty and non-nil", status)
	}
}

// TestModeration_OnlyTheKeyCanAlarmAboutItself is the rule that stops
// "silence this person" from becoming a one-signature attack: bob's
// key-compromised label about alice is a rumour, and a viewer who holds it
// still does not quarantine alice.
func TestModeration_OnlyTheKeyCanAlarmAboutItself(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, false, false)
	bob := newUser(t, net, false, false)

	bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: alice.pubkey(), Namespace: "annotation", Value: moderation.ValueKeyCompromised,
	}, &moderation.FlagPersonResponse{})

	var status moderation.IdentityStatusResponse
	alice.handle(t, "moderation", "identityStatus", moderation.IdentityStatusRequest{Pubkey: alice.pubkey()}, &status)
	if status.Compromised {
		t.Fatal("a stranger's alarm about somebody else quarantined them — the flag is self-signed or it is nothing")
	}
	// And the label is still stored and visible, because a rumour worth
	// reading is not a rumour worth deleting: personFlags shows it untrusted.
	var flags moderation.PersonFlagsResponse
	alice.handle(t, "moderation", "personFlags", moderation.PersonFlagsRequest{Pubkey: alice.pubkey()}, &flags)
	if len(flags.Trusted)+len(flags.Untrusted) != 1 {
		t.Fatalf("person labels = %+v, want bob's rumour still on the record", flags)
	}
}

// TestModeration_AlarmsAreNotRetractable is the load-bearing rule of ADR 0041:
// the attacker holds the same key the victim does, so nothing a later
// signature can do may clear the flag. Two attempts, both refused by
// derivation — a fresh self-label of any kind, and a namespace collision
// (key-compromised written under ugc), which must not quarantine anybody in
// either direction.
func TestModeration_AlarmsAreNotRetractable(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, false, false)
	alice.handle(t, "moderation", "declareCompromised", moderation.DeclareCompromisedRequest{}, &moderation.DeclareCompromisedResponse{})

	// A second alarm, an unrelated annotation, and the same value under the
	// wrong namespace: none of these are a way back.
	for _, v := range []string{moderation.ValueKeyCompromised, "nsfw", "all-fine-now"} {
		alice.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
			Pubkey: alice.pubkey(), Namespace: "annotation", Value: v,
		}, &moderation.FlagPersonResponse{})
	}
	alice.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: alice.pubkey(), Namespace: "ugc", Value: moderation.ValueKeyCompromised,
	}, &moderation.FlagPersonResponse{})

	var status moderation.IdentityStatusResponse
	alice.handle(t, "moderation", "identityStatus", moderation.IdentityStatusRequest{Pubkey: alice.pubkey()}, &status)
	if !status.Compromised {
		t.Fatal("a later self-label cleared the alarm; the thief would clear it first")
	}

	// The namespace is required on the read side too: the ugc collision
	// alone must not flag a clean key.
	bob := newUser(t, net, false, false)
	bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: bob.pubkey(), Namespace: "ugc", Value: moderation.ValueKeyCompromised,
	}, &moderation.FlagPersonResponse{})
	alice.handle(t, "moderation", "identityStatus", moderation.IdentityStatusRequest{Pubkey: bob.pubkey()}, &status)
	if status.Compromised {
		t.Fatal("a ugc-shaped label with a colliding value quarantined a key")
	}
}

// TestModeration_MigrationClaimIsReadableFromBothEnds: the claim targets the
// successor, so the old account's side needs the by-value read
// (ListPersonLabelsWithValue) and the new account's side does not. Both must
// answer, or the UI can only ever tell half the story.
func TestModeration_MigrationClaimIsReadableFromBothEnds(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, false, false)
	bob := newUser(t, net, false, false)

	alice.handle(t, "moderation", "declareCompromised", moderation.DeclareCompromisedRequest{}, &moderation.DeclareCompromisedResponse{})
	var claim moderation.MigrationResponse
	bob.handle(t, "moderation", "claimMigration", moderation.ClaimMigrationRequest{
		FromPubkey: alice.pubkey(), Reason: "key was copied, this one is me",
	}, &claim)
	if !claim.Published || claim.Label.SubjectPubkey != bob.pubkey() {
		t.Fatalf("claim = %+v, want published and targeted at the successor", claim)
	}
	if claim.Label.Value != "migration-from:"+alice.pubkey() {
		t.Fatalf("claim value = %q, want the old pubkey embedded in the value", claim.Label.Value)
	}

	var newEnd moderation.IdentityStatusResponse
	alice.handle(t, "moderation", "identityStatus", moderation.IdentityStatusRequest{Pubkey: bob.pubkey()}, &newEnd)
	if len(newEnd.Continues) != 1 || newEnd.Continues[0].OldPubkey != alice.pubkey() {
		t.Fatalf("successor's view = %+v, want one claim naming alice", newEnd.Continues)
	}
	if !newEnd.Continues[0].ClaimedBySuccessor || !newEnd.Continues[0].OldCompromised {
		t.Fatalf("successor's view = %+v, want self-claimed and about a flagged key", newEnd.Continues[0])
	}

	var oldEnd moderation.IdentityStatusResponse
	alice.handle(t, "moderation", "identityStatus", moderation.IdentityStatusRequest{Pubkey: alice.pubkey()}, &oldEnd)
	if !oldEnd.Compromised {
		t.Fatal("the old key lost its own alarm while reading about its successor")
	}
	if len(oldEnd.SucceededBy) != 1 || oldEnd.SucceededBy[0].NewPubkey != bob.pubkey() {
		t.Fatalf("old key's view = %+v, want one successor named bob", oldEnd.SucceededBy)
	}
}

// TestModeration_AttestationTally is the whole reason the feature is not
// decoration: the count comes from signatures this viewer holds, weighted by
// this viewer's trust, with the two signers who must never lend weight
// excluded by construction.
func TestModeration_AttestationTally(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	// alice is the compromised account, bob the successor. carol is trusted
	// by dave, erin is a stranger to dave, and frank is himself flagged.
	alice := newUser(t, net, false, true)
	bob := newUser(t, net, false, true)
	carol := newUser(t, net, false, true)
	erin := newUser(t, net, false, true)
	frank := newUser(t, net, false, true)
	dave := newUser(t, net, false, true)

	dave.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: carol.pubkey(), Score: 0.9}, nil)
	alice.handle(t, "moderation", "declareCompromised", moderation.DeclareCompromisedRequest{}, &moderation.DeclareCompromisedResponse{})
	frank.handle(t, "moderation", "declareCompromised", moderation.DeclareCompromisedRequest{}, &moderation.DeclareCompromisedResponse{})
	bob.handle(t, "moderation", "claimMigration", moderation.ClaimMigrationRequest{FromPubkey: alice.pubkey()}, &moderation.MigrationResponse{})

	attest := func(from *user, reason string) {
		from.handle(t, "moderation", "attestMigration", moderation.AttestMigrationRequest{
			NewPubkey: bob.pubkey(), FromPubkey: alice.pubkey(), Reason: reason,
		}, &moderation.MigrationResponse{})
	}
	attest(carol, "we have been friends for years")
	attest(erin, "I also know them")
	attest(frank, "attesting while myself flagged")
	attest(bob, "trust me")   // the successor vouching for itself
	attest(alice, "it is me") // the quarantined key endorsing its own successor

	var status moderation.IdentityStatusResponse
	dave.handle(t, "moderation", "identityStatus", moderation.IdentityStatusRequest{Pubkey: bob.pubkey()}, &status)
	if len(status.Continues) != 1 {
		t.Fatalf("claims held = %+v, want one", status.Continues)
	}
	mig := status.Continues[0]
	// Five signers signed; the successor and the old key are excluded from
	// the denominator by construction, so it is three and not five. A
	// self-reported count could have been anything; this one is the
	// signatures dave actually holds.
	if mig.Attestations != 3 {
		t.Errorf("attestations = %d, want 3 (carol, erin, frank): %+v", mig.Attestations, mig)
	}
	// Of those three, only carol's testimony carries belief for dave: erin
	// is a stranger and frank is himself quarantined.
	if mig.TrustedAttestations != 1 {
		t.Errorf("trusted attestations = %d, want 1 (carol only): %+v", mig.TrustedAttestations, mig)
	}
	if !mig.OldCompromised {
		t.Errorf("old compromised = false, want dave to see that the account bob claims is flagged")
	}

	// The viewer's own attestation counts, and counts as trusted: this is
	// their own graph, read back.
	dave.handle(t, "moderation", "attestMigration", moderation.AttestMigrationRequest{
		NewPubkey: bob.pubkey(), FromPubkey: alice.pubkey(),
	}, &moderation.MigrationResponse{})
	dave.handle(t, "moderation", "identityStatus", moderation.IdentityStatusRequest{Pubkey: bob.pubkey()}, &status)
	if status.Continues[0].Attestations != 4 || status.Continues[0].TrustedAttestations != 2 {
		t.Errorf("after dave attested: %+v, want 4 held / 2 trusted", status.Continues[0])
	}
}

// TestModeration_TheOldKeyNeverAuthorisesItsSuccessor holds ADR 0041's rule
// apart from the quarantine case: even with no alarm anywhere, the account
// named in a claim cannot be the one who vouches for it, however much the
// viewer trusts it. Denial is a key's to make; authorisation never is.
func TestModeration_TheOldKeyNeverAuthorisesItsSuccessor(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, false, true)
	bob := newUser(t, net, false, true)
	dave := newUser(t, net, false, true)
	dave.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: alice.pubkey(), Score: 0.9}, nil)

	// No alarm at all: an ordinary rotation (ADR 0042).
	bob.handle(t, "moderation", "claimMigration", moderation.ClaimMigrationRequest{FromPubkey: alice.pubkey()}, &moderation.MigrationResponse{})
	alice.handle(t, "moderation", "attestMigration", moderation.AttestMigrationRequest{
		NewPubkey: bob.pubkey(), FromPubkey: alice.pubkey(),
	}, &moderation.MigrationResponse{})

	var status moderation.IdentityStatusResponse
	dave.handle(t, "moderation", "identityStatus", moderation.IdentityStatusRequest{Pubkey: bob.pubkey()}, &status)
	if len(status.Continues) != 1 {
		t.Fatalf("claims = %+v, want bob's own claim", status.Continues)
	}
	mig := status.Continues[0]
	if mig.OldCompromised {
		t.Errorf("old compromised = true, want false — this is a rotation, not a compromise")
	}
	// The only signer is the account named in the claim, and dave trusts it
	// outright. It still counts zero: otherwise the stolen key supplies the
	// loudest endorsement in the room.
	if mig.Attestations != 0 || mig.TrustedAttestations != 0 {
		t.Errorf("tally = %+v, want 0/0: the named key's endorsement counts zero", mig)
	}
}

// TestModeration_AFlaggedAuthorsPostsLeaveThisViewersFeed is the reach half of
// ADR 0041's quarantine table — the half the vouching freeze does not cover,
// because in a trust-ranked network a stolen key that keeps posting is a
// problem for the people it posts at, not for the key's own rank.
//
// Everything the rule is *not* is asserted in the same history: the alarm is a
// label in one viewer's store, so a viewer who does not hold it keeps the posts
// (no network-wide removal, ADR 0022's boundary); the flagged notes stay
// directly readable, so a flagged profile is a flag and not a blank page; and
// the effects kill-switch brings them back, because a hidden author is an
// acting effect like a hidden post. No rating module is booted anywhere here —
// the hide follows the alarm, not the WoT.
func TestModeration_AFlaggedAuthorsPostsLeaveThisViewersFeed(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUserModules(t, net, newModules(true, false, false)) // the viewer
	bob := newUserModules(t, net, newModules(true, false, false))   // the flagged author
	carol := newUserModules(t, net, newModules(true, false, false)) // an ordinary author

	bob.handle(t, "moderation", "declareCompromised", moderation.DeclareCompromisedRequest{},
		&moderation.DeclareCompromisedResponse{})

	// Dana boots after the alarm, so the wire never carried it to him: the
	// same posts, no flag, and a feed that must say so.
	dana := newUserModules(t, net, newModules(true, false, false))

	var bobPost, carolPost post.CreateResponse
	bob.handle(t, "post", "create",
		post.CreateRequest{Content: "still posting under a copied key", Tags: []string{"golang"}}, &bobPost)
	carol.handle(t, "post", "create",
		post.CreateRequest{Content: "an ordinary post", Tags: []string{"golang"}}, &carolPost)

	var tagFeed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &tagFeed)
	if len(tagFeed.Posts) != 1 || tagFeed.Posts[0].Note.ID != carolPost.Note.ID {
		t.Fatalf("alice's tag feed = %s, want only carol's post", postIDs(tagFeed))
	}

	// The All list is a different assembly path (no tag to detach), so it is
	// asserted separately rather than assumed to share the tag feed's pass.
	var allFeed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{}, &allFeed)
	if len(allFeed.Posts) != 1 || allFeed.Posts[0].Note.ID != carolPost.Note.ID {
		t.Fatalf("alice's all feed = %s, want only carol's post", postIDs(allFeed))
	}

	var danaFeed post.FeedResponse
	dana.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &danaFeed)
	if len(danaFeed.Posts) != 2 {
		t.Fatalf("a viewer without the alarm sees %s, want both posts — the quarantine never travels", postIDs(danaFeed))
	}

	// Hidden here is not gone: read directly, the post is intact for alice too.
	var got post.GetResponse
	alice.handle(t, "post", "get", post.GetRequest{PostID: bobPost.Note.ID}, &got)
	if got.Post.Note.ID != bobPost.Note.ID {
		t.Fatalf("direct read of the flagged post = %+v, want it intact", got.Post.Note)
	}

	alice.handle(t, "moderation", "setEffects", moderation.SetEffectsRequest{Enabled: false}, nil)
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &tagFeed)
	if len(tagFeed.Posts) != 2 {
		t.Fatalf("tag feed with effects off = %s, want both posts back", postIDs(tagFeed))
	}
}

// postIDs names a feed's posts in a failure message by author and id prefix,
// so "whose post went missing" is readable without dumping whole notes.
func postIDs(feed post.FeedResponse) string {
	out := "["
	for i, p := range feed.Posts {
		if i > 0 {
			out += " "
		}
		out += p.Note.Author.Node.Pubkey[:8] + ":" + p.Note.ID[:8]
	}
	return out + "]"
}

// TestModeration_AFlaggedKeyIsStillReachableByDM is the reachability row of
// ADR 0041's quarantine table, and the row that keeps this a flag rather than
// a deletion. The way a victim hears "your account is flagged, this is the
// successor I believe" is a friend writing to them; a quarantine that cut DMs
// would hide the alarm from exactly the people who need to act on it. Neither
// direction is gated: dm never asks moderation anything.
func TestModeration_AFlaggedKeyIsStillReachableByDM(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	mods := map[string]module.ModuleInfo{
		"moderation": (&moderation.Moderation{}).HyfaeModule(),
		"dm":         (&dm.DM{}).HyfaeModule(),
	}
	alice := newUserModules(t, net, mods) // the key about to be flagged
	bob := newUserModules(t, net, mods)

	alice.handle(t, "moderation", "declareCompromised", moderation.DeclareCompromisedRequest{},
		&moderation.DeclareCompromisedResponse{})
	var flagged moderation.IdentityStatusResponse
	alice.handle(t, "moderation", "identityStatus", moderation.IdentityStatusRequest{Pubkey: alice.pubkey()}, &flagged)
	if !flagged.Compromised {
		t.Fatal("the alarm did not take, so nothing below would say anything about reachability")
	}

	const inbound = "your account looks hijacked, is this you now?"
	bob.handle(t, "dm", "send", dm.SendRequest{PeerPubkey: alice.pubkey(), Content: inbound}, &dm.SendResponse{})

	var inbox dm.HistoryResponse
	alice.handle(t, "dm", "history", dm.HistoryRequest{PeerPubkey: bob.pubkey()}, &inbox)
	if len(inbox.Messages) != 1 || inbox.Messages[0].Content != inbound {
		t.Fatalf("inbox of a flagged key = %+v, want bob's message delivered", inbox.Messages)
	}

	// And the flagged key is not gagged either. The premise of the whole
	// design is that the victim still holds this key and is the only one who
	// can sign the alarm; silencing it would leave the accusation standing
	// alone with no way for its subject to reply.
	const reply = "yes, that was me — my laptop was stolen"
	alice.handle(t, "dm", "send", dm.SendRequest{PeerPubkey: bob.pubkey(), Content: reply}, &dm.SendResponse{})

	var bobBox dm.HistoryResponse
	bob.handle(t, "dm", "history", dm.HistoryRequest{PeerPubkey: alice.pubkey()}, &bobBox)
	// Order is not asserted: both sends land in the same second, which makes
	// "newest" genuinely ambiguous (dm's own suite steps the clock to test
	// ordering). Set membership is the claim here.
	if len(bobBox.Messages) != 2 {
		t.Fatalf("bob's history = %+v, want his own message and the reply", bobBox.Messages)
	}
	seen := map[string]bool{}
	for _, msg := range bobBox.Messages {
		seen[msg.Content] = true
	}
	if !seen[inbound] || !seen[reply] {
		t.Fatalf("bob's history = %+v, want both %q and %q", bobBox.Messages, inbound, reply)
	}
}

// TestModeration_MigrationOpsRefuseImpossibleInputs: an npub is accepted
// wherever a pubkey is (flagPerson's accept-both idiom), and the three shapes
// that describe nothing are client errors rather than silent labels.
func TestModeration_MigrationOpsRefuseImpossibleInputs(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, false, false)
	bob := newUser(t, net, false, false)

	npub, err := nip19.EncodePublicKey(bob.pubkey())
	if err != nil {
		t.Fatalf("encode npub: %v", err)
	}

	var claim moderation.MigrationResponse
	alice.handle(t, "moderation", "claimMigration", moderation.ClaimMigrationRequest{FromPubkey: npub}, &claim)
	if claim.Label.Value != "migration-from:"+bob.pubkey() {
		t.Fatalf("claim from an npub = %q, want the hex form in the value", claim.Label.Value)
	}

	for name, req := range map[string]moderation.ClaimMigrationRequest{
		"empty pubkey": {FromPubkey: ""},
		"not a pubkey": {FromPubkey: "hello"},
		"short hex":    {FromPubkey: strings.Repeat("ab", 20)},
		"itself":       {FromPubkey: alice.pubkey()},
	} {
		if _, err := alice.engine.Handle(context.Background(), "moderation", "claimMigration", mustMarshal(t, req)); err == nil {
			t.Errorf("%s: claimMigration accepted an impossible input", name)
		}
	}

	// Upper case is a valid hex spelling of a real key and a *different
	// string; the value must still come out lowercase, because the exact
	// match the status read performs is a string comparison.
	var up moderation.MigrationResponse
	alice.handle(t, "moderation", "claimMigration",
		moderation.ClaimMigrationRequest{FromPubkey: strings.Repeat("AB", 32)}, &up)
	if !strings.HasSuffix(up.Label.Value, "migration-from:"+strings.Repeat("ab", 32)) {
		t.Fatalf("uppercase claim value = %q, want the lowercase form", up.Label.Value)
	}

	same := moderation.AttestMigrationRequest{NewPubkey: bob.pubkey(), FromPubkey: bob.pubkey()}
	if _, err := alice.engine.Handle(context.Background(), "moderation", "attestMigration", mustMarshal(t, same)); err == nil {
		t.Error("attestMigration accepted an account attesting that it is its own successor")
	}

	// A status read about a key nothing has said anything about is an empty
	// answer, not an error: "nothing flagged, nothing claimed" is the honest
	// state of a stranger. (Not bob, above — alice did claim to be him.)
	erin := newUser(t, net, false, false)
	var status moderation.IdentityStatusResponse
	alice.handle(t, "moderation", "identityStatus", moderation.IdentityStatusRequest{Pubkey: erin.pubkey()}, &status)
	if status.Compromised || len(status.Continues) != 0 || len(status.SucceededBy) != 0 {
		t.Fatalf("status of an uninvolved key = %+v, want nothing flagged and no claims", status)
	}
}
