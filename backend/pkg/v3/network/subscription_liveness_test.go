package network

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Tests for streamFromRelay and its watermark (subscription_liveness.go): the
// ticket's two demands are "stand the pump, kill the connection, publish,
// reconnect, and assert the event arrives" and "an event delivered at T moves
// the next stand's Since to T, and the catch-up cap is honoured".
//
// The scripted part is deliberately hand-driven: the fake's feed channel is
// closed by the test, at the moment the test chooses, which is the only way to
// produce the state this is about — a leg whose stream ended while the
// subscription above it is still standing. Nothing in the plain fakes above
// (fakeConn handing out one channel forever) can express that.

// ─── fakes ────────────────────────────────────────────────────────────────────

// dropFeed is one REQ's stream, keeping the two ways a stream ends distinct:
// hangUp is the relay dropping the connection (nothing above called cancel),
// cancel is the subscription releasing the leg. Both close the channel exactly
// once; only cancel is counted, because the count is how a test sees a leg
// released twice — and a second cancel on a channel-closing implementation is a
// panic, not a no-op (see subLeg.stood).
type dropFeed struct {
	ch   chan Note
	once sync.Once
	conn *dropConn
}

// hangUp is the socket dying: the stream closes, the cancel is never invoked.
func (f *dropFeed) hangUp() { f.once.Do(func() { close(f.ch) }) }

// cancel is the subscription letting go of the leg.
func (f *dropFeed) cancel() {
	f.conn.noteCancel()
	f.once.Do(func() { close(f.ch) })
}

// dropConn is a Conn whose subscription streams the test can hang up by hand.
// Every Subscribe records the filter it was given and hands back a feed of its
// own, so a test can read back what the next REQ asked for and end the stream
// the previous REQ was standing on.
type dropConn struct {
	mu      sync.Mutex
	filters []Filter
	feeds   []*dropFeed
	cancels int
	closes  int
	subErr  error
}

func (c *dropConn) Endpoint() Endpoint { return Endpoint{} }

func (c *dropConn) Healthy() bool                { return true }
func (c *dropConn) Publish(Note) error           { return nil }
func (c *dropConn) Query(Filter) ([]Note, error) { return nil, nil }
func (c *dropConn) Close() error                 { c.noteClose(); return nil }
func (c *dropConn) cancelCount() int             { c.mu.Lock(); defer c.mu.Unlock(); return c.cancels }
func (c *dropConn) subCount() int                { c.mu.Lock(); defer c.mu.Unlock(); return len(c.feeds) }
func (c *dropConn) noteClose()                   { c.mu.Lock(); c.closes++; c.mu.Unlock() }
func (c *dropConn) noteCancel()                  { c.mu.Lock(); c.cancels++; c.mu.Unlock() }
func (c *dropConn) filter(i int) Filter          { c.mu.Lock(); defer c.mu.Unlock(); return c.filters[i] }
func (c *dropConn) hangUp()                      { c.mu.Lock(); defer c.mu.Unlock(); c.feeds[len(c.feeds)-1].hangUp() }

func (c *dropConn) Subscribe(f Filter) (<-chan Note, func(), error) {
	c.mu.Lock()
	if c.subErr != nil {
		c.mu.Unlock()
		return nil, nil, c.subErr
	}
	feed := &dropFeed{ch: make(chan Note, 16), conn: c}
	c.filters = append(c.filters, f)
	c.feeds = append(c.feeds, feed)
	c.mu.Unlock()
	return feed.ch, feed.cancel, nil
}

// push hands a note over this relay's newest stream, as a relay pushing at us.
func (c *dropConn) push(n Note) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.feeds[len(c.feeds)-1].ch <- n
}

// livenessDialer hands out a fresh dropConn per successful dial, counts every
// dial, and can be told to refuse the next few.
type livenessDialer struct {
	mu       sync.Mutex
	dials    []string
	conns    []*dropConn
	failures int
}

func (d *livenessDialer) Transport() Transport { return TransportWSS }

func (d *livenessDialer) Dial(addr Address) (Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.dials = append(d.dials, addr.Addr)
	if d.failures > 0 {
		d.failures--
		return nil, errors.New("dial refused (scripted)")
	}
	conn := &dropConn{}
	d.conns = append(d.conns, conn)
	return conn, nil
}

func (d *livenessDialer) dialCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.dials)
}

func (d *livenessDialer) dialAddrs() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.dials...)
}

// lastConn is the newest connection handed out (nil if the dialer refused every
// dial so far), which after a re-stand is the connection the new leg rides.
func (d *livenessDialer) lastConn() *dropConn {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.conns) == 0 {
		return nil
	}
	return d.conns[len(d.conns)-1]
}

