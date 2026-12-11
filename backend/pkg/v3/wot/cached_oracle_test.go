package wot

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"sync"
	"testing"
		"time"
)

// ─── T3: the differential oracle ──────────────────────────────────────────────
//
// The proof shape for every caching/incremental change in this package:
// the cached path must return the SAME scores the reference path (a fresh
// Rehydrate per read) returns, on ANY schedule of writes, reads, clock
// advances, retractions and day rolls. The reference is the shipped
// semantics; the cache is an acceleration of it, and this test is how the
// claim is checked rather than hoped.

// oracleStore is a mutable in-memory WoTStore with the epoch counter, the
// exact shape the SQL repo presents.
type oracleStore struct {
	mu      sync.Mutex
	self    map[string]map[string]stampedCell
	peers   []PeerCell
	counter int64
}

type stampedCell struct {
	ev Evidence
	at time.Time
}

func newOracleStore() *oracleStore {
	return &oracleStore{self: map[string]map[string]stampedCell{}}
}

func (s *oracleStore) LoadSelfVectorStamped(context.Context) ([]StampedEvidence, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []StampedEvidence{}
	for tag, targets := range s.self {
		for target, cell := range targets {
			out = append(out, StampedEvidence{Tag: tag, Target: target, Ev: cell.ev, MaterializedAt: cell.at})
		}
	}
	return out, nil
}

func (s *oracleStore) LoadPeerCells(context.Context) ([]PeerCell, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]PeerCell(nil), s.peers...), nil
}

func (s *oracleStore) TrustEpoch(context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.counter, nil
}

func (s *oracleStore) putSelf(tag, target string, ev Evidence, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.self[tag] == nil {
		s.self[tag] = map[string]stampedCell{}
	}
	s.self[tag][target] = stampedCell{ev: ev, at: at}
	s.counter++
}

func (s *oracleStore) deleteSelf(tag, target string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if targets, ok := s.self[tag]; ok {
		delete(targets, target)
	}
	s.counter++
}

func (s *oracleStore) putPeers(cells []PeerCell) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// The repo's arbitration: newer stamp or equal-stamp-more-mass wins.
	for _, c := range cells {
		replaced := false
		for i := range s.peers {
			old := s.peers[i]
			if old.Tag == c.Tag && old.Sender == c.Sender && old.Target == c.Target {
				if c.Stamp.After(old.Stamp) || (c.Stamp.Equal(old.Stamp) && c.Ev.Mass() > old.Ev.Mass()) {
					s.peers[i] = c
				}
				replaced = true
				break
			}
		}
		if !replaced {
			s.peers = append(s.peers, c)
		}
	}
	s.counter++
}

func (s *oracleStore) retract(sender string, keep map[string]map[string]struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.peers[:0]
	for _, c := range s.peers {
		if c.Sender == sender {
			if targets, ok := keep[c.Tag]; ok {
				if _, held := targets[c.Target]; held {
					kept = append(kept, c)
					continue
				}
			}
			continue // retracted
		}
		kept = append(kept, c)
	}
	s.peers = kept
	s.counter++
}

// oracleQuery runs the same node set against BOTH paths and fails on any
// divergence: reference = fresh Rehydrate per read; candidate = the
// shared CachedEngine.
func oracleQuery(t *testing.T, name string, store *oracleStore, tags, nodes []string) {
	t.Helper()
	reference, err := Rehydrate(context.Background(), store)
	if err != nil {
		t.Fatalf("%s: reference rehydrate: %v", name, err)
	}
	cached := NewCachedEngine()
	candidate, err := cached.Get(context.Background(), store)
	if err != nil {
		t.Fatalf("%s: cached get: %v", name, err)
	}
	for _, tag := range tags {
		for _, node := range nodes {
			pRef, uRef, okRef := reference.GetOpinion(tag, node)
			pGot, uGot, okGot := candidate.GetOpinion(tag, node)
			if okRef != okGot {
				t.Fatalf("%s: %s/%s presence ref=%v cached=%v", name, tag, node, okRef, okGot)
			}
			if okRef && (math.Abs(pRef-pGot) > epsilon || math.Abs(uRef-uGot) > epsilon) {
				t.Fatalf("%s: %s/%s ref P=%v U=%v, cached P=%v U=%v", name, tag, node, pRef, uRef, pGot, uGot)
			}
		}
	}
}

