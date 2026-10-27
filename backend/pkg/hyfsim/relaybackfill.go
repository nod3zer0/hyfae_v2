package hyfsim

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network/repobridge"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"

	"github.com/nbd-wtf/go-nostr"
)

// relaybackfill.go gives relay-mode personas the third leg of the app's
// network composition the sim used to reduce out: ADR 0015's Backfill (and
// its responder sibling, the Fulfiller), stood per persona exactly the way
// cmd/hyfae_ffi/engine.go's startBackfill stands them for the app. Without
// them the sim cannot answer the question the relay-scale runs exist to
// answer — whether a node that missed content actually heals — because the
// pump's since=now-1min cutoff makes everything older than a minute
// permanently unreachable by construction, while the app hands that
// boundary to the backfill.
//
// The store/sink layering mirrors the app's own choice. The backfill's
// ContentSource is the merged MultiSource(repobridge(store), delivery
// cache) — gap detection and held-checks see repository rows first, then
// everything this node has observed on the wire. The sink (simSink below)
// is where the sim deliberately goes stricter than the app, and one place
// it compensates for a known fidelity gap:
//
//   - The app lands fetched notes in the netNotes cache only; nothing in
//     the FFI root drains that cache into the engine, so a fetched note
//     informs serving and dedup but never reaches a module. The sim's
//     sink hands the fetched note to DeliverEvent — same entry point the
//     pump uses — so "the backfill worked" here means the module actually
//     stored the content, not merely that a cache entry appeared. This is
//     harness wiring, not an engine change: every protocol step in
//     between (gap detection, Layer-1 query, FetchRequest, Fulfiller
//     serving, relay-mediated delivery) runs unmodified.
//   - The app's pump re-reads from persisted since-marks, so a replan
//     re-feeds recently-seen events and an event the modules once refused
//     (a comment or a rating whose post row was missing — the radek FK
//     failure) lands on the retry once its parent exists. The sim pump is live-tail only,
//     so it retains what it delivered in a bounded cache (simIngest) and
//     the sink replays from that cache: when a fetched note arrives, any
//     cached note referencing it is re-delivered. Same healing, paid for
//     with a harness-side re-delivery instead of a relay re-query.
//   - The cache's retained notes carry a derived ReplyTo (withThreadRefs,
//     next to the pump path), because the wire Note carries none and the
//     comment module that would persist one drops the note when its root
//     is absent — together leaving the app's gap detection structurally
//     blind to the hole the pump just displayed. That blindness is
//     reported as a finding, not silently measured past: see
//     withThreadRefs' own comment.

// simIngest is the persona's single delivery path into its engine: the
// pump's raw subscription events and the backfill sink's fetched notes
// both arrive here, so the dedup is one map and the delivery cache one
// store no matter which path carried the note.
type simIngest struct {
	eng *engine.Engine
	// cache is the sim's stand-in for the app's netNotes: every note this
	// node delivered, retained whole (FIFO, bounded — sim runs are hours
	// long and unbounded retention would pay for a fidelity feature the
	// fake wire never had). The backfill reads it as part of its
	// ContentSource, which is also what makes a wire-observed comment with
	// a missing parent gap-detectable at all: the module refused the row,
	// but the note is held here, and DetectGaps sees its dangling ref.
	cache *network.NoteStore

	mu   sync.Mutex
	seen map[string]struct{}
}

// simIngestSeenBound is the FFI pump's dedup-map bound, kept verbatim: a
// re-seen note after a reset re-delivers harmlessly (module ingest is
// idempotent by content-derived ids).
const simIngestSeenBound = 4096

// simIngestCacheBound bounds the delivery cache. Equal to the dedup bound
// by the same reasoning the dedup bound has: it only needs to cover the
// run's recent working set, and both reset paths are loss-tolerant.
const simIngestCacheBound = 4096

func newSimIngest(eng *engine.Engine) *simIngest {
	return &simIngest{
		eng:   eng,
		cache: network.NewNoteStore(simIngestCacheBound),
		seen:  make(map[string]struct{}, 256),
	}
}

