package main

// wire_wot_trust_test.go — the two claims the WoT leg of the serving gate makes
// (relays-as-trackers ticket 05), each of which is worth a test because each is
// the kind that fails silently:
//
//   - it keeps "absent" and "zero" apart (doctrine 2: the client answers
//     correctly). This is the exact bug the ticket exists to prevent — an
//     adapter that reads wot.OverallScore and drops the second value turns every
//     fresh identity into a peer with a known, middling reputation. Checked here
//     against a real store and a real Rehydrate, and then through the gate's own
//     Decide, because the pair (score, known) is only worth keeping if a verdict
//     comes out of it.
//   - it costs one graph read per window however many peers ask (doctrine 3: this
//     cannot overwhelm the network). The counting fake below is the whole point:
//     an unauthenticated want must not buy a whole-graph rebuild, and a store
//     outage must not buy one per want either.

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// TestServingTrust_KeepsAbsentAndZeroApart is the ticket's acceptance line, at
// the one place the WoT meets the network package.
//
// The three requesters are the three states the gate was written to distinguish,
// and the store holds the arithmetic rather than a fixture's opinion about it:
// one positive rating projects (1+1)/(1+2) = ⅔, one negative (0+1)/(1+2) = ⅓
// under the engine's own prior, and "dave" is a pubkey nobody has ever
// mentioned. Hand-writing those numbers here is deliberate — if the engine's
// prior ever moves, this test moves with it and says so, instead of agreeing in
// advance with whatever the code now does.
func TestServingTrust_KeepsAbsentAndZeroApart(t *testing.T) {
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	at := time.Now()
	require.NoError(t, store.WoT().SaveSelfRating(ctx, "go", "bob", wot.Evidence{R: 1, W: 0}, at))
	require.NoError(t, store.WoT().SaveSelfRating(ctx, "go", "carol", wot.Evidence{R: 0, W: 1}, at))

	reader := newServingTrust(store.WoT(), nil)
	reader.warm()

	score, known := reader.Trust("bob")
	require.True(t, known, "we rated bob, so he is a known quantity")
	assert.InDelta(t, 2.0/3.0, score, 1e-9)

	score, known = reader.Trust("carol")
	require.True(t, known, "a negative rating is still a rating")
	assert.InDelta(t, 1.0/3.0, score, 1e-9)

	score, known = reader.Trust("dave")
	assert.False(t, known, "the whole ticket is this bool: dave is absent, not middling")
	assert.Zero(t, score, "and the value that arrives with found=false is zero, which is why it may not be read")

	// The verdicts those three readings produce. Two of the three would be
	// identical if the adapter had flattened known into a number — dave would
	// read as a carol with no history — so this is the half that fails when the
	// seam is written the obvious way.
	gate := network.NewTrustGated(network.ServingInputs{Trust: reader.Trust})
	for _, row := range []struct {
		pk      string
		verdict network.Verdict
		reason  string
	}{
		{"bob", network.VerdictTrusted, network.ReasonWoTTrusted},
		{"carol", network.VerdictDistrusted, network.ReasonWoTDistrusted},
		{"dave", network.VerdictUnknown, network.ReasonUnknown},
	} {
		for _, what := range []network.RequestClass{network.AskLocation, network.AskContent} {
			dec := gate.Decide(network.BareServeRequest(row.pk, what))
			assert.Equal(t, row.verdict, dec.Verdict, "%s under %s", row.pk, what)
			assert.Equal(t, row.reason, dec.Reason, "%s under %s", row.pk, what)
		}
	}
}

// countingWoTStore is a wot.WoTStore that reports how many times it has been
// read, so the cache is something a test can count rather than believe.
type countingWoTStore struct {
	mu    sync.Mutex
	loads int
	fail  error
	self  []wot.StampedEvidence
}

func (s *countingWoTStore) LoadSelfVectorStamped(context.Context) ([]wot.StampedEvidence, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loads++
	if s.fail != nil {
		return nil, s.fail
	}
	return s.self, nil
}

func (s *countingWoTStore) LoadPeerCells(context.Context) ([]wot.PeerCell, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return nil, s.fail
	}
	return nil, nil
}

func (s *countingWoTStore) readCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loads
}

func (s *countingWoTStore) setFail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = err
}

// ratedPeer puts one positive rating in the fake store's self vector, projected
// at ⅔ — comfortably over the gate's trust line, so a test can tell "stale but
// real" from "nothing at all".
//
// The stamp travels because Rehydrate decays every cell from it against the
// engine's own clock, and that clock is time.Now with no seam: a cell stamped at
// a fixture's synthetic 2023 would come back pruned, which is ticket 08's
// forgetting working correctly rather than a bug in the cache under test. The
// test clocks below therefore start at the real clock and move forward by the
// window, which is minutes and decay-neutral.
func ratedPeer(pk string, at time.Time) wot.StampedEvidence {
	return wot.StampedEvidence{Tag: "go", Target: pk, Ev: wot.Evidence{R: 1, W: 0}, MaterializedAt: at}
}