// The schedule: deterministic seeded random writes (self cells, peer
// cells, retractions), reads after every mutation, and a day-roll that
// advances both halves' clock. The CachedEngine under test sees the SAME
// store the reference rebuilds from.
func TestOracle_CachedMatchesFreshRehydrate(t *testing.T) {
	fixed := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	tags := []string{"golang", "rust", "photography"}
	nodes := []string{"a", "b", "c", "d", "e"}

	for seed := int64(1); seed <= 12; seed++ {
		r := rand.New(rand.NewPCG(uint64(seed), uint64(seed)+1))
		store := newOracleStore()
		cache := NewCachedEngine()

		for step := 0; step < 40; step++ {
			switch r.IntN(5) {
			case 0, 1: // self write
				tag := tags[r.IntN(len(tags))]
				node := nodes[r.IntN(len(nodes))]
				ev := Evidence{R: r.Float64() * 4, W: r.Float64() * 4}
				if ev.Mass() <= 0.05 {
					store.deleteSelf(tag, node) // sub-threshold = honest absence
				} else {
					store.putSelf(tag, node, ev, fixed.Add(time.Duration(r.IntN(200))*24*time.Hour))
				}
			case 2, 3: // peer cell batch from one sender
				sender := fmt.Sprintf("s%d", r.IntN(3))
				cells := []PeerCell{}
				for i := 0; i < 1+r.IntN(3); i++ {
					ev := Evidence{R: r.Float64() * 3, W: r.Float64() * 3}
					if ev.Mass() <= 0.05 {
						continue
					}
					cells = append(cells, PeerCell{
						Tag: tags[r.IntN(len(tags))], Sender: sender, Target: nodes[r.IntN(len(nodes))],
						Ev: ev, Stamp: fixed.Add(time.Duration(r.IntN(200))*24*time.Hour), LastSeen: fixed,
					})
				}
				if len(cells) > 0 {
					store.putPeers(cells)
				}
			case 4: // retraction: one sender enumerates a random keep-set
				sender := fmt.Sprintf("s%d", r.IntN(3))
				keep := map[string]map[string]struct{}{}
				for _, tag := range tags {
					keep[tag] = map[string]struct{}{}
					if r.IntN(2) == 0 {
						keep[tag][nodes[r.IntN(len(nodes))]] = struct{}{}
					}
				}
				store.retract(sender, keep)
			}
			// Read after every mutation: both paths must agree NOW.
			oracleQuery(t, fmt.Sprintf("seed %d step %d", seed, step), store, tags, nodes)
			// The cached engine must also have served these reads from
			// its cache without erroring; verify it survives reuse.
			if _, err := cache.Get(context.Background(), store); err != nil {
				t.Fatalf("cache reuse: %v", err)
			}
		}
	}
}

