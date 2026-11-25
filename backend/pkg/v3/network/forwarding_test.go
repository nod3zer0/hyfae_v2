package network

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Round-trips for the post-notice forwarding family. Every test pins the
// same security invariant the coordination family shares: From reflects
// the note author (the signed identity), never a payload value.

func TestPresence_Roundtrip(t *testing.T) {
	orig := Presence{Relays: []string{"wss://a", "wss://b"}}

	note := orig.ToNote(contact("fwd"))
	assert.Equal(t, KindPresence, note.Kind)

	got, ok := ParsePresence(note)
	require.True(t, ok)
	assert.Equal(t, "fwd", got.From, "From reflects the note author, not the payload")
	assert.Equal(t, []string{"wss://a", "wss://b"}, got.Relays)
}

func TestPresence_EmptyRejected(t *testing.T) {
	_, ok := ParsePresence(Note{Kind: KindPresence, Content: `{"relays":[]}`})
	assert.False(t, ok, "presence with no relays could never pass the claim cross-check")
}

func TestPresence_ClampedToBudget(t *testing.T) {
	relays := make([]string, BudgetPresenceRelays+8)
	for i := range relays {
		relays[i] = "wss://r" + strconv.Itoa(i)
	}
	// hostile oversized list arrives clipped to the budget, prefix kept
	got, ok := parseEvent[Presence](Note{Kind: KindPresence, Content: mustJSONStr(Presence{Relays: relays})}, KindPresence, func(p Presence) bool { return true })
	require.True(t, ok)
	assert.Len(t, got.Relays, BudgetPresenceRelays, "oversized relay list clipped to budget prefix")
}

func TestForwarderClaim_RoundtripAndDTag(t *testing.T) {
	orig := ForwarderClaim{SubjectType: ClaimSubjectAuthor, SubjectID: "pk-author"}

	note := orig.ToNote(contact("fwd"))
	assert.Equal(t, KindForwarderClaim, note.Kind)
	assert.Equal(t, ClaimDTag(ClaimSubjectAuthor, "pk-author"), note.DTag,
		"d-tag is the replaceable coordinate: one live edition per (signaler, subject)")

	got, ok := ParseForwarderClaim(note)
	require.True(t, ok)
	assert.Equal(t, "fwd", got.From)
	assert.Equal(t, ClaimSubjectAuthor, got.SubjectType)
	assert.Equal(t, "pk-author", got.SubjectID)
}

func TestForwarderClaim_InvalidSubjectRejected(t *testing.T) {
	for _, subject := range []string{"", "channel", "Author"} {
		_, ok := ParseForwarderClaim(Note{Kind: KindForwarderClaim,
			Content: mustJSONStr(ForwarderClaim{SubjectType: subject, SubjectID: "x"})})
		assert.False(t, ok, "subject %q must be rejected", subject)
	}
}

func TestForwarderClaim_RetractionValidOnRetractedAlone(t *testing.T) {
	// retraction supersedes the live edition: valid even though it names
	// no subject, the WantList.Retracted discipline
	got, ok := ParseForwarderClaim(Note{Kind: KindForwarderClaim,
		Content: mustJSONStr(ForwarderClaim{Retracted: true})})
	require.True(t, ok)
	assert.True(t, got.Retracted)

	// an un-retracted edition with an invalid subject is still rejected
	_, ok = ParseForwarderClaim(Note{Kind: KindForwarderClaim,
		Content: mustJSONStr(ForwarderClaim{Retracted: false})})
	assert.False(t, ok)
}

func TestForwarderClaim_ClaimSubjectsAreFixed(t *testing.T) {
	for _, s := range []string{ClaimSubjectAuthor, ClaimSubjectTag, ClaimSubjectThread} {
		assert.True(t, ValidClaimSubject(s))
	}
	assert.False(t, ValidClaimSubject(""), "empty subject type can never route")
}

func TestPostNotice_RoundtripAndDTag(t *testing.T) {
	published := time.Now().Add(-time.Minute).Truncate(time.Second)
	orig := PostNotice{Author: "pk-author", PostID: "post-1", NoteKind: 1,
		Tags: []string{"mycology"}, PublishedAt: published}

	note := orig.ToNote(contact("fwd"))
	assert.Equal(t, KindPostNotice, note.Kind)
	assert.Equal(t, "pk-author", note.DTag,
		"d-tag = subject author: replaceable-latest per (forwarder, author), bursts collapse")

	got, ok := ParsePostNotice(note)
	require.True(t, ok)
	assert.Equal(t, "fwd", got.From)
	assert.Equal(t, "pk-author", got.Author)
	assert.Equal(t, "post-1", got.PostID)
	assert.Equal(t, 1, got.NoteKind)
	assert.Equal(t, []string{"mycology"}, got.Tags)
	assert.True(t, got.PublishedAt.Equal(published))
}

func TestPostNotice_MissingPostIDRejected(t *testing.T) {
	_, ok := ParsePostNotice(Note{Kind: KindPostNotice,
		Content: mustJSONStr(PostNotice{Author: "pk-author"})})
	assert.False(t, ok, "notice without a concrete post ID gives the audit nothing to check")

	_, ok = ParsePostNotice(Note{Kind: KindPostNotice,
		Content: mustJSONStr(PostNotice{PostID: "post-1"})})
	assert.False(t, ok, "notice without an author cannot be attributed")
}

