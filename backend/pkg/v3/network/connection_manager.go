package network

import (
	"fmt"
	"golang.org/x/time/rate"
	"log"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ConnectionManager is the single stateful I/O chokepoint of the network layer.
// It owns the relay connection pool and one Dialer per transport, and it asks
// Rendezvous which endpoints to use, so every read from and write to the network
// flows through here. Higher layers hold one ConnectionManager and never open
// relay connections themselves.
//
// Responsibilities split cleanly:
//   - Rendezvous decides *which* endpoints (policy);
//   - ConnectionManager decides *how* to dial and reuse them (mechanism);
//   - it reports dial outcomes into NetworkView so future plans improve.
//
// Its methods also split by lifetime: Publish and Query are one-shot
// request/response; Subscribe opens a long-lived stream that BackgroundServices
// (Subscriber, Healer, Signaler) build on to maintain state across relay churn.
type ConnectionManager struct {
	rendezvous *Rendezvous
	view       *NetworkView
	// dialers holds one transport adapter per supported transport.
	dialers map[Transport]Dialer

	// SeedAnswerBudget overrides defaultSeedAnswerBudget for this manager: how
	// long one bootstrap seed gets to answer a recent read before the read
	// proceeds without it. Zero is the default; a negative value disables the
	// bound, which is what a test asserting the unbounded shape of a historical
	// read wants rather than a second code path.
	SeedAnswerBudget time.Duration

	// SubscriptionCatchUpCap overrides DefaultSubscriptionCatchUpCap for this
	// manager: how far back the re-stand of a dropped subscription may ask for,
	// counted from the moment of the re-stand. Zero is the default; a negative
	// value removes the floor, which is what a test asserting the uncapped
	// watermark wants rather than a second code path.
	SubscriptionCatchUpCap time.Duration

	// SubscriptionRetryBackoff overrides subRetryBackoff for this manager: how
	// long to wait before each consecutive re-stand of a dropped subscription.
	// nil is the production ladder; a test that has to watch more than one retry
	// replaces it rather than sleeping through a minute of real backoff.
	SubscriptionRetryBackoff []time.Duration

	mu sync.Mutex
	// conns is the live relay connection pool, keyed by relay ID. It is the only
	// place raw relay connections live.
	conns map[string]Conn
	// subCounts tracks how many live subscriptions we hold per relay ID, mirrored
	// into NetworkView so ranking can factor in how hard we lean on each relay.
	subCounts map[string]int
	leases    *relayLeaseBook
	// homePlanMu serializes anchor replacements, including their dials.
	// homeMu protects only the published lease map and epoch, so shutdown
	// never waits for a slow replacement dial.
	homePlanMu  sync.Mutex
	homeMu      sync.Mutex
	homeEpoch   uint64
	homeRemoved map[string]uint64
	home        map[string]*RelayLease
	homeEnabled bool
	responses   *responseBroker

	// relayRates is the per-relay AIMD request-pressure state (ADR 0054's
	// shared per-relay memory): a failure halves the allowance, a success
	// series recovers it toward the default. The request paths gate on
	// it, so a relay that signals pressure (closes, dropped requests,
	// NOTICE complaints) is asked slower before the planner even sinks
	// it.
	rateMu    sync.Mutex
	rateState map[string]*relayRateState

	// relayRefresher is ticket 18's recovery hook: installed by
	// modules/rendezvous (via SetRelayListRefresher), fired after a
	// total-unreachability bootstrap fallback actually gets through, so
	// the node doesn't just quietly keep using bootstrap/friend relays
	// forever without ever retrying its own real convergence set. Nil
	// until the composition root wires it; a fallback still succeeds
	// without one, it just skips the recovery nudge.
	relayRefresher RelayListRefresher
}

// RelayListRefresher is the sibling interface ticket 18's bootstrap-fallback
// recovery uses. modules/rendezvous.Rendezvous implements this (its
// RelayListChanged re-syncs and re-publishes this node's own relay list) —
// this package only needs the one method, not a dependency on that module.
type RelayListRefresher interface {
	RelayListChanged()
}

// SetRelayListRefresher installs the recovery hook ticket 18's
// total-unreachability fallback calls on success. Optional: a nil (or never
// set) refresher just means a fallback publish/query succeeds without
// triggering a recovery attempt.
func (c *ConnectionManager) SetRelayListRefresher(r RelayListRefresher) {
	c.relayRefresher = r
}

// NewConnectionManager creates a manager backed by the given planner and view.
// Register a Dialer for each supported transport before use.
func NewConnectionManager(rendezvous *Rendezvous, view *NetworkView) *ConnectionManager {
	c := &ConnectionManager{
		rendezvous: rendezvous,
		view:       view,
		dialers:    make(map[Transport]Dialer),
		conns:      make(map[string]Conn),
		subCounts:  make(map[string]int),
		leases:     newRelayLeaseBook(),
		home:       make(map[string]*RelayLease),
	}
	c.responses = newResponseBroker(c)
	return c
}

// EnableHomeAnchors opts a production connection manager into selecting
// and maintaining Home leases. Composer/planner tests leave this off so a
// bare target computation cannot cause unsolicited real network dials.
// Call before Start; convergence consumes it on its next plan pass.
func (c *ConnectionManager) EnableHomeAnchors() {
	c.homeEnabled = true
}

// SetRelayCapacity sets a resource ceiling, not a TCP-count target. The default
// is a conservative platform budget; the operating system may still refuse a
// lower number, in which case sustained pressure reduces the dynamic limit.
func (c *ConnectionManager) SetRelayCapacity(limit int) {
	c.leases.setCeiling(limit)
}

// RelayCapacityHealth reports admitted relays, reserved Home capacity, and any
// visible shortfall caused by resource admission.
func (c *ConnectionManager) RelayCapacityHealth() RelayCapacityHealth {
	return c.leases.health()
}

func (c *ConnectionManager) acquireRelay(role RelayRole, relayID string, kind relayLeaseKind) (*RelayLease, error) {
	c.mu.Lock()
	live := c.subCounts[relayID]
	c.mu.Unlock()
	maxSubscriptions := 0
	if facts, ok := c.view.RelayFact(relayID); ok {
		maxSubscriptions = facts.MaxSubscriptions
	}
	return c.leases.acquire(role, relayID, kind, maxSubscriptions, live)
}

// RegisterDialer adds a transport adapter. Call once per supported transport at
// startup (yggdrasil, wss, p2p, i2p, tor).
//
// A WSS dialer gets the NOTICE pressure feed installed here: the relay's
// own complaints (rate-limit lines, "your IP has been temporarily
// blocked", the closed/restricted prefixes) flow through its notice
// handler into relayRateFailure — the AIMD accounting's real arrival
// point. Without this the allowance tightened only when a publish error
// happened to carry a marker substring, while the relay's own NOTICE
// ("we have blocked you") went to the library's default logger and died
// there: the "no backoff, 64 rps while blocked" report. Dial failures
// stay liveness's domain (RecordDial), not pressure's.
func (c *ConnectionManager) RegisterDialer(d Dialer) {
	if wss, ok := d.(*WSSDialer); ok {
		wss.OnRelayPressure = func(addr, notice string) {
			if !publishRejected(fmt.Errorf("%s", notice)) {
				return
			}
			relayID, ok := c.view.RelayIDForAddress(addr)
			if !ok {
				// An address the registry never pinned: the notice has
				// no relay to punish. Dropped, not guessed.
				return
			}
			c.relayRateFailure(relayID)
		}
	}
	c.dialers[d.Transport()] = d
}

// dialConcurrency bounds how many endpoints one fan-out works over at once.
// High enough for any realistic plan (the five bootstrap seeds plus a user's
// pins fit inside one wave), low enough that a plan assembled against a wall of
// stale outbox entries cannot spray unbounded dials across the network.
//
// It is also the reason DefaultBootstrapRelays is kept at five rather than
// twelve: a second wave is still concurrent within itself but serial after the
// first, so seeds past a wave's worth buy redundancy with exactly the latency
// the day-zero path exists to avoid.
const dialConcurrency = 8

// fanOutEndpoints runs fn for every endpoint concurrently, bounded by
// dialConcurrency, and waits for all of them. fn records its own outcome into
// caller-owned per-index state: each goroutine owns index i and nothing else
// touches that slot, so no locking is needed here.
//
// Every fan-out in this file used to be a serial `for _, ep := range
// endpoints` loop, and serial sums the worst case instead of taking it: a
// relay that is down costs the full dial timeout merely to fail (measured on
// this tree's own WSSDialer — nos.lol and relay.nostr.band each at exactly the
// timeout from a network that cannot reach them, relay.damus.io at 0.7s), so
// one cold Query over the bootstrap set cost ~21s, ~20s of it waiting on
// relays that were never going to answer. That charge landed inline on the
// app's first reads. Concurrent, the cost is the slowest single endpoint.
//
// The figure to quote now, for the CURRENT seed set rather than the three-host
// one that number was measured against (cmd/relayprobe, 2026-10-24): dial plus
// an answered REQ for the app's own kinds is 0.19-0.69s per seed, so a cold
// read over all five costs about 0.7s, and an unreachable host lifts the floor
// to the 3s dial bound rather than adding to it. The read round trips joined
// the dials in being fanned out at the same time (see queryAll), which is what
// makes the second half of that sentence true: a seed that handshakes and then
// says nothing used to cost the transport's whole 10s budget serially, and the
// dials being parallel did not help it.
//
// What stays serial is everything observable: callers collect per-index
// results and assemble them in plan order afterwards, so merged note order,
// SeenOn origins, the subbed list, and the "last:" error keep exactly the
// values the serial loop produced. Nothing is raced into a shared slice, and
// no result depends on which relay answered first. Concurrency is also
// endpoint-keyed — the pool holds one Conn per relay and dial dedups
// concurrent callers — so two goroutines never drive one connection.
func fanOutEndpoints(endpoints []Endpoint, fn func(i int, ep Endpoint)) {
	sem := make(chan struct{}, dialConcurrency)
	var wg sync.WaitGroup
	for i, ep := range endpoints {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			fn(i, ep)
		}()
	}
	wg.Wait()
}

