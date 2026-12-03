package moderation_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	moderation "nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// vouch_test.go pins the moderation-standing tickets' carrier rule:
// the vouch role (ticket 04) carries outright on both tallies with no
// structural floor; the device-local exclusion kv zeroes an excluded
// flagger; roles never ride the 8803 trust-share vector; and the
// structure-scaled carrier rule (ticket 03) keeps the thin fast path
// while requiring corroboration on an established target.

// establishTarget records enough first-seen history for one pubkey to
// read structurally established: mass accumulates as tenure (one
// testimony unit per half-year of presence, per the structure axis's
// derivation), so four years of tenure saturates past the established
// threshold whatever the continuity and diversity terms do. Seeded
// directly into the viewer's own store — the record is local fact, not
// opinion, and the read path consumes exactly this row.
func establishTarget(t *testing.T, u *user, pubkey string) {
	t.Helper()
	now := time.Now()
	// The earliest observation four years back (the tenure mass), the
	// rest recent — last_seen is the axis's decay stamp, so it must
	// read fresh for the tenure to count at full weight.
	if err := u.store.FirstSeen().RecordObservation(context.Background(), pubkey, 1, now.Add(-24*365*4*time.Hour)); err != nil {
		t.Fatalf("RecordObservation: %v", err)
	}
	for i := range 5 {
		if err := u.store.FirstSeen().RecordObservation(context.Background(), pubkey, int64(i+2), now.Add(-time.Duration(5-i)*time.Minute)); err != nil {
			t.Fatalf("RecordObservation: %v", err)
		}
	}
}

// TestVouchCarrier_AppliesOutrightBothTallies: a vouched flagger's
// single label applies on BOTH tallies — post and person — and on an
// ESTABLISHED target too (no structural floor for the role grant).
// The vouch comes from the viewer's own vouch_lists row (ticket 04's
// op writes it; ticket 05's wire event completes it).
func TestVouchCarrier_AppliesOutrightBothTallies(t *testing.T) {
	for _, tc := range []struct {
		name        string
		established bool
	}{
		{"thin", false},
		{"established", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			net := enginetest.NewRecordingNet()
			alice := newUser(t, net, true, true) // the viewer
			bob := newUser(t, net, true, true)   // the vouched flagger
			carol := newUser(t, net, true, true) // the target

			var resp moderation.VouchesResponse
			alice.handle(t, "moderation", "setVouches", moderation.VouchesRequest{Pubkeys: []string{bob.pubkey()}}, &resp)
			if !resp.Published || len(resp.Pubkeys) != 1 || resp.Pubkeys[0] != bob.pubkey() {
				t.Fatalf("setVouches = %+v, want published with bob", resp)
			}
			if tc.established {
				establishTarget(t, alice, carol.pubkey())
			}

			// The post half: bob's lone label applies (postLabels).
			var created post.CreateResponse
			carol.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
			flagPost(t, bob, created.Note.ID, "spam")
			labels := readPostLabels(t, alice, created.Note.ID)
			if findApplied(labels, "spam") == nil {
				t.Fatalf("vouched flagger's post label did not apply (%s target): %+v", tc.name, labels)
			}

			// The person half: bob's person label blocks carol.
			var flagResp moderation.FlagPersonResponse
			bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
				Pubkey: carol.pubkey(), Namespace: "ugc", Value: "harassment", Reason: "test",
			}, &flagResp)
			ids := blockPage(t, alice, "golang")
			blocked := true
			for _, id := range ids {
				if id == created.Note.ID {
					blocked = false
				}
			}
			if !blocked {
				t.Fatalf("vouched flagger's person label did not block (%s target): %v", tc.name, ids)
			}
		})
	}
}