// TestServingTrust_ReadsTheGraphOncePerWindow is doctrine 3 at this seam: a
// stranger's want-list burst arrives as many requests, and each one used to be
// entitled to a rebuild of the whole trust graph. The asks below are all
// distinct pubkeys on purpose — a per-pubkey memo that got the job done would
// still let a Sybil fan-out through, and this test would catch that.
func TestServingTrust_ReadsTheGraphOncePerWindow(t *testing.T) {
	restore := servingTrustTTL
	servingTrustTTL = time.Minute
	t.Cleanup(func() { servingTrustTTL = restore })

	now := time.Now()
	store := &countingWoTStore{self: []wot.StampedEvidence{ratedPeer("bob", now)}}
	reader := newServingTrust(store, func() time.Time { return now })
	reader.warm()
	require.Equal(t, 1, store.readCount(), "warm is the boot read, and the only one until the window turns")

	for i := 0; i < 100; i++ {
		reader.Trust(peerAt(i))
	}
	assert.Equal(t, 1, store.readCount(), "a hundred asks from a hundred pubkeys, one graph read")

	// The window turns: the answer still comes from the graph in hand, and the
	// reload happens behind it rather than in front of the request.
	now = now.Add(servingTrustTTL)
	score, known := reader.Trust("bob")
	assert.True(t, known, "a stale snapshot is still an answer, and a false unknown is not")
	assert.InDelta(t, 2.0/3.0, score, 1e-9)
	require.Eventually(t, func() bool { return store.readCount() == 2 }, 2*time.Second, 10*time.Millisecond,
		"the reload runs off the request path")

	for i := 0; i < 100; i++ {
		reader.Trust(peerAt(i))
	}
	// Never, not "not yet": the claim is that no second reload was started at
	// all, and the only way to tell that apart from one that has not landed yet is
	// to sit on the count for a while. A plain Equal here passes on a cache that
	// reloads per ask and simply has not finished the first one yet.
	assert.Never(t, func() bool { return store.readCount() > 2 }, 200*time.Millisecond, 10*time.Millisecond,
		"one reload in flight stays one, however many asks find the snapshot stale")
}

// TestServingTrust_AStoreFailureKeepsTheLastGoodGraph is the failure half of the
// same budget: a reload that fails must not blank the graph the gate decides
// with, and must not be retried per inbound request either.
func TestServingTrust_AStoreFailureKeepsTheLastGoodGraph(t *testing.T) {
	restoreTTL, restoreRetry := servingTrustTTL, servingTrustRetry
	servingTrustTTL, servingTrustRetry = time.Minute, time.Minute
	t.Cleanup(func() { servingTrustTTL, servingTrustRetry = restoreTTL, restoreRetry })

	now := time.Now()
	store := &countingWoTStore{self: []wot.StampedEvidence{ratedPeer("bob", now)}}
	reader := newServingTrust(store, func() time.Time { return now })
	reader.warm()

	store.setFail(errors.New("disk on fire"))
	now = now.Add(servingTrustTTL)
	score, known := reader.Trust("bob")
	require.True(t, known, "a failed reload is not a reason to forget who bob is")
	assert.InDelta(t, 2.0/3.0, score, 1e-9)
	for i := 0; i < 50; i++ {
		_, known := reader.Trust("bob")
		assert.True(t, known, "ask %d still answers from the graph in hand", i)
	}

	require.Eventually(t, func() bool { return store.readCount() == 2 }, 2*time.Second, 10*time.Millisecond)
	assert.Equal(t, 2, store.readCount(),
		"the retry backoff is what keeps a broken store from serving one whole-graph read per want")
}

// TestServingTrust_AFailedBootRecovers is warm()'s other side: the boot read
// fails, so every answer is the honest unknown for a while — and then the store
// works and the graph comes back without a restart. A node that booted during a
// store hiccup and stayed deaf forever would look like a broken gate.
func TestServingTrust_AFailedBootRecovers(t *testing.T) {
	restoreRetry := servingTrustRetry
	servingTrustRetry = 10 * time.Millisecond
	t.Cleanup(func() { servingTrustRetry = restoreRetry })

	now := time.Now()
	store := &countingWoTStore{self: []wot.StampedEvidence{ratedPeer("bob", now)}, fail: errors.New("locked")}
	clk := func() time.Time { return now }
	reader := newServingTrust(store, clk)
	reader.warm() // logs and gives up, by contract

	_, known := reader.Trust("bob")
	assert.False(t, known, "no graph, no opinion — and no invented middling score")

	store.setFail(nil)
	require.Eventually(t, func() bool {
		// The clock moves because the backoff is a span of it: a frozen clock
		// would hold the retry off forever, which is what the reader promises and
		// not what this test is checking.
		now = time.Now()
		score, known := reader.Trust("bob")
		return known && score > 0.6
	}, 2*time.Second, 20*time.Millisecond, "the next ask after the backoff retries the load")
}

// TestServingTrust_NoTrustStoreIsNoInputAtAll pins the posture a host with no
// trust storage takes: not a reader that answers unknown, which the gate would
// report as a graph that has nothing on you, but the input left out.
func TestServingTrust_NoTrustStoreIsNoInputAtAll(t *testing.T) {
	reader := newServingTrust(nil, nil)
	reader.warm() // no store: nothing to read, nothing to retry

	score, known := reader.Trust("bob")
	assert.False(t, known)
	assert.Zero(t, score)

	// What wireServePolicy does with that is the part worth pinning: a nil store
	// leaves ServingInputs.Trust nil, and the gate says so under its own reason.
	gate := network.NewTrustGated(network.ServingInputs{})
	dec := gate.Decide(network.BareServeRequest("bob", network.AskContent))
	assert.Equal(t, network.VerdictUnknown, dec.Verdict)
	assert.Equal(t, network.ReasonUnknown, dec.Reason)
}

// peerAt is a distinct pubkey per ask — the Sybil shape a memo-only cache would
// not survive.
func peerAt(i int) string { return "peer-" + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) }