// dialStats counts the dial path's outcomes for the studies' leak
// diagnostics: dials vs pool hits, plus the pool's live entry count.
// dialSites aggregates dials by the caller's file:line — the ticket 13
// churn hunt needs to know WHO dials, not just how often: a storm whose
// source is the library's auto-reconnect looks identical to one whose
// source is a replan loop until the call sites are counted.
var dialStats struct {
	dials    atomic.Int64
	poolHits atomic.Int64
	sites    sync.Map // file:line -> *atomic.Int64
}

// DialStats reads the diagnostic counters.
func DialStats() (dials, poolHits int64) {
	return dialStats.dials.Load(), dialStats.poolHits.Load()
}

// DialSites snapshots the per-callsite dial counts, most-frequent first.
// The key is the caller's basename:line at the ConnectionManager.Dial /
// EnsureRelay boundary — the first app-level frame above dial().
func DialSites() []string {
	type siteCount struct {
		site  string
		count int64
	}
	out := []siteCount{}
	dialStats.sites.Range(func(key, value any) bool {
		out = append(out, siteCount{key.(string), value.(*atomic.Int64).Load()})
		return true
	})
	sort.Slice(out, func(i, j int) bool { return out[i].count > out[j].count })
	lines := make([]string, len(out))
	for i, sc := range out {
		lines[i] = fmt.Sprintf("%s=%d", sc.site, sc.count)
	}
	return lines
}

// recordDialSite attributes one dial to its caller's file:line.
func recordDialSite() {
	_, file, line, ok := runtime.Caller(2)
	if !ok {
		return
	}
	base := file
	if i := strings.LastIndexByte(base, '/'); i >= 0 {
		base = base[i+1:]
	}
	key := fmt.Sprintf("%s:%d", base, line)
	v, _ := dialStats.sites.LoadOrStore(key, &atomic.Int64{})
	v.(*atomic.Int64).Add(1)
}

// dialResult is one endpoint's outcome from dialAll.
type dialResult struct {
	conn  Conn
	err   error
	lease *RelayLease
}

// dialAll connects every endpoint concurrently. results[i] corresponds to
// endpoints[i]; a nil conn means that dial failed, with its error preserved.
func (c *ConnectionManager) dialAll(endpoints []Endpoint) []dialResult {
	results := make([]dialResult, len(endpoints))
	fanOutEndpoints(endpoints, func(i int, ep Endpoint) {
		results[i].conn, results[i].err = c.dial(ep)
	})
	return results
}

func (c *ConnectionManager) dialAllQueries(endpoints []Endpoint, role RelayRole) []dialResult {
	results := make([]dialResult, len(endpoints))
	fanOutEndpoints(endpoints, func(i int, ep Endpoint) {
		lease, err := c.acquireRelay(role, ep.Relay.ID, leaseQuery)
		if err != nil {
			results[i].err = err
			return
		}
		results[i].lease = lease
		results[i].conn, results[i].err = c.dial(ep)
		if results[i].err != nil {
			c.leases.recordOutcome(results[i].err)
		}
	})
	return results
}

// defaultSeedAnswerBudget bounds one round trip to a bootstrap seed on a recent
// read (user-testing ticket 02); ConnectionManager.SeedAnswerBudget overrides it
// per manager. It is shorter than the transport's own budget
// because the seeds are interchangeable: measured with cmd/relayprobe on
// 2026-10-24 the seed set answered a REQ for the app's own kinds in 34-191 ms,
// so five seconds is twenty-five times the slowest host that answered with an
// order of magnitude of patience left for a test user on a bad mobile link,
// while still being half the transport's 10s — i.e. this timer fires only on a
// host that was going to cost the long one anyway.
//
// It is deliberately NOT applied to QueryHistorical reads. Backfill is where a
// single slow relay may be the only holder of the thing being looked for, and
// it runs off the pump rather than in front of a first paint, so there
// completeness outranks the latency this trades away.
const defaultSeedAnswerBudget = 5 * time.Second

// queryRound is one endpoint's outcome from Query's read phase.
type queryRound struct {
	notes []Note
	err   error
	// rateLimited marks a round the AIMD gate skipped before any wire
	// traffic: a pacing decision of our own, not the relay's answer.
	// Health recording (RecordDial, the failover ring, the lease
	// outcome) skips it — a denial must not read as the relay
	// misbehaving, and with the sweep's per-author gap demand running
	// thousands of asks per second through one relay's 64 rps budget,
	// every denied round used to append a failure-ring entry (the
	// window's whole ring copied per append: 118 GB of allocation in
	// the profiled 80s run) and mark the relay's liveness stale.
	rateLimited bool
}

// queryAll runs the read phase concurrently. The case it exists for is the one
// dialAll cannot catch: a relay that handshakes and then never answers. The
// read loop used to be serial, so that host cost the transport's whole query
// budget ADDED to every other relay's — two silent seeds charged a cold read
// twenty seconds for information nobody was waiting on — and nothing about it
// looked like a failure, because no error arrives. Concurrent, the set costs
// its slowest relay; bounded (seedsOnly, recent reads), the slowest relay costs
// the manager's SeedAnswerBudget and is reported as silent instead of being
// waited on.
//
// rounds[i] corresponds to endpoints[i]; an endpoint whose dial failed gets a
// zero round, since dialAll's error is the caller's to report. Concurrency is
// endpoint-keyed exactly as dialAll's is — the pool holds one Conn per relay —
// so two goroutines never drive one connection.
func (c *ConnectionManager) queryAll(endpoints []Endpoint, dials []dialResult, filter Filter, seedsOnly bool) []queryRound {
	rounds := make([]queryRound, len(endpoints))
	budget := time.Duration(0)
	if filter.AnswerBudget > 0 {
		// The caller's own per-filter bound wins: a read running inside
		// a foreground handler sets this exactly so a silent relay
		// cannot hold the request past the caller's deadline, whatever
		// endpoint set the plan picked.
		budget = filter.AnswerBudget
	} else if seedsOnly && filter.Mode != QueryHistorical {
		budget = c.SeedAnswerBudget
		if budget == 0 {
			budget = defaultSeedAnswerBudget
		}
	}
	fanOutEndpoints(endpoints, func(i int, ep Endpoint) {
		if dials[i].err != nil || dials[i].conn == nil {
			return
		}
		// The AIMD gate, same as the publish path: a relay under
		// pressure sits this query round out. The skip is an ERROR, not
		// an empty round: a nil-err zero round reads to the caller as
		// "the relay had nothing", which would bound a pending fetch on
		// our own pacing decision - the difference between "try again
		// later" and "there is nothing there".
		if !c.relayRateAllow(ep.Relay.ID) {
			rounds[i] = queryRound{err: errRateLimited(ep.Relay.ID), rateLimited: true}
			return
		}
		// Network-pooling ticket 01: a relay whose fetched NIP-11 facts
		// declare a max_limit clamps this endpoint's page request to it —
		// asking for more would be silently capped by the relay anyway,
		// which makes an incomplete page look like "everything there is".
		// Unknown facts never shrink a request.
		perEndpoint := filter
		if facts, ok := c.view.RelayFact(ep.Relay.ID); ok && facts.MaxLimit > 0 && perEndpoint.Limit > facts.MaxLimit {
			perEndpoint.Limit = facts.MaxLimit
		}
		rounds[i] = queryOne(ep, dials[i].conn, perEndpoint, budget)
	})
	return rounds
}

