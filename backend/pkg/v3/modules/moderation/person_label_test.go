// The person-label tests (block-and-report ticket 02): wire-shape
// round trip through the labels package, the flagPerson op contract,
// ingest routing (p to person_labels, e to post_labels, both-targets
// resolved as post), and the personFlags trust split.
package moderation_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/labels"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

// mustMarshal is handle's own marshal, for the op paths that must
// fail (handle t.Fatal's on error, the reject-tests need the raw
// Handle return).
func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	payload, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	return payload
}

// TestModeration_FlagPersonOpContract pins the loud halves: an empty
// pubkey, an unknown namespace, and an empty value are client errors
// (never silent no-ops), and a well-formed report stores the row,
// publishes the kind:1985, and echoes it with published:true. The
// viewer's own report then reads back through personFlags on the
// trusted side — the own-labels-are-trusted-outright rule.
func TestModeration_FlagPersonOpContract(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, false, false)
	subject := newUser(t, net, false, false)

	for name, req := range map[string]moderation.FlagPersonRequest{
		"empty pubkey": {Pubkey: "", Namespace: "ugc", Value: "spam"},
		"unknown ns":   {Pubkey: subject.pubkey(), Namespace: "bogus", Value: "spam"},
		"empty value":  {Pubkey: subject.pubkey(), Namespace: "ugc", Value: ""},
	} {
		if _, err := alice.engine.Handle(context.Background(), "moderation", "flagPerson", mustMarshal(t, req)); err == nil {
			t.Fatalf("%s should be rejected", name)
		}
	}

	var resp moderation.FlagPersonResponse
	alice.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: subject.pubkey(), Namespace: "ugc", Value: "spam", Reason: "r",
	}, &resp)
	if !resp.Published {
		t.Fatal("flagPerson should report published on a working network")
	}
	if resp.Label.SubjectPubkey != subject.pubkey() || resp.Label.Value != "spam" {
		t.Fatalf("echoed label = %+v, want the subject and value back", resp.Label)
	}
	if resp.Label.LabelerPubkey != alice.pubkey() {
		t.Fatalf("labeler = %q, want alice", resp.Label.LabelerPubkey)
	}

	var flags moderation.PersonFlagsResponse
	alice.handle(t, "moderation", "personFlags", moderation.PersonFlagsRequest{Pubkey: subject.pubkey()}, &flags)
	if len(flags.Trusted) != 1 || flags.Trusted[0].Value != "spam" {
		t.Fatalf("trusted flags = %+v, want one spam row", flags.Trusted)
	}
	if len(flags.Untrusted) != 0 {
		t.Fatalf("untrusted flags = %+v, want none", flags.Untrusted)
	}
}

// TestModeration_FlagPersonWireShape pins what actually goes on the
// wire: one kind:1985 carrying ["p", subject] + L/l tags, NIP-32's
// p-tag profile form — and never an e tag.
func TestModeration_FlagPersonWireShape(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, false, false)
	subject := newUser(t, net, false, false)

	alice.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: subject.pubkey(), Namespace: "annotation", Value: "nsfw", Reason: "r",
	}, &moderation.FlagPersonResponse{})

	events := net.OfKind(moderation.KindLabel)
	if len(events) != 1 {
		t.Fatalf("kind:1985 events = %d, want 1", len(events))
	}
	evt := events[0]
	if evt.PubKey != alice.pubkey() {
		t.Fatalf("publisher = %q, want alice", evt.PubKey)
	}
	pTag := evt.Tags.GetFirst([]string{"p"})
	if pTag == nil || (*pTag)[1] != subject.pubkey() {
		t.Fatalf("p tag missing or wrong: %v", evt.Tags)
	}
	if evt.Tags.GetFirst([]string{"e"}) != nil {
		t.Fatalf("a profile label must not carry an e tag: %v", evt.Tags)
	}
}