func TestPostNotice_TagsClampedToBudget(t *testing.T) {
	tags := make([]string, BudgetNoticeTags+8)
	for i := range tags {
		tags[i] = "t" + strconv.Itoa(i)
	}
	got, ok := parseEvent[PostNotice](Note{Kind: KindPostNotice,
		Content: mustJSONStr(PostNotice{Author: "a", PostID: "p", Tags: tags})},
		KindPostNotice, func(n PostNotice) bool { return true })
	require.True(t, ok)
	assert.Len(t, got.Tags, BudgetNoticeTags, "oversized tag hint clipped to budget prefix")
}

func TestSubscriptionAck_RoundtripAndPTag(t *testing.T) {
	orig := SubscriptionAck{SubjectType: ClaimSubjectTag, SubjectID: "mycology", Subscriber: "pk-sub"}

	note := orig.ToNote(contact("fwd"))
	assert.Equal(t, KindSubscriptionAck, note.Kind)

	got, ok := ParseSubscriptionAck(note)
	require.True(t, ok)
	assert.Equal(t, "fwd", got.From)
	assert.Equal(t, ClaimSubjectTag, got.SubjectType)
	assert.Equal(t, "mycology", got.SubjectID)
	assert.Equal(t, "pk-sub", got.Subscriber)

	// the ack must be signed-wire shaped with the subscriber p-tag riding
	// along, so inbox-relay routing can deliver it
	priv := nostr.GeneratePrivateKey()
	signed, err := SignNote(testSigner{priv}, note)
	require.NoError(t, err)
	var evt nostr.Event
	require.NoError(t, json.Unmarshal(signed.Raw, &evt))
	find := false
	for _, tag := range evt.Tags {
		if len(tag) == 2 && tag[0] == "p" && tag[1] == "pk-sub" {
			find = true
		}
	}
	assert.True(t, find, "subscriber p-tag must ride the signed wire form")
}

func TestSubscriptionAck_InvalidRejected(t *testing.T) {
	_, ok := ParseSubscriptionAck(Note{Kind: KindSubscriptionAck,
		Content: mustJSONStr(SubscriptionAck{SubjectType: "author", SubjectID: "a"})})
	assert.False(t, ok, "ack without a subscriber addresses nobody")

	_, ok = ParseSubscriptionAck(Note{Kind: KindSubscriptionAck,
		Content: mustJSONStr(SubscriptionAck{SubjectType: "bogus", SubjectID: "a", Subscriber: "s"})})
	assert.False(t, ok, "bogus subject type cannot route")
}

func TestForwardingKindRouting(t *testing.T) {
	assert.True(t, IsCoordinationKind(KindSubscriptionAck),
		"ack is coordination-plane traffic: it answers a want, like the NIP-HR family")
	assert.False(t, IsCoordinationKind(KindPresence),
		"presence rides module subscriptions like the relay list, not the coordination REQ")
	assert.False(t, IsCoordinationKind(KindForwarderClaim))
	assert.False(t, IsCoordinationKind(KindPostNotice),
		"notice is an ordinary ingested event: module Subscription routes it")

	kinds := CoordinationKinds()
	assert.Contains(t, kinds, KindSubscriptionAck,
		"a caller standing the coordination REQ must be able to see acks")
}

func TestKindNumbersDoNotCollide(t *testing.T) {
	used := map[int]string{
		KindSubscriptionAck: "ack", KindPresence: "presence",
		KindForwarderClaim: "claim", KindPostNotice: "notice",
		KindCapabilities: "capabilities", KindMediaSignal: "media",
		KindWantList: "want", KindRelayVerdict: "verdict",
		KindFollowObserved: "follow-observed", KindRelayList: "relay-list",
	}
	if len(used) != 10 {
		t.Fatalf("kind number collision in the forwarding family or its neighbors: %v", used)
	}
}

// recordingAckHandler captures routed acks for the routing test.
type recordingAckHandler struct {
	acks  []SubscriptionAck
	notes []Note
}

func (h *recordingAckHandler) RecordSubscriptionAck(note Note, ack SubscriptionAck) {
	h.notes = append(h.notes, note)
	h.acks = append(h.acks, ack)
}

func TestSubscriberRoutesSubscriptionAckToHandler(t *testing.T) {
	view := NewNetworkView()
	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	sub := NewSubscriber(conn)
	handler := &recordingAckHandler{}
	sub.SetSubscriptionAckHandler(handler)

	note := SubscriptionAck{SubjectType: ClaimSubjectAuthor, SubjectID: "pk-a",
		Subscriber: "pk-sub"}.ToNote(contact("fwd"))
	sub.ingest(note)
	require.Len(t, handler.acks, 1)
	assert.Equal(t, "fwd", handler.acks[0].From, "From reflects the signed note author")
	assert.Equal(t, note.ID, handler.notes[0].ID, "the whole note rides along for provenance")

	// malformed ack dropped without reaching the handler
	sub.ingest(Note{Kind: KindSubscriptionAck, Content: "{}"})
	assert.Len(t, handler.acks, 1)

	// nil handler never panics (optional seam, like fulfiller/requester)
	bare := NewSubscriber(conn)
	bare.ingest(note)

	// coordination rule: an ack never reaches the caller's delivery queue
	assert.Empty(t, sub.queue)
}

// mustJSONStr marshals v or fails the calling test.
func mustJSONStr(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}