// queryOne reads from one already-dialled relay, abandoning the read after
// budget when one is set.
//
// The abandoned read's goroutine is the honest price of a bound the transport
// does not offer itself, and it is bounded rather than leaked: the send is on a
// buffered channel, so the goroutine exits as soon as its own Query returns,
// which for the live WSSDialer is its own 10s ceiling (dialer_wss.go). The
// caller is unblocked at the budget either way; what the extra goroutine costs
// is one stack for a few seconds on a read that has already been written off.
func queryOne(ep Endpoint, conn Conn, filter Filter, budget time.Duration) queryRound {
	if budget <= 0 {
		notes, err := conn.Query(filter)
		return queryRound{notes: notes, err: err}
	}
	done := make(chan queryRound, 1)
	go func() {
		notes, err := conn.Query(filter)
		done <- queryRound{notes: notes, err: err}
	}()
	select {
	case round := <-done:
		return round
	case <-time.After(budget):
		// Wording matters: this is not a transport error and not a relay
		// refusing us, it is a relay that said nothing, and a report that says
		// "no answer" is the one a reader can act on (ticket 02's "reported as
		// such rather than hanging the first query").
		return queryRound{err: fmt.Errorf("network: %s gave no answer within %s", ep.Relay.ID, budget)}
	}
}

// Publish sends a note to every endpoint Rendezvous selects for it: the author's
// outbox for discovery plus the inbox relays of everyone the note addresses. The
// post-vs-reply distinction lives entirely in the note's recipient set, so this
// method has no special cases.
//
// Fan-out is best-effort: a failed relay is skipped and the next is tried.
// Returns an error only when every endpoint failed, and every fallback this
// method knows about (ticket 18) also failed.
// relayRateState is one relay's AIMD request-pressure state. The
// pattern is the TCP congestion control's: a failure halves the
// allowance, a success series recovers it toward the default.
// Self-tuning by design - no configured per-relay numbers to guess.
type relayRateState struct {
	lim *rate.Limiter
	// fails and streak are read and written from concurrent publish and
	// query goroutines (each relay's fan-out legs run in parallel), so
	// their accounting is mutex-guarded; lim is safe on its own.
	mu     sync.Mutex
	fails  int
	streak int
}

const (
	// relayRateDefault is the steady-state request rate per relay. It is
	// deliberately generous - sixty-four requests per second with a
	// burst of one hundred and twenty-eight - because the AIMD's value
	// is REACTING to pressure signals, not preemptively throttling a
	// healthy relay: a relay that never signals gets asked at full
	// speed, and two failures halve the allowance long before any
	// operator's threshold is threatened. The floor (one request per
	// eight seconds) keeps a punished relay provable.
	relayRateDefault = rate.Limit(64)
	relayRateBurst   = 128
	// relayRateFloor keeps a repeatedly punished relay at one request
	// per eight seconds instead of zero - a relay that recovers must be
	// able to say so.
	relayRateFloor = rate.Limit(0.125)
	// relaySuccessRecover is the success streak that restores one step
	// of allowance: five sends that neither failed nor drew a
	// rate-limit signal.
	relaySuccessRecover = 5
)

// errRateLimited names the pacing skip: the caller must be able to tell
// "we chose not to ask right now" from "the relay had nothing".
func errRateLimited(relayID string) error {
	return fmt.Errorf("relay %s: rate-limited, backing off", relayID)
}

// publishRejected classifies one wire-publish error as a relay-side
// REJECTION — a rate-limit or block answer, not a transport failure.
// These are the AIMD pressure signals: the relay is telling us to slow
// down, and the allowance must tighten. Transport failures (dial
// errors, dead connections) are liveness's domain, not pressure's.
func publishRejected(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, marker := range []string{
		"rate-limited",
		"rate limited",
		"temporarily blocked",
		"blocked:",
		"restricted:",
		"auth-required",
		"pow:",
		"too much", // "you are noting too much", damus's phrasing
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

// RelayPressureSnapshot reads one relay's AIMD state for reporting (the
// relay detail page): the current allowance in requests per second, the
// consecutive failure count, and whether the state has ever left the
// default (hasPressure distinguishes "healthy, never punished" from
// "healthy again after punishment" - both read 2 rps).
func (c *ConnectionManager) RelayPressureSnapshot(relayID string) RelayPressure {
	r := c.relayRateFor(relayID)
	c.rateMu.Lock()
	defer c.rateMu.Unlock()
	return RelayPressure{
		ReqPerSec: float64(r.lim.Limit()),
		Failures:  r.fails,
		Punished:  r.fails > 0 || r.lim.Limit() < relayRateDefault,
	}
}

// RelayPressure is the AIMD state's report shape.
type RelayPressure struct {
	ReqPerSec float64 `json:"reqPerSec"`
	Failures  int     `json:"failures"`
	Punished  bool    `json:"punished"`
}

func (c *ConnectionManager) relayRateFor(relayID string) *relayRateState {
	c.rateMu.Lock()
	defer c.rateMu.Unlock()
	if c.rateState == nil {
		c.rateState = make(map[string]*relayRateState, 8)
	}
	r, ok := c.rateState[relayID]
	if !ok {
		r = &relayRateState{lim: rate.NewLimiter(relayRateDefault, relayRateBurst)}
		c.rateState[relayID] = r
	}
	return r
}

// relayRateAllow spends one request token for the relay, false when the
// AIMD allowance is exhausted - the caller skips this relay this round
// and the queue's retry returns to it.
func (c *ConnectionManager) relayRateAllow(relayID string) bool {
	return c.relayRateFor(relayID).lim.Allow()
}

// relayRateFailure records one failed request to the relay: two
// consecutive failures halve the allowance, floored at relayRateFloor.
func (c *ConnectionManager) relayRateFailure(relayID string) {
	r := c.relayRateFor(relayID)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fails++
	r.streak = 0
	if r.fails >= 2 {
		lim := r.lim.Limit() / 2
		if lim < relayRateFloor {
			lim = relayRateFloor
		}
		r.lim.SetLimit(lim)
	}
}

// relayRateSuccess records one successful request; a streak of
// relaySuccessRecover recovers one AIMD step toward the default and
// clears the failure count.
func (c *ConnectionManager) relayRateSuccess(relayID string) {
	r := c.relayRateFor(relayID)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.streak++
	if r.streak >= relaySuccessRecover {
		r.fails = 0
		lim := r.lim.Limit() * 3 / 2
		if lim > relayRateDefault {
			lim = relayRateDefault
		}
		if r.lim.Limit() < relayRateDefault {
			r.lim.SetLimit(lim)
		}
	}
}

func (c *ConnectionManager) Publish(note Note) error {
	endpoints := c.rendezvous.GetPublishRelays(note)
	if len(endpoints) == 0 {
		// The same treatment Subscribe already got (ticket 35): a
		// day-zero node with no pins, no outbox, and no followers
		// would otherwise store a friend request or DM locally and
		// silently never send it -- Published: false, nothing
		// surfaced. A message that goes somewhere public is the
		// nostr model's own assumption, so the empty plan falls back
		// to the bootstrap seeds (lvp-finishing ticket 02).
		return c.publishTo(note, c.rendezvous.rankEndpoints(DefaultBootstrapRelays), "publish")
	}
	if err := c.publishTo(note, endpoints, "publish"); err != nil {
		// Ticket 18: this plan was NOT empty — it is the day-zero case's
		// opposite, a convergence set that went from populated to fully
		// unreachable (a coordinated outage, or "every relay dropped
		// everything" at once). Retry once against bootstrap relays plus
		// trusted friends' advertised relays, for this publish only —
		// never written back as this node's new pinned/outbox state,
		// which would be flapping on what may be a transient outage.
		if fallback := c.unreachableFallbackEndpoints(); len(fallback) > 0 {
			if ferr := c.publishTo(note, fallback, "publish"); ferr == nil {
				c.afterUnreachableFallback()
				return nil
			}
		}
		return err
	}
	return nil
}

// unreachableFallbackEndpoints is ticket 18's total-unreachability fallback
// candidate set: the static bootstrap seeds plus any relays trusted friends
// have advertised (NetworkView.TrustedFriendRelays — data already collected
// for ranking elsewhere, reused here for free). rankEndpoints dedupes by
// relay ID, so a friend who happens to also run a bootstrap seed does not
// produce a double dial.
func (c *ConnectionManager) unreachableFallbackEndpoints() []Endpoint {
	relays := append([]Relay{}, DefaultBootstrapRelays...)
	if c.view != nil {
		relays = append(relays, c.view.TrustedFriendRelays()...)
	}
	return c.rendezvous.rankEndpoints(relays)
}

// afterUnreachableFallback fires ticket 18's recovery hook, if one is
// installed, once a total-unreachability fallback actually got through. A
// quiet success on bootstrap/friend relays must not leave the node sitting
// there forever without ever retrying its real convergence set.
func (c *ConnectionManager) afterUnreachableFallback() {
	if c.relayRefresher != nil {
		c.relayRefresher.RelayListChanged()
	}
}

// Mirror re-publishes note verbatim to relays that do not already have it (those
// not in note.SeenOn), spreading trusted, high-quality content so more of the
// network sees it. It is the amplification counterpart to Publish: the note is
// copied unchanged — same author, same ID — not wrapped in a repost.
//
// Like Publish it is best-effort and returns an error only when every target
// failed, so DeliveryQueue can retry.
func (c *ConnectionManager) Mirror(note Note) error {
	return c.publishTo(note, c.rendezvous.GetMirrorRelays(note), "mirror")
}

// publishTo sends note to every endpoint, best-effort: a failed relay is skipped
// and recorded unhealthy. Returns an error only when every endpoint failed.
//
// Dials fan out concurrently (dialAll); the publishes themselves stay serial,
// and in plan order — go-nostr's Publish is not documented safe for concurrent
// use on one relay, and preserving order keeps the "last:" error the serial
// loop reported the same error, not one raced into place.
func (c *ConnectionManager) publishTo(note Note, endpoints []Endpoint, op string) error {
	if len(endpoints) == 0 {
		return fmt.Errorf("%s: no usable relay endpoints", op)
	}
	if err := c.prepareResponse(note, responseHandleForPublish(note), endpoints); err != nil {
		log.Printf("network: response listener setup for %s: %v", op, err)
	}
	dials := c.dialAll(endpoints)
	var lastErr error
	sent := 0
	accepted := []string{}
	failed := []string{}

	// No AIMD gate on the publish path, deliberately: the publishes are
	// new content fan-out and the fulfillment replies to explicit
	// fetches - traffic that tracks real demand, not the request volume
	// the limiter exists to pace. The delivery queue's own retry cadence
	// already paces this path; an AIMD skip here throttles a node's
	// serving under load and reads to the peers as an unreliable relay.
	for i, ep := range endpoints {
		conn, err := dials[i].conn, dials[i].err
		if err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", ep.Relay.ID, err))
			lastErr = err
			continue
		}
		if err := conn.Publish(note); err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", ep.Relay.ID, err))
			c.view.RecordDial(ep, err) // mark unhealthy so Rendezvous deprioritises it
			// A wire rejection is pressure the AIMD state must SEE
			// (the owner's relay-detail report: "no backoff, 64 rps"
			// while the relay answered "your IP has been temporarily
			// blocked" — the publish path's rejection never reached
			// relayRateFailure, so the allowance never tightened and
			// the queue kept hammering a relay that had blocked us).
			// The AIMD gate itself stays off the publish path (the
			// delivery queue owns pacing); only the ACCOUNTING moves.
			if publishRejected(err) {
				c.relayRateFailure(ep.Relay.ID)
			}
			lastErr = err
			continue
		}
		c.view.RecordPublishSuccess(ep.Relay.ID)
		c.relayRateSuccess(ep.Relay.ID)
		accepted = append(accepted, ep.Relay.ID)
		sent++
		c.markResponseAccepted(note, ep.Relay.ID)
		// The canary's probe input (main-functions ticket 06): this
		// relay now carries this note of ours. Recorded for every
		// publish, not just the author's own content — coordination
		// events and fulfilled content alike give the canary something
		// to re-request on the relay.
		if note.ID != "" {
			c.view.RecordPublishTarget(ep.Relay.ID, note.ID, time.Now())
			// Ticket 17's dedicated per-kind target: a no-op for every
			// kind outside CanaryIdentityKinds, so this call is
			// unconditional here the same way RecordPublishTarget above
			// is -- the filtering lives in the view, not at every call
			// site.
			c.view.RecordIdentityTarget(ep.Relay.ID, note.Kind, note.ID, time.Now())
		}
	}

	log.Printf("PUBLISH_TRACE op=%s kind=%d id=%s accepted=%v failed=%v", op, note.Kind, note.ID, accepted, failed)
	if sent == 0 && lastErr != nil {
		return fmt.Errorf("%s: all %d relay(s) failed, last: %w", op, len(endpoints), lastErr)
	}
	return nil
}