// deliver is the pump path: dedup, retain, dispatch.
func (s *simIngest) deliver(n network.Note) {
	if n.ID != "" {
		s.mu.Lock()
		_, dup := s.seen[n.ID]
		if !dup {
			s.seen[n.ID] = struct{}{}
			if len(s.seen) > simIngestSeenBound {
				s.seen = make(map[string]struct{}, 256)
			}
		}
		s.mu.Unlock()
		if dup {
			return
		}
	}
	s.force(withThreadRefs(n))
}

// withThreadRefs derives ReplyTo for a wire Note that lacks one, from the
// event's own e/E/p tags, walked exactly as comment.ingestComment walks
// them (uppercase E = root, lowercase e = parent, last occurrence wins per
// NIP-22's multi-context allowance).
//
// The derivation exists because of an engine invariant with two edges:
// NoteFromEvent never reads e tags — ReplyTo is only ever set by the
// modules, on notes they persist (post.go's editions test pins that
// invariant) — and comment ingest DROPS a comment whose root is not local
// rather than storing it unresolved. So on the app's own netNotes cache, a
// comment that arrived under a missing parent leaves no held note with a
// reference in it: DetectGaps' dangling-ref layer never sees the exact
// hole the pump just showed the node, and the shape never self-heals. The
// sim's cache is where gap detection reads the hole, so the cache carries
// the reference the module would have stored had its root been present —
// and the drop-without-a-trace behavior itself stands reported as a
// finding rather than silently inherited by the runs.
//
// Notes that already carry a ReplyTo (sink-put notes from the repository
// bridge, locally-authored content) are passed through untouched; other
// kinds' tag shapes are not guessed at — kind 1111 is the shape the gate
// scenario measures. Kinds that reference a post without a ReplyTo-shaped
// derivation (ratings' "e" tag and friends) do not need one: the sink's
// replay matches raw tag values directly, see referencesNote.
func withThreadRefs(n network.Note) network.Note {
	if n.ReplyTo != nil || n.Kind != 1111 || len(n.Raw) == 0 {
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
	if rootID == "" || parentID == "" {
		return n // the ingest would drop it as malformed too
	}
	n.ReplyTo = &network.NoteRef{ID: parentID, Root: rootID, Author: parentAuthor}
	return n
}

// force skips the dedup — it is the re-delivery path (a sink Put for a
// freshly fetched note, or a replay of a note the modules refused once),
// where being unseen is exactly the point. Engine ingest is idempotent by
// content-derived id, so a genuinely duplicate force costs one no-op
// insert attempt.
func (s *simIngest) force(n network.Note) {
	if os.Getenv("HYFSIM_INGEST_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "hyfsim-ingest-trace: force kind=%d id=%.8s\n", n.Kind, n.ID)
	}
	s.cache.Put(n)
	var evt nostr.Event
	if err := json.Unmarshal(n.Raw, &evt); err != nil {
		return // not a signed event this engine could dispatch
	}
	s.eng.DeliverEvent(&evt)
}

// simSink is the backfill's NoteSink: cache-and-deliver, then replay the
// notes that were waiting on this one. DeliverEvent dispatches module
// handlers synchronously, so the put-before-replay order is the engine
// actually seeing the parent row before the child event.
type simSink struct{ ingest *simIngest }

func (s *simSink) Put(n network.Note) {
	if n.ID == "" {
		return
	}
	if os.Getenv("HYFSIM_INGEST_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "hyfsim-ingest-trace: sink.Put kind=%d id=%.8s\n", n.Kind, n.ID)
	}
	s.ingest.force(n)
	for _, m := range s.ingest.cache.Snapshot() {
		if m.ID != n.ID && referencesNote(m, n.ID) {
			s.ingest.force(m)
		}
	}
}

// referencesNote reports whether a cached note names the given note id —
// through the derived ReplyTo (comments, which the modules would have
// persisted with a parent ref) or through any tag value in the raw event
// that equals it. The tag scan is a 64-hex-char substring test, not a
// parse: a false positive needs an accidental 64-hex collision, and the
// cost of a miss is what replay exists for. Matching raw tags instead of
// only ReplyTo is what carries RATINGS (kind 8801, target post in the "e"
// tag) and every other post-referencing kind into the replay: the FK-
// dropped rating is exactly radek's other half, and the app's pump
// re-feeds it from persisted since-marks once the parent post exists —
// the sim's live-tail pump cannot re-query, so the cache replay stands in
// for that re-feed with no kind list to maintain. Engine ingest is
// idempotent by content-derived id, so re-forcing an already-stored
// rating is a no-op insert attempt.
func referencesNote(m network.Note, id string) bool {
	if m.ReplyTo != nil && (m.ReplyTo.ID == id || m.ReplyTo.Root == id) {
		return true
	}
	return len(m.Raw) > 0 && strings.Contains(string(m.Raw), id)
}

// simCatchup bundles one persona's backfill machinery for the persona's
// stop sequence.
type simCatchup struct {
	backfill  *network.Backfill
	fulfiller *network.Fulfiller
	sub       *network.Subscriber
}

// standSimCatchup mirrors startBackfill's composition for one relay-mode
// persona: the merged source, the Backfill over the stack's conn/queue,
// the Fulfiller (nil trust oracle — serve everyone, the app's own choice),
// and the Subscriber standing on the coordination kinds that feeds both.
// The app's contribution-ledger and name/d-tag searcher hooks are
// deliberately not stood: hyfsim has no contribution_ledger reader and no
// name-search scenario, and the protocol's degrade for an unwired searcher
// is the documented "answers nothing of that shape", not a failure.
//
// The sweep cadence is the one sim-compressed clock here (Config.
// BackfillSweep, default the app's 2 minutes): scripted gates run sweeps
// in seconds; LLM relay runs keep the app's cadence untouched.
//
// The signer is the persona's own device identity, exactly as the app
// passes id.Signer into its startBackfill: coordination events are nostr
// events, and the WSS publish path refuses unsigned ones — without a
// signer this node's fetches never leave the process and its answers
// never reach a requester.
func standSimCatchup(ingest *simIngest, stack *relayStack, store repository.Store, self string, signer network.SignerOfEvents, cfg *Config) (*simCatchup, error) {
	source := network.NewMultiSource(repobridge.New(store), ingest.cache)
	selfContact := social.Contact{Node: social.NewNode(self, "")}

	b := network.NewBackfill(stack.conn, source, &simSink{ingest: ingest}, selfContact, stack.queue)
	b.Signer = signer
	if cfg.BackfillSweep > 0 {
		b.SweepInterval = cfg.BackfillSweep
	}
	if err := b.Start(); err != nil {
		return nil, fmt.Errorf("hyfsim: persona %s: start backfill: %w", self[:8], err)
	}

	ful := network.NewFulfiller(stack.conn, source, selfContact, nil, 0)
	ful.Signer = signer
	if err := ful.Start(); err != nil {
		_ = b.Stop()
		return nil, fmt.Errorf("hyfsim: persona %s: start fulfiller: %w", self[:8], err)
	}

	sub := network.NewSubscriber(stack.conn)
	sub.SetFulfiller(ful)
	sub.SetRequester(b)
	// The coordination subscription is kinds-only by design (the app's own
	// filter, Since included by its absence): it plans the fallback set —
	// this persona's pinned home — so fetches and their answers ride the
	// hub the persona lives on, which is exactly the pull path the gate
	// scenario drives. A failed dial is the app's logged-degrade, not a
	// persona boot failure: this node simply answers no peer requests (and
	// its own Layer-2 fetches go unserved) until the next boot, which the
	// run's error log records.
	if _, err := sub.Subscribe(network.Filter{Kinds: network.CoordinationKinds()}); err != nil {
		fmt.Fprintf(os.Stderr, "hyfsim: persona %s: wantlist responder not started (%v) — answers no peer requests this session\n", self[:8], err)
	}
	if err := sub.Start(); err != nil {
		_ = sub.Stop()
		_ = ful.Stop()
		_ = b.Stop()
		return nil, fmt.Errorf("hyfsim: persona %s: start wantlist subscriber: %w", self[:8], err)
	}
	return &simCatchup{backfill: b, fulfiller: ful, sub: sub}, nil
}

// stop tears the machinery down in start-reverse order: no new requests
// fed, no new answers offered, no new sweeps — then the sweep loop itself.
func (c *simCatchup) stop() {
	_ = c.sub.Stop()
	_ = c.fulfiller.Stop()
	_ = c.backfill.Stop()
}
