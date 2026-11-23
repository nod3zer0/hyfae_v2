package post

// pins.go — the pinned-notes ops (pins-and-saves ticket 01). Two
// custodianship scopes share the pin store: "save" (the user's
// bookmark, owner = self) and "evidence" (a person-flag fan-out item,
// owner = self, value = the flag's label value — the retraction
// lookup's key). Pins are strictly local custody: this node holding
// content it refuses to lose silently, servable to peers who
// want-list it, and protected from the author's own kind:5 through the
// deletion-ask flow.

import (
	"context"
	"fmt"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// PinRequest pins one held note.
type PinRequest struct {
	NoteID string `json:"noteId"`
	// Scope is "save" (the bookmark) or "evidence" (a person-flag
	// fan-out item).
	Scope string `json:"scope"`
	// Value records the flag's label value for an evidence pin; empty
	// for saves.
	Value string `json:"value"`
}

// PinResponse echoes the stored pin.
type PinResponse struct {
	NoteID   string `json:"noteId"`
	Scope    string `json:"scope"`
	Owner    string `json:"owner"`
	Value    string `json:"value"`
	PinnedAt int64  `json:"pinnedAt"`
}

// UnpinRequest removes one pin (or, for evidence, every pin one flag
// owns when NoteID is empty and Value names the flag).
type UnpinRequest struct {
	NoteID string `json:"noteId"`
	Scope  string `json:"scope"`
	// Value, when NoteID is empty, unpins every evidence pin the local
	// user's flag with this value owns — the person-flag retraction's
	// unpin-all leg.
	Value string `json:"value"`
}

// SavedListRequest asks for the saved posts (scope save, active pins),
// resolved to full notes newest first.
type SavedListRequest struct{}

// SavedListResponse carries the saved notes in pin order.
type SavedListResponse struct {
	Notes []network.Note `json:"notes"`
}

// DeletionAsk is one held kind:5 the notification centre renders.
type DeletionAsk struct {
	NoteID  string `json:"noteId"`
	Author  string `json:"author"`
	AskedAt int64  `json:"askedAt"`
}

// DeletionAsksResponse carries the pending asks, oldest first.
type DeletionAsksResponse struct {
	Asks []DeletionAsk `json:"asks"`
}

// AnswerDeletionAskRequest settles one held deletion: keep stamps the
// pin kept (the row stays held and served); delete removes the note
// and stamps the pin's tombstone.
type AnswerDeletionAskRequest struct {
	NoteID string `json:"noteId"`
	Answer string `json:"answer"` // keep | delete
}

func (p *Post) pins() repository.PinRepository {
	if p.ownerStore == nil {
		return nil
	}
	return p.ownerStore.Pins()
}

// handlePin validates the note is held, writes the pin, and pins the
// note's imeta media attachments — an evidence post whose image was
// LRU-evicted is evidence with a hole in it.
func (p *Post) handlePin(ctx context.Context, req PinRequest) (PinResponse, error) {
	pins := p.pins()
	if pins == nil {
		return PinResponse{}, fmt.Errorf("post: no pin store configured")
	}
	if req.Scope != repository.PinScopeSave && req.Scope != repository.PinScopeEvidence {
		return PinResponse{}, fmt.Errorf("post: pin scope must be save or evidence")
	}
	note, err := p.notes.Get(ctx, req.NoteID)
	if err != nil {
		// The note is not held — a discovery-ring row or a backfill
		// delivery the main store never persisted (the netNotes cache
		// half of the merged source; the discover-page save report).
		// Fetch it by id (the same historical query fetchById rides),
		// store it, and pin that: a save is the reader's custody ask,
		// and the pin must not depend on which cache the feed read
		// from.
		fetched, ferr := p.handleFetchById(ctx, FetchByIdRequest{ID: req.NoteID})
		if ferr != nil {
			return PinResponse{}, fmt.Errorf("post: pin target %q: %w", req.NoteID, ferr)
		}
		if !fetched.Found || fetched.Note.ID == "" {
			return PinResponse{}, fmt.Errorf("post: pin target %q: not held and not fetchable", req.NoteID)
		}
		note = fetched.Note
	}
	owner := p.self
	at := time.Now().Unix()
	if err := pins.Pin(ctx, req.NoteID, req.Scope, owner, req.Value, at); err != nil {
		return PinResponse{}, fmt.Errorf("post: pin %q: %w", req.NoteID, err)
	}
	p.pinAttachments(ctx, note)
	return PinResponse{NoteID: req.NoteID, Scope: req.Scope, Owner: owner, Value: req.Value, PinnedAt: at}, nil
}

// handleUnpin removes one pin, or — for evidence with an empty NoteID —
// every evidence pin the local user's flag with this value owns.
func (p *Post) handleUnpin(ctx context.Context, req UnpinRequest) (struct{}, error) {
	pins := p.pins()
	if pins == nil {
		return struct{}{}, fmt.Errorf("post: no pin store configured")
	}
	if req.NoteID == "" && req.Value != "" {
		if req.Scope != repository.PinScopeEvidence {
			return struct{}{}, fmt.Errorf("post: unpin by value is the evidence leg")
		}
		if err := pins.UnpinEvidence(ctx, p.self, req.Value); err != nil {
			return struct{}{}, fmt.Errorf("post: unpin evidence %q: %w", req.Value, err)
		}
		return struct{}{}, nil
	}
	if err := pins.Unpin(ctx, req.NoteID, req.Scope, p.self); err != nil {
		return struct{}{}, fmt.Errorf("post: unpin %q: %w", req.NoteID, err)
	}
	return struct{}{}, nil
}

// handleSavedList resolves the saved pins to full notes, newest first.
// A pin whose note vanished (the user answered delete before the pin
// stamped, a manual store prune) reads as absent, not an error.
func (p *Post) handleSavedList(ctx context.Context, _ SavedListRequest) (SavedListResponse, error) {
	pins := p.pins()
	if pins == nil {
		return SavedListResponse{}, fmt.Errorf("post: no pin store configured")
	}
	pinRows, err := pins.ListPinned(ctx, repository.PinScopeSave)
	if err != nil {
		return SavedListResponse{}, fmt.Errorf("post: list saved: %w", err)
	}
	out := SavedListResponse{Notes: []network.Note{}}
	for _, row := range pinRows {
		if row.Status != repository.PinStatusActive {
			continue
		}
		note, err := p.notes.Get(ctx, row.NoteID)
		if err != nil {
			continue
		}
		out.Notes = append(out.Notes, note)
	}
	return out, nil
}

// handleDeletionAsks lists the pending held-deletion asks for the
// notification centre.
func (p *Post) handleDeletionAsks(ctx context.Context, _ struct{}) (DeletionAsksResponse, error) {
	pins := p.pins()
	if pins == nil {
		return DeletionAsksResponse{}, fmt.Errorf("post: no pin store configured")
	}
	asks, err := pins.ListPendingDeletionAsks(ctx)
	if err != nil {
		return DeletionAsksResponse{}, fmt.Errorf("post: list deletion asks: %w", err)
	}
	out := DeletionAsksResponse{Asks: []DeletionAsk{}}
	for _, ask := range asks {
		out.Asks = append(out.Asks, DeletionAsk{
			NoteID:  ask.NoteID,
			Author:  ask.Author,
			AskedAt: ask.AskedAt,
		})
	}
	return out, nil
}

// handleAnswerDeletionAsk settles one held deletion: keep stamps the
// pin kept; delete removes the note (the same tree walk the local
// delete op runs, this one root) and stamps the pin's tombstone. The
// ask row records the answer either way.
func (p *Post) handleAnswerDeletionAsk(ctx context.Context, req AnswerDeletionAskRequest) (struct{}, error) {
	pins := p.pins()
	if pins == nil {
		return struct{}{}, fmt.Errorf("post: no pin store configured")
	}
	switch req.Answer {
	case "keep":
		if err := pins.MarkPinKept(ctx, req.NoteID); err != nil {
			return struct{}{}, fmt.Errorf("post: keep %q: %w", req.NoteID, err)
		}
	case "delete":
		if _, err := p.notes.DeleteForAuthor(ctx, req.NoteID, p.self); err != nil {
			return struct{}{}, fmt.Errorf("post: delete %q: %w", req.NoteID, err)
		}
		if err := pins.MarkPinDeleted(ctx, req.NoteID, time.Now().Unix()); err != nil {
			return struct{}{}, fmt.Errorf("post: tombstone %q: %w", req.NoteID, err)
		}
	default:
		return struct{}{}, fmt.Errorf("post: deletion ask answer must be keep or delete")
	}
	if err := pins.AnswerDeletionAsk(ctx, req.NoteID, req.Answer); err != nil {
		return struct{}{}, fmt.Errorf("post: record answer %q: %w", req.NoteID, err)
	}
	return struct{}{}, nil
}

// PinStateResponse reports one note's pin custodianship: whether it is
// saved and whether it carries an evidence pin (either scope, active
// status). The card's affordance reads this; the Saved screen reads
// the list.
type PinStateResponse struct {
	Saved    bool `json:"saved"`
	Evidence bool `json:"evidence"`
}

// handlePinState reports one note's active pin scopes.
func (p *Post) handlePinState(ctx context.Context, req struct {
	NoteID string `json:"noteId"`
}) (PinStateResponse, error) {
	pins := p.pins()
	if pins == nil {
		return PinStateResponse{}, fmt.Errorf("post: no pin store configured")
	}
	pinned, err := pins.PinnedAmong(ctx, []string{req.NoteID})
	if err != nil {
		return PinStateResponse{}, fmt.Errorf("post: pin state %q: %w", req.NoteID, err)
	}
	state := PinStateResponse{}
	for _, row := range pinned[req.NoteID] {
		switch row.Scope {
		case repository.PinScopeSave:
			state.Saved = true
		case repository.PinScopeEvidence:
			state.Evidence = true
		}
	}
	return state, nil
}

// pinAttachments pins the note's imeta media blobs. Best-effort: a
// missing media row (the attachment is not held locally) is skipped —
// the pin protects what this node actually holds.
func (p *Post) pinAttachments(ctx context.Context, note network.Note) {
	media := p.ownerStore.Media()
	if media == nil {
		return
	}
	seen := map[string]bool{}
	for _, tag := range note.ExtraTags {
		attachment, ok := network.ImetaTagToMedia(tag)
		if !ok || attachment.SHA256 == "" || seen[attachment.SHA256] {
			continue
		}
		seen[attachment.SHA256] = true
		blob, err := media.GetBySHA256(ctx, attachment.SHA256)
		if err != nil {
			continue
		}
		_ = media.SetPinned(ctx, blob.CID, true)
	}
}

// holdDeletionForPins is the kind:5 handler's pin-protection leg
// (pins-and-saves ticket 01): the deletion tree is enumerated as a
// read-only walk, every pinned node stays held and served, and one ask
// per pinned note goes to the notification centre — the user decides
// keep or delete; unanswered means keep. Returns the skip set for
// DeleteForAuthorExcept. A note whose question is already settled
// (pending ask outstanding, or answered keep) does not re-ask.
func (p *Post) holdDeletionForPins(ctx module.Context, treeIDs []string, deletionEventID, author string, now int64) (map[string]struct{}, error) {
	pins := p.pins()
	if pins == nil {
		return nil, nil
	}
	pinned, err := pins.PinnedAmong(ctx, treeIDs)
	if err != nil {
		return nil, fmt.Errorf("post: pin pre-check: %w", err)
	}
	if len(pinned) == 0 {
		return nil, nil
	}
	skip := make(map[string]struct{}, len(pinned))
	for noteID := range pinned {
		skip[noteID] = struct{}{}
		blocking, err := pins.HasBlockingDeletionAsk(ctx, noteID)
		if err != nil {
			// A failed dedupe read must not delete a pinned note:
			// treat it as blocking (skip, no new ask) and keep the
			// content — the fail-safe direction for custody.
			return skip, nil
		}
		if blocking {
			continue
		}
		if err := pins.RecordDeletionAsk(ctx, repository.PinnedDeletionAsk{
			NoteID:          noteID,
			DeletionEventID: deletionEventID,
			Author:          author,
			AskedAt:         now,
		}); err != nil {
			return skip, nil
		}
		_ = ctx.Notify.Notify(ctx, module.Notification{
			Type: "pin.deletionAsk",
			For:  p.self,
			Payload: struct {
				NoteID string `json:"noteId"`
				Author string `json:"author"`
			}{NoteID: noteID, Author: author},
		})
	}
	return skip, nil
}

// PersonContentRequest asks for one author's held posts and comments —
// the evidence picker's list (pins-and-saves ticket 03): the rows this
// node actually holds, newest first, each kind capped so one prolific
// author cannot make the picker unbounded.
type PersonContentRequest struct {
	Pubkey string `json:"pubkey"`
}

// PersonContentResponse carries the held posts and comments separately
// — the picker renders both, labeled.
type PersonContentResponse struct {
	Posts    []network.Note `json:"posts"`
	Comments []network.Note `json:"comments"`
}

// personContentCap bounds each kind's read for the picker: the
// author's most recent held content of each kind. A picker page of
// fifty-plus rows is a scroll the flagger will not read anyway; the
// cap keeps one prolific author from making the read unbounded.
const personContentCap = 50

// handlePersonContent reads one author's held posts and comments for
// the evidence picker. Either leg may be empty; the picker renders
// what exists.
func (p *Post) handlePersonContent(ctx context.Context, req PersonContentRequest) (PersonContentResponse, error) {
	if req.Pubkey == "" {
		return PersonContentResponse{}, fmt.Errorf("post: pubkey is required")
	}
	posts, err := p.notes.ListByAuthorKindLimited(ctx, req.Pubkey, network.KindTextNote, personContentCap)
	if err != nil {
		return PersonContentResponse{}, fmt.Errorf("post: person content posts: %w", err)
	}
	comments, err := p.notes.ListByAuthorKindLimited(ctx, req.Pubkey, network.KindComment, personContentCap)
	if err != nil {
		return PersonContentResponse{}, fmt.Errorf("post: person content comments: %w", err)
	}
	return PersonContentResponse{Posts: posts, Comments: comments}, nil
}