// Query performs a one-shot request/response: it fetches the stored notes that
// match filter from every endpoint Rendezvous selects, stamps each note with the
// relay it came from (SeenOn), and merges duplicates so a note seen on several
// relays is returned once with all its origins recorded.
//
// Fan-in is best-effort: a failed relay is skipped. An error is returned only
// when every endpoint failed to produce results.
//
// The dials fan out concurrently; the queries themselves run serially in plan
// order and the merge below is unchanged, so a note's position in out and its
// SeenOn origin list come out identical to the serial implementation's.
// Plan returns the endpoints a Query with this filter would dial — the
// same planner and the same bootstrap fallback Query itself applies,
// without issuing the query. The routing observability half of a
// best-effort read: a caller whose query failed (or never ran) can
// still report which relays were asked, which is different from never
// having been asked at all.
func (c *ConnectionManager) Plan(filter Filter) []Endpoint {
	var endpoints []Endpoint
	if filter.Mode == QueryHistorical {
		endpoints = c.rendezvous.GetHistoricalRelays(filter)
	} else {
		endpoints = c.rendezvous.GetOptimalRelays(filter)
	}
	if len(endpoints) == 0 && filter.FallbackToBootstrap {
		endpoints = c.rendezvous.rankEndpoints(DefaultBootstrapRelays)
	}
	return endpoints
}

func (c *ConnectionManager) Query(filter Filter) ([]Note, error) {
	// Foreground is the legacy default: these reads predate explicit
	// roles. Backfill/maintenance callers choose QueryRole explicitly so
	// the shared budget does not turn ordinary bootstrap reads into a
	// hard two-endpoint coverage failure.
	return c.QueryRole(RoleAttention, filter)
}

// QueryRole performs a source-directed read under an explicit in-flight query
// lease. Convergence cannot disconnect the socket until every read releases.
func (c *ConnectionManager) QueryRole(role RelayRole, filter Filter) ([]Note, error) {
	var endpoints []Endpoint
	if filter.Mode == QueryHistorical {
		endpoints = c.rendezvous.GetHistoricalRelays(filter)
	} else {
		endpoints = c.rendezvous.GetOptimalRelays(filter)
	}
	emptyPlan := len(endpoints) == 0
	// seedsOnly records WHICH set this read is asking, because the two sets
	// deserve different patience (see queryAll): the plan a node built from the
	// people it follows has one relay per author and no substitute, while the
	// seed set is interchangeable by construction.
	seedsOnly := false
	if emptyPlan && filter.FallbackToBootstrap {
		// Publish's own day-zero rule (lvp-finishing ticket 02), applied
		// to reads whose caller opted in: an empty plan that queries
		// nothing silently returns an empty answer that looks identical
		// to "the network has nothing", which for a fallback-enabled
		// read is never the message.
		endpoints = c.rendezvous.rankEndpoints(DefaultBootstrapRelays)
		seedsOnly = true
	}
	notes, ok, err := c.runQueryRound(role, endpoints, filter, seedsOnly)
	if ok {
		return notes, nil
	}
	// Ticket 18: emptyPlan already got its bootstrap try above. This is the
	// other case — a NON-empty plan where every endpoint still failed (a
	// coordinated outage, or "every relay dropped everything" at once).
	// Retry once against bootstrap relays plus trusted friends' advertised
	// relays, for this read only.
	if !emptyPlan && filter.FallbackToBootstrap {
		if fallback := c.unreachableFallbackEndpoints(); len(fallback) > 0 {
			fnotes, fok, _ := c.runQueryRound(role, fallback, filter, true)
			if fok {
				c.afterUnreachableFallback()
				return fnotes, nil
			}
		}
	}
	if err != nil {
		return nil, err
	}
	return notes, nil
}

