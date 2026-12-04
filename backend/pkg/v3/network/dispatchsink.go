package network

import (
	"context"

	"golang.org/x/time/rate"

	"encoding/json"
	"strings"

	"github.com/nbd-wtf/go-nostr"
)

// dispatchsink.go holds the production shape of "a note arrived from the
// backfill (or the pump): keep it and make the engine see it" — the last
// hop the FFI root was missing (relay-scale findings RL-S 5+6: fetched
// notes landed in the netNotes cache and reached no module, and a comment
// the comment module dropped for a missing root left no held note either,
// so gap detection never saw the hole). The hyfsim sim ran this shape
// first (pkg/hyfsim/relaybackfill.go) and its relay gates proved the
// engine heals through it; the app and the sim now share one
// implementation, so the gates pin the app's code, not a sim dialect of
// it.

// DispatchSink is the backfill's NoteSink (and the pump's cache writer):
// every note lands in Store, gets dispatched to Deliver, and re-dispatches
// every cached note that references it. DeliverEvent-family dispatch is
// synchronous inside the engine, so put-before-replay means the engine
// really sees the parent row before the child event — which is exactly
// what a comment (or a kind-8801 rating, whose FK hits the posts row)
// needed at its first arrival and was refused for lack of.
//
// Store and Deliver are required. Store is typically the node's
// observed-notes cache (the app's netNotes, itself half of the backfill's
// MultiSource); Deliver is the engine's event entry point — the same one
// the pump uses, so module ingest stays one path and its idempotence by
// content-derived id bounds the cost of a re-delivery to one no-op insert.
type DispatchSink struct {
	Store   *NoteStore
	Deliver func(*nostr.Event)

	// pace meters the background ingest: the sink is the backfill's
	// injection point, and its caller (the sweep loop) blocks on the
	// pacer — so the pipeline's per-note cost lands on the backfill's
	// budget of time, not on whatever CPU the machine has to spare.
	// Nil means unpaced (tests, and the explicit single-note fetches
	// a user asked for keep their responsiveness by never batching
	// enough to feel the rate).
	//
	// The resource policy re-paces this limiter at runtime (SetLimit,
	// the limiter's intended mutation): a Quiet posture lowers the
	// rate, and the composition root's policy application is the only
	// writer — the sweep loop only waits on it.
	Pace *rate.Limiter
}

// Put keeps the note, dispatches it, then replays the notes that were
// waiting on it: anything in Store referencing this id gets force-fed
// once more (see ReferencesNote). A sink Put arriving for a note the
// Store already holds is still worth the pass — the stored copy may have
// been a pump observation whose modules refused it.
func (s *DispatchSink) Put(n Note) {
	if n.ID == "" {
		return
	}
	if s.Pace != nil {
		// The pacer's wait IS the resource-management contract: a sweep
		// that found a firehose waits its way through it instead of
		// pinning a core (the 2026-11-24 live-relay measurement).
		_ = s.Pace.Wait(context.Background())
	}
	s.Keep(n)
	for _, m := range s.Store.Snapshot() {
		if m.ID != n.ID && ReferencesNote(m, n.ID) {
			s.Keep(m)
		}
	}
}

// Keep is the unconditional keep-and-dispatch — the re-delivery path,
// where "modules already refused this once" is exactly the point, and the
// pump's own retention when its dispatch happens in the caller's
// transaction (the app pump records provenance and moves its since-mark
// around the same DeliverEvent call).
func (s *DispatchSink) Keep(n Note) {
	s.Store.Put(n)
	var evt nostr.Event
	if err := json.Unmarshal(n.Raw, &evt); err != nil {
		return // not a signed event this engine could dispatch
	}
	s.Deliver(&evt)
}

// ReferencesNote reports whether a cached note names the given note id —
// through a ReplyTo (comments, which the modules would have persisted
// with a parent ref) or through any tag value in the raw event that
// equals it. The tag scan is a 64-hex-char substring test, not a parse: a
// false positive needs an accidental 64-hex collision, and the cost of a
// miss is what replay exists for. Matching raw tags instead of only
// ReplyTo is what carries RATINGS (kind 8801, target post in the "e"
// tag) and every other post-referencing kind into the replay: the
// FK-dropped rating is the pump-side sibling of the dropped comment, and
// the cache replay is how it survives — the pump's since-mark has already
// advanced past it, so no relay re-query will ever offer it again. Engine
// ingest is idempotent by content-derived id, so re-forcing an
// already-stored note is a no-op insert attempt.
func ReferencesNote(m Note, id string) bool {
	if m.ReplyTo != nil && (m.ReplyTo.ID == id || m.ReplyTo.Root == id) {
		return true
	}
	return len(m.Raw) > 0 && strings.Contains(string(m.Raw), id)
}

// WithThreadRefs derives ReplyTo for a wire Note that lacks one, from the
// event's own e/E/p tags, walked exactly as comment ingest walks them
// (uppercase E = root, lowercase e = parent, last occurrence wins per
// NIP-22's multi-context allowance).
//
// The derivation exists because of an engine invariant with two edges:
// NoteFromEvent never reads e tags — ReplyTo is only ever set by the
// modules, on notes they persist (post.go's editions test pins that
// invariant) — and comment ingest DROPS a comment whose root is not local
// rather than storing it unresolved. So on a cache of wire-observed notes,
// a comment that arrived under a missing parent leaves no held note with a
// reference in it: DetectGaps' dangling-ref layer never sees the exact
// hole the pump just showed the node, and the shape never self-heals. The
// pump's cache write is where gap detection reads the hole, so the cache
// carries the reference the module would have stored had its root been
// present — and the drop-without-a-trace behavior itself stands reported
// (finding RL-S 5) rather than silently inherited.
//
// Notes that already carry a ReplyTo (sink-put notes from the repository
// bridge, locally-authored content) are passed through untouched; other
// kinds' tag shapes are not guessed at — kind 1111 is the shape the heal
// scenario measures, and kinds without a ReplyTo-shaped derivation
// (ratings' "e" tag and friends) do not need one: ReferencesNote matches
// raw tag values directly.
func WithThreadRefs(n Note) Note {
	if n.ReplyTo != nil || len(n.Raw) == 0 {
		return n
	}
	// Kind 1111 is the shape the heal scenario measures; kind 30011 (the
	// post notice) joins it because the notice's one #e reference IS its
	// thread root — the root a thread-subscription want matches through
	// refsAnyEvent (post-notice forwarding ticket 05). A notice names no
	// parent: its single reference plays both roles.
	notice := n.Kind == KindPostNotice
	if n.Kind != KindComment && !notice {
		return n
	}
	var evt nostr.Event
	if err := json.Unmarshal(n.Raw, &evt); err != nil {
		return n
	}
	var rootID, parentID, parentAuthor string
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "E":
			rootID = tag[1]
		case "e":
			parentID = tag[1]
		case "p":
			parentAuthor = tag[1]
		}
	}
	if notice {
		if rootID == "" {
			rootID = parentID // the single #e reference is the root itself
		}
		if rootID == "" {
			return n // a top-level post's notice names no thread
		}
		parentID = rootID
	} else if rootID == "" || parentID == "" {
		return n // the ingest would drop it as malformed too
	}
	n.ReplyTo = &NoteRef{ID: parentID, Root: rootID, Author: parentAuthor}
	return n
}
