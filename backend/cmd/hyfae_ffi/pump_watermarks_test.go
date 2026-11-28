package main

// Tests for the ingestion pump's watermarks (pump_watermarks.go): the ticket's
// wording is "an event delivered at T moves the next stand's Since to T, and the
// catch-up cap is honoured". The unit tests below pin the shape of the window;
// TestStartEventPump_ResumesEachStreamFromWhatItReadTo is the same claim through
// a real pump and a real store, which is what proves the cursor is recorded on
// delivery and that it actually reaches the wire.

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// ─── the window each stand asks for ──────────────────────────────────────────

// No memory, no change: a first-ever run — and every call site that has no store
// to persist to — asks for exactly the window this pump asked for before
// watermarks existed. The nil cases matter because the FFI passes nil marks to
// several harnesses, and because a node whose row is missing must behave like a
// first run rather than like a broken one.
func TestPumpWatermark_WithoutMemoryItAsksTheOrdinaryOverlap(t *testing.T) {
	now := time.Now()
	want := now.Add(-pumpStandOverlap)

	if got := (*pumpWatermarks)(nil).since(now); !got.Equal(want) {
		t.Errorf("nil stream: since = %v, want %v", got, want)
	}
	if got := (&pumpWatermarks{}).since(now); !got.Equal(want) {
		t.Errorf("fresh stream: since = %v, want %v", got, want)
	}
	if got := (*pumpWatermarkSet)(nil).posts().since(now); !got.Equal(want) {
		t.Errorf("nil set: since = %v, want %v", got, want)
	}
	if got := newPumpWatermarkSet(nil).control().since(now); !got.Equal(want) {
		t.Errorf("set with no store: since = %v, want %v", got, want)
	}
}

// The property the fixed sixty-second window could not give: a stream that read up
// to T asks from T on its next stand, so a replan or a restart covers the whole
// absence rather than the last minute of it.
func TestPumpWatermark_ADeliveredEventMovesTheNextStandBackToIt(t *testing.T) {
	now := time.Now()
	readTo := now.Add(-10 * time.Minute)

	w := &pumpWatermarks{}
	w.record(readTo)
	if got := w.since(now); !got.Equal(readTo) {
		t.Errorf("since = %v, want the watermark %v", got, readTo)
	}

	// Out of order (the subs' windows overlap, and relays answer per REQ rather
	// than per stream): an older note must not drag the cursor back, or everything
	// already read would be asked for again on every restart, forever.
	w.record(readTo.Add(-time.Hour))
	if got := w.since(now); !got.Equal(readTo) {
		t.Errorf("since after an older event = %v, want it to stay at %v", got, readTo)
	}

	// And a note stamped ahead of us — clock skew, or a relay answering with a
	// future event — must not push the cutoff into the future either, which would
	// ask for nothing at all and lose the present.
	w.record(now.Add(time.Hour))
	if got := w.since(now); !got.Equal(now.Add(-pumpStandOverlap)) {
		t.Errorf("since after a future event = %v, want the overlap window %v", got, now.Add(-pumpStandOverlap))
	}
}

// And the bound on it: past the cap, "catch me up" has stopped being a
// subscription's job — the pull path owns gaps that wide — so the window is
// measured from the moment of the stand, not from the moment of the absence.
func TestPumpWatermark_TheCatchUpCapBoundsHowFarBackItAsks(t *testing.T) {
	now := time.Now()
	w := &pumpWatermarks{catchUpCap: time.Hour}
	w.record(now.Add(-30 * 24 * time.Hour))

	if got, floor := w.since(now), now.Add(-time.Hour); !got.Equal(floor) {
		t.Errorf("since = %v, want it floored at the cap (%v)", got, floor)
	}

	// The production cap is the network layer's own constant, so the two layers
	// cannot drift: the re-stand below and the pump stand above agree on how far
	// back a standing subscription may ask at all.
	prod := &pumpWatermarks{}
	prod.record(now.Add(-30 * 24 * time.Hour))
	if got, floor := prod.since(now), now.Add(-network.DefaultSubscriptionCatchUpCap); !got.Equal(floor) {
		t.Errorf("default cap: since = %v, want %v", got, floor)
	}
}

// The overlap is a floor, not the whole window: a stream that was current a second
// ago still asks for the skew window, and one that read an hour ago asks for the
// hour. Both properties come from one `older of` — this pins that neither one eats
// the other.
func TestPumpWatermark_TheOverlapSurvivesAsTheFloor(t *testing.T) {
	now := time.Now()
	w := &pumpWatermarks{}
	w.record(now.Add(-time.Second))

	if got := w.since(now); !got.Equal(now.Add(-pumpStandOverlap)) {
		t.Errorf("since = %v, want the overlap window %v rather than the one-second watermark",
			got, now.Add(-pumpStandOverlap))
	}

	// A separate stream, because the watermark only ever moves forwards: recording
	// an hour-old event after a one-second-old one is correctly ignored, and this
	// half wants the hour-old event to be the newest thing the stream saw.
	older := &pumpWatermarks{}
	older.record(now.Add(-time.Hour))
	if got := older.since(now); !got.Equal(now.Add(-time.Hour)) {
		t.Errorf("since = %v, want the watermark, not the fixed window", got)
	}
}