// everyConn is every connection the dialer handed out, oldest first.
func (d *livenessDialer) everyConn() []*dropConn {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]*dropConn(nil), d.conns...)
}

func (d *livenessDialer) setFailures(n int) {
	d.mu.Lock()
	d.failures = n
	d.mu.Unlock()
}

// ─── helpers ──────────────────────────────────────────────────────────────────

// newLivenessSetup wires a manager over exactly one planned relay — one author
// whose outbox is that relay, so the plan holds one endpoint and every drop this
// file scripts has one leg to re-stand — with a backoff ladder short enough for
// a test to sit through.
func newLivenessSetup(t *testing.T) (*ConnectionManager, *livenessDialer, *NetworkView) {
	t.Helper()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "alice", "author-r", "wss://author.test")

	dialer := &livenessDialer{}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)
	mgr.SubscriptionRetryBackoff = []time.Duration{10 * time.Millisecond, 20 * time.Millisecond}
	return mgr, dialer, view
}

// livenessFilter is the one filter shape every test here stands: open-ended (no
// Until, no historical mode — those are the bounded case, tested separately),
// author-scoped so the plan selects the single scripted relay, and asking from
// ten minutes ago.
func livenessFilter() Filter {
	return Filter{Kinds: []int{1}, Authors: []string{"alice"}, Since: time.Now().Add(-10 * time.Minute)}
}

// livenessNote is a note as a relay would push it: stamped, because the
// watermark reads the timestamp and a note without one is a fixture artifact
// rather than wire traffic.
func livenessNote(id string, at time.Time) Note {
	return Note{ID: id, Kind: 1, Timestamp: at}
}

// nextNote reads one note off the merged subscription stream, failing the test
// rather than hanging when nothing arrives. ok is false when the stream closed,
// which only Cancel does (streamFromRelay's contract is that a dropped socket
// never ends the caller's stream).
func nextNote(t *testing.T, sub *Subscription, within time.Duration) (Note, bool) {
	t.Helper()
	select {
	case n, ok := <-sub.Notes:
		return n, ok
	case <-time.After(within):
		t.Fatal("timed out waiting for a note on the subscription")
		return Note{}, false
	}
}

// streamClosed reports whether the caller's merged stream has ended. The close is
// what distinguishes the two ways a leg can finish — Cancel (and a bounded
// stream that ended) close it, a dropped socket must not — and the read is timed
// because the close happens on the subscription's own goroutine, so an unguarded
// read would hang the test rather than fail it when the behaviour regresses.
func streamClosed(sub *Subscription, within time.Duration) bool {
	select {
	case _, ok := <-sub.Notes:
		return !ok
	case <-time.After(within):
		return false
	}
}

// ─── re-standing a dropped leg ────────────────────────────────────────────────

// The headline property, which did not hold before this file: a note published
// after the socket died still reaches the subscription the caller already
// holds. Before it, the leg's channel closing ended that endpoint's forwarding
// while Subscription.Notes stayed open, so the caller kept an
// alive-looking-but-permanently-silent stream.
func TestSubscribe_DeliversAcrossADroppedConnection(t *testing.T) {
	mgr, dialer, _ := newLivenessSetup(t)

	sub, err := mgr.Subscribe(livenessFilter())
	require.NoError(t, err)
	defer sub.Cancel()

	first := dialer.lastConn()
	require.NotNil(t, first)
	require.Equal(t, 1, first.subCount())

	first.push(livenessNote("before", time.Now()))
	got, ok := nextNote(t, sub, 2*time.Second)
	require.True(t, ok)
	assert.Equal(t, "before", got.ID)

	// The connection dies. Nothing above this layer can see it happen.
	first.hangUp()

	require.Eventually(t, func() bool { return dialer.dialCount() >= 2 },
		2*time.Second, 5*time.Millisecond, "the dropped leg should have been re-dialled")
	second := dialer.lastConn()
	require.NotNil(t, second)
	assert.NotSame(t, first, second, "the re-stand should sit on a fresh connection")
	require.Eventually(t, func() bool { return second.subCount() == 1 },
		2*time.Second, 5*time.Millisecond, "the re-stand should have sent a REQ on the new connection")

	second.push(livenessNote("after", time.Now()))
	got, ok = nextNote(t, sub, 2*time.Second)
	require.True(t, ok, "the merged stream must survive its relay hanging up")
	assert.Equal(t, "after", got.ID, "an event published after the drop must reach the same subscription")
	assert.Equal(t, []string{"author-r"}, got.SeenOn, "provenance is stamped on the re-stood leg too")

	// The stream is still open for the next one, and still the caller's to close.
	second.push(livenessNote("later", time.Now()))
	got, ok = nextNote(t, sub, 2*time.Second)
	require.True(t, ok)
	assert.Equal(t, "later", got.ID)

	sub.Cancel()
	assert.True(t, streamClosed(sub, 2*time.Second), "Cancel still ends the merged stream")
}

