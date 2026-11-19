package repository

import "context"

// PinScope names one pinned_notes custodianship kind. "save" is the
// user's bookmark; "evidence" is a person-flag fan-out item.
const (
	PinScopeSave     = "save"
	PinScopeEvidence = "evidence"
)

// PinnedNoteStatus names the deletion-ask lifecycle of one pin row:
// active serves normally; kept records the author's deletion attempt
// the user declined (the kept-despite-delete stamp); deleted is the
// tombstone stamp left when the user honored the deletion.
const (
	PinStatusActive  = "active"
	PinStatusKept    = "kept"
	PinStatusDeleted = "deleted"
)

// PinnedNote is one pinned_notes row: the custodianship record, not the
// content (the note itself lives in the notes store).
type PinnedNote struct {
	NoteID    string
	PinnedAt  int64
	Scope     string
	Owner     string
	Value     string
	Status    string
	DeletedAt int64
}

// PinnedDeletionAsk is one held kind:5 the notification centre renders:
// the author of a pinned note asked for deletion, the pin protection
// held it, and the user has not answered yet (answer "pending") or has
// (keep / delete).
type PinnedDeletionAsk struct {
	NoteID          string
	DeletionEventID string
	Author          string
	AskedAt         int64
	Answer          string
}

// PinRepository is the pinned-notes custodianship store (pins-and-saves
// ticket 01). Pins are strictly local: this node holding content it
// refuses to lose silently. Evidence pins are scoped to a standing flag
// — retraction unpins — and every pin consults the deletion-ask flow
// before an author's kind:5 lands.
type PinRepository interface {
	// Pin upserts one custodianship row. Re-pinning an existing
	// (note, scope) refreshes pinned_at; status is not overwritten by
	// a re-pin (a kept pin stays kept).
	Pin(ctx context.Context, noteID, scope, owner, value string, at int64) error
	// Unpin removes one row. Unpinning an absent pin is not an error.
	Unpin(ctx context.Context, noteID, scope, owner string) error
	// UnpinEvidence removes every evidence pin one flag owns — the
	// person-flag retraction's unpin-all leg.
	UnpinEvidence(ctx context.Context, owner, value string) error
	// PinnedAmong reports the ACTIVE pins of the given note ids — the
	// kind:5 handler's pre-check, one batched read instead of one per
	// tree node. A note can carry both scopes (saved AND evidence), so
	// the value is the pin list, not one row.
	PinnedAmong(ctx context.Context, noteIDs []string) (map[string][]PinnedNote, error)
	// IsPinned reports whether one note carries an ACTIVE pin.
	IsPinned(ctx context.Context, noteID string) (bool, error)
	// ListPinned returns one scope's pins newest first. Status filters
	// belong to the caller: the Saved list wants active rows, the
	// evidence trail may want the kept/deleted stamps too.
	ListPinned(ctx context.Context, scope string) ([]PinnedNote, error)
	// RecordDeletionAsk inserts the held kind:5's ask row. Insertion is
	// idempotent per (note, deletion event): a re-delivered event never
	// re-asks.
	RecordDeletionAsk(ctx context.Context, ask PinnedDeletionAsk) error
	// HasBlockingDeletionAsk reports whether an earlier ask for this
	// note already settled the question (pending or keep) — a new
	// deletion event must not re-ask what the user already decided.
	HasBlockingDeletionAsk(ctx context.Context, noteID string) (bool, error)
	// ListPendingDeletionAsks returns the unanswered asks, oldest first.
	ListPendingDeletionAsks(ctx context.Context) ([]PinnedDeletionAsk, error)
	// AnswerDeletionAsk settles one ask: "keep" stamps the pin kept;
	// "delete" deletes the note and stamps the pin's tombstone. The
	// note deletion itself runs in the notes store — this method only
	// records the answer; the post module's op sequences both legs.
	AnswerDeletionAsk(ctx context.Context, noteID, answer string) error
	// MarkPinKept stamps the pin row with the kept-despite-delete
	// status after the user chose keep.
	MarkPinKept(ctx context.Context, noteID string) error
	// MarkPinDeleted stamps the pin row's tombstone after the user chose
	// delete and the note row is gone.
	MarkPinDeleted(ctx context.Context, noteID string, at int64) error
}
