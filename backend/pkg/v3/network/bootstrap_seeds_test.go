package network

// User-testing ticket 02: day zero must not depend on relays nobody checked,
// and a seed that stays silent must arrive as a REPORT rather than as a slow
// first screen.
//
// The two properties are tested separately on purpose. The set itself is an
// ordinary data invariant (who is in it, and whether it still fits the fan-out
// it was sized for). The silence case is the one no data invariant can catch: a
// relay that handshakes and then never answers produces no error at all, so
// before queryOne it looked exactly like a network with nothing to say, and it
// cost the read the transport's whole query budget per silent host.

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ─── fakes ───────────────────────────────────────────────────────────────────

// scriptedConn answers a Query after a delay, or never when never is set. The
// "never" case is released by the test at cleanup so no goroutine outlives it.
type scriptedConn struct {
	ep    Endpoint
	delay time.Duration
	never bool
	notes []Note

	// queries records every filter this conn was asked, in order —
	// the rotation-scale test's observable (the batch size lives in
	// the filter's Authors, not in the dial count: one fan-out over
	// the seed set serves the whole batch, so dials stay constant).
	queries []Filter

	release chan struct{}
}

func newScriptedConn(ep Endpoint) *scriptedConn {
	return &scriptedConn{ep: ep, release: make(chan struct{})}
}

func (c *scriptedConn) Endpoint() Endpoint { return c.ep }

func (c *scriptedConn) Healthy() bool      { return true }
func (c *scriptedConn) Close() error       { return nil }
func (c *scriptedConn) Publish(Note) error { return nil }

func (c *scriptedConn) Query(filter Filter) ([]Note, error) {
	c.queries = append(c.queries, filter)
	if c.never {
		<-c.release
		return nil, nil
	}
	if c.delay > 0 {
		select {
		case <-time.After(c.delay):
		case <-c.release:
		}
	}
	return c.notes, nil
}

func (c *scriptedConn) Subscribe(Filter) (<-chan Note, func(), error) {
	ch := make(chan Note)
	return ch, func() {}, nil
}

// seedDialer hands each address the conn scripted for it. Keyed by address
// rather than by dial order because the fan-out dials concurrently: an
// order-dependent fake would pass or fail on scheduling, which is not the thing
// under test.
type seedDialer struct {
	mu    sync.Mutex
	conns map[string]*scriptedConn
	calls map[string]int
}

func (d *seedDialer) Transport() Transport { return TransportWSS }

func (d *seedDialer) Dial(addr Address) (Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.calls == nil {
		d.calls = map[string]int{}
	}
	d.calls[addr.Addr]++
	conn, ok := d.conns[addr.Addr]
	if !ok {
		return nil, fmt.Errorf("test: no conn scripted for %s", addr.Addr)
	}
	return conn, nil
}

// seedSetup wires a manager whose whole network is the compiled-in seed set:
// no relay lists, so every read plans nothing and lands on the day-zero
// fallback, which is the path a fresh install actually takes.
func seedSetup(t *testing.T) (*ConnectionManager, *seedDialer, map[string]*scriptedConn) {
	t.Helper()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)

	conns := map[string]*scriptedConn{}
	for _, seed := range DefaultBootstrapRelays {
		addr := seed.Addresses[0].Addr
		conns[addr] = newScriptedConn(Endpoint{Relay: seed, Address: seed.Addresses[0]})
	}
	dialer := &seedDialer{conns: conns}

	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)
	t.Cleanup(func() {
		for _, conn := range conns {
			select {
			case <-conn.release:
			default:
				close(conn.release)
			}
		}
	})
	return mgr, dialer, conns
}

// ─── the silent seed ─────────────────────────────────────────────────────────