// runQueryRound is Query's single dial-and-merge pass over one endpoint set,
// factored out so ticket 18's fallback retry can run the identical logic a
// second time against a different endpoint set without duplicating it.
//
// Fan-in is best-effort: a failed relay is skipped. ok reports whether at
// least one endpoint produced results; err carries the last failure, set
// whenever every endpoint failed (ok is false) — callers that go on to try a
// fallback should treat a non-nil err with ok false as "this round found
// nothing," not as fatal on its own.
func (c *ConnectionManager) runQueryRound(role RelayRole, endpoints []Endpoint, filter Filter, seedsOnly bool) ([]Note, bool, error) {
	dials := c.dialAllQueries(endpoints, role)
	defer func() {
		for _, result := range dials {
			result.lease.Release()
		}
	}()
	rounds := c.queryAll(endpoints, dials, filter, seedsOnly)
	var out []Note
	idx := make(map[string]int) // note ID -> position in out, for merging origins
	var lastErr error
	ok := false

	for di, ep := range endpoints {
		if dials[di].err != nil {
			lastErr = dials[di].err
			continue
		}
		notes, err := rounds[di].notes, rounds[di].err
		if err != nil {
			// A pacing denial never touched the wire: not a relay
			// failure (no rate punishment, no lease penalty, no
			// liveness write, no failover ring append), not evidence
			// for the caller's retry either — its error still fails
			// the round, but the relay's health record stays honest.
			if rounds[di].rateLimited {
				lastErr = err
				continue
			}
			c.relayRateFailure(ep.Relay.ID)
			c.leases.recordOutcome(err)
			c.view.RecordDial(ep, err)
			lastErr = err
			continue
		}
		c.relayRateSuccess(ep.Relay.ID)
		c.leases.recordOutcome(nil)
		ok = true
		for _, n := range notes {
			if n.ID != "" {
				if i, dup := idx[n.ID]; dup {
					out[i].SeenOn = appendUnique(out[i].SeenOn, ep.Relay.ID)
					continue
				}
				idx[n.ID] = len(out)
			}
			n.SeenOn = appendUnique(n.SeenOn, ep.Relay.ID)
			out = append(out, n)
		}
	}

	if !ok && lastErr != nil {
		return nil, false, fmt.Errorf("query: all %d relay(s) failed, last: %w", len(endpoints), lastErr)
	}
	return out, ok, nil
}

// Subscribe opens a long-lived subscription across the endpoints Rendezvous
// selects: matching notes from every relay are multiplexed onto one channel,
// each stamped with its origin relay (SeenOn), until the subscription is
// cancelled.
//
// Each endpoint's leg is held open for the subscription's whole life: when a
// relay's push stream dies — a backgrounded tab, a network handoff, a relay
// restart — this method's per-endpoint goroutine re-dials and re-stands the REQ
// from its own watermark rather than quietly ending that relay's contribution
// (streamFromRelay, subscription_liveness.go). What that does NOT cover is a plan
// that has gone stale rather than a socket that has gone down: relays this
// subscription never asked, or should no longer ask, are a replan, and replanning
// is each owner's own trigger — the ingestion pump's pins/follows/convergence
// hooks, a Subscriber caller's own re-subscribe. Subscriber, layered above this
// method, is about ingest, dedup, mirroring and the pull API — not about
// liveness, which it never provided; its streams now inherit the re-standing from
// here.
//
// A plan that selects nothing falls back to DefaultBootstrapRelays (mirroring
// Convergence's own targetRelaysFor fallback): unlike a one-shot Query — where
// "no relays to ask" is an honest, observable empty result — a standing
// subscription to nothing is a stream that never delivers and never errors,
// which for ticket 32's kinds-only ingestion pump would mean silently
// receiving no events at all. The fallback only ever applies to a plan that
// would be empty, so every already-selectable filter keeps exactly its
// previous result. StandRelays reads the same plan for callers that need relay
// identities without opening another subscription.
//
// Dial-and-subscribe fans out concurrently, which is what this method's share
// of boot cost consisted of: the ingestion pump stands three subscriptions,
// each previously paying every endpoint's dial timeout in turn. The bookkeeping
// that follows — incSub, the cancels list, subbed, one mux goroutine per live
// sub — is assembled serially in plan order, so the returned Subscription is
// the same object the serial loop built. An event that arrives on a
// subscription during the fan-out is not lost: each sub's forwarding goroutine
// blocks on its unbuffered send until this method's mux goroutine starts
// reading it.
func (c *ConnectionManager) Subscribe(filter Filter) (*Subscription, error) {
	return c.SubscribeRole(RoleAttention, filter)
}

// RelaySubscribeError retains the actual plan and every refusal on a total
// failure. Callers must not turn this into a successful, empty live surface.
type RelaySubscribeError struct {
	Attempted []string
	Failed    []RelayFailure
}

func (e *RelaySubscribeError) Error() string {
	if len(e.Failed) == 0 {
		return "subscribe: no usable relay endpoints"
	}
	return fmt.Sprintf("subscribe: all %d relay(s) failed, last: %s", len(e.Attempted), e.Failed[len(e.Failed)-1].Error)
}

// SubscribeRole stands one logical role lease per accepted relay on the shared
// physical pool. Attention plans are bounded to four simultaneous sources.
func (c *ConnectionManager) SubscribeRole(role RelayRole, filter Filter) (*Subscription, error) {
	endpoints, fallback := c.readPlanDetailed(filter)
	if role == RoleAttention && len(endpoints) > 4 {
		endpoints = endpoints[:4]
	}
	return c.subscribeRoleEndpoints(role, filter, endpoints, fallback)
}

// subscribeEndpoint pins a listener to the concrete relay that accepted a
// request. Response delivery must not silently re-plan onto a different relay.
func (c *ConnectionManager) subscribeEndpoint(role RelayRole, ep Endpoint, filter Filter) (*Subscription, error) {
	return c.subscribeRoleEndpoints(role, filter, []Endpoint{ep}, false)
}

func (c *ConnectionManager) subscribeRoleEndpoints(role RelayRole, filter Filter, endpoints []Endpoint, fallback bool) (*Subscription, error) {
	type subAttempt struct {
		conn   Conn
		ch     <-chan Note
		cancel func()
		lease  *RelayLease
		err    error
	}
	attempts := make([]subAttempt, len(endpoints))
	fanOutEndpoints(endpoints, func(i int, ep Endpoint) {
		lease, err := c.acquireRelay(role, ep.Relay.ID, leaseSubscription)
		if err != nil {
			attempts[i].err = err
			return
		}
		attempts[i].lease = lease
		conn, err := c.dial(ep)
		if err != nil {
			c.leases.recordOutcome(err)
			attempts[i].err = err
			lease.Release()
			attempts[i].lease = nil
			return
		}
		ch, cancel, err := conn.Subscribe(filter)
		if err != nil {
			c.leases.recordOutcome(err)
			c.view.RecordDial(ep, err)
			attempts[i].err = err
			lease.Release()
			attempts[i].lease = nil
			return
		}
		c.leases.recordOutcome(nil)
		attempts[i].conn, attempts[i].ch, attempts[i].cancel = conn, ch, cancel
	})

	out := make(chan Note)
	done := make(chan struct{})
	var wg sync.WaitGroup
	var cancels []func()
	var subbed, attempted []string
	var failed []RelayFailure

	for i, ep := range endpoints {
		attempted = append(attempted, ep.Relay.ID)
		if attempts[i].err != nil {
			failed = append(failed, RelayFailure{Relay: ep.Relay.ID, Error: attempts[i].err.Error()})
			continue
		}
		relayID := ep.Relay.ID
		c.incSub(relayID)
		cancels = append(cancels, attempts[i].cancel)
		subbed = append(subbed, relayID)

		// The leg's lifetime is the subscription's, not the socket's: see
		// streamFromRelay. Handing it the Conn it read from is what lets a drop be
		// answered by a fresh dial rather than by `dial` handing back the same dead
		// pooled connection.
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.streamFromRelay(ep, filter, subLeg{
				conn:   attempts[i].conn,
				notes:  attempts[i].ch,
				cancel: attempts[i].cancel,
			}, out, done)
		}()
	}

	if len(subbed) == 0 {
		close(out)
		for _, attempt := range attempts {
			attempt.lease.Release()
		}
		return nil, &RelaySubscribeError{Attempted: attempted, Failed: failed}
	}

	var once sync.Once
	cancelAll := func() {
		once.Do(func() {
			close(done)
			for _, cn := range cancels {
				cn()
			}
			for _, id := range subbed {
				c.decSub(id)
			}
			for _, attempt := range attempts {
				attempt.lease.Release()
			}
			go func() {
				wg.Wait()
				close(out)
			}()
		})
	}
	for _, attempt := range attempts {
		if attempt.lease != nil && role == RoleMaintenance {
			c.leases.setCancel(attempt.lease.handle, cancelAll)
		}
	}
	return &Subscription{Filter: filter, Notes: out, Relays: subbed, Attempted: attempted, Failed: failed, Fallback: fallback, cancel: cancelAll}, nil
}

// Fulfill publishes each note verbatim to a specific set of relays (by ID),
// rather than to a Rendezvous-selected set. It is the targeted send behind
// content fulfillment: the responder delivers the requested originals — and its
// own coordination events — straight to the relays the requester or request named.
// Unknown relay IDs are dialed as bare WSS addresses. Best-effort, like Publish:
// an error is returned only when every (relay, note) send failed. Use it for
// coordination events (markers, HAVE, rejects) that carry no transport constraint.
func (c *ConnectionManager) Fulfill(notes []Note, relayIDs []string) error {
	return c.FulfillOn(notes, relayIDs, nil)
}

