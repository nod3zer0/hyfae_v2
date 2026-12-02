package network

import (
	"golang.org/x/time/rate"

	"sync"
	"time"
)

// retryEntry holds a note awaiting re-delivery.
type retryEntry struct {
	note      Note
	attempts  int       // total delivery attempts so far
	firstTry  time.Time // when the note was first enqueued
	nextRetry time.Time // earliest time for the next attempt
}

// DeliveryQueue is a BackgroundService that retries failed note publications.
//
// Use it as the single outbound publish path instead of calling
// ConnectionManager.Publish directly. Call Enqueue; if the relay is reachable
// the note is sent immediately. If every relay fails, the note is queued and
// retried by Loop with exponential backoff until it either succeeds or the note
// exceeds MaxRetries or MaxAge.
//
//	queue := NewDeliveryQueue(conn)
//	queue.Start()
//	defer queue.Stop()
//
//	queue.Enqueue(note) // fire and forget — retries are transparent
type DeliveryQueue struct {
	// publish is how a note is sent. It is conn.Publish for the ordinary outbound
	// path and conn.Mirror for the amplification path, so both reuse this retry
	// machinery.
	publish func(Note) error
	// pace meters the immediate publishes to BudgetDeliveryPublish's
	// rate; the retry ladder's own cadence covers the failures.
	pace *rate.Limiter

	// MaxRetries caps how many times a note is attempted before being dropped.
	MaxRetries int
	// MaxAge caps how long a note stays in the queue (wall clock from first try).
	MaxAge time.Duration

	mu      sync.Mutex
	pending []retryEntry

	// tick drives the retry loop. Defaults to time.NewTicker(5m); injectable for
	// testing by setting it before calling Start.
	tick     <-chan time.Time
	ticker   *time.Ticker // the handle behind tick, so Stop can release it
	done     chan struct{}
	loopDone chan struct{} // closed by Loop on exit; Stop waits on it
}

// NewDeliveryQueue creates a queue that publishes through conn.
func NewDeliveryQueue(conn *ConnectionManager) *DeliveryQueue {
	return NewDeliveryQueueFunc(conn.Publish)
}

// NewDeliveryQueueFunc creates a queue that sends via an arbitrary publish
// function, letting non-Publish paths (e.g. mirroring) reuse the retry logic.
func NewDeliveryQueueFunc(publish func(Note) error) *DeliveryQueue {
	return &DeliveryQueue{
		pace:       rate.NewLimiter(rate.Limit(BudgetDeliveryPublishPerSecond), BudgetDeliveryPublishBurst),
		publish:    publish,
		MaxRetries: 10,
		MaxAge:     24 * time.Hour,
		done:       make(chan struct{}),
		loopDone:   make(chan struct{}),
	}
}

// Enqueue attempts to publish note immediately via ConnectionManager. If every
// relay fails the note is added to the retry queue — the caller does not need to
// handle transient relay failures.
//
// The immediate attempt runs on the caller's goroutine: the publish path's
// own rule (widenThinTagFeed's fetch, follow's edition publish, the app's
// request timeout) is that a network round trip must never block the
// requester longer than it takes to hand the note off, so Enqueue only
// blocks for the local bookkeeping — the deferred-retry Loop owns
// re-delivery, and an Enqueue whose publish hangs on an unreachable relay
// is the caller's latency budget, not the queue's. Callers that cannot
// afford that latency (an engine op answering a UI request) wrap their
// Enqueue in their own goroutine, exactly like follow.publishEditionAsync.
// DeliveryReceipt reports the immediate attempt's outcome. Accepted means at
// least one publish path accepted the note; queued means the retry queue owns
// it. Neither can mean "fulfilled" or "delivered to peers".
type DeliveryReceipt struct {
	Accepted bool
	Queued   bool
}

// EnqueueWithReceipt is Enqueue with the synchronous outcome needed by
// publication-state ledgers that must not record un-delivered handles.
func (q *DeliveryQueue) EnqueueWithReceipt(note Note) DeliveryReceipt {
	if !q.pace.Allow() {
		now := time.Now()
		q.mu.Lock()
		q.pending = append(q.pending, retryEntry{
			note:      note,
			attempts:  1,
			firstTry:  now,
			nextRetry: now.Add(BudgetDeliveryPublishPacedRetry),
		})
		q.mu.Unlock()
		return DeliveryReceipt{Queued: true}
	}
	if q.publish(note) == nil {
		return DeliveryReceipt{Accepted: true}
	}
	now := time.Now()
	q.mu.Lock()
	q.pending = append(q.pending, retryEntry{
		note:      note,
		attempts:  1,
		firstTry:  now,
		nextRetry: now.Add(retryBackoff(1)),
	})
	q.mu.Unlock()
	return DeliveryReceipt{Queued: true}
}

