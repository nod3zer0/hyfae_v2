package post_test

import (
	"context"
	"strings"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// TestPost_PinSaveAndList covers the save half of the pinned-notes
// custodianship (pins-and-saves ticket 01): a saved post lists back
// newest first, an unpin removes it, and the response carries the save
// scope owned by self.
func TestPost_PinSaveAndList(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{
		Content: "a post worth keeping",
		Tags:    []string{"journal"},
	}, &created)

	var pinned post.PinResponse
	alice.handle(t, "pinNote", post.PinRequest{
		NoteID: created.Note.ID,
		Scope:  repository.PinScopeSave,
	}, &pinned)
	if pinned.Scope != repository.PinScopeSave || pinned.Owner != alice.pubkey() {
		t.Fatalf("pin response = %+v, want the save scope owned by self", pinned)
	}

	var saved post.SavedListResponse
	alice.handle(t, "savedList", post.SavedListRequest{}, &saved)
	if len(saved.Notes) != 1 || saved.Notes[0].ID != created.Note.ID {
		t.Fatalf("saved list = %+v, want exactly the saved post", saved.Notes)
	}

	// Unpin removes it.
	alice.handle(t, "unpinNote", post.UnpinRequest{
		NoteID: created.Note.ID,
		Scope:  repository.PinScopeSave,
	}, &struct{}{})
	alice.handle(t, "savedList", post.SavedListRequest{}, &saved)
	if len(saved.Notes) != 0 {
		t.Fatalf("saved list after unpin = %+v, want empty", saved.Notes)
	}
}

// TestPost_PinProtectsAgainstAuthorDeletion is the deletion-ask flow's
// whole arc (pins-and-saves ticket 01): a pinned note survives its
// author's kind:5, one held ask lands in the notification centre,
// "keep" stamps the pin kept, and a re-delivered deletion never
// re-asks. An unpinned note by the same author still deletes normally.
func TestPost_PinProtectsAgainstAuthorDeletion(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var bobsFirst, bobsSecond post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "evidence one", Tags: []string{"case"}}, &bobsFirst)
	bob.handle(t, "create", post.CreateRequest{Content: "disposable", Tags: []string{"case"}}, &bobsSecond)

	// Alice pins one of them as evidence.
	alice.handle(t, "pinNote", post.PinRequest{
		NoteID: bobsFirst.Note.ID,
		Scope:  repository.PinScopeEvidence,
		Value:  "harassment",
	}, &post.PinResponse{})

	// Bob deletes both over the wire.
	del := nostr.Event{Kind: nostr.KindDeletion, CreatedAt: nostr.Now()}
	del.Tags = nostr.Tags{{"e", bobsFirst.Note.ID}, {"e", bobsSecond.Note.ID}}
	if err := bob.id.Signer.Sign(&del); err != nil {
		t.Fatalf("sign deletion: %v", err)
	}
	alice.engine.DeliverEvent(&del)

	// The pinned note is held and served; the unpinned one is gone.
	if _, err := alice.store.Notes().Get(context.Background(), bobsFirst.Note.ID); err != nil {
		t.Fatalf("pinned note vanished despite the pin: %v", err)
	}
	if _, err := alice.store.Notes().Get(context.Background(), bobsSecond.Note.ID); err == nil {
		t.Fatalf("unpinned note survived the author deletion; want honored")
	}

	// Exactly one held ask for the pinned note, deduped on re-delivery.
	alice.engine.DeliverEvent(&del)
	var asks post.DeletionAsksResponse
	alice.handle(t, "pinDeletionAsks", struct{}{}, &asks)
	if len(asks.Asks) != 1 || asks.Asks[0].NoteID != bobsFirst.Note.ID {
		t.Fatalf("deletion asks = %+v, want exactly one for the pinned note", asks.Asks)
	}

	// Keep: the pin stamps kept, the note stays held and served.
	alice.handle(t, "answerDeletionAsk", post.AnswerDeletionAskRequest{
		NoteID: bobsFirst.Note.ID,
		Answer: "keep",
	}, &struct{}{})
	if _, err := alice.store.Notes().Get(context.Background(), bobsFirst.Note.ID); err != nil {
		t.Fatalf("kept note vanished: %v", err)
	}
	pinRows, err := alice.store.Pins().ListPinned(context.Background(), repository.PinScopeEvidence)
	if err != nil {
		t.Fatalf("list evidence pins: %v", err)
	}
	if len(pinRows) != 1 || pinRows[0].Status != repository.PinStatusKept {
		t.Fatalf("evidence pins after keep = %+v, want one kept row", pinRows)
	}

	// A re-delivered deletion after "keep" must not re-ask.
	alice.engine.DeliverEvent(&del)
	alice.handle(t, "pinDeletionAsks", struct{}{}, &asks)
	if len(asks.Asks) != 0 {
		t.Fatalf("asks after keep = %+v, want none (the question is settled)", asks.Asks)
	}
}

