package network

// emission_limiter.go — the emitter-side counterpart to budgets.go
// (flood-control ticket 01). Every anti-amplification mechanism this
// package already has (jitter, delta-suppression, the welcome
// allowance) protects a RESPONDER from over-answering. Nothing
// protected a feature module's ingestion handler from over-accepting:
// moderation, community, post, comment, wiki and rating each carried
// their own "no trust/volume gate exists yet" admission, copy-pasted
// module to module rather than fixed once.
//
// EmissionLimiter is that fix, generic across kinds on purpose: it
// knows nothing about what a rating, a flag, or a wiki revision IS —
// it counts (pubkey, kind) occurrences inside a sliding window and
// compares the count to a limit the caller supplies. The caller (each
// feature module) decides which named budget in budgets.go applies to
// which of its own kinds; this file only does the counting.
//
// Trust classification deliberately does NOT route through
// ServePolicy/TrustGated — those are wired onto Fulfiller in the
// composition root (cmd/hyfae_ffi), and threading
// a live ServePolicy into every feature module would need new
// composition-root plumbing this ticket does not add. Instead,
// ClassifyTrust (serve_policy.go) reuses ServePolicy's own
// ServingTrustLine/ServingDistrustLine thresholds and Verdict type
// against whatever WoT opinion a caller already has to hand — every
// wired module already rehydrates its own WoT engine for other
// reasons, so this is zero new wiring, same trust vocabulary.

import (
	"sync"
	"time"
)

// emissionKey identifies one sender's traffic in one kind.
type emissionKey struct {
	pubkey string
	kind   int
}

// emissionWindowState is one sender/kind's running count inside the
// current window.
type emissionWindowState struct {
	start time.Time
	count int
}

// EmissionLimiter is one node's local, purely-in-memory emission
// ledger. Never shared over the wire, never coordinated with other
// nodes — the same "local accounting only" posture every other budget
// in this package already has.
type EmissionLimiter struct {
	mu          sync.Mutex
	now         func() time.Time
	windows     map[emissionKey]*emissionWindowState
	lastPruneAt time.Time
}

// NewEmissionLimiter constructs a limiter. now defaults to time.Now —
// tests supply a fixed clock the same way budgets_test.go's siblings
// do.
func NewEmissionLimiter(now func() time.Time) *EmissionLimiter {
	if now == nil {
		now = time.Now
	}
	return &EmissionLimiter{
		now:     now,
		windows: make(map[emissionKey]*emissionWindowState),
	}
}

// Allow reports whether one more event of this kind from this pubkey
// fits inside its budget, and records the attempt if so. verdict comes
// from ClassifyTrust (or any caller-side trust read using the same
// three states): VerdictTrusted is never capped, VerdictDistrusted is
// never allowed, VerdictUnknown is metered against unknownLimit per
// EmissionWindow. unknownLimit <= 0 is treated as "never allowed" —
// there is no uncapped-by-omission footgun here, unlike a bare zero
// value meaning "no limit" would be.
func (l *EmissionLimiter) Allow(pubkey string, kind int, verdict Verdict, unknownLimit int) bool {
	switch verdict {
	case VerdictTrusted:
		return true
	case VerdictDistrusted:
		return false
	default:
		if pubkey == "" {
			// Nothing to key a budget on — same "unknown, not a free
			// pass" posture ServePolicy takes for an empty requester.
			return false
		}
		return l.consume(pubkey, kind, unknownLimit)
	}
}

func (l *EmissionLimiter) consume(pubkey string, kind int, limit int) bool {
	if limit <= 0 {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.pruneLocked(now)
	key := emissionKey{pubkey: pubkey, kind: kind}
	w := l.windows[key]
	if w == nil || now.Sub(w.start) >= EmissionWindow {
		w = &emissionWindowState{start: now}
		l.windows[key] = w
	}
	if w.count >= limit {
		return false
	}
	w.count++
	return true
}

// pruneLocked drops windows that closed at least one EmissionWindow
// ago, so a flood of fresh/sybil pubkeys (the exact threat model an
// "unknown" budget exists for) does not grow this map forever. Swept
// opportunistically — at most once per EmissionWindow, on whichever
// call happens to notice — rather than on a separate ticker, since
// nothing here needs sub-window precision.
func (l *EmissionLimiter) pruneLocked(now time.Time) {
	if !l.lastPruneAt.IsZero() && now.Sub(l.lastPruneAt) < EmissionWindow {
		return
	}
	l.lastPruneAt = now
	for key, w := range l.windows {
		if now.Sub(w.start) >= 2*EmissionWindow {
			delete(l.windows, key)
		}
	}
}

// aggregateKey is one kind's node-wide window: the same window shape a
// per-sender entry uses, keyed without a sender. The empty-pubkey key
// cannot collide with a real sender (Allow rejects empty pubkeys, and
// no wire event carries one).
func aggregateKey(kind int) emissionKey {
	return emissionKey{pubkey: "", kind: kind}
}

// AllowAggregate is the node-wide half of the ingest gate (the sweep's
// security M4): a per-sender budget bounds one key, and a botnet of N
// keys multiplies it. This method meters the SUM across senders for one
// kind inside one EmissionWindow, against the aggregate limit the
// caller supplies (BudgetAggregateIngest). Verdict semantics match
// Allow: trusted senders pass without consuming the aggregate — the
// ceiling exists for the unevidenced middle, not for vouched readers —
// distrusted senders are refused outright, and unknown senders consume
// one slot of the shared window. A module that gates a kind calls both
// this and Allow at the same seam; a sender whose own window has room
// can still be refused because the node's window does not.
func (l *EmissionLimiter) AllowAggregate(kind int, verdict Verdict, limit int) bool {
	switch verdict {
	case VerdictTrusted:
		return true
	case VerdictDistrusted:
		return false
	default:
		if limit <= 0 {
			return false
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.pruneLocked(now)
	key := aggregateKey(kind)
	w := l.windows[key]
	if w == nil || now.Sub(w.start) >= EmissionWindow {
		w = &emissionWindowState{start: now}
		l.windows[key] = w
	}
	if w.count >= limit {
		return false
	}
	w.count++
	return true
}
