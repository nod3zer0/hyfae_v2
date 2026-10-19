package post_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// rawEvent parses a note's Raw bytes back into a nostr event so tests
// can assert on the wire form — the level the i18n ticket 03
// acceptance names ("verified at the event level, not inferred from
// absence of a log line").
func rawEvent(t *testing.T, n network.Note) nostr.Event {
	t.Helper()
	var evt nostr.Event
	if err := json.Unmarshal(n.Raw, &evt); err != nil {
		t.Fatalf("unmarshal raw event: %v", err)
	}
	return evt
}

// tagPresent reports whether the event carries exactly this tag.
func tagPresent(evt nostr.Event, want nostr.Tag) bool {
	for _, tag := range evt.Tags {
		if len(tag) == len(want) {
			match := true
			for i := range want {
				if tag[i] != want[i] {
					match = false
					break
				}
			}
			if match {
				return true
			}
		}
	}
	return false
}

func hasLangMark(evt nostr.Event) bool { return tagPresent(evt, nostr.Tag{"L", "lang"}) }

func langTagValue(evt nostr.Event) (string, bool) {
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "l" && tag[len(tag)-1] == "lang" {
			return tag[1], true
		}
	}
	return "", false
}

// TestPost_CreateWithLangEmitsBothTags: a post created with Lang: "cs"
// carries the L+l pair on the wire and nothing else changes about its
// event (the ticket's first acceptance clause).
func TestPost_CreateWithLangEmitsBothTags(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "ahoj svete", Tags: []string{"langtest"}, Lang: "cs"}, &created)

	evt := rawEvent(t, created.Note)
	if !hasLangMark(evt) {
		t.Fatalf("event %v carries no [L lang] mark", evt.Tags)
	}
	val, ok := langTagValue(evt)
	if !ok || val != "cs" {
		t.Fatalf("event %v carries no [l cs lang] tag", evt.Tags)
	}
	// the created note surfaces the normalized value too
	if created.Note.Lang != "cs" {
		t.Fatalf("note.Lang = %q, want cs", created.Note.Lang)
	}
}

// TestPost_CreateWithoutLangEmitsNoLangTags: no language means
// neither tag — the honest unspecified state, never a silent default.
func TestPost_CreateWithoutLangEmitsNoLangTags(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "hello", Tags: []string{"hi"}}, &created)

	evt := rawEvent(t, created.Note)
	if hasLangMark(evt) {
		t.Fatalf("event %v carries an [L lang] mark it was never given", evt.Tags)
	}
	if _, ok := langTagValue(evt); ok {
		t.Fatalf("event %v carries an l tag it was never given", evt.Tags)
	}
	if created.Note.Lang != "" {
		t.Fatalf("note.Lang = %q, want empty", created.Note.Lang)
	}
}

// TestPost_CreateLangNormalization: casing normalizes (CS -> cs) and
// junk is rejected as unspecified rather than erroring the create —
// the label is metadata, not a gate.
func TestPost_CreateLangNormalization(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "nazdar", Tags: []string{"langtest"}, Lang: "CS"}, &created)
	if created.Note.Lang != "cs" {
		t.Fatalf("note.Lang = %q, want cs (CS normalized)", created.Note.Lang)
	}

	var junk post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "junk", Tags: []string{"langtest"}, Lang: "not a language!"}, &junk)
	if junk.Note.Lang != "" {
		t.Fatalf("note.Lang = %q, want empty for junk", junk.Note.Lang)
	}
	evt := rawEvent(t, junk.Note)
	if hasLangMark(evt) {
		t.Fatalf("junk language still emitted [L lang]: %v", evt.Tags)
	}
}

// TestPost_IngestLegacyNamespace: the legacy ["l","cs","ISO-639-1"]
// mark on a peer's raw event yields the same normalized value as the
// new namespace (spec decision 4: read both, one representation out).
// The legacy path is pinned in network's own lang_test; this seam
// proves the value survives the module's save -> read-back round-trip
// from raw_event, the case a naive column-only implementation loses.
func TestPost_IngestLegacyNamespace(t *testing.T) {
	evt := nostr.Event{
		PubKey:    "dummypubkeyvalue",
		Kind:      1,
		Content:   "dobry den",
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{nostr.Tag{"t", "zdravim"}, nostr.Tag{"l", "cs", "ISO-639-1"}},
	}
	note := network.NoteFromEvent(evt)
	if note.Lang != "cs" {
		t.Fatalf("note.Lang = %q, want cs from legacy mark", note.Lang)
	}
	if got := network.LangFromNoteRaw(note.Raw); got != "cs" {
		t.Fatalf("LangFromNoteRaw = %q, want cs re-derived from raw", got)
	}
}

// TestPost_IngestUnknownMarkIgnored: an event with ["l","xx","nonsense"]
// leaves Lang empty and the note otherwise intact — no rejection, per
// PR#2451's MUST NOT reject clause.
func TestPost_IngestUnknownMarkIgnored(t *testing.T) {
	evt := nostr.Event{
		PubKey:    "dummypubkeyvalue",
		Kind:      1,
		Content:   "plain text",
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{nostr.Tag{"t", "ok"}, nostr.Tag{"l", "xx", "nonsense"}},
	}
	note := network.NoteFromEvent(evt)
	if note.Lang != "" {
		t.Fatalf("note.Lang = %q, want empty for unknown mark", note.Lang)
	}
	if note.Content != "plain text" || len(note.Tags) != 1 {
		t.Fatalf("note otherwise intact failed: %+v", note)
	}
}

// TestPost_RelayPathPreservesLangTagByteForByte: carry-don't-transcode
// (ADR 0006) means the signed event is never re-derived on the relay
// path, so the l tag must survive verbatim — the regression guard the
// acceptance names. Bob ingests Alice's event whole through the fake
// network and the exact tag set must come back out of Raw.
func TestPost_RelayPathPreservesLangTagByteForByte(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "preserve the tag", Lang: "cs", Tags: []string{"guard"}}, &created)

	var feed post.FeedResponse
	bob.handle(t, "feed", post.FeedRequest{Tag: "guard"}, &feed)
	if len(feed.Posts) != 1 {
		t.Fatalf("feed = %+v, want exactly one note", feed.Posts)
	}
	if feed.Posts[0].Note.Lang != "cs" {
		t.Fatalf("relayed note Lang = %q, want cs", feed.Posts[0].Note.Lang)
	}

	got := rawEvent(t, feed.Posts[0].Note)
	if !hasLangMark(got) {
		t.Fatalf("relayed event %v lost its [L lang] mark", got.Tags)
	}
	if val, ok := langTagValue(got); !ok || val != "cs" {
		t.Fatalf("relayed event %v lost its [l cs lang] tag", got.Tags)
	}
	// byte-for-byte: the exact serialized tags survive the hop
	var sent, received nostr.Event
	if err := json.Unmarshal(created.Note.Raw, &sent); err != nil {
		t.Fatalf("unmarshal sent: %v", err)
	}
	if err := json.Unmarshal(feed.Posts[0].Note.Raw, &received); err != nil {
		t.Fatalf("unmarshal received: %v", err)
	}
	if len(sent.Tags) != len(received.Tags) {
		t.Fatalf("tag count changed over relay: sent %d, received %d", len(sent.Tags), len(received.Tags))
	}
	for i := range sent.Tags {
		if fmt.Sprint(sent.Tags[i]) != fmt.Sprint(received.Tags[i]) {
			t.Fatalf("tag %d changed over relay: sent %v, received %v", i, sent.Tags[i], received.Tags[i])
		}
	}
}