// ─── the persisted checkpoint ────────────────────────────────────────────────

// Two streams, two cursors: the control sub's absence is what a returning user
// notices (replies, ratings, labels, wiki revisions, gift-wrapped DMs), so it must
// neither advance nor be advanced by the posts cursor.
func TestPumpWatermark_EachStreamKeepsItsOwnCursor(t *testing.T) {
	store := newWatermarkStore(t)
	now := time.Now()
	postsAt := now.Add(-20 * time.Minute)

	set := newPumpWatermarkSet(store)
	set.posts().record(postsAt)
	set.flush()

	if got := set.posts().since(now); !got.Equal(postsAt) {
		t.Errorf("posts since = %v, want %v", got, postsAt)
	}
	if got := set.control().since(now); !got.Equal(now.Add(-pumpStandOverlap)) {
		t.Errorf("control since = %v, want the untouched overlap window", got)
	}
	assertNoCheckpoint(t, store, "control")
}

// The restart case, which is the one a process actually hits: the checkpoint has to
// come back from the store, because after a crash, a phone's killed app, or a
// browser tab the OS reclaimed, there is no in-memory watermark to resume from.
func TestPumpWatermark_TheCheckpointSurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hyfae_v3.db")
	first, err := sqlstore.NewStore(path)
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	readTo := time.Now().Add(-3 * time.Hour)

	newPumpWatermarks(first, "control").record(readTo)
	first.Close() // no explicit flush: the first checkpoint of a stream is written at once

	second, err := sqlstore.NewStore(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() { second.Close() })

	resumed := newPumpWatermarks(second, "control")
	if got, want := resumed.since(time.Now()), time.Unix(readTo.Unix(), 0); !got.Equal(want) {
		t.Errorf("since after a restart = %v, want the checkpoint %v", got, want)
	}

	// The row is a unix second, because that is the unit the wire carries; a
	// nanosecond-precise cursor would be precision nothing downstream can use.
	assertCheckpoint(t, second, "control", readTo)
}

// A checkpoint nobody can read is a reason to start fresh, not a reason to stop: a
// row written by a different version, or damaged, must degrade to the ordinary
// overlap rather than to a subscription asking for the wrong window.
func TestPumpWatermark_AnUnreadableCheckpointIsIgnored(t *testing.T) {
	store := newWatermarkStore(t)
	if err := store.Settings().Save(context.Background(), pumpWatermarkKey+"posts", "yesterday, i think"); err != nil {
		t.Fatalf("settings save: %v", err)
	}

	now := time.Now()
	if got := newPumpWatermarks(store, "posts").since(now); !got.Equal(now.Add(-pumpStandOverlap)) {
		t.Errorf("since = %v, want the first-run window despite the unreadable row", got)
	}
}

// The write throttle: a note arrives far more often than a durable checkpoint is
// worth. The in-memory cursor moves every time (that is what the next stand reads);
// the row follows on flush, and an explicit flush always writes — so a clean
// shutdown cannot lose the last seconds to the throttle, and a store that fails
// costs a stale resume rather than a stopped pump.
func TestPumpWatermark_WritesAreThrottledAndFlushAlwaysCatchesUp(t *testing.T) {
	store := newWatermarkStore(t)
	now := time.Now()
	first, secondTS := now.Add(-time.Hour), now.Add(-59*time.Minute)

	w := newPumpWatermarks(store, "posts")
	w.record(first) // the first checkpoint of a stream is written at once
	assertCheckpoint(t, store, "posts", first)

	w.record(secondTS) // inside the throttle window: memory moves, the row waits
	assertCheckpoint(t, store, "posts", first)
	if got := w.since(now); !got.Equal(secondTS) {
		t.Errorf("since = %v, want the in-memory cursor %v", got, secondTS)
	}

	w.flush()
	assertCheckpoint(t, store, "posts", secondTS)

	// Flushing again writes nothing new — the row already says this — which is what
	// keeps a stop path that runs twice from touching the store twice.
	w.flush()
	assertCheckpoint(t, store, "posts", secondTS)
}

// A stream with nothing to persist is still a stream: the FFI passes nil marks where
// a harness has no store, and the nil set must answer a cutoff and survive flush.
func TestPumpWatermark_NilStreamsAreInert(t *testing.T) {
	var set *pumpWatermarkSet
	set.flush() // must not panic
	set.posts().record(time.Now())
	set.control().flush()
	if got := set.posts().since(time.Now()); got.IsZero() {
		t.Error("a nil set's stream must still answer a cutoff, not the zero time")
	}
}