func TestQuery_ASeedThatNeverAnswersIsReportedRatherThanWaitedFor(t *testing.T) {
	mgr, _, conns := seedSetup(t)
	mgr.SeedAnswerBudget = 80 * time.Millisecond

	addrs := seedAddrs()
	live := conns[addrs[0]]
	live.notes = []Note{{ID: "from-a-live-seed", Content: "hello"}}
	// Two hosts that handshake and then say nothing at all. Without the bound
	// this test does not fail, it hangs, which is the honest reproduction of
	// what a user gets: a first screen that never arrives.
	conns[addrs[1]].never = true
	conns[addrs[2]].never = true

	start := time.Now()
	notes, err := mgr.Query(Filter{Mode: QueryRecent, FallbackToBootstrap: true})
	elapsed := time.Since(start)

	require.NoError(t, err, "one answering seed is enough: a silent peer must not turn the read into a failure")
	require.Len(t, notes, 1)
	assert.Equal(t, "from-a-live-seed", notes[0].ID)
	assert.Less(t, elapsed, 2*time.Second,
		"a seed that never answers must be abandoned at the budget (%s), not waited on", mgr.SeedAnswerBudget)

	// And it is REPORTED, not just skipped: the verdict a support conversation
	// needs is per-relay, and the only place that survives to ticket 08's
	// collector is the view's health record.
	silent := mgr.SeedReport()[2]
	assert.True(t, silent.Attempted, "the silent seed was dialled, so the report must not read as never-tried")
	assert.False(t, silent.Alive, "a seed that never answered must not be marked alive")
	assert.Contains(t, silent.Reason, "gave no answer within", "the reason must say silence, not a transport error: %q", silent.Reason)
	assert.Equal(t, addrs[2], silent.Relay)

	liveOutcome := mgr.SeedReport()[0]
	assert.True(t, liveOutcome.Attempted)
	assert.True(t, liveOutcome.Alive, "a seed that answered is alive whatever its neighbours did")
	assert.Empty(t, liveOutcome.Reason, "a success carries no stale reason")
}

func TestQuery_ReadsAcrossSlowSeedsOverlapRatherThanQueueUp(t *testing.T) {
	mgr, _, conns := seedSetup(t)
	// No bound (negative disables it), so this measures the fan-out alone: three
	// hosts answering 300ms apart must cost about 300ms, not 900ms. The margin
	// is deliberately wide - a loaded CI box can stretch 300 to 500, and this
	// assertion is about the sum-vs-max distinction, not about scheduling.
	mgr.SeedAnswerBudget = -1

	slow := 300 * time.Millisecond
	for i, addr := range seedAddrs() {
		conns[addr].delay = slow + time.Duration(i)*10*time.Millisecond
	}

	start := time.Now()
	notes, err := mgr.Query(Filter{Mode: QueryRecent, FallbackToBootstrap: true})
	elapsed := time.Since(start)

	require.NoError(t, err)
	assert.Empty(t, notes, "these seeds answer slowly and emptily; the point is the clock, not the payload")
	assert.Less(t, elapsed, 600*time.Millisecond,
		"%d slow relays took %s, which is queueing (%s serial) rather than fanning out",
		len(DefaultBootstrapRelays), elapsed, time.Duration(len(DefaultBootstrapRelays))*slow)
}

func TestQuery_AHistoricalSeedReadIsNotCutShortByTheSeedBudget(t *testing.T) {
	mgr, _, conns := seedSetup(t)
	mgr.SeedAnswerBudget = 50 * time.Millisecond

	addr := seedAddrs()[0]
	conns[addr].delay = 250 * time.Millisecond
	conns[addr].notes = []Note{{ID: "slow-but-complete", Content: "backfill"}}

	// The other seeds answer instantly and empty, so if the bound were applied
	// here too the read would still succeed - what is under test is that THIS
	// relay's answer survives rather than being abandoned at 50ms.
	notes, err := mgr.Query(Filter{Mode: QueryHistorical, FallbackToBootstrap: true})

	require.NoError(t, err)
	require.Len(t, notes, 1, "a historical read's slow relay must not be dropped: it may be the only holder")
	assert.Equal(t, "slow-but-complete", notes[0].ID)
	assert.True(t, mgr.SeedReport()[0].Alive)
}

