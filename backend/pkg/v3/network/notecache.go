package network

import "sync"

// defaultNoteCacheCap bounds how many whole notes a NoteCache retains by default.
const defaultNoteCacheCap = 4096

// NoteCache is a bounded, concurrency-safe store of whole notes keyed by ID.
//
// It exists so the client can republish a note *verbatim* — same author, same
// ID, same signature — long after it first streamed past. Mirroring is the
// motivating case: to amplify trusted content without wrapping it in a repost we
// must copy the original signed event, which means keeping the whole note (and,
// once the wire layer lands, its Raw bytes) rather than a reconstruction. The
// same store also serves reply-parent lookup and thread reconstruction.
//
// On re-observation of a note already held, its provenance (SeenOn) is merged
// rather than overwritten, so the cached copy accumulates every relay the note
// has been seen on — exactly the set Mirror subtracts to find relays still
// lacking it. A previously-missing Raw is filled in the first time it arrives;
// the cached copy only ever gains information, never loses the original bytes.
//
// Eviction is FIFO by first insertion, bounding memory on a long-running client.
type NoteCache struct {
	mu    sync.Mutex
	cap   int
	notes map[string]Note
	order []string // IDs in insertion order, oldest first
}

// NewNoteCache creates a cache holding up to capacity notes. A non-positive
// capacity falls back to defaultNoteCacheCap.
func NewNoteCache(capacity int) *NoteCache {
	if capacity <= 0 {
		capacity = defaultNoteCacheCap
	}
	return &NoteCache{
		cap:   capacity,
		notes: make(map[string]Note),
	}
}

// Put stores note under its ID. If the note is already cached, its SeenOn origins
// are merged (union) and a non-empty Raw fills a previously missing one; the
// insertion order is left unchanged. Notes without an ID are ignored — there is
// nothing to key or dedup them on.
func (c *NoteCache) Put(note Note) {
	if note.ID == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if existing, ok := c.notes[note.ID]; ok {
		for _, relay := range note.SeenOn {
			existing.SeenOn = appendUnique(existing.SeenOn, relay)
		}
		if len(existing.Raw) == 0 && len(note.Raw) > 0 {
			existing.Raw = note.Raw
		}
		c.notes[note.ID] = existing
		return
	}

	c.notes[note.ID] = note
	c.order = append(c.order, note.ID)
	c.evictLocked()
}

// Get returns the cached whole note for id, carrying all merged provenance and
// the original Raw. ok is false when the note is not cached (never seen or
// evicted).
func (c *NoteCache) Get(id string) (note Note, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	note, ok = c.notes[id]
	return note, ok
}

// Len reports how many notes are currently cached.
func (c *NoteCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.notes)
}

// evictLocked drops oldest-inserted notes until the cache is within capacity.
func (c *NoteCache) evictLocked() {
	for len(c.notes) > c.cap && len(c.order) > 0 {
		oldest := c.order[0]
		c.order = c.order[1:]
		delete(c.notes, oldest)
	}
}