// TestModeration_PersonLabelIngestRouting pins the subscription's
// routing: a p-targeted 1985 stores a person_labels row, an e-targeted
// one stores a post_labels row, and neither ever lands in the other's
// table. bob's report about alice, seen by alice's engine through the
// shared FakeNetwork, is stored on arrival (everything ingested) —
// and surfaces untrusted, since alice trusts a stranger not.
func TestModeration_PersonLabelIngestRouting(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, false)
	bob := newUser(t, net, true, false)

	bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: alice.pubkey(), Namespace: "ugc", Value: "harassment", Reason: "r",
	}, &moderation.FlagPersonResponse{})

	var view moderation.PersonFlagsResponse
	alice.handle(t, "moderation", "personFlags", moderation.PersonFlagsRequest{Pubkey: alice.pubkey()}, &view)
	if len(view.Trusted) != 0 || len(view.Untrusted) != 1 {
		t.Fatalf("split = trusted %d / untrusted %d, want 0/1: a stranger's flag never surfaces as trusted",
			len(view.Trusted), len(view.Untrusted))
	}
	if view.Untrusted[0].Value != "harassment" {
		t.Fatalf("untrusted flag = %+v, want bob's harassment row", view.Untrusted[0])
	}

	// An e-targeted label never lands in person_labels: bob flags a
	// post, and alice's person view stays at one row.
	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	// Alice flags bob's post — a stranger flagging someone else's
	// post, no self-label rule in play.
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: created.Note.ID, Namespace: "ugc", Value: "spam",
	}, &moderation.FlagResponse{})

	var after moderation.PersonFlagsResponse
	alice.handle(t, "moderation", "personFlags", moderation.PersonFlagsRequest{Pubkey: alice.pubkey()}, &after)
	if len(after.Trusted)+len(after.Untrusted) != 1 {
		t.Fatalf("person labels after an e-targeted flag = %+v, want still one row", after)
	}
	// And the e-targeted flag IS stored where it belongs — read back
	// through postLabels on alice's engine (her own label, trusted
	// outright).
	var postFlags moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &postFlags)
	if len(postFlags.Trusted) != 1 || postFlags.Trusted[0].Value != "spam" {
		t.Fatalf("post labels = %+v, want the e-targeted spam row still read via postLabels", postFlags.Trusted)
	}
}

// TestModeration_PersonLabelForeignIngest pins the raw subscription
// path directly: a hand-built p-targeted 1985 from a stranger is
// stored by alice's engine (everything ingested, the view applies
// trust), and a label with no target at all is a no-op.
func TestModeration_PersonLabelForeignIngest(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, false, false)
	bob := newUser(t, net, false, false)

	stranger := labels.BuildForProfile(bob.pubkey(), alice.pubkey(), "ugc", "spam", "r", time.Unix(1000, 0))
	if err := bob.id.Signer.Sign(&stranger); err != nil {
		t.Fatalf("sign: %v", err)
	}
	alice.engine.DeliverEvent(&stranger)

	var view moderation.PersonFlagsResponse
	alice.handle(t, "moderation", "personFlags", moderation.PersonFlagsRequest{Pubkey: alice.pubkey()}, &view)
	if len(view.Untrusted) != 1 || view.Untrusted[0].Value != "spam" {
		t.Fatalf("person labels = %+v, want bob's spam row untrusted (a stranger's flag)", view)
	}

	// A label with no target at all is dropped, not stored.
	bare := nostr.Event{PubKey: bob.pubkey(), Kind: labels.Kind, CreatedAt: nostr.Now()}
	bare.Tags = append(bare.Tags, nostr.Tag{"L", "ugc"}, nostr.Tag{"l", "spam", "ugc"})
	if err := bob.id.Signer.Sign(&bare); err != nil {
		t.Fatalf("sign bare: %v", err)
	}
	alice.engine.DeliverEvent(&bare)

	var after moderation.PersonFlagsResponse
	alice.handle(t, "moderation", "personFlags", moderation.PersonFlagsRequest{Pubkey: alice.pubkey()}, &after)
	if len(after.Trusted)+len(after.Untrusted) != 1 {
		t.Fatalf("person labels after bare event = %+v, want still one row", after)
	}
}