// ─── the report ticket 08 sends ──────────────────────────────────────────────

func TestSeedReport_ListsEverySeedInOrderAndSaysWhetherItWasTried(t *testing.T) {
	mgr, _, _ := seedSetup(t)

	// Nothing has been attempted yet: the report must distinguish that from
	// "every seed is down", which is a different finding for a cohort readout
	// (one is a node that never started, the other is a network that ignored it).
	fresh := mgr.SeedReport()
	require.Len(t, fresh, len(DefaultBootstrapRelays))
	for i, outcome := range fresh {
		assert.Equal(t, DefaultBootstrapRelays[i].ID, outcome.Relay, "the report follows seed-list order")
		assert.False(t, outcome.Attempted, "no read has run yet")
		assert.False(t, outcome.Alive)
		assert.True(t, outcome.LastSeen.IsZero())
		assert.Empty(t, outcome.Reason)
	}

	// After a read over the set, every seed is attempted - including the ones
	// that answered nothing, which is the row the collector is there to see.
	if _, err := mgr.Query(Filter{Mode: QueryRecent, FallbackToBootstrap: true}); err != nil {
		t.Logf("the read reported %v; per-seed verdicts below are still the point", err)
	}
	after := mgr.SeedReport()
	require.Len(t, after, len(DefaultBootstrapRelays))
	for _, outcome := range after {
		assert.True(t, outcome.Attempted, "seed %s was dialled by the read above", outcome.Relay)
		assert.False(t, outcome.LastSeen.IsZero())
	}
}

// ─── the set itself ──────────────────────────────────────────────────────────

// TestDefaultBootstrapRelays_StayInsideTheFanOutTheyWereSizedFor pins the two
// claims bootstrap.go makes about the list as a whole. Both are things a future
// addition breaks silently: a ninth seed turns a day-zero read into two serial
// waves, and a relay whose ID is not its address stops matching the health
// records and the relay module's own seed labelling, both keyed by ID.
func TestDefaultBootstrapRelays_StayInsideTheFanOutTheyWereSizedFor(t *testing.T) {
	require.NotEmpty(t, DefaultBootstrapRelays)
	assert.LessOrEqual(t, len(DefaultBootstrapRelays), dialConcurrency,
		"seeds past one wave of dials buy redundancy with the latency the day-zero path exists to avoid")
	// Three third-party hosts was the original set and two of them were found
	// unreachable; the floor is about surviving one more such discovery.
	assert.GreaterOrEqual(t, len(DefaultBootstrapRelays), 4,
		"the set exists to survive a seed going quiet, which four or more does and three does not")

	seen := map[string]bool{}
	for _, seed := range DefaultBootstrapRelays {
		require.Len(t, seed.Addresses, 1, "seed %s: day zero dials one address per relay", seed.ID)
		assert.Equal(t, TransportWSS, seed.Addresses[0].Transport)
		assert.Equal(t, seed.ID, seed.Addresses[0].Addr,
			"a seed is keyed by its URL everywhere (health, pins, the relay module's seed rows)")
		assert.Equal(t, RelayTemp, seed.Type, "a seed is ignition, not a pin: Convergence must be free to leave it")
		require.True(t, strings.HasPrefix(seed.ID, "wss://"), "seed %q is not a TLS websocket address", seed.ID)
		require.False(t, seen[seed.ID], "seed %s is listed twice", seed.ID)
		seen[seed.ID] = true
	}
}

// seedAddrs is the dial address of every seed, in list order, so a test names
// the host it sabotages instead of hard-coding a URL that a future re-measure
// may swap out.
func seedAddrs() []string {
	out := make([]string, 0, len(DefaultBootstrapRelays))
	for _, seed := range DefaultBootstrapRelays {
		out = append(out, seed.Addresses[0].Addr)
	}
	return out
}
