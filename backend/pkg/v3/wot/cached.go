package wot

import (
	"context"
	"sync"
	"time"
)

// ─── The shared cached engine (ticket 16) ─────────────────────────────────────
//
// The per-call wot.Rehydrate was the wasm tier's read storm: two full
// table scans plus two full-graph discount walks per READ, and the feed
// page ran several per screen. The fix is one engine per module instance,
// validated by the store's write counter (TrustEpoch) and the UTC day:
//
//   - the epoch catches every structural change (upserts, deletes,
//     retractions — wot_epoch's counter bumps inside the repo's mutation
//     methods, the only write paths, so no mutation can bypass it);
//   - the day catches decay: evidence relaxes toward the base rate on
//     the whole-day floor (ticket 08), so an engine loaded yesterday is
//     exact-stale past midnight even with zero writes. This is the same
//     documented property the explain sheet relies on ("exact on the
//     same whole day"), borrowed for reads.
//
// A failed load or probe answers nil WITHOUT caching the failure: the
// next read retries, and callers degrade to neutral-trust paths (each
// caller's own contract) rather than erroring.

// CachedEngine is one module's shared trust engine. Zero value is not
// usable — construct with NewCachedEngine. Safe for concurrent use.
type CachedEngine struct {
	mu     sync.Mutex
	engine *WoTEngine
	epoch  int64
	day    int64 // unix days of the load (UTC)
}

// NewCachedEngine builds the cache over the store.
func NewCachedEngine() *CachedEngine { return &CachedEngine{} }

// utcDay is time.Now's whole-day bucket — the decay granularity, so the
// cache's freshness claim ("same whole day") rides the same clock the
// arithmetic uses. A var seam so the oracle's day-roll test can advance
// the boundary; production never reassigns it.
var utcDayFn = func() int64 { return time.Now().UTC().Unix() / 86400 }

func utcDay() int64 { return utcDayFn() }

// Get answers the cached engine, rebuilding when the epoch moved or the
// UTC day rolled. A failed load or probe answers nil without caching the
// failure. A nil receiver answers nil: hand-built module graphs (the
// contract tests) skip Provision, and a nil cache degrading to the
// caller's neutral-trust path beats a panic on a read.
func (c *CachedEngine) Get(ctx context.Context, store WoTStore) (*WoTEngine, error) {
	if c == nil || store == nil {
		return nil, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	day := utcDay()
	prober, ok := store.(interface {
		TrustEpoch(ctx context.Context) (int64, error)
	})
	if ok && c.engine != nil && day == c.day {
		epoch, err := prober.TrustEpoch(ctx)
		if err == nil && epoch == c.epoch {
			return c.engine, nil
		}
	} else if !ok && c.engine != nil && day == c.day {
		// Stores without the probe (test fixtures): the day is the
		// only freshness axis — the documented same-day exactness.
		return c.engine, nil
	}

	engine, err := Rehydrate(ctx, store)
	if err != nil {
		return nil, err
	}
	c.engine = engine
	c.day = day
	// Record the epoch even when the probe is unavailable: the nil-probe
	// path above never compares it, and a probe that appears later (the
	// store swapping in) restarts from a full reload on the first call.
	if epoch, perr := prober.TrustEpoch(ctx); perr == nil {
		c.epoch = epoch
	}
	return c.engine, nil
}

// Invalidate drops the cached engine outright — the belt to the epoch
// probe's suspenders, for callers that KNOW a mutation just landed
// through a path the counter cannot see (test seams, direct engine
// writes). Production callers should not need it; the counter is
// complete by construction.
func (c *CachedEngine) Invalidate() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.engine = nil
	c.epoch = 0
	c.day = 0
	c.mu.Unlock()
}
