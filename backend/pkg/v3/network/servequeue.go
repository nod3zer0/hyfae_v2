package network

import (
	"sync"
	"time"
)

// ServeQueue is the weighted fair admission in front of outbound serving
// (relays-as-trackers ticket 06). It wraps the trust-gated ServePolicy —
// the gate still owns who may be served at all and what the welcome
// window still holds — and adds the scarcity arithmetic the gate does not
// know: when the serving capacity is free, anyone the gate admits is
// served; when it is scarce, each class gets its reserved share, blobs
// get a plane cap so they cannot crowd out event serving, and a peer
// repeatedly sending junk drops a class for the window.
//
// The control plane never goes through here: Have answers, fulfillment
// markers and rejects are emissions the fulfiller sends directly, which
// is the spec's "control > events > blobs" by construction — control
// answers cannot wait behind a blob.
//
// Classification is injected, not owned: the composition root wires the
// participation ledger's blended exchange ratio (70% 24h / 30% 7d, the
// ticket-05 arithmetic) and the follow/trust floor. The queue caches the
// verdict per peer for ClassificationTTL, so an admission never costs a
// store read, and a Sybil flood costs at most one read per peer per
// minute.
type ServeQueue struct {
	mu sync.Mutex

	inner ServePolicy

	// capacity is the serving capacity the shares divide. Live-settable
	// (the user-budget op), read without a lock on the hot path only
	// under mu.
	capacity int

	// active counts serves in flight, total and per plane, and per class
	// — the share arithmetic's inputs.
	active        int
	activeByPlane map[RequestClass]int
	activeByClass map[ServeClass]int

	// classify returns the peer's blended exchange ratio and evidence
	// volume (item equivalents); nil classifies nobody, and a peer with
	// no verdict is welcome-class, the honest default.
	classify func(peer string) (ratio, evidence float64)
	// trusted is the follow/trust floor inside the contributor share.
	trusted func(peer string) bool
	// junk is per-peer unwanted-traffic counts (the composition root's
	// decline hook feeds them); junkDemoteAt strikes demote the peer one
	// class for junkDemoteWindow.
	junk   map[string]int
	junkAt map[string]time.Time
	// lastGc stamps the per-peer maps' lazy GC (classifyVerdictsLocked):
	// ServeQueue has no goroutine of its own, so the admission path sweeps.
	lastGc   time.Time
	verdicts map[string]serveVerdict
	now      func() time.Time
	// blobLoad is the blob plane's in-flight counter (SetBlobLoad); the
	// plane cap reads it when scarce.
	blobLoad func() int
}

// serveVerdict is one peer's cached classification.
type serveVerdict struct {
	class ServeClass
	at    time.Time
}

// ServeClass is the fair-queue class an admission lands in.
type ServeClass int

const (
	// ServeContributor is a peer giving at least as much as it takes
	// (blended ratio ≥ the seed line, above the evidence floor), or a
	// trusted/followed peer — the floor inside the contributor share.
	ServeContributor ServeClass = iota
	// ServeWelcome is an unevidenced or balanced peer: the welcome
	// posture the serve gate already extends.
	ServeWelcome
	// ServeBestEffort is a peer taking measurably more than it gives.
	ServeBestEffort
)

// ServeQueue shares (relays-as-trackers ticket 06), percent of capacity.
// The contributor share carries the trusted-peer floor inside it; the
// three shares sum to the whole capacity, so a scarce node still serves
// every class — the leech's tenth is small, not zero.
const (
	ServeQueueContributorShare = 70
	ServeQueueWelcomeShare     = 20
	ServeQueueBestEffortShare  = 10
	// ServeQueueTrustedFloor is the direct-follow/trusted minimum inside
	// the contributor share: no flood of best-effort peers can push a
	// followed peer's ask out of the queue.
	ServeQueueTrustedFloor = 10
	// ServeQueueBlobShare caps in-flight blob serving when scarce — the
	// plane priority's blob side. Events have no such cap, so blob
	// traffic cannot starve them; control answers bypass the queue.
	ServeQueueBlobShare = 30
)

// junkDemoteAt is the unwanted-traffic count that demotes a peer one
// class, and junkDemoteWindow is how long the strikes stay counted.
const (
	junkDemoteAt     = 3
	junkDemoteWindow = 10 * time.Minute
)

// ClassificationTTL bounds how long one peer's verdict is reused, so an
// admission never costs a store read and a changing ratio still lands
// within a minute.
const ClassificationTTL = time.Minute