// FulfillOn is Fulfill restricted to endpoints reachable over one of prefer, in
// preference order. A relay with no usable address on a preferred transport is
// skipped — the signal a responder uses to reject a fetch it cannot route. An
// empty prefer means any transport (identical to Fulfill).
func (c *ConnectionManager) FulfillOn(notes []Note, relayIDs []string, prefer []Transport) error {
	endpoints := c.resolveEndpointsOn(relayIDs, prefer)
	if len(notes) == 0 || len(endpoints) == 0 {
		if len(notes) == 1 && notes[0].Kind == KindMediaSignal {
			for _, id := range relayIDs {
				relay, ok := c.view.RelayByID(id)
				if !ok {
					relay = Relay{ID: id, Addresses: []Address{{Transport: TransportWSS, Addr: id}}}
				}
				log.Printf("network: media signal endpoint unavailable relay=%s addresses=%v wssUsable=%v\n",
					id, relay.Addresses, c.view.TransportUsable(TransportWSS))
			}
			log.Printf("network: media signal not published: no endpoints relays=%v\n", relayIDs)
		}
		return nil
	}
	media := len(notes) == 1 && notes[0].Kind == KindMediaSignal
	dials := c.dialAll(endpoints)
	var lastErr error
	sent := 0
	for di, ep := range endpoints {
		conn, err := dials[di].conn, dials[di].err
		if err != nil {
			lastErr = err
			if media {
				log.Printf("network: media signal dial failed relay=%s err=%v\n", ep.Relay.ID, err)
			}
			continue
		}
		for _, n := range notes {
			if err := conn.Publish(n); err != nil {
				c.view.RecordDial(ep, err)
				lastErr = err
				// One relay failure is one root cause — stop publishing
				// the rest of the batch to a connection that already
				// failed, and let the next relay take it whole.
				break
			}
			sent++
			if media {
				log.Printf("network: media signal accepted relay=%s\n", ep.Relay.ID)
			}
			// Deliberately NO canary bookkeeping here, unlike
			// publishTo: FulfillOn carries whatever a caller hands
			// it — the Fulfiller's strangers' notes as often as the
			// redeliverer's own — and a probe target must be this
			// node's own published content (the canary's contract:
			// "re-request one of my own recently-published events").
			// A relay legitimately pruning a stranger's event we
			// once served would otherwise be convicted of wiping us.
		}
	}
	if media {
		log.Printf("network: media signal publish done sent=%d relays=%d\n", sent, len(endpoints))
	}
	if sent == 0 && lastErr != nil {
		return fmt.Errorf("fulfill: all sends failed, last: %w", lastErr)
	}
	return nil
}

// resolveEndpoints turns relay IDs into dialable endpoints, resolving addresses
// from the view's registry and falling back to a bare WSS address when unknown.
// Duplicate and unaddressable IDs are dropped.
func (c *ConnectionManager) resolveEndpoints(relayIDs []string) []Endpoint {
	return c.resolveEndpointsOn(relayIDs, nil)
}

// resolveEndpointsOn is resolveEndpoints constrained to a transport preference:
// each relay's address on the most-preferred usable transport in prefer wins, and
// a relay advertising none of them (usably) is dropped. With an empty prefer it
// falls back to the relay's best usable transport (bestEndpoint), like the plain
// resolveEndpoints.
func (c *ConnectionManager) resolveEndpointsOn(relayIDs []string, prefer []Transport) []Endpoint {
	seen := make(map[string]struct{}, len(relayIDs))
	out := make([]Endpoint, 0, len(relayIDs))
	for _, id := range relayIDs {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		relay, ok := c.view.RelayByID(id)
		if !ok || len(relay.Addresses) == 0 {
			// A known-but-addressless registry row is just as undialable
			// as an unknown relay: an ID-only row must not shadow the
			// bare-WSS fallback. This can happen when the relay module
			// learns an ID before its addresses arrive.
			relay = Relay{ID: id, Addresses: []Address{{Transport: TransportWSS, Addr: id}}}
		}
		if ep, ok := c.endpointOn(relay, prefer); ok {
			out = append(out, ep)
		}
	}
	return out
}

// endpointOn picks relay's address on the most-preferred usable transport in
// prefer. With an empty prefer it defers to bestEndpoint (relay address order). It
// reports false when the relay advertises none of the preferred usable transports.
func (c *ConnectionManager) endpointOn(relay Relay, prefer []Transport) (Endpoint, bool) {
	if len(prefer) == 0 {
		return c.rendezvous.bestEndpoint(relay)
	}
	for _, t := range prefer {
		if !c.view.TransportUsable(t) {
			continue
		}
		for _, addr := range relay.Addresses {
			if addr.Transport == t {
				return Endpoint{Relay: relay, Address: addr}, true
			}
		}
	}
	return Endpoint{}, false
}

// EnsureHomeAnchors keeps two independent declared inbox/outbox anchors under
// persistent Home holds. Repeating the same configuration is a no-op; an
// ordinary content replan therefore cannot churn the anchors.
func (c *ConnectionManager) EnsureHomeAnchors(self string) error {
	relays := append(c.view.InboxRelays(self), c.view.OutboxRelays(self)...)
	if len(relays) == 0 {
		relays = c.view.PinnedRelays()
	}
	if len(relays) == 0 {
		relays = append(relays, DefaultBootstrapRelays[:min(homeAnchorTarget, len(DefaultBootstrapRelays))]...)
	}
	return c.SetHomeAnchors(relays)
}

// homeRelays exposes the currently accepted anchors to convergence so a
// persistent lease also has a reconnect target after a dropped socket.
func (c *ConnectionManager) homeRelays() []Relay {
	c.homeMu.Lock()
	defer c.homeMu.Unlock()
	ids := make([]string, 0, len(c.home))
	for id := range c.home {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]Relay, 0, len(ids))
	for _, id := range ids {
		if relay, ok := c.view.RelayByID(id); ok {
			out = append(out, relay)
		}
	}
	return out
}

// SetHomeAnchors applies an explicit Home configuration make-before-break.
// Content coverage and one-shot relay success never call this method.
func (c *ConnectionManager) SetHomeAnchors(relays []Relay) error {
	c.homePlanMu.Lock()
	defer c.homePlanMu.Unlock()
	chosen := make([]Relay, 0, homeAnchorTarget)
	seen := make(map[string]struct{}, homeAnchorTarget)
	for _, relay := range relays {
		if _, duplicate := seen[relay.ID]; duplicate || relay.ID == "" {
			continue
		}
		seen[relay.ID] = struct{}{}
		chosen = append(chosen, relay)
		if len(chosen) == homeAnchorTarget {
			break
		}
	}
	c.leases.expectHomes(len(chosen))

	// Snapshot the incumbent plan, then release homeMu during every dial.
	// DisconnectAll uses that mutex and must never wait for a wedged relay.
	c.homeMu.Lock()
	epoch := c.homeEpoch
	same := len(chosen) == len(c.home)
	newHolds := make(map[string]*RelayLease, len(chosen))
	if same {
		for _, relay := range chosen {
			if c.home[relay.ID] == nil {
				same = false
				break
			}
		}
	}
	if !same {
		for _, relay := range chosen {
			if c.home[relay.ID] != nil {
				newHolds[relay.ID] = c.home[relay.ID]
			}
		}
	}
	c.homeMu.Unlock()
	if same {
		return nil
	}

	acquired := make(map[string]*RelayLease)
	releaseAcquired := func() {
		for id, held := range acquired {
			held.Release()
			// A canceled replacement has no owner for the connections it
			// already dialed. Release drops the Home lease, not the pool row.
			c.ForgetIdle(id)
		}
	}
	for _, relay := range chosen {
		if newHolds[relay.ID] != nil {
			continue
		}
		lease, err := c.acquireRelay(RoleHome, relay.ID, leaseHold)
		if err != nil {
			releaseAcquired()
			return err
		}
		if err := c.Connect(relay); err != nil {
			lease.Release()
			releaseAcquired()
			// Do not evict a working incumbent until every replacement
			// anchor connects. Retrying may happen on the next plan pass;
			// the failure remains a relay-health error, not a Home swap.
			return fmt.Errorf("home anchor %s: %w", relay.ID, err)
		}
		acquired[relay.ID] = lease
		newHolds[relay.ID] = lease
	}

	c.homeMu.Lock()
	if epoch != c.homeEpoch {
		c.homeMu.Unlock()
		releaseAcquired()
		return fmt.Errorf("home anchors changed while connecting")
	}
	var dropped []string
	for id, old := range c.home {
		if newHolds[id] == nil {
			dropped = append(dropped, id)
			old.Release()
		}
	}
	c.home = newHolds
	c.homeMu.Unlock()

	// The releases above lifted the dropped anchors' protection: a relay
	// whose Home hold was the only thing keeping its pooled connection
	// alive lingers "connected, discovered" until Convergence's
	// five-minute tick reconciles the pool — the removed-pin ghost the
	// relay.list round trip caught. ForgetIdle applies the pump
	// teardown's own rule to the swap: drop the pooled connection when
	// nobody's subscription, pin, or seed role wants it. Live
	// subscriptions and re-pins keep it, exactly as there.
	for _, id := range dropped {
		c.ForgetIdle(id)
	}
	return nil
}