// ─── the same claim through a standing pump ──────────────────────────────────

// markingFeedConn hands every Subscribe its own feed and remembers the filter it was
// given, so a test can push at one specific leg and read back what the next stand
// asked for. fakeFeedConn can do neither: it shares one channel across all the
// pump's subscriptions — deliberately, since that is how the dedup tests deliver one
// note twice — which leaves a test unable to say which stream an event arrived on.
type markingFeedConn struct {
	mu    sync.Mutex
	stood []feedLeg
}

// feedLeg is one stood REQ: the stream to push at, and the filter it was stood with.
type feedLeg struct {
	feed   chan network.Note
	filter network.Filter
}

func (c *markingFeedConn) Endpoint() network.Endpoint { return network.Endpoint{} }
func (c *markingFeedConn) Healthy() bool              { return true }
func (c *markingFeedConn) Publish(network.Note) error { return nil }
func (c *markingFeedConn) Query(network.Filter) ([]network.Note, error) {
	return nil, nil
}
func (c *markingFeedConn) Close() error { return nil }

func (c *markingFeedConn) Subscribe(f network.Filter) (<-chan network.Note, func(), error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	feed := make(chan network.Note, 8)
	c.stood = append(c.stood, feedLeg{feed: feed, filter: f})
	return feed, func() {}, nil
}

// legs is every REQ stood so far, oldest first — the pump stands the author-scoped
// posts sub before the control sub, so after one restart legs[2] and legs[3] are the
// second stand's posts and control legs.
func (c *markingFeedConn) legs() []feedLeg {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]feedLeg(nil), c.stood...)
}

// isPosts is how a leg is told apart: the posts REQ is the only one the pump stands
// with an authors set (the control REQ stays kinds-only by ADR 0036's argument, and
// the discovery sub is not stood at all in this test).
func (l feedLeg) isPosts() bool { return len(l.filter.Authors) > 0 }

type markingDialer struct{ conn *markingFeedConn }

func (markingDialer) Transport() network.Transport { return network.TransportWSS }
func (d markingDialer) Dial(network.Address) (network.Conn, error) {
	return d.conn, nil
}

