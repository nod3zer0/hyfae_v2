package network

import "sync"

// NoteStore is the in-memory store of record for whole notes, keyed by ID. It
// retains every note's original signed bytes (Note.Raw) so any note can later be
// republished verbatim: feed rendering, mirroring, and want-list fulfillment all
// read from this one store rather than each keeping parallel copies.
//
// On re-observation of a note already held, its provenance (SeenOn) is merged
// (union) and a previously-missing Raw is filled in, so a stored note only ever
// gains information — never loses the original bytes. Notes without an ID are
// ignored, as there is nothing to key or dedup them on.
//
// It is the in-memory stand-in until the persistence layer lands. A positive
// capacity bounds memory in the meantime (FIFO eviction by first insertion); a
// non-positive capacity keeps every note (unbounded), which is the intended
// steady state once notes are persisted to disk.
type NoteStore struct {
	mu    sync.Mutex
	cap   int // <= 0 means unbounded
	notes map[string]Note
	order []string // IDs in insertion order, oldest first; used only when bounded
}

// NewNoteStore creates a store holding up to capacity notes, evicting the
// oldest-inserted beyond it. A non-positive capacity makes the store unbounded.
func NewNoteStore(capacity int) *NoteStore {
	return &NoteStore{
		cap:   capacity,
		notes: make(map[string]Note),
	}
}

// Put stores note under its ID. If the note is already held, its SeenOn origins
// are merged (union) and a non-empty Raw fills a previously missing one; the
// insertion order is left unchanged. Notes without an ID are ignored.
func (s *NoteStore) Put(note Note) {
	if note.ID == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if existing, ok := s.notes[note.ID]; ok {
		for _, relay := range note.SeenOn {
			existing.SeenOn = appendUnique(existing.SeenOn, relay)
		}
		if len(existing.Raw) == 0 && len(note.Raw) > 0 {
			existing.Raw = note.Raw
		}
		s.notes[note.ID] = existing
		return
	}

	s.notes[note.ID] = note
	s.order = append(s.order, note.ID)
	s.evictLocked()
}

// Get returns the stored whole note for id, carrying all merged provenance and
// the original Raw. ok is false when the note is not held (never seen or evicted).
func (s *NoteStore) Get(id string) (note Note, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	note, ok = s.notes[id]
	return note, ok
}

// Has reports whether a note with id is held. Cheaper than Get when the note
// itself is not needed — e.g. gap detection deciding whether a referenced note is
// missing.
// Delete drops one id from the cache and reports whether it was held.
// The fetched-content bookkeeping pairs with the repository's own delete:
// a row removed from the store must stop reading as held, or held-checks
// keep answering yes for content that is gone.
func (s *NoteStore) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.notes[id]
	delete(s.notes, id)
	return ok
}

func (s *NoteStore) Has(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.notes[id]
	return ok
}

// ForEachNote streams every held note through fn under the store's
// lock — no copy of the cache (perf-hardening ticket 04). fn returning
// false stops the walk.
func (s *NoteStore) ForEachNote(fn func(Note) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, n := range s.notes {
		if !fn(n) {
			return
		}
	}
}

// CountWhere counts held notes satisfying pred, under the lock, no
// copy.
func (s *NoteStore) CountWhere(pred func(Note) bool) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, n := range s.notes {
		if pred(n) {
			count++
		}
	}
	return count
}

var _ CountingSource = (*NoteStore)(nil)

// Snapshot returns a copy of every held note. The slice is freshly allocated, so
// callers may iterate without holding the store's lock (used by gap detection).
func (s *NoteStore) Snapshot() []Note {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Note, 0, len(s.notes))
	for _, n := range s.notes {
		out = append(out, n)
	}
	return out
}

// Len reports how many notes are currently held.
func (s *NoteStore) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.notes)
}

// evictLocked drops oldest-inserted notes until the store is within capacity. It
// is a no-op for an unbounded store (cap <= 0).
func (s *NoteStore) evictLocked() {
	if s.cap <= 0 {
		return
	}
	for len(s.notes) > s.cap && len(s.order) > 0 {
		oldest := s.order[0]
		s.order = s.order[1:]
		delete(s.notes, oldest)
	}
}