// A dead connection must leave the pool, or the re-stand re-subscribes on the
// very socket that just died: `dial` hands back whatever is pooled without
// probing it, and go-nostr's Relay never redials itself (its read loop nils the
// connection on teardown, so every later REQ answers "not connected"). That is
// why eviction is part of the drop path rather than an optimisation.
func TestSubscribe_DeadConnectionIsEvictedSoTheReStandRedials(t *testing.T) {
	mgr, dialer, _ := newLivenessSetup(t)

	sub, err := mgr.Subscribe(livenessFilter())
	require.NoError(t, err)
	defer sub.Cancel()

	first := dialer.lastConn()
	require.Equal(t, 1, dialer.dialCount())
	first.hangUp()

	require.Eventually(t, func() bool { return dialer.dialCount() >= 2 },
		2*time.Second, 5*time.Millisecond, "a dead pooled connection must not be handed to the re-stand")
	assert.Equal(t, []string{"wss://author.test", "wss://author.test"}, dialer.dialAddrs(),
		"exactly one redial, on the same address, and the fresh connection is now what the pool holds")

	// Which is to say: the pool's entry for this relay is the re-stood connection,
	// so the next caller of `dial` — here an ordinary Connect — rides it instead of
	// opening a third socket to a relay we are already connected to.
	require.NoError(t, mgr.Connect(Relay{
		ID:        "author-r",
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://author.test"}},
	}))
	assert.Equal(t, 2, dialer.dialCount(), "Connect reused the re-stood connection")
}

// Each re-stand is a dial plus a REQ, so a relay that is simply gone must not
// cost one of each per attempt: the ladder grows, a failing dial keeps walking it
// rather than abandoning the subscription, and the stream still works when the
// relay comes back.
func TestSubscribe_KeepsRetryingThroughDialFailuresAndRecovers(t *testing.T) {
	mgr, dialer, _ := newLivenessSetup(t)

	sub, err := mgr.Subscribe(livenessFilter())
	require.NoError(t, err)
	defer sub.Cancel()

	dialer.setFailures(3)
	dialer.lastConn().hangUp()

	// Three refusals plus the eventual success: the loop survived the failures.
	require.Eventually(t, func() bool { return dialer.dialCount() >= 5 },
		3*time.Second, 5*time.Millisecond, "a failing dial should keep the retry loop going, not end it")

	fresh := dialer.lastConn()
	require.NotNil(t, fresh)
	require.Eventually(t, func() bool { return fresh.subCount() == 1 },
		2*time.Second, 5*time.Millisecond, "the first successful dial re-stands the REQ")
	fresh.push(livenessNote("recovered", time.Now()))
	got, ok := nextNote(t, sub, 2*time.Second)
	require.True(t, ok, "the subscription must still deliver after a run of failed dials")
	assert.Equal(t, "recovered", got.ID)
}

// The drop must be visible somewhere, because this layer does not log: a
// recorded failure is the only way "the feed went quiet" becomes an answer
// rather than a mystery (ticket 02's seed report reads exactly this state).
func TestSubscribe_ALostStreamIsRecordedAsAFailedRelay(t *testing.T) {
	mgr, dialer, view := newLivenessSetup(t)

	sub, err := mgr.Subscribe(livenessFilter())
	require.NoError(t, err)
	defer sub.Cancel()
	require.True(t, view.Health("author-r").Alive, "the stand itself succeeded")

	// Keep every redial failing, so the failure state is stable to read.
	dialer.setFailures(1000)
	dialer.lastConn().hangUp()

	require.Eventually(t, func() bool { return !view.Health("author-r").Alive },
		2*time.Second, 5*time.Millisecond, "a dropped subscription should mark the relay unreachable")
	assert.NotEmpty(t, view.Health("author-r").LastErr, "and say what failed, not merely that it did")

	// And it recovers on its own: the reason is cleared by the next real dial, so
	// a relay that came back is not still reported broken by its last hiccup.
	dialer.setFailures(0)
	require.Eventually(t, func() bool { return view.Health("author-r").Alive },
		3*time.Second, 10*time.Millisecond, "a successful re-stand clears the recorded reason")
	assert.Empty(t, view.Health("author-r").LastErr)
}

// ─── the watermark a re-stand asks from ───────────────────────────────────────