// The ticket's watermark test, end to end: stand the pump, deliver one event at T,
// tear the pump down, stand it again from the persisted checkpoint — and see the next
// posts REQ ask from T while the stream that saw nothing keeps the ordinary
// one-minute window.
//
// The second stand deliberately builds a fresh pumpWatermarkSet over the same store,
// because that is what a restart does: it makes the assertion travel the whole path
// — recorded on delivery, written to the settings row, read back, put on the wire —
// rather than only the in-memory half of it.
func TestStartEventPump_ResumesEachStreamFromWhatItReadTo(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	authorID, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	store := newWatermarkStore(t)
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	// The followed author publishes from one known relay, so both REQs plan onto it
	// — the posts sub through its authors, the graph-scoped control sub through the
	// same coverage set (ADR 0036) — which keeps each stand at exactly one leg per
	// subscription instead of five bootstrap fallbacks whose order a test could not
	// name.
	view.SetRelayList(authorID.Signer.Pubkey(), []network.Relay{{
		ID:        "author-r",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://author.test"}},
		Type:      network.RelayOutbox,
	}})

	graph := social.NewFollowGraph()
	graph.Follow(id.Signer.Pubkey(), authorID.Signer.Pubkey())

	conn := &markingFeedConn{}
	// The graph goes into the Rendezvous as well, exactly as InitEngine wires it:
	// the control REQ's GraphScoped plan reads the follow graph from the planner,
	// not from the pump, so a manager built without it would silently widen this
	// test back to the bootstrap fallback and five legs whose order means nothing.
	mgr := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), graph), view)
	mgr.RegisterDialer(markingDialer{conn: conn})

	e, err := engine.New(map[string]module.ModuleInfo{
		"post": (&post.Post{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(&enginetest.FakeNetwork{}),
		engine.WithStore(store),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	// Kind 1 goes to the posts sub, kind 30007 (an attached check) to the control
	// sub: two streams, so the test can show one resuming from its own cursor while
	// the other keeps the plain window.
	kinds := []int{1, 30007}

	pumpDone := make(chan struct{})
	stop, _ := startEventPump(mgr, e, kinds, id.Signer.Pubkey(), graph, pumpDone, discoverySink{}, newPumpWatermarkSet(store), nil, nil, nil, nil, store)
	t.Cleanup(func() { stop(); <-pumpDone })

	first := conn.legs()
	if len(first) != 2 {
		t.Fatalf("the pump stood %d subscriptions, want 2 (posts + control, discovery off)", len(first))
	}
	for _, l := range first {
		if age := time.Since(l.filter.Since); age < 10*time.Second || age > 5*time.Minute {
			t.Fatalf("first stand asked since = %v (%v old), want the ordinary window: a watermark must not be invented before anything is read",
				l.filter.Since, age)
		}
	}

	// An event from ten minutes ago — comfortably outside the overlap window, so
	// only a watermark can produce it as the next cutoff. Second-aligned, because
	// that is the unit both the wire and the settings row carry.
	readTo := time.Now().Add(-10 * time.Minute).Truncate(time.Second)
	note := watermarkNote(t, authorID, 1, readTo)
	var postsFeed chan network.Note
	for _, l := range first {
		if l.isPosts() {
			postsFeed = l.feed
		}
	}
	if postsFeed == nil {
		t.Fatal("the pump stood no author-scoped posts sub")
	}
	postsFeed <- note

	// Delivery, not receipt: the cursor moves only past events the engine actually
	// saw, so the note landing in the post store is the signal that it was recorded.
	pollFor(t, func() bool {
		rows, err := store.Notes().ListByAuthor(context.Background(), authorID.Signer.Pubkey())
		return err == nil && len(rows) == 1 && rows[0].ID == note.ID
	}, "the watermark note to be delivered")

	stop()
	<-pumpDone
	assertCheckpoint(t, store, "posts", readTo)

	secondDone := make(chan struct{})
	stop2, _ := startEventPump(mgr, e, kinds, id.Signer.Pubkey(), graph, secondDone, discoverySink{}, newPumpWatermarkSet(store), nil, nil, nil, nil, store)
	t.Cleanup(func() { stop2(); <-secondDone })

	second := conn.legs()
	if len(second) != 4 {
		t.Fatalf("after the restart the pump has stood %d subscriptions in total, want 4", len(second))
	}
	resumed, control := second[2], second[3]
	if !resumed.isPosts() || control.isPosts() {
		t.Fatalf("the second stand's legs are not posts-then-control: %v / %v", resumed.filter, control.filter)
	}
	if got := resumed.filter.Since; !got.Equal(readTo) {
		t.Errorf("the restarted posts sub asks since = %v, want the last delivered event %v", got, readTo)
	}
	// The control stream delivered nothing, so it must not have inherited the posts
	// cursor: the ordinary window, not ten minutes back and not a week.
	if age := time.Since(control.filter.Since); age < 10*time.Second || age > 5*time.Minute {
		t.Errorf("the control sub, which saw nothing, asks since = %v (%v old), want the ordinary one-minute overlap",
			control.filter.Since, age)
	}
}

// ─── fixtures ────────────────────────────────────────────────────────────────

func newWatermarkStore(t *testing.T) *sqlstore.SQLStore {
	t.Helper()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

// checkpointOf reads a stream's row, reporting "" for a stream that never wrote
// one: the store answers an error for a missing key, and the pump treats that
// exactly the same way (no row is no memory), so the test reads it the same way
// too rather than inventing a second notion of "absent".
func checkpointOf(t *testing.T, store *sqlstore.SQLStore, stream string) string {
	t.Helper()
	raw, err := store.Settings().Get(context.Background(), pumpWatermarkKey+stream)
	if err != nil {
		return ""
	}
	return raw
}

func assertCheckpoint(t *testing.T, store *sqlstore.SQLStore, stream string, at time.Time) {
	t.Helper()
	if want := strconv.FormatInt(at.Unix(), 10); checkpointOf(t, store, stream) != want {
		t.Errorf("checkpoint %s = %q, want %q", stream, checkpointOf(t, store, stream), want)
	}
}

func assertNoCheckpoint(t *testing.T, store *sqlstore.SQLStore, stream string) {
	t.Helper()
	if got := checkpointOf(t, store, stream); got != "" {
		t.Errorf("checkpoint %s = %q, want no row at all", stream, got)
	}
}

// watermarkNote is signedNote with a chosen timestamp and the Timestamp field
// populated: the shape a relay actually hands over (NoteFromEvent sets both), and
// the shape the watermark needs, since the reader records n.Timestamp and skips a
// note whose Raw it cannot parse.
func watermarkNote(t *testing.T, id *identity.Identity, kind int, at time.Time) network.Note {
	t.Helper()
	evt := nostr.Event{Kind: kind, Content: "watermarked", CreatedAt: nostr.Timestamp(at.Unix())}
	if err := id.Signer.Sign(&evt); err != nil {
		t.Fatalf("sign: %v", err)
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return network.Note{
		ID:        evt.ID,
		Kind:      kind,
		Raw:       raw,
		Timestamp: time.Unix(int64(evt.CreatedAt), 0),
		Author:    social.Contact{Node: social.NewNode(id.Signer.Pubkey(), "")},
	}
}
