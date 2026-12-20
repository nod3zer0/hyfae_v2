package main

// wire_wot_trust.go — the WoT leg of the serving gate (relays-as-trackers
// ticket 05), which needs a file of its own for one reason: the answer has to
// be cheap, and reading this codebase's trust graph is not cheap.
//
// The graph has no resident engine in this binary. Every consumer — the feed
// builder, moderation, the wiki, rating — calls wot.Rehydrate on its own
// operation, because the cold rebuild is what makes a direct-trust change take
// effect on the next read. On the feed path that is fine: one rebuild serves a
// hundred posts, and the caller is a human waiting for a screen. On the serving
// path it is the wrong shape entirely. An OnFetch or OnDiscovery arrives from an
// unauthenticated socket, from anybody, at whatever rate they like, and the
// rebuild is O(tags × nodes) over the whole graph plus two store reads. That is
// doctrine 3's exact failure shape — a cheap inbound request buying an expensive
// local computation — and the attacker chooses the rate.
//
// So the read is cached, and cached in the one place that can be honest about
// it: a snapshot of one materialisation, memoised per pubkey, refreshed off the
// request path. Staleness here is bounded by servingTrustTTL and costs a gate
// decision made on a graph up to that old. Blocking the request path to avoid it
// would trade a bounded staleness for an unbounded queue behind a database read,
// which is the trade this file exists to refuse.
//
// What is deliberately NOT cached: the follow graph and the contribution
// ledger's tally. Both are in-memory maps the composition root already holds,
// so caching them would only add a second copy to keep in sync.