// The ticket's watermark demand, at the network layer: an event delivered at T
// moves the next stand's Since to T. Without it a re-stand would either re-pull
// the whole original window or, worse, start at "now" and lose everything that
// arrived while the socket was down.
func TestSubscribe_ReStandAsksFromTheLastDeliveredEvent(t *testing.T) {
	mgr, dialer, _ := newLivenessSetup(t)
	// The uncapped seam: this test is about where the watermark sits, not about
	// the floor on it, which is the next test's subject.
	mgr.SubscriptionCatchUpCap = -1

	delivered := time.Now().Add(-5 * time.Minute)
	f := livenessFilter()
	sub, err := mgr.Subscribe(f)
	require.NoError(t, err)
	defer sub.Cancel()

	conn := dialer.lastConn()
	require.True(t, conn.filter(0).Since.Equal(f.Since),
		"the first REQ carries the caller's own cutoff, got %v want %v", conn.filter(0).Since, f.Since)

	conn.push(livenessNote("seen", delivered))
	got, ok := nextNote(t, sub, 2*time.Second)
	require.True(t, ok)
	require.Equal(t, "seen", got.ID)

	// A note older than the cutoff must not drag the cursor backwards.
	conn.push(livenessNote("older", delivered.Add(-time.Hour)))
	got, ok = nextNote(t, sub, 2*time.Second)
	require.True(t, ok)
	require.Equal(t, "older", got.ID)

	conn.hangUp()
	require.Eventually(t, func() bool { return dialer.dialCount() >= 2 },
		2*time.Second, 5*time.Millisecond)

	redialed := dialer.lastConn()
	require.Eventually(t, func() bool { return redialed.subCount() == 1 }, 2*time.Second, 5*time.Millisecond)
	assert.True(t, redialed.filter(0).Since.Equal(delivered),
		"the re-stand asks from the newest delivered event (%v), got %v", delivered, redialed.filter(0).Since)
}

// And the bound on it: the cap is measured from the moment of the re-stand, so a
// subscription whose cursor is a month old — an absence, or a REQ stood from such
// a cursor — never comes back asking a relay to replay a month. "Catch me up"
// stops being a subscription's job there and becomes the pull path's.
func TestSubscribe_ReStandNeverAsksBeyondTheCatchUpCap(t *testing.T) {
	mgr, dialer, _ := newLivenessSetup(t)
	mgr.SubscriptionCatchUpCap = time.Hour

	f := livenessFilter()
	f.Since = time.Now().Add(-30 * 24 * time.Hour) // a cursor from a month of absence
	sub, err := mgr.Subscribe(f)
	require.NoError(t, err)
	defer sub.Cancel()

	conn := dialer.lastConn()
	conn.push(livenessNote("ancient", f.Since.Add(time.Minute)))
	got, ok := nextNote(t, sub, 2*time.Second)
	require.True(t, ok)
	require.Equal(t, "ancient", got.ID)

	conn.hangUp()
	require.Eventually(t, func() bool { return dialer.dialCount() >= 2 },
		2*time.Second, 5*time.Millisecond)
	// Read the new connection only after the redial, or this would be a reference
	// to the original leg — whose filter carries the month-old cursor and would
	// make the assertion below pass for the wrong reason.
	redialed := dialer.lastConn()
	require.Eventually(t, func() bool { return redialed.subCount() == 1 },
		2*time.Second, 5*time.Millisecond)

	since := redialed.filter(0).Since
	assert.False(t, since.Before(time.Now().Add(-75*time.Minute)),
		"a month-old cursor must be floored at the cap, not asked for: since = %v", since)
	assert.True(t, since.Before(time.Now().Add(-45*time.Minute)),
		"the floor is the cap itself (one hour back), got %v", since)
}

// ─── what is deliberately not re-stood ────────────────────────────────────────

