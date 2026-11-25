package main

// The ingestion pump's watermarks: how a node knows where it stopped reading.
//
// The pump's REQs carried one cutoff since they were introduced — `now` minus a
// minute, to cover clock skew and the dial gap without asking a relay for its
// stored history. That one minute is correct for the case it was written for
// (start the app, tail the present) and wrong for every other way a subscription
// can come back: the same pump re-stands on a pin change, a follow change, or a
// convergence gain (replanNetPump), and the whole process comes back after a
// restart, a crash, or a browser tab the OS reclaimed. Each of those stood a
// subscription that asked for the last minute of a world it had been absent from
// for as long as it had been gone, so everything in between was simply not in
// this node's view — including direct messages, whose only push path is this
// pump. The ticket that scoped this counted the window as sixty seconds; the
// honest number was "the length of the absence".
//
// So each stream remembers the newest event it actually delivered, and asks from
// there on its next stand. Two details make that safe rather than dangerous:
//
//   - The one-minute overlap survives. The cutoff is the OLDER of the watermark
//     and "a minute ago", so a node that was current a second ago still asks for
//     the skew window it always did, and a node returning after a week asks for
//     the week. Duplicates from the overlap cost nothing: the pump dedups by note
//     id before delivering.
//   - The look-back is capped (network.DefaultSubscriptionCatchUpCap, seven days
//     from the moment of the stand, the same constant the network layer re-stands
//     with so the two cannot drift). Past a week, "catch me up" has stopped being
//     a subscription's job: the pull path (want-list broadcast, backfill, ADR
//     0015) owns gaps that wide, and the app's standing-stream rule — never ask a
//     relay for its database — holds at the reconnect as firmly as at the first
//     stand.
//
// The discovery sub is deliberately not watermarked. It is a bounded sample of the
// global kind:1 firehose kept precisely because a cold graph is not silence; its
// ring holds the newest discoveryRingSize notes, so replaying a week of strangers'
// posts into it on return would spend the whole ring on stale samples and reproduce
// the volume the authors filter exists to prevent. It keeps the plain one-minute
// tail.
//
// Persistence is the `settings` kv, one row per stream. That table is the store's
// only string-keyed value slot and this is a host-side bookkeeping value of exactly
// the kind its schema comment names, so no new table is invented for two integers;
// writes are throttled (pumpWatermarkWriteEvery) because a note arrives far more
// often than a durable checkpoint needs to be written, and a failed write logs and
// carries on — the worst case is resuming from an older watermark, which is the
// case the overlap and the dedup already handle.