// Enqueue attempts to publish note immediately via ConnectionManager. If every
// relay fails the note is added to the retry queue — the caller does not need to
// handle transient relay failures.
//
// The immediate attempt runs on the caller's goroutine: the publish path's
// own rule (widenThinTagFeed's fetch, follow's edition publish, the app's
// request timeout) is that a network round trip must never block the
// requester longer than it takes to hand the note off, so Enqueue only
// blocks for the local bookkeeping — the deferred-retry Loop owns
// re-delivery, and an Enqueue whose publish hangs on an unreachable relay
// is the caller's latency budget, not the queue's. Callers that cannot
// afford that latency (an engine op answering a UI request) wrap their
// Enqueue in their own goroutine, exactly like follow.publishEditionAsync.
func (q *DeliveryQueue) Enqueue(note Note) {
	q.EnqueueWithReceipt(note)
}

// Pending returns the number of notes currently awaiting delivery.
func (q *DeliveryQueue) Pending() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.pending)
}

// Start launches Loop in the background. Non-blocking.
func (q *DeliveryQueue) Start() error {
	if q.tick == nil {
		q.ticker = time.NewTicker(BudgetDeliveryQueueTick)
		q.tick = q.ticker.C
	}
	go q.Loop()
	return nil
}

// Loop drains the retry queue on every tick, attempting delivery for notes that
// are due. Runs until Stop is called.
func (q *DeliveryQueue) Loop() {
	defer close(q.loopDone)
	for {
		select {
		case <-q.done:
			return
		case now := <-q.tick:
			q.drainDue(now)
		}
	}
}

// Stop signals Loop to exit and waits for it to actually return: a drainDue
// already in flight when close(done) lands would otherwise keep publishing
// onto a connection pool the caller is concurrently tearing down.
func (q *DeliveryQueue) Stop() error {
	close(q.done)
	<-q.loopDone
	if q.ticker != nil {
		q.ticker.Stop()
	}
	return nil
}

// drainDue processes the pending queue at the given instant. It snapshots the
// queue without holding the lock (Publish can be slow), then merges results back.
func (q *DeliveryQueue) drainDue(now time.Time) {
	q.mu.Lock()
	snapshot := make([]retryEntry, len(q.pending))
	copy(snapshot, q.pending)
	q.pending = q.pending[:0]
	q.mu.Unlock()

	var requeue []retryEntry
	for _, e := range snapshot {
		// Drop if the note has exceeded its lifetime.
		if e.attempts >= q.MaxRetries || now.Sub(e.firstTry) >= q.MaxAge {
			continue
		}
		// Not yet due for another attempt.
		if now.Before(e.nextRetry) {
			requeue = append(requeue, e)
			continue
		}
		// Attempt delivery, metered like Enqueue's immediate attempt:
		// the tick's burst of due notes must not become its own
		// unpaced burst. A denied note waits one paced-retry step.
		if !q.pace.Allow() {
			e.nextRetry = now.Add(BudgetDeliveryPublishPacedRetry)
			requeue = append(requeue, e)
			continue
		}
		if err := q.publish(e.note); err != nil {
			e.attempts++
			e.nextRetry = now.Add(retryBackoff(e.attempts))
			requeue = append(requeue, e)
		}
		// On success the entry is not re-added.
	}

	// Merge processed entries with anything newly enqueued while we worked.
	q.mu.Lock()
	q.pending = append(requeue, q.pending...)
	q.mu.Unlock()
}

// retryBackoff returns the wait before the nth delivery attempt.
//
//	attempt 1 →  5 min
//	attempt 2 → 15 min
//	attempt 3 → 15 min
//	attempt 4 →  1 h
//	attempt 5 →  1 h
//	attempt 6 →  1 h
//	attempt 7+ → 4 h
//
// retryBackoffLadder is the wait before the nth delivery attempt, in
// ascending steps. Package-level so the sim's shrinkForwardingCadences can
// compress it alongside the freshness windows it serves: a first retry 5
// minutes out is safe against the production 30-minute coordination
// freshness windows, but against a shrunk 20s window the note is long
// stale before its first retry ever runs — the queue's at-least-once
// contract collapses to at-most-once for exactly the notes that needed
// the retry.
var retryBackoffLadder = []time.Duration{
	5 * time.Minute,
	15 * time.Minute,
	time.Hour,
	4 * time.Hour,
}

// RetryBackoffLadder returns a copy of the package's current retry ladder
// (the wait before the nth delivery attempt, ascending). Callers that
// temporarily override it — the sim's shrinkForwardingCadences — snapshot
// this and restore it through SetRetryBackoffLadder in their cleanup.
func RetryBackoffLadder() []time.Duration {
	out := make([]time.Duration, len(retryBackoffLadder))
	copy(out, retryBackoffLadder)
	return out
}

// SetRetryBackoffLadder replaces the retry ladder wholesale. The sim's
// cadence shrink uses this to keep the queue's retry contract aligned
// with the shrunk freshness windows; production never calls it.
func SetRetryBackoffLadder(steps ...time.Duration) {
	ladder := make([]time.Duration, len(steps))
	copy(ladder, steps)
	retryBackoffLadder = ladder
}

func retryBackoff(attempts int) time.Duration {
	switch {
	case attempts <= 1:
		return retryBackoffLadder[0]
	case attempts <= 3:
		return retryBackoffLadder[1]
	case attempts <= 6:
		return retryBackoffLadder[2]
	default:
		return retryBackoffLadder[3]
	}
}