// BudgetServeQueueCapacity is the adaptive default serving capacity the
// shares divide: the fulfiller's own handler bound, one number for the
// plane, so the queue and the responder cannot disagree about how full
// "full" is. The user's budget op overrides it live.
const BudgetServeQueueCapacity = 64

// NewServeQueue wraps the serving policy with the fair queue. capacity is
// the adaptive default; the user's budget op replaces it live.
func NewServeQueue(inner ServePolicy, capacity int) *ServeQueue {
	return &ServeQueue{
		inner:         inner,
		capacity:      capacity,
		activeByPlane: make(map[RequestClass]int),
		activeByClass: make(map[ServeClass]int),
		junk:          make(map[string]int),
		junkAt:        make(map[string]time.Time),
		verdicts:      make(map[string]serveVerdict),
		now:           time.Now,
	}
}

// SetClassify installs the participation-ledger scorer. Composition time.
func (q *ServeQueue) SetClassify(fn func(peer string) (ratio, evidence float64)) {
	q.mu.Lock()
	q.classify = fn
	q.classifyVerdictsLocked()
	q.mu.Unlock()
}

// SetTrusted installs the follow/trust floor. Composition time.
func (q *ServeQueue) SetTrusted(fn func(peer string) bool) {
	q.mu.Lock()
	q.trusted = fn
	q.classifyVerdictsLocked()
	q.mu.Unlock()
}

// SetCapacity replaces the serving capacity live — the user-budget op's
// write target, no restart involved.
func (q *ServeQueue) SetCapacity(n int) {
	if n < 1 {
		n = 1
	}
	q.mu.Lock()
	q.capacity = n
	q.mu.Unlock()
}

// Capacity reports the current serving capacity.
func (q *ServeQueue) Capacity() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.capacity
}

// Active reports the current in-flight event serves against Capacity.
func (q *ServeQueue) Active() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.active
}

// classifyVerdictsLocked re-derives every cached verdict after the
// classifier or the floor changes, and lazily garbage-collects the
// per-peer maps: verdicts past their TTL and junk strikes whose demote
// window closed have no reader left, and ServeQueue has no goroutine of
// its own to sweep them — without this both maps grew one entry per
// distinct peer the node ever served, for the process's whole life.
// Throttled to once per ClassificationTTL so the admission path pays
// the walk once per TTL, not per request. Caller holds mu.
func (q *ServeQueue) classifyVerdictsLocked() {
	now := q.now()
	if now.Sub(q.lastGc) >= ClassificationTTL {
		q.lastGc = now
		for peer, v := range q.verdicts {
			if now.Sub(v.at) >= ClassificationTTL {
				delete(q.verdicts, peer)
				continue
			}
			v.class = q.classifyLocked(peer)
			q.verdicts[peer] = v
		}
		for peer, at := range q.junkAt {
			if now.Sub(at) > junkDemoteWindow {
				delete(q.junkAt, peer)
				delete(q.junk, peer)
			}
		}
		return
	}
	for peer, v := range q.verdicts {
		v.class = q.classifyLocked(peer)
		q.verdicts[peer] = v
	}
}

// classifyLocked derives the peer's class: trusted first (the floor),
// then the participation verdict against the spec's seed/leech lines.
// Caller holds mu.
func (q *ServeQueue) classifyLocked(peer string) ServeClass {
	if q.trusted != nil && q.trusted(peer) {
		return ServeContributor
	}
	if q.classify == nil {
		return ServeWelcome
	}
	ratio, evidence := q.classify(peer)
	switch {
	case evidence >= participationEvidenceFloor && ratio >= participationSeedRatio:
		return ServeContributor
	case evidence >= participationEvidenceFloor && ratio < participationLeechRatio:
		return ServeBestEffort
	default:
		return ServeWelcome
	}
}

// The classification thresholds, restated from the participation spec so
// the queue and the ledger's read op cannot drift apart: 1.25 seed line,
// 0.8 leech line, 16 item equivalents of evidence.
const (
	participationSeedRatio     = 1.25
	participationLeechRatio    = 0.8
	participationEvidenceFloor = 16
)

// classOf returns the peer's class, consulting the injected classifier at
// most once per TTL. Caller holds mu.
func (q *ServeQueue) classOf(peer string) ServeClass {
	if v, ok := q.verdicts[peer]; ok && q.now().Sub(v.at) < ClassificationTTL {
		return v.class
	}
	v := serveVerdict{class: q.classifyLocked(peer), at: q.now()}
	q.verdicts[peer] = v
	return v.class
}