// TestVouchList_ReplaceableRowAndForeignInert: the SELF row is the
// only policy source — a foreign 11005 edition changes nothing this
// viewer sees — and a second edition replaces the first wholesale
// (replaceable semantics, never accumulated).
func TestVouchList_ReplaceableRowAndForeignInert(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true) // the viewer
	bob := newUser(t, net, true, true)   // the vouched flagger
	carol := newUser(t, net, true, true) // a foreign author
	dan := newUser(t, net, true, true)   // the target

	trustFully(t, alice, bob.pubkey())

	establishTarget(t, alice, dan.pubkey())

	// dan's post: no post-level flag anywhere in this test — a
	// post-level flag from a fully-trusted carrier hides the post
	// regardless of the person rule (and would confound the person
	// verdict's phases). The person label is the only acting input.
	var created post.CreateResponse
	dan.handle(t, "post", "create", post.CreateRequest{Content: "dan's post", Tags: []string{"golang"}}, &created)

	// No vouch yet: on an established target the lone computed-trusted
	// carrier must NOT act — the person block waits for a vouch-role
	// voice or corroboration. blocked = the post is ABSENT from the feed.
	var flagResp moderation.FlagPersonResponse
	bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: dan.pubkey(), Namespace: "ugc", Value: "spam", Reason: "test",
	}, &flagResp)
	ids := blockPage(t, alice, "golang")
	found := false
	for _, id := range ids {
		if id == created.Note.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("unvouched carrier blocked an established target (post absent): %v", ids)
	}

	// Alice vouches for bob: the role grant unlocks the block — the
	// post disappears.
	var resp moderation.VouchesResponse
	alice.handle(t, "moderation", "setVouches", moderation.VouchesRequest{Pubkeys: []string{bob.pubkey()}}, &resp)
	ids = blockPage(t, alice, "golang")
	found = false
	for _, id := range ids {
		if id == created.Note.ID {
			found = true
		}
	}
	if found {
		t.Fatalf("vouched carrier did not block: %v", ids)
	}

	// A foreign author's 11005 naming dan changes nothing: roles are
	// consumer-side policy, and carol's endorsement never spends
	// alice's trust. The post stays hidden under alice's own vouch.
	carol.handle(t, "moderation", "setVouches", moderation.VouchesRequest{Pubkeys: []string{dan.pubkey()}}, nil)
	ids = blockPage(t, alice, "golang")
	for _, id := range ids {
		if id == created.Note.ID {
			t.Fatalf("a foreign vouch edition ungated this viewer's own vouch: %v", ids)
		}
	}

	// Replaceable semantics: the new edition replaces the stored one
	// wholesale — revoking the vouch (empty set) dissolves the block
	// and the post returns.
	alice.handle(t, "moderation", "setVouches", moderation.VouchesRequest{}, &resp)
	if len(resp.Pubkeys) != 0 {
		t.Fatalf("empty setVouches = %+v, want empty (retract-all)", resp)
	}
	ids = blockPage(t, alice, "golang")
	found = false
	for _, id := range ids {
		if id == created.Note.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("the revoked vouch still carried: %v", ids)
	}
}

// TestExcludedCarrier_ZeroWeight: the device-local kv excludes a
// flagger everywhere, same zero-weight behavior the exclusion table's
// switch produces.
func TestExcludedCarrier_ZeroWeight(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)

	trustFully(t, alice, bob.pubkey())
	var created post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	flagPost(t, bob, created.Note.ID, "spam")

	var policy moderation.SetFlaggerPolicyResponse
	alice.handle(t, "moderation", "flaggerPolicy.set", moderation.SetFlaggerPolicyRequest{Excluded: []string{bob.pubkey()}}, &policy)
	labels := readPostLabels(t, alice, created.Note.ID)
	if findApplied(labels, "spam") != nil {
		t.Fatalf("excluded carrier still applied: %+v", labels)
	}
	if row := labelerRow(labels.Untrusted, bob.pubkey()); row == nil || row.Weight != 0 {
		t.Fatalf("excluded carrier = %+v, want zero-weight untrusted row", labels.Untrusted)
	}
	// The get op echoes the set back.
	var readback moderation.GetFlaggerPolicyResponse
	alice.handle(t, "moderation", "flaggerPolicy.get", moderation.GetFlaggerPolicyRequest{}, &readback)
	if len(readback.Excluded) != 1 || readback.Excluded[0] != bob.pubkey() {
		t.Fatalf("flaggerPolicy.get = %+v, want bob", readback)
	}
}

