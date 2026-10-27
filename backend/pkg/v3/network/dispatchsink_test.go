package network

import (
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"
)

// wireNote builds a Note whose Raw is a well-formed (unsigned, unfetched)
// nostr event JSON — enough for DispatchSink's unmarshal-and-dispatch and
// for ReferencesNote's raw-tag substring test, with no signer in the test.
func wireNote(t *testing.T, id string, kind int, tags nostr.Tags, content string) Note {
	t.Helper()
	raw, err := json.Marshal(nostr.Event{
		ID:      id,
		Kind:    kind,
		Tags:    tags,
		Content: content,
	})
	if err != nil {
		t.Fatalf("marshal wire note %s: %v", id, err)
	}
	return Note{ID: id, Kind: kind, Raw: raw}
}

func TestDispatchSinkPutKeepsParentThenReplaysReferrers(t *testing.T) {
	const rootID = "aaaa1111"
	store := NewNoteStore(0)
	var delivered []string
	sink := &DispatchSink{
		Store:   store,
		Deliver: func(e *nostr.Event) { delivered = append(delivered, e.ID) },
	}

	// Two notes the modules refused once, retained in the cache by the
	// pump's write: a comment with a derived ReplyTo, and a kind-8801
	// rating that references the root only through its "e" tag (no ReplyTo
	// — the rating carries no ReplyTo-shaped derivation). Seed them via the
	// store directly so their first arrival is not a sink delivery.
	comment := wireNote(t, "bbbb2222", 1111, nostr.Tags{{"e", rootID}, {"E", rootID}, {"p", "author"}}, "c")
	comment.ReplyTo = &NoteRef{ID: rootID, Root: rootID, Author: "author"}
	store.Put(comment)
	store.Put(wireNote(t, "cccc3333", 8801, nostr.Tags{{"e", rootID}, {"p", "author"}}, `{"agreement":0.6}`))
	// An unrelated note must never be replayed.
	store.Put(wireNote(t, "dddd4444", 1111, nostr.Tags{{"e", "unrelated"}, {"E", "unrelated"}}, "x"))

	sink.Put(wireNote(t, rootID, 1, nil, "the root the pump missed"))

	// The parent is kept and dispatched first, then the two children — the
	// engine sees the post row before either refused child re-arrives.
	if len(delivered) != 3 || delivered[0] != rootID {
		t.Fatalf("delivery = %v, want [root, comment, rating] in three", delivered)
	}
	if !hasIDStr(delivered, "bbbb2222") || !hasIDStr(delivered, "cccc3333") {
		t.Fatalf("a refused child was not replayed on the root's arrival: %v", delivered)
	}
	if hasIDStr(delivered, "dddd4444") {
		t.Fatalf("an unrelated note was replayed: %v", delivered)
	}
	for _, id := range []string{rootID, "bbbb2222", "cccc3333"} {
		if !store.Has(id) {
			t.Fatalf("%s not retained in the cache after the sink put", id)
		}
	}
}

func TestDispatchSinkKeepDispatchesWithoutReplay(t *testing.T) {
	store := NewNoteStore(0)
	var delivered []string
	sink := &DispatchSink{Store: store, Deliver: func(e *nostr.Event) { delivered = append(delivered, e.ID) }}
	store.Put(wireNote(t, "child", 1111, nostr.Tags{{"e", "root"}}, "c"))

	sink.Keep(wireNote(t, "root", 1, nil, "r"))

	if len(delivered) != 1 || delivered[0] != "root" {
		t.Fatalf("Keep must keep-and-dispatch the one note without replaying referrers, got %v", delivered)
	}
}

func TestDispatchSinkPutIgnoresEmptyID(t *testing.T) {
	var delivered int
	sink := &DispatchSink{Store: NewNoteStore(0), Deliver: func(*nostr.Event) { delivered++ }}
	sink.Put(Note{})
	if delivered != 0 {
		t.Fatalf("an empty-id note must not dispatch, got %d deliveries", delivered)
	}
}

func TestReferencesNote(t *testing.T) {
	const id = "ffff9999"
	byReplyTo := Note{ReplyTo: &NoteRef{ID: "parent", Root: id}}
	if !ReferencesNote(byReplyTo, id) {
		t.Fatal("a ReplyTo.Root reference was not seen")
	}
	byRaw := wireNote(t, "x", 8801, nostr.Tags{{"e", id}}, "")
	if !ReferencesNote(byRaw, id) {
		t.Fatal("a raw e-tag reference (kind 8801) was not seen")
	}
	miss := wireNote(t, "y", 1, nostr.Tags{{"e", "other"}}, "")
	if ReferencesNote(miss, id) {
		t.Fatal("an unrelated note matched")
	}
}

func TestWithThreadRefsDerivesCommentReplyTo(t *testing.T) {
	n := wireNote(t, "c", 1111, nostr.Tags{{"e", "parent"}, {"E", "root"}, {"p", "pauthor"}}, "")
	got := WithThreadRefs(n)
	if got.ReplyTo == nil {
		t.Fatal("kind 1111 with E/e/p tags gained no ReplyTo")
	}
	if got.ReplyTo.ID != "parent" || got.ReplyTo.Root != "root" || got.ReplyTo.Author != "pauthor" {
		t.Fatalf("derived ReplyTo = %+v, want parent/root/pauthor", *got.ReplyTo)
	}

	// A non-comment kind is passed through untouched.
	post := WithThreadRefs(wireNote(t, "p", 1, nostr.Tags{{"e", "x"}}, ""))
	if post.ReplyTo != nil {
		t.Fatal("a kind-1 note was given a ReplyTo by the derivation")
	}
	// A malformed comment (no root) is left for ingest to drop, not derived.
	orphan := WithThreadRefs(wireNote(t, "o", 1111, nostr.Tags{{"e", "only-parent"}}, ""))
	if orphan.ReplyTo != nil {
		t.Fatal("a comment with no E root was derived anyway")
	}
}

// hasIDStr reports whether id appears in ids.
func hasIDStr(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}