// ReleaseHomeAnchor drops one persistent Home hold without forcing any
// in-flight query or subscription off the relay. Explicit relay removal uses
// it before Disconnect: an unpin removes the user's Home claim, but a query
// already running keeps its own lease until that work finishes.
func (c *ConnectionManager) ReleaseHomeAnchor(relayID string) {
	// Deliberately no homePlanMu: SetHomeAnchors holds that lock across
	// replacement dials. Taking it here would make relay removal wait for a
	// wedged dial instead of advancing the epoch that cancels the old plan.
	c.homeMu.Lock()
	lease := c.home[relayID]
	if lease != nil {
		delete(c.home, relayID)
	}
	// Invalidate even when the removed anchor has not committed yet. An
	// in-flight SetHomeAnchors holds no c.home entry at this point; without
	// the epoch bump it can finish after the removal and reinstall the relay.
	c.homeEpoch++
	if c.homeRemoved == nil {
		c.homeRemoved = make(map[string]uint64)
	}
	c.homeRemoved[relayID] = c.homeEpoch
	remaining := len(c.home)
	c.homeMu.Unlock()
	c.leases.expectHomes(remaining)
	if lease != nil {
		lease.Release()
	}
}

// Connect ensures a live pooled connection to relay exists over its best
// usable transport, dialing it if needed. It is the exported counterpart to
// dial for callers that manage connection lifetime themselves, such as
// Convergence.
func (c *ConnectionManager) Connect(relay Relay) error {
	ep, ok := c.rendezvous.bestEndpoint(relay)
	if !ok {
		return fmt.Errorf("network: relay %s has no usable transport", relay.ID)
	}
	_, err := c.dialTopology(ep, true)
	return err
}

// Disconnect closes and removes any pooled connection to relayID. A no-op if
// no connection is pooled.
func (c *ConnectionManager) Disconnect(relayID string) error {
	return c.disconnect(relayID, false)
}

// DisconnectForce closes and removes a pooled connection even while role or
// query leases protect it. It is reserved for transport-failure injection and
// teardown, where the connection is gone regardless of the work it carried;
// ordinary relay removal must use Disconnect so live leases remain authoritative.
func (c *ConnectionManager) DisconnectForce(relayID string) error {
	return c.disconnect(relayID, true)
}

func (c *ConnectionManager) disconnect(relayID string, force bool) error {
	if !force && c.leases.protected(relayID) {
		return fmt.Errorf("relay %s has active role/query leases", relayID)
	}
	c.mu.Lock()
	conn, ok := c.conns[relayID]
	if ok {
		delete(c.conns, relayID)
	}
	c.mu.Unlock()
	if ok && os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
		log.Printf("dial-trace: DISCONNECT manager=%p relay=%s", c, relayID)
	}
	if !ok {
		return nil
	}
	// The close is asynchronous on purpose. A half-dead socket (ticket
	// 13: the hub stopped servicing reads, the client's writes queue
	// un-answered) completes neither its write side nor the close
	// handshake, and the websocket library's Close waits for that
	// handshake — a synchronous Close here blocks the caller forever,
	// which is exactly where a replan-time recycle deadlocked the
	// static-overlay study. The pool entry is already gone, so the
	// next dial builds a fresh socket regardless of when (or whether)
	// the old one finishes closing; the closing goroutine is one per
	// evicted connection, bounded by the eviction rate.
	go func() {
		if err := conn.Close(); err != nil {
			log.Printf("network: disconnect %s: %v", relayID, err)
		}
	}()
	return nil
}

// ConnectedRelayIDs returns the relay IDs currently pooled.
func (c *ConnectionManager) ConnectedRelayIDs() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, 0, len(c.conns))
	for id := range c.conns {
		out = append(out, id)
	}
	return out
}

// ForgetConn evicts relayID from the pool without closing the underlying
// connection. Ticket 13's transport anomaly leaves pooled sockets deaf —
// TCP stays ESTABLISHED, the websocket read loop idles, Healthy() stays
// true, and every REQ written into the socket vanishes (the hub never
// processes it). Disconnect on such a socket is safe in principle, but
// the websocket library's close handshake can block its unbuffered
// answer channel when other subscriptions still ride the connection, so
// a wholesale disconnect at replan time deadlocks the process. Orphaning
// avoids the close entirely: the next dial for that relay builds a fresh
// socket, the dead one's goroutines drain when its remote finally gives
// up, and no caller ever blocks.
func (c *ConnectionManager) ForgetConn(relayID string) {
	c.mu.Lock()
	if _, ok := c.conns[relayID]; ok {
		delete(c.conns, relayID)
		if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
			log.Printf("dial-trace: FORGET manager=%p relay=%s", c, relayID)
		}
	}
	c.mu.Unlock()
}

// ProbeRelay runs one query against only the pooled connection for
// relayID — the response watchdog's round trip. A deaf-but-healthy
// socket (ticket 13: TCP ESTABLISHED, read loop idle, REQ vanishes)
// answers nothing; the caller's timeout is the probe's verdict. The
// probe does NOT touch the rendezvous plan or the fallback rules: it is
// a liveness check against exactly the socket the pool holds, not a
// content read.
func (c *ConnectionManager) ProbeRelay(relayID string, filter Filter) ([]Note, error) {
	c.mu.Lock()
	conn, ok := c.conns[relayID]
	c.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("relay %s not pooled", relayID)
	}
	return conn.Query(filter)
}

// ForgetIdle closes the pooled connection to relayID only when it has become
// nobody's working connection: no live subscription rides it, the user has
// not pinned it, and it is not one of the bootstrap fallbacks. The same
// outrank order relay.handleRemove applies — a live read stream beats the
// removal, a pin beats it, and the fallback fleet stays warm for queries —
// just re-checked after the fact instead of at removal time.
//
// It exists for the pump's superseded-stand cleanup (cmd/hyfae_ffi
// standPump): a replan torn down mid-dial cancels its subscriptions, but
// every relay its dials reached stays pooled, and when one of those is the
// relay the user just removed, the pool is what answers relay.list —
// "connected, discovered" — until Convergence's next tick five minutes
// later. Forgetting is safe from any caller: a wanted relay is re-dialled
// on demand by Query/Subscribe, and Convergence re-stands its set.
func (c *ConnectionManager) ForgetIdle(relayID string) {
	c.mu.Lock()
	_, pooled := c.conns[relayID]
	subs := c.subCounts[relayID]
	c.mu.Unlock()
	if !pooled || subs > 0 {
		return
	}
	c.homeMu.Lock()
	removed := c.homeRemoved[relayID] > 0
	c.homeMu.Unlock()
	if removed {
		// Explicit removal cancels the stale work that kept role/query
		// leases alive; only that case may force the pool row out.
		_ = c.DisconnectForce(relayID)
		return
	}
	for _, pin := range c.view.PinnedRelays() {
		if pin.ID == relayID {
			return // re-pinned since the pump stood: the user's decision wins
		}
	}
	for _, b := range DefaultBootstrapRelays {
		if b.ID == relayID {
			return // the fallback fleet stays warm for queries and pulls
		}
	}
	_ = c.Disconnect(relayID)
}

// DisconnectAll closes and removes every pooled connection — the teardown
// counterpart to whatever Connect/dial accumulated over the manager's
// lifetime (e.g. a composition root's own shutdown path). Best-effort:
// disconnects every relay ID it currently knows about regardless of any
// single one failing to close cleanly.
func (c *ConnectionManager) DisconnectAll() {
	c.responseBook().close()
	c.homeMu.Lock()
	c.homeEpoch++
	for id, lease := range c.home {
		lease.Release()
		delete(c.home, id)
	}
	c.homeMu.Unlock()
	for _, id := range c.ConnectedRelayIDs() {
		_ = c.disconnect(id, true)
	}
}