import (
	"context"
	"log"
	"strconv"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

const (
	// pumpStandOverlap is the look-back every pump stand keeps, watermark or not:
	// clock skew between this node and the relay, plus the gap while the REQ is
	// still being dialled. It is the original cutoff, unchanged, now serving as
	// the floor of the window rather than the whole of it.
	pumpStandOverlap = time.Minute

	// pumpWatermarkWriteEvery bounds how often a stream's checkpoint reaches the
	// store during a busy tail. The in-memory watermark moves with every delivered
	// note; the row exists so a restart does not lose it.
	pumpWatermarkWriteEvery = 5 * time.Second

	// pumpWatermarkKey is the settings key prefix; the stream name is appended, so
	// the two streams keep two rows and neither can advance the other's cursor.
	pumpWatermarkKey = "pump_watermark_"
)

// pumpWatermarks is one stream's memory of where it read to. The zero value and a
// nil pointer are both usable: they behave as "no memory", which is the
// pre-watermark behaviour (the plain overlap), so a caller that has nothing to
// persist — a harness with no store — passes nil rather than opting out of the
// pump.
type pumpWatermarks struct {
	stream string
	store  *sqlstore.SQLStore

	// overlap and catchUpCap are test seams: zero means the production values.
	overlap    time.Duration
	catchUpCap time.Duration

	mu        sync.Mutex
	loaded    bool
	readTo    time.Time // newest event delivered on this stream
	flushed   time.Time // newest event written to the row
	lastFlush time.Time
}

func newPumpWatermarks(store *sqlstore.SQLStore, stream string) *pumpWatermarks {
	return &pumpWatermarks{store: store, stream: stream}
}

// since is the cutoff this stream asks for on its next stand: the older of its
// watermark and the ordinary overlap window, no further back than the catch-up cap.
func (w *pumpWatermarks) since(now time.Time) time.Time {
	overlap, budget := pumpStandOverlap, network.DefaultSubscriptionCatchUpCap
	if w == nil {
		return now.Add(-overlap)
	}
	if w.overlap > 0 {
		overlap = w.overlap
	}
	if w.catchUpCap != 0 {
		budget = w.catchUpCap
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	w.loadLocked()

	since := now.Add(-overlap)
	// The zero watermark means "this stream has read nothing yet", and must be
	// treated as silence rather than as a time: the zero time is Before every
	// instant there is, so comparing against it unguarded would have every first
	// run of a fresh install — the most-travelled path this code has — ask each
	// relay for the full catch-up week instead of the ordinary minute. That is the
	// "a relay streams its whole database at app start" regression the pump's
	// since-cutoff exists to prevent, arriving through the fix rather than the old
	// bug.
	if !w.readTo.IsZero() && w.readTo.Before(since) {
		since = w.readTo
	}
	if budget > 0 {
		if floor := now.Add(-budget); since.Before(floor) {
			since = floor
		}
	}
	return since
}

// record notes that an event was delivered, moving the stream forward. Events
// arriving out of order (the pump's subs overlap, and relays answer per REQ rather
// than per stream) never move it back: the watermark is "the newest thing seen",
// and reading a little twice is cheap while missing something is not.
func (w *pumpWatermarks) record(at time.Time) {
	if w == nil || at.IsZero() {
		return
	}
	w.mu.Lock()
	w.loadLocked()
	if !at.After(w.readTo) {
		w.mu.Unlock()
		return
	}
	w.readTo = at
	throttled := w.store != nil && time.Since(w.lastFlush) >= pumpWatermarkWriteEvery
	w.mu.Unlock()

	if throttled {
		w.flush()
	}
}

// flush writes the watermark to the store if it has moved. Best-effort by
// construction: a node that cannot write its checkpoint still ingests, and resumes
// next time from the last one it managed to save.
func (w *pumpWatermarks) flush() {
	if w == nil || w.store == nil {
		return
	}
	w.mu.Lock()
	pending := w.readTo
	if pending.IsZero() || pending.Equal(w.flushed) {
		w.mu.Unlock()
		return
	}
	w.mu.Unlock()

	if err := w.store.Settings().Save(context.Background(), pumpWatermarkKey+w.stream, strconv.FormatInt(pending.Unix(), 10)); err != nil {
		log.Printf("Pump watermark %s not saved: %v\n", w.stream, err)
		return
	}

	w.mu.Lock()
	w.flushed, w.lastFlush = pending, time.Now()
	w.mu.Unlock()
}

// loadLocked reads the row once per stream per process. Called with mu held.
func (w *pumpWatermarks) loadLocked() {
	if w.loaded {
		return
	}
	w.loaded = true
	if w.store == nil {
		return
	}
	raw, err := w.store.Settings().Get(context.Background(), pumpWatermarkKey+w.stream)
	if err != nil || raw == "" {
		// No row (never ran, or the store was wiped) or an unreadable one: both
		// mean "no memory", which is the safe direction — the first stand behaves
		// the way this pump always behaved.
		return
	}
	secs, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		log.Printf("Pump watermark %s unreadable (%q), starting without it\n", w.stream, raw)
		return
	}
	w.readTo = time.Unix(secs, 0)
	w.flushed = w.readTo
}

// pumpWatermarkSet is the pump's watermarked streams. The discovery sub is absent
// on purpose; see the comment at the top of this file.
type pumpWatermarkSet struct {
	postsStream   *pumpWatermarks
	controlStream *pumpWatermarks
	tagsStream    *pumpWatermarks
	// noticesStream is the notice reception leg's cursor (post-notice
	// forwarding ticket 07): a distinct wire filter with its own
	// since-cutoff, so it carries its own stream the same reason the
	// tags REQ does.
	noticesStream *pumpWatermarks
}

func newPumpWatermarkSet(store *sqlstore.SQLStore) *pumpWatermarkSet {
	return &pumpWatermarkSet{
		postsStream:   newPumpWatermarks(store, "posts"),
		controlStream: newPumpWatermarks(store, "control"),
		// The tags-scoped REQ's own cursor (network-pooling ticket 11's
		// consumer): a third stream, because the tags REQ is a distinct
		// wire filter with its own since-cutoff — sharing the posts
		// stream would let one sub's progress mask the other's.
		tagsStream: newPumpWatermarks(store, "tags"),
		// The notice REQ's own cursor, same rule as the tags stream.
		noticesStream: newPumpWatermarks(store, "notices"),
	}
}

// posts is the authors-scoped sub's cursor; nil-safe like the streams themselves.
func (s *pumpWatermarkSet) posts() *pumpWatermarks {
	if s == nil {
		return nil
	}
	return s.postsStream
}

// tags is the tags-scoped REQ's cursor (network-pooling ticket 11's
// consumer): strangers' tagged posts on the relays where the tags live.
// nil-safe like the streams themselves.
func (s *pumpWatermarkSet) tags() *pumpWatermarks {
	if s == nil {
		return nil
	}
	return s.tagsStream
}

// control is the graph-scoped control sub's cursor: the one that carries replies,
// ratings, labels, wiki revisions and gift-wrapped DMs, and therefore the one whose
// absence a returning user notices most.
func (s *pumpWatermarkSet) control() *pumpWatermarks {
	if s == nil {
		return nil
	}
	return s.controlStream
}

// notices is the notice reception leg's cursor (post-notice forwarding
// ticket 07): claimants' replaceable-latest post notices. nil-safe like
// the streams themselves.
func (s *pumpWatermarkSet) notices() *pumpWatermarks {
	if s == nil {
		return nil
	}
	return s.noticesStream
}

// flush checkpoints every stream — the pump's stop path calls it, so a clean
// shutdown never loses the last few seconds of progress to the write throttle.
// (The tags stream rode unflushed until the notice leg's addition made the
// omission visible; both were the same intent, "checkpoint what the reader
// progressed", so both flush now.)
func (s *pumpWatermarkSet) flush() {
	if s == nil {
		return
	}
	s.postsStream.flush()
	s.controlStream.flush()
	s.tagsStream.flush()
	s.noticesStream.flush()
}