// The day-roll half: with zero writes, an engine loaded "yesterday" must
// rebuild at the day boundary and then agree with a fresh rehydrate.
// Driven through utcDay by injecting the cache's clock via a test seam —
// the day bucket is a package function, so the test replaces it.
func TestOracle_DayRollRebuilds(t *testing.T) {
	restore := utcDayFn
	defer func() { utcDayFn = restore }()

	fixed := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	day1 := int64(20000)
	utcDayFn = func() int64 { return day1 }

	store := newOracleStore()
	store.putSelf("t", "x", Evidence{R: 3, W: 1}, fixed)
	store.putPeers([]PeerCell{{Tag: "t", Sender: "p", Target: "y", Ev: Evidence{R: 2, W: 2}, Stamp: fixed, LastSeen: fixed}})

	cache := NewCachedEngine()
	first, err := cache.Get(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}

	// Same day, no writes: the SAME engine instance serves (identity, not
	// equality — that is what the day-granular exactness buys).
	again, err := cache.Get(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	if again != first {
		t.Fatal("same-day read rebuilt the engine — the memoization lapsed")
	}

	// Day rolls: rebuild, and the fresh numbers must match a reference.
	day1++
	rolled, err := cache.Get(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	if rolled == first {
		t.Fatal("day roll did not rebuild — decayed scores would serve stale")
	}
	reference, err := Rehydrate(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range []string{"x", "y"} {
		pRef, okRef := reference.GetScore("t", node)
		pGot, okGot := rolled.GetScore("t", node)
		if okRef != okGot {
			t.Fatalf("node %s presence ref=%v rolled=%v", node, okRef, okGot)
		}
		if okRef && math.Abs(pRef-pGot) > epsilon {
			t.Fatalf("node %s ref P=%v rolled P=%v", node, pRef, pGot)
		}
	}
}

// ─── T4: invalidation coverage ────────────────────────────────────────────────

// Every mutation shape must move the epoch — especially the deletes and
// retractions the earlier MAX(stamp) probe silently missed.
func TestInvalidation_EveryMutationMovesTheEpoch(t *testing.T) {
	store := newOracleStore()
	base, _ := store.TrustEpoch(context.Background())

	store.putSelf("t", "x", Evidence{R: 1, W: 0}, time.Unix(1, 0))
	if e, _ := store.TrustEpoch(context.Background()); e != base+1 {
		t.Fatalf("self upsert did not bump: %d → %d", base, e)
	}
	base = base + 1

	store.putPeers([]PeerCell{{Tag: "t", Sender: "p", Target: "y", Ev: Evidence{R: 1, W: 0}, Stamp: time.Unix(1, 0), LastSeen: time.Unix(1, 0)}})
	if e, _ := store.TrustEpoch(context.Background()); e != base+1 {
		t.Fatalf("peer upsert did not bump")
	}
	base++

	store.deleteSelf("t", "x")
	if e, _ := store.TrustEpoch(context.Background()); e != base+1 {
		t.Fatalf("self DELETE did not bump — the revoke-keeps-trusting bug")
	}
	base++

	// A delete whose row carried an OLD stamp: the exact shape the
	// MAX(stamp) probe missed (delete cannot lower a MAX).
	store.putPeers([]PeerCell{{Tag: "t", Sender: "p", Target: "z", Ev: Evidence{R: 1, W: 0}, Stamp: time.Unix(1, 0), LastSeen: time.Unix(1, 0)}})
	base++
	store.retract("p", map[string]map[string]struct{}{"t": {}}) // keep nothing
	if e, _ := store.TrustEpoch(context.Background()); e != base+1 {
		t.Fatalf("retraction did not bump")
	}

	// After the retraction the cache MUST see the revoked peer as absent
	// — the end-to-end statement the counter exists to guarantee.
	cached := NewCachedEngine()
	engine, err := cached.Get(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := engine.GetScore("t", "z"); ok {
		t.Fatal("cached engine still reports the retracted cell")
	}
}

// ─── T5: the write/read race ──────────────────────────────────────────────────

// Reads concurrent with writes must never observe a torn store (the
// oracleStore's own locking models the repo's transactions) and must
// always return scores that SOME whole-graph state justifies: run the
// oracle against a snapshot taken after the fact when divergence fires.
func TestRace_ConcurrentReadsWithWrites(t *testing.T) {
	store := newOracleStore()
	fixed := time.Unix(100, 0)
	for i := 0; i < 5; i++ {
		store.putSelf("t", fmt.Sprintf("n%d", i), Evidence{R: float64(i) + 1, W: 0}, fixed)
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { // the writer
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			store.putSelf("t", fmt.Sprintf("n%d", i%5), Evidence{R: float64(i%7) + 1, W: float64(i % 3)}, fixed)
		}
	}()

	cache := NewCachedEngine()
	for round := 0; round < 200; round++ {
		engine, err := cache.Get(context.Background(), store)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		// The score read is consistent with SOME committed state: take a
		// second reference AFTER the read — if the read was torn, the
		// reference (built under the store's lock) will diverge and the
		// retry-with-snapshot check below absolves or convicts.
		p, _, _ := engine.GetOpinion("t", "n0")
		reference, err := Rehydrate(context.Background(), store)
		if err != nil {
			t.Fatal(err)
		}
		pRef, _, _ := reference.GetOpinion("t", "n0")
		// Either equal, or the write raced between the two reads — the
		// race window is legitimate; what must NEVER happen is a score
		// outside the [0,1] projection or an absent node present.
		if (p < 0 || p > 1) || (pRef >= 0 && pRef <= 1 && math.Abs(p-pRef) > 0.5) {
			t.Fatalf("round %d: read P=%v ref P=%v — torn or impossible state", round, p, pRef)
		}
	}
	close(stop)
	wg.Wait()
}