import (
	"context"
	"log"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// servingTrustTTL is how long one materialisation of the trust graph answers for
// — one minute, which is a rating the user just gave taking effect on the next
// stranger who asks, against a rebuild per minute per busy node rather than one
// per inbound event. There is no timer: the refresh is triggered by a request
// that finds the snapshot old, so an idle node reloads nothing at all.
var servingTrustTTL = time.Minute

// servingTrustRetry is how long a failed reload is left alone. Without it, a
// store that cannot answer turns every inbound want into another whole-graph
// read — the amplification this file exists to prevent, arriving through the
// error path instead of the success path.
var servingTrustRetry = 15 * time.Second

// servingTrustLoadTimeout bounds one rebuild's two store reads, on the same
// 5-second budget every other store read in this binary uses. A load that
// overruns is a stale snapshot, which the caller already knows how to serve from.
var servingTrustLoadTimeout = 5 * time.Second

// trustAnswer is one pubkey's projection, as the gate wants it: the value and
// whether there is a value at all. The second field is the entire reason this is
// a struct and not a map[string]float64 — a missing key and a stored 0.0 mean
// different verdicts, and the read that had both available (wot.OverallScore)
// throws one of them away. See wot.OverallOpinion for the read that does not.
type trustAnswer struct {
	score float64
	known bool
}

// trustRead is one materialisation of the trust graph, plus the answers read off
// it. engine is safe for concurrent reads on its own; answers is not, which is
// why every call goes through servingTrust's mutex.
type trustRead struct {
	engine *wot.WoTEngine
	// answers memoises per pubkey for this snapshot's lifetime: an
	// OverallOpinion is a walk of every tag, and a requester's want-list burst
	// asks the same question dozens of times.
	answers map[string]trustAnswer
	readAt  time.Time
}

// opinion returns pk's projection, computing it once per snapshot. Callers hold
// servingTrust.mu (the memo is a write).
func (r *trustRead) opinion(pk string) (float64, bool) {
	if a, ok := r.answers[pk]; ok {
		return a.score, a.known
	}
	score, known := r.engine.OverallOpinion(pk)
	r.answers[pk] = trustAnswer{score: score, known: known}
	return score, known
}

// topicOpinion is the per-tag read used by sharing's trusted audience. The
// separate key namespace prevents a topic answer from poisoning the overall one.
func (r *trustRead) topicOpinion(tag, pk string) (float64, bool) {
	key := "topic\x00" + tag + "\x00" + pk
	if a, ok := r.answers[key]; ok {
		return a.score, a.known
	}
	score, known := r.engine.GetScore(tag, pk)
	r.answers[key] = trustAnswer{score: score, known: known}
	return score, known
}

// servingTrust is the gate's WoT input: a read of this node's trust graph that
// never blocks the request path and never answers "absent" with a number.
//
// It satisfies network.ServingInputs.Trust by method value. The nil *servingTrust
// answers unknown for everyone, which is the same posture as leaving the input
// out — but wireServePolicy leaves it out instead, so that a node with no trust
// store reports the reason the gate gives for a host that cannot tell, rather
// than the one it gives for a graph that has nothing to say.
type servingTrust struct {
	store wot.WoTStore
	now   func() time.Time

	mu sync.Mutex
	// current is the last successful materialisation. It is kept past its TTL on
	// purpose: a reload in flight means the caller serves the previous graph, not
	// a false "unknown", which for this consumer means the difference between a
	// stranger getting the welcome window and a follower of ours being treated as
	// one.
	current *trustRead
	// loading guards the one-reload-in-flight rule; nextTry is the backoff set
	// by a failed reload.
	loading bool
	nextTry time.Time
}

// newServingTrust returns a reader over the two persisted halves of the trust
// graph. A nil store is a host with no trust storage — the browser tier before
// its first sync — and answers unknown for everyone rather than pretending to an
// opinion.
func newServingTrust(store wot.WoTStore, now func() time.Time) *servingTrust {
	if now == nil {
		now = time.Now
	}
	return &servingTrust{store: store, now: now}
}

// warm takes the first materialisation synchronously, on the boot path, where a
// store read is what every other line of this Init cycle is already doing (see
// seedPeerRank). It exists so the first peer to ask anything after a restart is
// judged on the graph we have rather than on an empty one: answering "never
// heard of you" to a peer we have rated for years, for the length of one cold
// load, is the migration this ticket's acceptance refuses.
//
// A failure is logged and left: Trust keeps trying in the background, and every
// answer in the meantime is the honest unknown.
func (t *servingTrust) warm() {
	if t == nil || t.store == nil {
		return
	}
	read, err := loadTrustRead(t.store, t.now)
	if err != nil {
		log.Printf("Serving trust graph load: %v\n", err)
		return
	}
	t.mu.Lock()
	t.current = read
	t.mu.Unlock()
}

// Trust is the gate's WoT input: this node's projection for the requester, and
// whether it holds one at all.
func (t *servingTrust) Trust(requester string) (float64, bool) {
	if t == nil || requester == "" {
		return 0, false
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.current == nil {
		// The boot read failed, or there is no store. Serve unknown and try again
		// off this path; the backoff inside refresh is what keeps a burst of
		// strangers from turning that retry into a reload each time.
		t.refresh()
		return 0, false
	}
	if t.now().Sub(t.current.readAt) >= servingTrustTTL {
		// Stale, and stale-but-real beats fresh-but-blocking: the reload happens
		// behind this answer.
		t.refresh()
	}
	return t.current.opinion(requester)
}

// TrustTopic is the topic-scoped serving input. It shares the same bounded,
// off-request-path refresh lifecycle as the overall projection.
func (t *servingTrust) TrustTopic(tag, requester string) (float64, bool) {
	if t == nil || tag == "" || requester == "" {
		return 0, false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.current == nil {
		t.refresh()
		return 0, false
	}
	if t.now().Sub(t.current.readAt) >= servingTrustTTL {
		t.refresh()
	}
	return t.current.topicOpinion(tag, requester)
}

// refresh starts a background reload unless one is already running, the host has
// no trust storage, or the last attempt failed recently. Caller holds mu — which
// is what makes the in-flight guard a guard rather than a race.
func (t *servingTrust) refresh() {
	if t.loading || t.store == nil || t.now().Before(t.nextTry) {
		return
	}
	t.loading = true
	go func() {
		read, err := loadTrustRead(t.store, t.now)
		t.mu.Lock()
		defer t.mu.Unlock()
		t.loading = false
		if err != nil {
			// Keep serving what we had. The snapshot is not invalidated by a
			// failed reload — a store hiccup must not blank the graph the gate is
			// deciding with, and an empty graph is a graph full of strangers.
			log.Printf("Serving trust graph reload: %v\n", err)
			t.nextTry = t.now().Add(servingTrustRetry)
			return
		}
		t.current = read
		t.nextTry = time.Time{}
	}()
}

// loadTrustRead rebuilds the engine and stamps the result with the clock read
// afterwards, so a slow rebuild does not come back already looking stale.
func loadTrustRead(store wot.WoTStore, now func() time.Time) (*trustRead, error) {
	ctx, cancel := context.WithTimeout(context.Background(), servingTrustLoadTimeout)
	defer cancel()
	engine, err := wot.Rehydrate(ctx, store)
	if err != nil {
		return nil, err
	}
	return &trustRead{engine: engine, answers: map[string]trustAnswer{}, readAt: now()}, nil
}
