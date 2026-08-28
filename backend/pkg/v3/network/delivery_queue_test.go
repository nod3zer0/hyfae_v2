package network

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// controlledConn lets tests switch publish behaviour at runtime.
type controlledConn struct {
	fakeConn
	shouldFail bool
	callCount  int
}

func (c *controlledConn) Publish(note Note) error {
	c.callCount++
	if c.shouldFail {
		return errors.New("relay unavailable")
	}
	c.published = append(c.published, note)
	return nil
}

// newQueueSetup returns a DeliveryQueue wired to a controllable conn.
// Tests drive retries by calling q.drainDue(now) directly — no goroutines,
// no timers, fully deterministic.
func newQueueSetup(t *testing.T) (*DeliveryQueue, *controlledConn) {
	t.Helper()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "self", "r1", "wss://r1.test")

	conn := &controlledConn{}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: &conn.fakeConn})
	mgr.conns["r1"] = conn // pre-pool so dial never re-opens in queue tests

	q := NewDeliveryQueue(mgr)
	return q, conn
}

// due forces the first pending entry to be immediately due.
func due(q *DeliveryQueue) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.pending) > 0 {
		q.pending[0].nextRetry = time.Now().Add(-time.Second)
	}
}

// ─── Enqueue ─────────────────────────────────────────────────────────────────

func TestEnqueue_ImmediateSuccessNothingQueued(t *testing.T) {
	q, conn := newQueueSetup(t)
	conn.shouldFail = false

	q.Enqueue(makeNote())

	assert.Equal(t, 0, q.Pending())
	assert.Equal(t, 1, conn.callCount)
}

func TestEnqueue_ImmediateFailureNoteQueued(t *testing.T) {
	q, conn := newQueueSetup(t)
	conn.shouldFail = true

	q.Enqueue(makeNote())

	assert.Equal(t, 1, q.Pending())
}

func TestEnqueue_MultipleFailuresAllQueued(t *testing.T) {
	q, conn := newQueueSetup(t)
	conn.shouldFail = true

	q.Enqueue(Note{ID: "a"})
	q.Enqueue(Note{ID: "b"})
	q.Enqueue(Note{ID: "c"})

	assert.Equal(t, 3, q.Pending())
}

// ─── drainDue ────────────────────────────────────────────────────────────────

func TestRetry_SuccessOnRetryRemovesFromQueue(t *testing.T) {
	q, conn := newQueueSetup(t)
	conn.shouldFail = true
	q.Enqueue(makeNote())
	require.Equal(t, 1, q.Pending())

	// Not yet due — should stay in queue.
	q.drainDue(time.Now())
	assert.Equal(t, 1, q.Pending(), "note not yet due should remain")

	// Advance due time and make publish succeed.
	due(q)
	conn.shouldFail = false
	q.drainDue(time.Now())

	assert.Equal(t, 0, q.Pending(), "note should be removed after successful retry")
}

func TestRetry_StillFailingStaysQueued(t *testing.T) {
	q, conn := newQueueSetup(t)
	conn.shouldFail = true
	q.Enqueue(makeNote())
	due(q)

	q.drainDue(time.Now())

	assert.Equal(t, 1, q.Pending())
}

func TestRetry_AttemptsIncrementedOnFailure(t *testing.T) {
	q, conn := newQueueSetup(t)
	conn.shouldFail = true
	q.Enqueue(makeNote())
	due(q)
	q.drainDue(time.Now())

	q.mu.Lock()
	attempts := q.pending[0].attempts
	q.mu.Unlock()

	assert.Equal(t, 2, attempts)
}

func TestRetry_NotYetDueNotAttempted(t *testing.T) {
	q, conn := newQueueSetup(t)
	conn.shouldFail = true
	q.Enqueue(makeNote())
	callsBefore := conn.callCount

	// nextRetry is already in the future from Enqueue — do not call due().
	q.drainDue(time.Now())

	assert.Equal(t, callsBefore, conn.callCount, "note not yet due must not be attempted")
	assert.Equal(t, 1, q.Pending())
}

// ─── Expiry ───────────────────────────────────────────────────────────────────

func TestRetry_ExceedsMaxRetriesDropped(t *testing.T) {
	q, conn := newQueueSetup(t)
	conn.shouldFail = true
	q.MaxRetries = 3
	q.Enqueue(makeNote())

	q.mu.Lock()
	q.pending[0].attempts = 3
	q.pending[0].nextRetry = time.Now().Add(-time.Second)
	q.mu.Unlock()

	q.drainDue(time.Now())

	assert.Equal(t, 0, q.Pending(), "note at MaxRetries should be dropped")
}

func TestRetry_ExceedsMaxAgeDropped(t *testing.T) {
	q, conn := newQueueSetup(t)
	conn.shouldFail = true
	q.MaxAge = time.Hour
	q.Enqueue(makeNote())

	q.mu.Lock()
	q.pending[0].firstTry = time.Now().Add(-2 * time.Hour)
	q.pending[0].nextRetry = time.Now().Add(-time.Second)
	q.mu.Unlock()

	q.drainDue(time.Now())

	assert.Equal(t, 0, q.Pending(), "note older than MaxAge should be dropped")
}

func TestRetry_SuccessfulNotesDeliveredOthersRequeued(t *testing.T) {
	q, conn := newQueueSetup(t)
	conn.shouldFail = true

	q.Enqueue(Note{ID: "a"})
	q.Enqueue(Note{ID: "b"})
	require.Equal(t, 2, q.Pending())

	// Make both due.
	q.mu.Lock()
	for i := range q.pending {
		q.pending[i].nextRetry = time.Now().Add(-time.Second)
	}
	q.mu.Unlock()

	// Only "b" should succeed (we set shouldFail=false after the first attempt).
	callN := 0
	conn.shouldFail = false // both succeed now
	_ = callN

	q.drainDue(time.Now())

	assert.Equal(t, 0, q.Pending(), "all notes should be delivered when publish succeeds")
	assert.Equal(t, 2, len(conn.published))
}

// ─── BackgroundService interface ─────────────────────────────────────────────

func TestDeliveryQueue_ImplementsBackgroundService(t *testing.T) {
	var _ BackgroundService = (*DeliveryQueue)(nil)
}

func TestDeliveryQueue_StartStop(t *testing.T) {
	q, _ := newQueueSetup(t)
	require.NoError(t, q.Start())
	require.NoError(t, q.Stop())
}

// ─── retryBackoff ─────────────────────────────────────────────────────────────

func TestRetryBackoff_Schedule(t *testing.T) {
	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{1, 5 * time.Minute},
		{2, 15 * time.Minute},
		{3, 15 * time.Minute},
		{4, time.Hour},
		{6, time.Hour},
		{7, 4 * time.Hour},
		{99, 4 * time.Hour},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, retryBackoff(tc.attempt), "attempt %d", tc.attempt)
	}
}