// TestRoleNotInTrustShare: roles are consumer-side policy, never
// evidence — the 8803 trust-share vector rating broadcasts must not
// contain any role. Vouching and excluding change nothing in the
// viewer's own trust vector (the ops write no wot axis).
func TestRoleNotInTrustShare(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	trustFully(t, alice, bob.pubkey())

	var before rating.SelfVectorResponse
	alice.handle(t, "rating", "selfVector", rating.SelfVectorRequest{}, &before)

	alice.handle(t, "moderation", "setVouches", moderation.VouchesRequest{Pubkeys: []string{bob.pubkey()}}, nil)
	alice.handle(t, "moderation", "flaggerPolicy.set", moderation.SetFlaggerPolicyRequest{Excluded: []string{bob.pubkey()}}, nil)

	var after rating.SelfVectorResponse
	alice.handle(t, "rating", "selfVector", rating.SelfVectorRequest{}, &after)
	if len(after.Entries) != len(before.Entries) {
		t.Fatalf("role ops moved the trust vector: before %+v, after %+v", before.Entries, after.Entries)
	}
}

// TestStructureScaledCarrier_ThinFastEstablishedCorroborated: the
// thin fast path keeps today's rule (one honored carrier applies); an
// established target holds a lone carrier at the badge tier; a second
// voice unlocks the ordinary arithmetic.
func TestStructureScaledCarrier_ThinFastEstablishedCorroborated(t *testing.T) {
	for _, tc := range []struct {
		name        string
		established bool
		corroborate bool
		wantApply   bool
	}{
		// Thin + one honored flagger: the lone-flag fusion reaches the
		// apply cut (the anchor) — the cross-camp gate still holds a
		// single camp at prompt, exactly today's rule.
		{"thin-one-flagger", false, false, false},
		// Established + same: prompt (badge/contribution only, no apply).
		{"established-lone", true, false, false},
		// Established + second voice: corroboration unlocks the apply.
		{"established-corroborated", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			net := enginetest.NewRecordingNet()
			alice := newUser(t, net, true, true) // the viewer
			bob := newUser(t, net, true, true)   // the honored flagger
			carol := newUser(t, net, true, true) // the target
			dan := newUser(t, net, true, true)   // the second voice

			trustFully(t, alice, bob.pubkey())
			if tc.established {
				establishTarget(t, alice, carol.pubkey())
			}

			var created post.CreateResponse
			carol.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
			flagPost(t, bob, created.Note.ID, "spam")
			if tc.corroborate {
				// The second voice: DAN's agreeing vote on bob's label —
				// the vote evidence joins the row (the BoD/carrier mass
				// that materialises past the engine's floor). Alice must
				// not be the voter: her own vote rides her viewer
				// believer leg, which bypasses the carrier rule
				// entirely, and would not exercise corroboration.
				alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: dan.pubkey(), Score: 0.9}, nil)
				dan.handle(t, "moderation", "vote", moderation.VoteRequest{
					PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true,
				}, nil)
			}
			labels := readPostLabels(t, alice, created.Note.ID)
			if tc.wantApply {
				if findApplied(labels, "spam") == nil {
					t.Fatalf("spam row did not apply (%s): %+v", tc.name, labels)
				}
			} else if findPrompted(labels, "spam") == nil {
				t.Fatalf("spam row did not reach prompt (%s): %+v", tc.name, labels)
			}
		})
	}
}

