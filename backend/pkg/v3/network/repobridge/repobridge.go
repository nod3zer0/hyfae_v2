// Package repobridge adapts pkg/v3/repository's persistent, module-backed
// storage (posts, comments, and wiki revisions — everything a module
// saves through repository.Store) into network.ContentSource, so
// Fulfiller and Backfill can serve and detect gaps against a node's full
// persistent history, not just whatever NoteStore's capacity-bounded
// in-memory cache still holds (ticket 13).
//
// This package, not pkg/v3/network itself, is where the two live:
// repository already depends on network (for network.Note), so network
// depending back on repository would cycle. A bridge package that depends
// on both, one level up, is what breaks that.
package repobridge

import (
	"context"
	"errors"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// snapshotCacheTTL bounds how often Snapshot actually re-queries the
// store: a full Notes().List() plus one ListTagsForNote per row (the
// N+1 pattern that query's own doc comment already accepts at this
// store's scale) run on every call otherwise, and Snapshot is called on
// every inbound discovery request once a Fulfiller is built over a
// Source — see Snapshot's own doc comment.
const snapshotCacheTTL = 5 * time.Second

// storeOpTimeout bounds one repository read on the peer-fetch serving
// path: Get/Snapshot run on a Fulfiller's request goroutine, and a
// slow or lock-blocked SQLite op would otherwise hold that goroutine
// (and the fetch answer it owes) indefinitely.
const storeOpTimeout = 5 * time.Second

// Source adapts a repository.Store to network.ContentSource.
type Source struct {
	store repository.Store

	// now is injectable so tests can control the Snapshot cache's TTL
	// deterministically without a real sleep.
	now func() time.Time

	mu       sync.Mutex
	cache    []network.Note
	cachedAt time.Time
}

// New adapts store into a network.ContentSource.
func New(store repository.Store) *Source {
	return &Source{store: store, now: time.Now}
}

var _ network.ContentSource = (*Source)(nil)

// Has reports whether the store holds id, as a note or a wiki revision.
func (s *Source) Has(id string) bool {
	_, ok := s.Get(id)
	return ok
}

// Get returns id as a network.Note, checking notes (posts, comments) then
// wiki revisions. A wiki revision's Note carries Raw (the original signed
// event) but not the fields ADR 0016 deliberately treats as
// caller-computed (e.g. which revision of an article is "current") —
// those live only in repository.WikiRevision itself, reachable through
// repository.Store directly for anything that needs them.
//
// ContentSource has no error channel (it matches NoteStore's own
// zero-cost map lookups, which can't fail), so a genuine storage failure
// here is indistinguishable to the caller from "not held" — Fulfiller
// answers "nothing we can offer" and Backfill may re-issue a redundant
// but harmless (Save is idempotent) fetch for content this node actually
// has. What Get does guard against is compounding that: a real error
// from Notes().Get no longer falls through to also try Wiki() (which
// would either mask which table actually failed or spuriously "succeed"
// against an unrelated id), only a genuine repository.ErrNotFound does.
func (s *Source) Get(id string) (network.Note, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), storeOpTimeout)
	defer cancel()
	switch note, err := s.store.Notes().Get(ctx, id); {
	case err == nil:
		return note, true
	case !errors.Is(err, repository.ErrNotFound):
		return network.Note{}, false
	}
	rev, err := s.store.Wiki().GetRevision(ctx, id)
	if err != nil {
		return network.Note{}, false
	}
	return noteFromRevision(rev), true
}

// Snapshot returns every note (post, comment) the store holds, cached for
// snapshotCacheTTL. Wiki revisions are deliberately excluded: unlike a
// note, a wiki revision has no single enumerable "list everything" query
// (ADR 0016 has no concept of one canonical list), and Snapshot only
// needs to support gap detection and discovery-filter matching over
// content actively being offered as a whole — not the fetch-by-known-id
// path (Get, above), which is how a specific historical wiki revision is
// actually requested and does not depend on Snapshot at all.
//
// The cache exists because Fulfiller.OnDiscovery calls Snapshot on every
// inbound discovery request it doesn't reject outright on the trust
// gate — without it, that becomes a full Notes().List() plus one
// ListTagsForNote per row on every such request, not just once per
// snapshotCacheTTL window. A failed List() is never cached (so the next
// call retries rather than being stuck returning nil for a full TTL
// window), matching this bridge's established "swallow as absence, keep
// trying" convention (see Get's own doc comment).
func (s *Source) Snapshot() []network.Note {
	s.mu.Lock()
	if !s.cachedAt.IsZero() && s.now().Sub(s.cachedAt) < snapshotCacheTTL {
		defer s.mu.Unlock()
		return s.cache
	}
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), storeOpTimeout)
	defer cancel()
	notes, err := s.store.Notes().List(ctx)
	if err != nil {
		return nil
	}
	s.mu.Lock()
	s.cache, s.cachedAt = notes, s.now()
	s.mu.Unlock()
	return notes
}

// noteFromRevision builds the network.Note representation of a wiki
// revision for verbatim delivery. Raw carries the original signed event —
// the only field that actually matters for serving a fetch-by-id request;
// the rest are best-effort informational fields for a caller that doesn't
// bother unmarshaling Raw itself.
func noteFromRevision(rev repository.WikiRevision) network.Note {
	return network.Note{
		ID:      rev.ID,
		Content: rev.Content,
		Author:  social.Contact{Node: social.NewNode(rev.AuthorPubkey, "")},
		Tags:    rev.Tags,
		DTag:    rev.DTag,
		Raw:     rev.RawEvent,
	}
}

// ForEachNote streams the cached snapshot through fn (perf-hardening
// ticket 04): the cache already materializes the held notes once per
// snapshotCacheTTL window, so the walk adds no read the Snapshot
// callers were not already paying. fn returning false stops the walk.
func (s *Source) ForEachNote(fn func(network.Note) bool) {
	for _, n := range s.Snapshot() {
		if !fn(n) {
			return
		}
	}
}

// CountWhere counts the cached snapshot against pred - the same read
// the Snapshot callers already ran, with no extra copy.
func (s *Source) CountWhere(pred func(network.Note) bool) int {
	count := 0
	for _, n := range s.Snapshot() {
		if pred(n) {
			count++
		}
	}
	return count
}

var _ network.CountingSource = (*Source)(nil)
