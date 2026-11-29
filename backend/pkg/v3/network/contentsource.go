package network

// ContentSource is anything Fulfiller, Backfill, and DetectGaps can check
// for held content and serve it from, verbatim, by id. NoteStore satisfies
// this already, as the capacity-bounded in-memory cache fed by whatever
// this node has directly observed over the wire. A second, independent
// source — e.g. one backed by the module system's own persistent storage
// (see pkg/v3/network/repobridge) — can satisfy it too, so this node can
// also serve and detect gaps in content it holds for reasons NoteStore was
// never told about (a locally-authored post, an ingested wiki revision),
// without Fulfiller/Backfill needing to know two different storage
// mechanisms exist.
type ContentSource interface {
	Has(id string) bool
	Get(id string) (Note, bool)
	Snapshot() []Note
}

// CountingSource is the optional counted-read half of ContentSource
// (perf-hardening ticket 04): a store that can count and stream its
// held notes without materializing the whole cache implements it, and
// the counted callers (Backfill's reply/author counters, DetectGaps'
// full walk) go through CountNotesWhere/ForEachNote, which fall back
// to Snapshot for sources that do not. Snapshot returns a fresh copy
// of every held note; a counter that runs three times a tick pays
// that copy three times for nothing.
type CountingSource interface {
	// CountWhere returns how many held notes satisfy pred.
	CountWhere(pred func(Note) bool) int
	// ForEachNote walks every held note through fn. fn returning
	// false stops the walk early. The walk sees each id once, in the
	// same first-source-wins order Snapshot deduplicates to.
	//
	// fn MUST NOT re-enter the store (Has/Get): a streaming walk may
	// hold the store's lock for its whole duration, and a re-entrant
	// Has deadlocks it. DetectGaps keeps Snapshot for exactly this
	// reason — its callback calls Has per ref.
	ForEachNote(fn func(Note) bool)
}

// CountNotesWhere counts held notes satisfying pred, using the
// counted read when the store offers one and falling back to a
// Snapshot scan when it does not.
func CountNotesWhere(store ContentSource, pred func(Note) bool) int {
	if cs, ok := store.(CountingSource); ok {
		return cs.CountWhere(pred)
	}
	count := 0
	for _, n := range store.Snapshot() {
		if pred(n) {
			count++
		}
	}
	return count
}

// ForEachNote walks the store's held notes through fn, using the
// streaming read when the store offers one and falling back to a
// Snapshot scan when it does not.
func ForEachNote(store ContentSource, fn func(Note) bool) {
	if cs, ok := store.(CountingSource); ok {
		cs.ForEachNote(fn)
		return
	}
	for _, n := range store.Snapshot() {
		if !fn(n) {
			return
		}
	}
}

var _ ContentSource = (*NoteStore)(nil)

// NoteSink accepts newly-fetched notes into local storage — the write side
// of relay-fetched content landing after a historical Query (Backfill's
// fetch/paginate). Kept separate from the read-only ContentSource:
// content pulled from a live relay Query is transient/cache-like and
// belongs in NoteStore, not wherever a ContentSource's other sources
// persist their own domain data (e.g. the module system's own
// repository.Store, written to only through its own Save calls with full
// domain semantics a bare Note can't carry).
type NoteSink interface {
	Put(Note)
}

var _ NoteSink = (*NoteStore)(nil)

// MultiSource checks multiple ContentSources in order for Has/Get (first
// hit wins) and unions their Snapshot results, deduplicating by ID (first
// occurrence wins there too). This is what lets Fulfiller/Backfill/
// DetectGaps see one merged view across, for instance, a fast in-memory
// NoteStore and a peer's full persistent history, without either source
// needing to know the other exists.
//
// Order is a priority, not an arbitrary implementation detail: if the
// same id is genuinely held by more than one source — e.g. NoteStore
// independently cached a copy of the same event the raw wire Subscriber
// observed, while a repository-backed source holds the module system's
// own, possibly richer copy (with ReplyTo/Tags the module pipeline
// resolved that a bare wire copy never carries) — whichever source is
// listed first wins outright, with no reconciliation between them. Pass
// sources most-authoritative/complete first.
type MultiSource struct {
	sources []ContentSource
}

// NewMultiSource combines sources into one ContentSource, consulted in the
// given order — see MultiSource's own doc comment for why that order is
// a priority ranking, not just a consultation sequence.
func NewMultiSource(sources ...ContentSource) *MultiSource {
	return &MultiSource{sources: sources}
}



func (m *MultiSource) Has(id string) bool {
	for _, s := range m.sources {
		if s.Has(id) {
			return true
		}
	}
	return false
}

func (m *MultiSource) Get(id string) (Note, bool) {
	for _, s := range m.sources {
		if n, ok := s.Get(id); ok {
			return n, true
		}
	}
	return Note{}, false
}

// ForEachNote walks the union walk Snapshot deduplicates to (first
// source wins per id) without materializing the union: each source's
// notes stream through fn once, ids already seen skipped.
func (m *MultiSource) ForEachNote(fn func(Note) bool) {
	seen := make(map[string]struct{})
	for _, s := range m.sources {
		stop := false
		ForEachNote(s, func(n Note) bool {
			if n.ID == "" {
				return true
			}
			if _, dup := seen[n.ID]; dup {
				return true
			}
			seen[n.ID] = struct{}{}
			if !fn(n) {
				stop = true
				return false
			}
			return true
		})
		if stop {
			return
		}
	}
}

// CountWhere counts over the deduplicated union, via the walk above.
func (m *MultiSource) CountWhere(pred func(Note) bool) int {
	count := 0
	m.ForEachNote(func(n Note) bool {
		if pred(n) {
			count++
		}
		return true
	})
	return count
}

func (m *MultiSource) Snapshot() []Note {
	seen := make(map[string]struct{})
	var out []Note
	for _, s := range m.sources {
		for _, n := range s.Snapshot() {
			if n.ID == "" {
				continue
			}
			if _, dup := seen[n.ID]; dup {
				continue
			}
			seen[n.ID] = struct{}{}
			out = append(out, n)
		}
	}
	return out
}

var _ ContentSource = (*MultiSource)(nil)