// A finished query is not a dropped connection. A filter with an `until`, or one
// asking for stored history, describes a finite result, and re-standing it would
// re-run a completed request forever — one REQ per backoff step, resilience in
// name only.
func TestSubscribe_BoundedRequestIsNotReStood(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(f *Filter)
	}{
		{"until set", func(f *Filter) { f.Until = time.Now().Add(time.Minute) }},
		{"historical mode", func(f *Filter) { f.Mode = QueryHistorical }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr, dialer, _ := newLivenessSetup(t)
			// A ladder long enough that a stray re-stand would still be waiting
			// when the "no redial happened" check runs.
			mgr.SubscriptionRetryBackoff = []time.Duration{200 * time.Millisecond}

			f := livenessFilter()
			tc.mutate(&f)
			sub, err := mgr.Subscribe(f)
			require.NoError(t, err)
			defer sub.Cancel()

			require.Equal(t, 1, dialer.dialCount())
			dialer.lastConn().hangUp()

			time.Sleep(400 * time.Millisecond) // comfortably past the pending retry
			assert.Equal(t, 1, dialer.dialCount(), "a finished query must not be re-run")

			// The merged stream is the subscription's, not the leg's: only Cancel
			// closes it (see Subscription.Notes), so a bounded stream that finished
			// leaves the caller's read waiting rather than telling it "done". That
			// asymmetry predates this file — the leg's goroutine returning closed the
			// channel no more before than now — and a bounded Subscribe is a one-shot
			// read in practice, so nothing ranges over it. Asserted so the next reader
			// learns it from a test and not by surprise.
			assert.False(t, streamClosed(sub, 200*time.Millisecond),
				"a leg finishing does not close the caller's stream; only Cancel does")
			sub.Cancel()
			assert.True(t, streamClosed(sub, 2*time.Second), "and Cancel does")
			assert.Equal(t, 1, dialer.lastConn().cancelCount(), "with the leg released once, by Cancel alone")
		})
	}
}

type gatedRestandDialer struct {
	*livenessDialer
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (d *gatedRestandDialer) Dial(addr Address) (Conn, error) {
	if d.dialCount() > 0 {
		d.once.Do(func() { close(d.entered) })
		<-d.release
	}
	return d.livenessDialer.Dial(addr)
}

func TestSubscribe_CancelDuringRestandDialForgetsPooledRelay(t *testing.T) {
	mgr, dialer, _ := newLivenessSetup(t)
	gated := &gatedRestandDialer{
		livenessDialer: dialer, entered: make(chan struct{}), release: make(chan struct{}),
	}
	mgr.RegisterDialer(gated)
	sub, err := mgr.Subscribe(livenessFilter())
	require.NoError(t, err)

	dialer.lastConn().hangUp()
	select {
	case <-gated.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("re-stand never entered its dial")
	}
	sub.Cancel()
	close(gated.release)
	require.Eventually(t, func() bool {
		return !slices.Contains(mgr.ConnectedRelayIDs(), "wss://author.test")
	}, 2*time.Second, 5*time.Millisecond, "canceled re-stand left its relay pooled")
}

// Cancelling while a re-stand is waiting must stand nothing further: the wait is
// interruptible, and a REQ that lands after the cancel would otherwise be a live
// subscription on a dead one, with nothing left to close it.
func TestSubscribe_CancelDuringBackoffStandsNoNewRequest(t *testing.T) {
	mgr, dialer, _ := newLivenessSetup(t)
	mgr.SubscriptionRetryBackoff = []time.Duration{200 * time.Millisecond}

	sub, err := mgr.Subscribe(livenessFilter())
	require.NoError(t, err)

	dialer.lastConn().hangUp()
	sub.Cancel()

	time.Sleep(500 * time.Millisecond) // comfortably past the pending retry
	assert.Equal(t, 1, dialer.dialCount(), "the cancel must cut in front of the scheduled redial")
	assert.True(t, streamClosed(sub, 2*time.Second), "the caller's stream is closed by Cancel")
	assert.Equal(t, 1, dialer.lastConn().cancelCount(), "and the leg is released exactly once")
}

// The ownership rule that keeps a re-stand from releasing a leg twice: the leg
// the subscription was built with belongs to its own cancelAll, and only the legs
// this file stands are its to release. `Conn.Subscribe`'s cancel closes its
// channel, so a double call is a panic — the one this tree's own FFI fakes
// produce, which is why the rule is stated rather than assumed.
func TestSubscribe_NoLegIsReleasedTwiceAcrossReStands(t *testing.T) {
	mgr, dialer, _ := newLivenessSetup(t)

	sub, err := mgr.Subscribe(livenessFilter())
	require.NoError(t, err)

	// Two drops, so there are two legs this file stood as well as the original.
	for round := 1; round <= 2; round++ {
		dialer.lastConn().hangUp()
		require.Eventually(t, func() bool { return dialer.dialCount() == round+1 },
			2*time.Second, 5*time.Millisecond, "round %d should have re-stood exactly one new connection", round)
	}
	sub.Cancel()
	time.Sleep(100 * time.Millisecond)

	conns := dialer.everyConn()
	require.Len(t, conns, 3, "the original plus two re-stands")
	for i, conn := range conns {
		assert.Equal(t, 1, conn.cancelCount(),
			"connection %d was released %d times, want exactly once (a second cancel closes an already-closed channel)",
			i, conn.cancelCount())
	}
}