// NoteJunk records one unwanted-traffic strike against a peer
// (relays-as-trackers ticket 06): the composition root's decline hook
// feeds it, and junkDemoteAt strikes inside the window demote the peer
// one class for junkDemoteWindow — junk lowers queue priority without
// ever making the peer unanswerable.
func (q *ServeQueue) NoteJunk(peer string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	now := q.now()
	if at, ok := q.junkAt[peer]; ok && now.Sub(at) > junkDemoteWindow {
		delete(q.junk, peer)
	}
	q.junk[peer]++
	q.junkAt[peer] = now
	if q.junk[peer] < junkDemoteAt {
		return
	}
	delete(q.junk, peer)
	if v, ok := q.verdicts[peer]; ok && q.now().Sub(v.at) < ClassificationTTL {
		switch v.class {
		case ServeContributor:
			v.class = ServeWelcome
		case ServeWelcome:
			v.class = ServeBestEffort
		}
		q.verdicts[peer] = v
	}
}

// shareFor is a class's reserved share of the capacity, in serves.
func (q *ServeQueue) shareFor(class ServeClass) int {
	share := 0
	switch class {
	case ServeContributor:
		share = ServeQueueContributorShare
	case ServeWelcome:
		share = ServeQueueWelcomeShare
	case ServeBestEffort:
		share = ServeQueueBestEffortShare
	}
	// Round up so a class with any claim at all keeps at least one slot:
	// a tenth of a small capacity is a floor, not a zero.
	n := q.capacity * share / 100
	if share > 0 && n < 1 {
		n = 1
	}
	return n
}

// blobCap is the blob plane's in-flight cap when scarce.
func (q *ServeQueue) blobCap() int {
	n := q.capacity * ServeQueueBlobShare / 100
	if n < 1 {
		n = 1
	}
	return n
}

// Begin records a serve starting and returns the class it was counted
// under — End must decrement the same class, because a peer's verdict can
// change (a junk demotion) between the Begin and the End, and decrementing
// the new class would corrupt the share arithmetic for everyone.
func (q *ServeQueue) Begin(requester string, plane RequestClass) ServeClass {
	q.mu.Lock()
	defer q.mu.Unlock()
	class := q.classOf(requester)
	q.active++
	q.activeByPlane[plane]++
	q.activeByClass[class]++
	return class
}

// End records a serve finishing, under the class Begin returned.
func (q *ServeQueue) End(requester string, plane RequestClass, class ServeClass) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.active > 0 {
		q.active--
	}
	if q.activeByPlane[plane] > 0 {
		q.activeByPlane[plane]--
	}
	if q.activeByClass[class] > 0 {
		q.activeByClass[class]--
	}
}

// SetBlobLoad installs the blob plane's in-flight counter (the rtc
// manager's ActiveBlobServes, via the composition root). The plane cap
// compares it against the blob share when capacity is scarce. nil means
// no blob load is known — the plane cap then never binds, the pre-ticket
// posture.
func (q *ServeQueue) SetBlobLoad(fn func() int) {
	q.mu.Lock()
	q.blobLoad = fn
	q.mu.Unlock()
}

// Decide admits or refuses one serving ask, the wrapped policy's own
// contract. Free capacity serves anyone the inner policy admits; scarce
// capacity admits per class share and per plane cap, and everything the
// queue refuses is the wrapped policy's decline shape — a rate-limit
// answer, never a silence.
func (q *ServeQueue) Decide(request ServeRequest) Decision {
	requester, what := request.Requester, request.Class
	q.mu.Lock()
	if q.capacity <= 0 || q.active < q.capacity {
		// Capacity is free: the spec's "serve anyone".
		q.mu.Unlock()
		return q.inner.Decide(request)
	}
	class := q.classOf(requester)
	classFull := q.activeByClass[class] >= q.shareFor(class)
	planeFull := what == AskBlob && q.blobLoad != nil && q.blobLoad() >= q.blobCap()
	if !classFull && !planeFull {
		q.mu.Unlock()
		return q.inner.Decide(request)
	}
	q.mu.Unlock()
	return Decision{Verdict: VerdictUnknown, Reason: "serve-queue-scarce", Locations: what == AskLocation}
}