// TestSenderStandingGate_StructureScaled: the ingest gate follows the
// same predicate — on an established target, a lone honored flagger's
// person block stops gating ingest (the gate's fast path is
// structure-scaled too); the vouch role re-arms it; revoking the vouch
// reopens admission. The gate is observed through the wire (a signed
// kind:1 published onto the net, landing or not landing in alice's
// store), the way TestPost_SenderStandingGate pins it: alice's own
// create op saves directly and never traverses the subscription gate,
// so only a cross-node publish exercises the gate.
func TestSenderStandingGate_StructureScaled(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true) // the node under test
	bob := newUser(t, net, true, true)   // the honored flagger
	carol := newUser(t, net, true, true) // the established target

	trustFully(t, alice, bob.pubkey())
	establishTarget(t, alice, carol.pubkey())

	publish := func(author *user, content string) nostr.Event {
		t.Helper()
		evt := nostr.Event{
			PubKey:    author.pubkey(),
			Kind:      post.Kind,
			Content:   content,
			CreatedAt: nostr.Now(),
		}
		if err := author.id.Signer.Sign(&evt); err != nil {
			t.Fatalf("sign: %v", err)
		}
		if err := net.Publish(context.Background(), evt); err != nil {
			t.Fatalf("publish: %v", err)
		}
		return evt
	}
	landed := func(evt nostr.Event, want bool, what string) {
		t.Helper()
		_, err := alice.store.Notes().Get(context.Background(), evt.ID)
		if want && err != nil {
			t.Fatalf("%s never landed: %v", what, err)
		}
		if !want && err == nil {
			t.Fatalf("%s landed; want the gate to refuse it", what)
		}
	}

	// The newcomer envelope: carol's first post lands unconditionally.
	landed(publish(carol, "hello, I just joined"), true, "the unflagged sender's first post")

	// One honored flagger's person label on an ESTABLISHED target: the
	// lone computed-trusted carrier does not act (the structure-scaled
	// rule), so the gate keeps admitting carol.
	var flagResp moderation.FlagPersonResponse
	bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: carol.pubkey(), Namespace: "ugc", Value: "bot", Reason: "the standing gate test",
	}, &flagResp)
	landed(publish(carol, "my second post"), true, "the lone-carrier block on an established target")

	// Alice vouches for bob: the role grant is the outright carrier —
	// the block re-arms and the gate refuses carol's next post.
	alice.handle(t, "moderation", "setVouches", moderation.VouchesRequest{Pubkeys: []string{bob.pubkey()}}, nil)
	landed(publish(carol, "carol's third post"), false, "the vouched carrier's block")

	// Replaceable semantics: revoking the vouch dissolves the block
	// and admission reopens.
	alice.handle(t, "moderation", "setVouches", moderation.VouchesRequest{}, nil)
	landed(publish(carol, "back after the block dissolved"), true, "the dissolved block")
}

// TestVouchesGet_SurvivesRestart: the read op returns the SELF row the
// set op wrote — the same source the gate loads — so the picker's
// state survives a process restart and a later whole-set replace can
// never clobber a vouch this session never saw. A fresh identity with
// no row reads as an empty set, not an error.
func TestVouchesGet_SurvivesRestart(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	// No row yet: the honest default is an empty set.
	var before moderation.VouchesResponse
	alice.handle(t, "moderation", "vouches.get", struct{}{}, &before)
	if len(before.Pubkeys) != 0 {
		t.Fatalf("vouches.get with no row = %+v, want empty", before)
	}

	alice.handle(t, "moderation", "setVouches", moderation.VouchesRequest{Pubkeys: []string{bob.pubkey()}}, nil)

	// The read-back is the stored row, not session state: a fresh
	// engine over the SAME identity and store (a restarted process)
	// reads the same set. The prior session's engine is shut down
	// first — two live engines on one identity's store would double
	// every subscription.
	var after moderation.VouchesResponse
	alice.engine.Shutdown(context.Background())
	restarted, err := engine.New(newModules(true, true),
		engine.WithSigner(alice.id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(alice.store),
	)
	if err != nil {
		t.Fatalf("engine.New (restarted): %v", err)
	}
	t.Cleanup(func() { restarted.Shutdown(context.Background()) })
	payload, err := json.Marshal(struct{}{})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	out, err := restarted.Handle(context.Background(), "moderation", "vouches.get", payload)
	if err != nil {
		t.Fatalf("restarted vouches.get: %v", err)
	}
	if err := json.Unmarshal(out, &after); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(after.Pubkeys) != 1 || after.Pubkeys[0] != bob.pubkey() {
		t.Fatalf("vouches.get after restart = %+v, want exactly bob", after)
	}
}