// TestPost_PinDeleteHonorsTheUser covers the delete leg: answering
// "delete" removes the note and stamps the pin's tombstone.
func TestPost_PinDeleteHonorsTheUser(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var bobs post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "to be released", Tags: []string{"case"}}, &bobs)
	alice.handle(t, "pinNote", post.PinRequest{
		NoteID: bobs.Note.ID,
		Scope:  repository.PinScopeSave,
	}, &post.PinResponse{})

	del := nostr.Event{Kind: nostr.KindDeletion, CreatedAt: nostr.Now()}
	del.Tags = nostr.Tags{{"e", bobs.Note.ID}}
	if err := bob.id.Signer.Sign(&del); err != nil {
		t.Fatalf("sign deletion: %v", err)
	}
	alice.engine.DeliverEvent(&del)

	// Held pending the answer.
	if _, err := alice.store.Notes().Get(context.Background(), bobs.Note.ID); err != nil {
		t.Fatalf("pinned note vanished before the ask was answered: %v", err)
	}
	alice.handle(t, "answerDeletionAsk", post.AnswerDeletionAskRequest{
		NoteID: bobs.Note.ID,
		Answer: "delete",
	}, &struct{}{})
	if _, err := alice.store.Notes().Get(context.Background(), bobs.Note.ID); err == nil {
		t.Fatalf("note survived an answered delete; want honored")
	}
	pinRows, err := alice.store.Pins().ListPinned(context.Background(), repository.PinScopeSave)
	if err != nil {
		t.Fatalf("list pins: %v", err)
	}
	if len(pinRows) != 1 || pinRows[0].Status != repository.PinStatusDeleted || pinRows[0].DeletedAt == 0 {
		t.Fatalf("pins after delete = %+v, want one tombstoned row", pinRows)
	}
}

// TestPost_PinEvidenceUnpinsWithRetraction covers the retraction leg:
// every evidence pin one flag value owns leaves with it, while other
// pins stay.
func TestPost_PinEvidenceUnpinsWithRetraction(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var a, b post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "one", Tags: []string{"case"}}, &a)
	alice.handle(t, "create", post.CreateRequest{Content: "two", Tags: []string{"case"}}, &b)
	alice.handle(t, "pinNote", post.PinRequest{NoteID: a.Note.ID, Scope: repository.PinScopeEvidence, Value: "harassment"}, &post.PinResponse{})
	alice.handle(t, "pinNote", post.PinRequest{NoteID: b.Note.ID, Scope: repository.PinScopeEvidence, Value: "other"}, &post.PinResponse{})

	alice.handle(t, "unpinNote", post.UnpinRequest{Scope: repository.PinScopeEvidence, Value: "harassment"}, &struct{}{})
	rows, err := alice.store.Pins().ListPinned(context.Background(), repository.PinScopeEvidence)
	if err != nil {
		t.Fatalf("list evidence pins: %v", err)
	}
	if len(rows) != 1 || rows[0].NoteID != b.Note.ID {
		t.Fatalf("evidence pins after unpin = %+v, want only the other-value pin", rows)
	}
}

// TestPost_PinSkipsAbsentMedia covers the media leg's skip shape: a
// pin whose note carries an imeta attachment this node does not hold
// succeeds — the custody covers what the node actually holds, and the
// unheld attachment is a skip, not an error.
func TestPost_PinSkipsAbsentMedia(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	note := network.Note{
		ID:      strings.Repeat("a", 64),
		Kind:    1,
		Content: "with attachment",
	}
	note.ExtraTags = nostr.Tags{
		{"imeta", "x " + strings.Repeat("b", 64), "m image/png"},
	}
	if err := alice.store.Notes().Save(context.Background(), note); err != nil {
		t.Fatalf("save note: %v", err)
	}
	alice.handle(t, "pinNote", post.PinRequest{
		NoteID: note.ID,
		Scope:  repository.PinScopeSave,
	}, &post.PinResponse{})
	rows, err := alice.store.Pins().ListPinned(context.Background(), repository.PinScopeSave)
	if err != nil || len(rows) != 1 {
		t.Fatalf("save pin rows = %+v err=%v, want exactly one", rows, err)
	}
}