// SeedOutcome is what THIS node knows about one bootstrap seed, as of its last
// attempt. The JSON tags are there because the intended consumer is not this
// process: user-testing ticket 08's collector is the reason the per-seed verdict
// exists at all, so that "half the cohort never reached a relay" arrives as a
// row rather than being inferred from a cohort that produced no events.
type SeedOutcome struct {
	Relay string `json:"relay"`
	// Attempted is false when this node has never tried the seed at all. It is
	// a separate field rather than folded into Alive because the two read
	// identically otherwise, and "we never asked" is a different finding from
	// "we asked and it did not answer" — one is a wiring bug, the other is the
	// relay being down.
	Attempted bool      `json:"attempted"`
	Alive     bool      `json:"alive"`
	LastSeen  time.Time `json:"lastSeen,omitempty"`
	// Reason is the engine's own error text behind a failed attempt, empty on a
	// success. Verbatim on purpose: it is what a report quotes, and a
	// paraphrase of it matches nothing in the backend.
	Reason string `json:"reason,omitempty"`
}

// SeedReport reads the standing per-seed verdicts, in seed-list order.
//
// Nothing in the engine calls this yet, and that is deliberate rather than
// forgotten: the network layer has no logging and no telemetry of its own (see
// this package's silence on the subject), and inventing a transport here would
// duplicate ticket 08's opt-out switch by building a second reporting path that
// the switch does not know about. The seam is this method — one call, already
// shaped — so ticket 08's payload gains the seeds without re-deriving them from
// connection state.
func (c *ConnectionManager) SeedReport() []SeedOutcome {
	out := make([]SeedOutcome, 0, len(DefaultBootstrapRelays))
	for _, seed := range DefaultBootstrapRelays {
		h := c.view.Health(seed.ID)
		out = append(out, SeedOutcome{
			Relay:     seed.ID,
			Attempted: !h.LastSeen.IsZero(),
			Alive:     h.Alive,
			LastSeen:  h.LastSeen,
			Reason:    h.LastErr,
		})
	}
	return out
}

// incSub / decSub adjust the live subscription count for a relay and mirror it
// into NetworkView so ranking can see how heavily we depend on each relay.
func (c *ConnectionManager) incSub(relayID string) {
	c.mu.Lock()
	c.subCounts[relayID]++
	n := c.subCounts[relayID]
	c.mu.Unlock()
	c.view.RecordSubCount(relayID, n)
}

func (c *ConnectionManager) decSub(relayID string) {
	c.mu.Lock()
	if c.subCounts[relayID] > 0 {
		c.subCounts[relayID]--
	}
	n := c.subCounts[relayID]
	c.mu.Unlock()
	c.view.RecordSubCount(relayID, n)
}

// appendUnique appends s to xs only if it is not already present.
func appendUnique(xs []string, s string) []string {
	for _, x := range xs {
		if x == s {
			return xs
		}
	}
	return append(xs, s)
}

// pooledConns returns a snapshot of the live connection pool. Used by Healer to
// probe every open relay without holding the lock while it does slow I/O.
func (c *ConnectionManager) pooledConns() []Conn {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Conn, 0, len(c.conns))
	for _, conn := range c.conns {
		out = append(out, conn)
	}
	return out
}

// pooledByRelay pairs every pooled connection with the relay ID the
// pool keys it under. The conn's own Endpoint is NOT authoritative
// here: wssConn's Endpoint carries no Relay.ID (it is built from the
// dialed Address alone), so the Healer's per-relay bookkeeping —
// latency records, congestion marks, canary miss counts — must use the
// pool's key, which is where Subscribe and Query already read identity
// from.
func (c *ConnectionManager) pooledByRelay() map[string]Conn {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]Conn, len(c.conns))
	for id, conn := range c.conns {
		out[id] = conn
	}
	return out
}

// dial returns a pooled connection to the endpoint, opening one via the matching
// transport dialer if none exists. Every new dial attempt is recorded in
// NetworkView so Rendezvous can factor liveness into future plans.
//
// The lock is held only for the map lookup/insert, never across the actual
// I/O: a slow or hanging dial to one relay must not stall every other
// Publish/Query/Subscribe/Connect/Disconnect call in the app. Two goroutines
// racing to dial the same not-yet-pooled relay is possible as a result; the
// loser's connection is closed and discarded in favor of whichever pooled
// first.
func (c *ConnectionManager) dial(ep Endpoint) (Conn, error) {
	return c.dialTopology(ep, false)
}

func (c *ConnectionManager) dialTopology(ep Endpoint, allowTopology bool) (Conn, error) {
	c.mu.Lock()
	if conn, ok := c.conns[ep.Relay.ID]; ok {
		healthy := conn.Healthy()
		if healthy {
			c.mu.Unlock()
			dialStats.poolHits.Add(1)
			// The fault layer's refusal is a dial attempt the caller
			// would have paid: apply it to the pooled connection, so the
			// refused dial reaches RecordDial (liveness and the failover
			// window) instead of vanishing into the pool hit.
			if refused, ok := c.dialers[ep.Address.Transport].(interface {
				Refuse(ep Endpoint) bool
			}); ok && refused.Refuse(ep) {
				err := fmt.Errorf("network: relay %s refused by the link layer", ep.Relay.ID)
				c.view.RecordDialTopology(ep, err, allowTopology)
				return nil, err
			}
			return conn, nil
		}
		// The pool's reuse check: a pooled conn that lost its socket is
		// worse than no conn — a REQ sent on it is silently lost, and
		// every subscription standing on it starves. Drop the corpse and
		// redial; the fresh socket re-delivers whatever the dead one
		// swallowed on its next REQ.
		if existing, ok := c.conns[ep.Relay.ID]; ok && existing == conn {
			delete(c.conns, ep.Relay.ID)
		}
		c.mu.Unlock()
		go conn.Close()
	} else {
		c.mu.Unlock()
	}
	d, ok := c.dialers[ep.Address.Transport]
	if !ok {
		return nil, fmt.Errorf("network: no dialer registered for transport %s", ep.Address.Transport)
	}
	c.homeMu.Lock()
	removedAt := c.homeRemoved[ep.Relay.ID]
	c.homeMu.Unlock()
	if removedAt > 0 {
		pinned := false
		for _, pin := range c.view.PinnedRelays() {
			if pin.ID == ep.Relay.ID {
				pinned = true
				break
			}
		}
		if !pinned {
			return nil, fmt.Errorf("network: relay %s removed while dialing", ep.Relay.ID)
		}
	}

	dialStats.dials.Add(1)
	recordDialSite()
	if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
		// Snapshot under the lock: this diagnostic read races the pool's
		// writers (a concurrent dial or disconnect), and Go's runtime
		// fatally aborts a concurrent map iteration — the sim's
		// trace-enabled wipe runs tripped exactly that.
		c.mu.Lock()
		keys := make([]string, 0, len(c.conns))
		for k := range c.conns {
			keys = append(keys, k)
		}
		c.mu.Unlock()
		sort.Strings(keys)
		log.Printf("dial-trace: MISS manager=%p want=%s pooled=%v", c, ep.Relay.ID, keys)
	}
	conn, err := d.Dial(ep.Address)
	if err == nil {
		c.homeMu.Lock()
		removed := c.homeRemoved[ep.Relay.ID] > removedAt
		c.homeMu.Unlock()
		if removed {
			pinned := false
			for _, pin := range c.view.PinnedRelays() {
				if pin.ID == ep.Relay.ID {
					pinned = true
					break
				}
			}
			if !pinned {
				// The attempt began before the user removed this relay. Its
				// late connection must not re-enter the pool as an ownerless
				// ghost; a deliberate re-pin after the removal still wins.
				conn.Close()
				err = fmt.Errorf("network: relay %s removed while dialing", ep.Relay.ID)
			}
		}
	}
	c.view.RecordDialTopology(ep, err, allowTopology)
	if err != nil {
		return nil, err
	}

	// Network-pooling ticket 01: a successful dial is the one trigger that
	// may fetch the relay's NIP-11 facts — dial-triggered only, so a relay
	// no plan named is never fetched speculatively, and non-HTTP-shaped
	// addresses (ygg/p2p/tor) are rejected inside the view. Async and
	// best-effort; the connection is pooled regardless of the outcome.
	go c.view.OnDialFetchFacts(ep.Relay.ID, ep.Address.Addr)

	c.mu.Lock()
	defer c.mu.Unlock()
	if existing, ok := c.conns[ep.Relay.ID]; ok {
		conn.Close()
		return existing, nil
	}
	c.conns[ep.Relay.ID] = conn
	return conn, nil
}

// Dialers exposes the registered transport dialers to the diagnostic layer:
// a fault-posture question ("would this transport refuse the dial?") is
// answered by the transport adapter that owns it.
func (c *ConnectionManager) Dialers() map[Transport]Dialer {
	out := make(map[Transport]Dialer, len(c.dialers))
	for t, d := range c.dialers {
		out[t] = d
	}
	return out
}
