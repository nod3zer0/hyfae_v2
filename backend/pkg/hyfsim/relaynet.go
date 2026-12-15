package hyfsim

import (
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/localrelay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/follow"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/noticeforward"
	v3post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	v3relay "nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	v3retention "nod3zer0/hyfae-v2/backend/pkg/v3/modules/retention"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// This file is the relay-topology spec's D1-D3: the `net: relay` wire.
// Where the default FakeNetwork bus hands every engine every event the
// moment it is published, the relay fabric gives each persona the same
// production network stack cmd/hyfae_ffi/engine.go composes for the app
// — ConnectionManager with the real WSS dialer, DeliveryQueue,
// Convergence, EnginePublisher, an ingestion pump over SubscriptionFilters
// — talking to N in-process localrelay hubs on 127.0.0.1. Delivery
// becomes asynchronous, relay-scoped, and re-plan-driven: exactly the
// physics no hyfsim run has ever exercised.

// simPostKind and simReactionKind are the pump-split constants the FFI
// pump defines in package main (postKind=1, KindReaction=7); KindRepost
// comes from the post module itself. The values mirror the app's split
// of the REQs, not new kinds.
const (
	simPostKind     = 1
	simReactionKind = 7
)

// relayFabric is the run's hub set: N real khatru relays
// (pkg/testbench/localrelay, the same harness the network e2e suite
// dials) on ephemeral loopback ports. Personas pin them round-robin by
// index, so with the default two the topology is already the cross-relay
// shape: half the cast publishes where the other half is not subscribed
// until rendezvous earns the route.
type relayFabric struct {
	live   []*localrelay.LocalRelay
	relays []network.Relay
	faults *relayFaults
}

func startRelayFabric(n int) (*relayFabric, error) {
	f := &relayFabric{}
	for i := 0; i < n; i++ {
		lr, err := localrelay.Start("127.0.0.1:0")
		if err != nil {
			f.Close()
			return nil, fmt.Errorf("hyfsim: start relay hub %d: %w", i, err)
		}
		f.live = append(f.live, lr)
		f.relays = append(f.relays, network.Relay{
			ID:        lr.URL,
			Addresses: []network.Address{{Transport: network.TransportWSS, Addr: lr.URL}},
		})
	}
	f.faults = newRelayFaults(f.relays)
	return f, nil
}

// homeFor is persona (name, idx)'s hub: the config's deliberate pin
// when it has one, round-robin over the fabric otherwise.
func (f *relayFabric) homeFor(cfg *Config, name string, idx int) network.Relay {
	if hub, ok := cfg.RelayPins[name]; ok {
		return f.relays[hub%len(f.relays)]
	}
	return f.relays[idx%len(f.relays)]
}

// Wipe deletes every event the fabric's hubs hold — the relay-amnesia
// fault (the reconciliation-continuity scenario): the relays survive
// as processes and their sockets stay up, but their stored history is
// gone, so every discovery read, replay, and cold-start catch-up runs
// against empty stores until the users repopulate them.
func (f *relayFabric) Wipe() (int, error) {
	total := 0
	for i, lr := range f.live {
		n, err := lr.Wipe()
		if err != nil {
			return total, fmt.Errorf("hyfsim: wipe hub %d: %w", i, err)
		}
		total += n
		if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
			fmt.Fprintf(os.Stderr, "hyfsim-wipe: hub=%d deleted=%d\n", i, n)
		}
	}
	return total, nil
}

// Close stops every hub. Idempotent — World.Shutdown and the
// boot-failure path both call it.
func (f *relayFabric) Close() {
	if f.faults != nil {
		f.faults.close()
	}
	for _, lr := range f.live {
		_ = lr.Stop()
	}
	f.live = nil
}

// neuterBootstrap empties network.DefaultBootstrapRelays for the
// lifetime of a relay-mode world and returns the restore func. There is
// no other way to honor the spec's "views must never consult the
// bootstrap relays": every empty-plan fallback (ConnectionManager's
// publish, query, and Subscribe paths, and Convergence's target set)
// appends the three internet relays unconditionally, pin-independent —
// a pinned localrelay limits the fallback to pinned+bootstrap, never to
// pinned alone. hyfsim is a standalone binary running one world at a
// time, so the swap is contained; the restore runs in World.Shutdown.
func neuterBootstrap() (restore func()) {
	saved := network.DefaultBootstrapRelays
	network.DefaultBootstrapRelays = nil
	return func() { network.DefaultBootstrapRelays = saved }
}

// relayStack is one persona's production network composition — the sim's
// mirror of newNetworkPublisher, with the app's bootstrap start replaced
// by the pinned home hub and the persona's own NIP-65 outbox fact
// (without a self relay-list, EnginePublisher's relay resolution has no
// outbox to publish to until a subscription happens to dial home first).
// The view/conn/queue/follows it owns are the same handles the relayhost
// sibling hands the modules, so rendezvous, relay, topic, and post all
// plan over the live fabric.
type relayStack struct {
	view        *network.NetworkView
	subscriber  *network.Subscriber
	conn        *network.ConnectionManager
	queue       *network.DeliveryQueue
	follows     *social.FollowGraph
	convergence *network.Convergence
	failover    *network.Failover
	publisher   network.EnginePublisher

	// replanPump re-stands the persona's pump subscriptions on demand —
	// the harness's handle on the closure startSimPump owns, the same
	// trigger the FFI root's replanNetPump exposes to its hooks. The
	// covered-set trim makes it load-bearing: OnConverged fires on
	// growth only, so a plan that must SHRINK (a covered author's hub
	// dropping out) reaches the pump only through an explicit replan —
	// the forwarder's claims-changed hook in production, this seam in
	// the scenarios that drive the covered set directly. Nil before the
	// pump stands and after it stops.
	replanPump func()
	// planMu guards the read shape the pump last stood, which the report
	// reads at report time: how many hubs each persona's control
	// subscription actually sits on (ADR 0036's fan-out number, and the
	// volume side of its claim) rather than how many its pin implies.
	planMu        sync.Mutex
	controlRelays []string
	postRelays    []string

	// noticeforward is the persona's noticeforward module handle — the
	// studies' diagnostic read into the forwarder's matcher and claim
	// set. Set by the composition root when the module is created; nil
	// under --no-noticeforward.
	noticeforward *noticeforward.Module

	// ingest is the pump's delivery path handle — the diagnostic read
	// the hold-check failures use (setPlan records the plans, this
	// records the cache). Set by startSimPump; nil before it stands.
	ingest *simIngest
}

// noticeforwardForwarder returns the persona's NoticeForwarder, or nil
// when the module is absent (the diagnostic callers' gate).
func (s *relayStack) noticeforwardForwarder() *network.NoticeForwarder {
	if s == nil || s.noticeforward == nil {
		return nil
	}
	return s.noticeforward.Forwarder()
}

// ingestCache exposes the pump's delivery cache — the diagnostic half of
// simIngest the hold-check failures read to split "the wire never
// delivered" from "the engine dropped the row".
func (s *relayStack) ingestCache() *network.NoteStore {
	if s == nil || s.ingest == nil {
		return network.NewNoteStore(0)
	}
	return s.ingest.cache
}

// ingestForget drops one event id from the persona's ingest dedup —
// the local-loss recovery seam's handle (see simIngest.Forget). Nil
// ingest (the pump not stood) is a no-op: nothing was marked seen.
func (s *relayStack) ingestForget(id string) {
	if s == nil || s.ingest == nil {
		return
	}
	s.ingest.Forget(id)
}

// setPlan records the relay union the pump's control and post requests stand
// on. Each Subscription handle carries its own successful plan (never failed
// attempts); the stack keeps the latest generation so the report can read it
// without reaching into the pump.
func (s *relayStack) setPlan(control, posts []string) {
	s.planMu.Lock()
	defer s.planMu.Unlock()
	s.controlRelays = control
	s.postRelays = posts
}

// plan returns the relays the control and posts subscriptions are live on.
func (s *relayStack) plan() (control, posts []string) {
	s.planMu.Lock()
	defer s.planMu.Unlock()
	return s.controlRelays, s.postRelays
}

func newRelayStack(self string, home network.Relay, faults *relayFaults, follows *social.FollowGraph) (*relayStack, error) {
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	view.PinRelay(home)
	view.SetRelayList(self, []network.Relay{withRelayType(home, network.RelayOutbox)})

	// follows is the composition root's graph — the one the follow module's
	// ops mutate. The rendezvous must plan against THAT graph: a
	// stack-private graph would leave every Followers()-keyed audience
	// (the publish plans' follower-coverage leg, the want plans' audience)
	// permanently empty, and the whole coordination plane would travel
	// only by the fallback legs' accidents.
	if follows == nil {
		follows = social.NewFollowGraph()
	}
	conn := network.NewConnectionManager(network.NewRendezvous(view, self, follows), view)
	dialer := network.Dialer(&network.WSSDialer{})
	if faults != nil {
		dialer = &relayFaultDialer{inner: dialer, faults: faults, from: faults.hubIndex(home.ID)}
	}
	conn.RegisterDialer(dialer)

	queue := network.NewDeliveryQueue(conn)
	if err := queue.Start(); err != nil {
		return nil, fmt.Errorf("start delivery queue: %w", err)
	}
	convergence := network.NewConvergence(conn, view, self, follows)
	// The sim mirrors the app's failover wiring (relays-as-trackers
	// ticket 03): the dial watcher is installed before anything dials, the
	// window's degraded transition kicks the same convergence the canary
	// kicks, and convergence reads the profile budget and fallback ladder
	// from the service. Participation stays unwired — the sim asserts
	// reachability, not credit ranking.
	failover := network.NewFailover(conn, view, self)
	view.SetDialWatcher(failover)
	failover.SetKick(convergence.Kick)
	convergence.SetFailover(failover)
	if err := convergence.Start(); err != nil {
		_ = queue.Stop()
		return nil, fmt.Errorf("start convergence: %w", err)
	}
	if err := failover.Start(); err != nil {
		_ = queue.Stop()
		_ = convergence.Stop()
		return nil, fmt.Errorf("start failover: %w", err)
	}
	return &relayStack{
		view:        view,
		conn:        conn,
		queue:       queue,
		follows:     follows,
		convergence: convergence,
		failover:    failover,
		publisher:   network.EnginePublisher{Conn: conn},
	}, nil
}

// stop tears the stack's background services down (the pump has its own
// stop; persona close sequences them).
func (s *relayStack) stop() {
	_ = s.failover.Stop()
	_ = s.convergence.Stop()
	_ = s.queue.Stop()
}

// withRelayType returns a copy of r typed t — Relay is a value struct
// and SetRelayList keys outbox/inbox selection off the entry's Type.
func withRelayType(r network.Relay, t network.RelayType) network.Relay {
	r.Type = t
	return r
}

// subRelayIDs is the forwarding-leg traces' relay list: nil-safe, since
// a failed Subscribe returns a nil subscription. Package-level (not
// test-local) because the notice and serve-read trace lines live in
// startSimPump, which go build compiles without the test files.
func subRelayIDs(sub *network.Subscription) []string {
	if sub == nil {
		return nil
	}
	return sub.Relays
}

// startSimPump stands the persona's ingestion pump: the sim's mirror of
// the FFI root's startEventPump. It keeps the parts the substrate
// measurements depend on — kinds from SubscriptionFilters, the FFI split
// into an authors-scoped posts REQ (self + following, which is what
// selects the followed authors' outbox relays in the plan) and a
// kinds-only-but-graph-planned control REQ (Filter.GraphScoped, ADR 0036:
// the plan widens to the graph's hubs, the REQ itself stays author-free so
// strangers' checks still arrive), the one-minute since cutoff separating
// live tail from history, and delivery of the raw signed bytes through the
// simIngest — the shared bounded dedup, the delivery cache the backfill
// sink reads and replays from (see relaybackfill.go), and DeliverEvent —
// and drops the app-only parts:
// the discovery REQ (the sim has no discovery tab) and SeenOn
// provenance recording (the report never asks which relay served a
// note).
//
// Two replan triggers, both load-bearing for what the fabric runs measure.
// OnFollowsChanged, because the authors set is fixed at subscribe time, so
// without a rebuild a follower on relay A would never subscribe to followed
// bob's relay B at all. And OnConverged, because a followed author's
// kind:10002 can arrive long after the last follow change: the graph's hub
// set grows with no follow event to announce it, and a control subscription
// planned before that moment reads hubs it no longer needs to read and
// misses the one it just learned about. (relayrun, before this hook existed,
// measured the consequence: 457 attached checks published across three hubs,
// none reaching a viewer homed elsewhere.)
//
// The listeners arrive on their own goroutines — the follow module's and
// convergence's; replanMu serializes rebuilds the way the FFI root's pumpMu
// does, and teardown precedes re-stand so two live pumps never share the
// dedup map. Every relay here is an in-process loopback hub, so a rebuild
// costs milliseconds and the sim rebuilds per signal where the app debounces.
func startSimPump(eng *engine.Engine, stack *relayStack, store repository.Store, followMod *follow.Follow, relayMod *v3relay.Relay, retentionMod *v3retention.Retention, self string, noticeClaimants func() []string, serveRead func() []string, observeServeRead func(string), recycleAll bool) (ingest *simIngest, stop func()) {
	var postKinds, otherKinds []int
	for _, k := range eng.SubscriptionFilters() {
		switch k {
		case simPostKind, v3post.KindRepost, simReactionKind:
			postKinds = append(postKinds, k)
		default:
			otherKinds = append(otherKinds, k)
		}
	}

	ingest = newSimIngest(eng, stack.view, store, self)
	stack.ingest = ingest

	var replanMu sync.Mutex
	var current []*network.Subscription
	var replanTimer *time.Timer

	stand := func() {
		// The sim's REQs backfill an hour: the static-overlay study plants
		// its population's posts at boot and checks the feed minutes
		// later, and a one-minute since window would skip every planted
		// post on each replan's re-stand — the feed would never flow no
		// matter how long the wait rode out the wiring storm.
		since := time.Now().Add(-time.Hour)
		var subs []*network.Subscription
		var controlRelays, postRelays []string
		if len(postKinds) > 0 {
			authors := append([]string{self}, stack.follows.Following(self)...)
			// The posts leg stays out of the GraphScoped trim on
			// purpose: the covered author's content must keep flowing
			// through this leg (the notice leg only carries pointers,
			// and the resolve-on-act fetch would have no hub to fetch
			// from once the trim removed the author's hub from this
			// plan). The coverage budget the trim frees is the control
			// leg's set-cover; the content plane keeps its hub.
			sub, err := stack.conn.Subscribe(network.Filter{Kinds: postKinds, Authors: authors, Since: since})
			if err != nil {
				fmt.Fprintf(os.Stderr, "hyfsim: pump %s: posts subscription not started: %v\n", self[:8], err)
			} else {
				subs = append(subs, sub)
				postRelays = sub.Relays
			}
		}
		// Network-pooling ticket 11's consumer, mirrored from the app's
		// pump: a tags-scoped REQ for every subscribed tag, so strangers'
		// posts carrying a followed tag arrive as ORDINARY rows. The set is
		// read fresh at each stand; the retention hook re-stands on change.
		if retentionMod != nil {
			subscribedTags := retentionMod.SubscribedTags()
			if len(subscribedTags) > 0 {
				sub, err := stack.conn.Subscribe(network.Filter{Kinds: postKinds, Tags: subscribedTags, Since: since})
				if err != nil {
					fmt.Fprintf(os.Stderr, "hyfsim: pump %s: tags subscription not started: %v\n", self[:8], err)
				} else {
					subs = append(subs, sub)
				}
			}
		}
		if len(otherKinds) > 0 {
			// GraphScoped, exactly as the app's control REQ (ADR 0036):
			// author-free on the wire so strangers' checks and labels
			// still arrive, planned onto the relays the followed authors
			// publish to so they arrive from further than home. Declared
			// tag constraints are relay-side filters too; dropping them
			// here would make the sim kind wider than the real app.
			for _, filter := range network.FiltersWithTagConstraints(otherKinds, eng.SubscriptionTagFilters()) {
				// NIP-59 gift wraps deliberately backdate their outer
				// created_at to obscure timing, so a since cutoff would
				// drop messages that were signed and stored moments ago.
				// A p-tagged gift-wrap REQ is already private to this
				// identity; leave it without Since.
				if slices.Contains(filter.Kinds, nostr.KindGiftWrap) {
					filter.Since = time.Time{}
				} else {
					filter.Since = since
				}
				filter.GraphScoped = true
				sub, err := stack.conn.Subscribe(filter)
				if err != nil {
					fmt.Fprintf(os.Stderr, "hyfsim: pump %s: control subscription not started: %v\n", self[:8], err)
				} else {
					subs = append(subs, sub)
					controlRelays = append(controlRelays, sub.Relays...)
				}
			}
		}
		// Post-notice forwarding (ticket 08's sim parity with the FFI
		// pump's notice leg): the covered subjects' claimants publish
		// their replaceable-latest notices to their OWN outbox hubs, and
		// the control leg's coverage plan cannot carry every claimant's
		// hub at scale — so the notice REQ is its own leg, Authors-scoped
		// to the qualifying claimants the covered-set gate names, re-read
		// fresh at every replan (the forwarder's claims-changed hook
		// replans the pump).
		if noticeClaimants != nil {
			if claimants := noticeClaimants(); len(claimants) > 0 {
				sub, err := stack.conn.Subscribe(network.Filter{
					Kinds: []int{network.KindPostNotice}, Authors: claimants, Since: since,
				})
				if os.Getenv("HYFSIM_PRESENCE_TRACE") != "" {
					fmt.Fprintf(os.Stderr, "notice-leg: self=%.8s authors=%d relays=%v err=%v\n",
						self[:8], len(claimants), subRelayIDs(sub), err)
				}
				if err != nil {
					fmt.Fprintf(os.Stderr, "hyfsim: pump %s: notice subscription not started: %v\n", self[:8], err)
				} else {
					subs = append(subs, sub)
				}
			} else if os.Getenv("HYFSIM_PRESENCE_TRACE") != "" {
				fmt.Fprintf(os.Stderr, "notice-leg: self=%.8s SKIPPED no claimants\n", self[:8])
			}
		}
		// Post-notice forwarding (ticket 12): the serve-read leg — the
		// claimant's volunteered firehose. Kinds [1, 1111], author-free,
		// planned onto self's OWN NIP-65 inbox relays (the relays the
		// forwarder names as where it reads — the static-overlay study's
		// bootstrap change), stood when the forwarder exists and its
		// inbox list names at least one relay, re-stood by the replan
		// hooks like every leg. What arrives here the noticeforward
		// module's serve-read leg records into the observed-authors set
		// — the claim source. The engine union impact is nil: kinds 1 and
		// 1111 already ride the posts and control legs.
		if serveRead != nil {
			if inbox := serveRead(); len(inbox) > 0 {
				sub, err := stack.conn.Subscribe(network.Filter{
					Kinds: []int{network.KindTextNote, network.KindComment}, ServeRead: true, Since: since,
				})
				if os.Getenv("HYFSIM_PRESENCE_TRACE") != "" {
					fmt.Fprintf(os.Stderr, "serve-read-leg: self=%.8s inbox=%v err=%v\n", self[:8], subRelayIDs(sub), err)
				}
				if err != nil {
					fmt.Fprintf(os.Stderr, "hyfsim: pump %s: serve-read subscription not started: %v\n", self[:8], err)
				} else {
					subs = append(subs, sub)
				}
			} else if os.Getenv("HYFSIM_PRESENCE_TRACE") != "" {
				fmt.Fprintf(os.Stderr, "serve-read-leg: self=%.8s SKIPPED no inbox relays\n", self[:8])
			}
		}
		for _, sub := range subs {
			go func(sub *network.Subscription) {
				for n := range sub.Notes {
					// The serve-read's observation rides the pipeline
					// boundary, not the module dispatch: the admission
					// plane must know the author before the post
					// module's Save can ask about them.
					if observeServeRead != nil && (n.Kind == simPostKind || n.Kind == network.KindComment) {
						observeServeRead(n.Author.Node.Pubkey)
					}
					ingest.deliver(n)
				}
			}(sub)
		}
		current = subs
		// A constrained kind stands alongside the ordinary control REQ, so
		// adjacent requests can succeed on the same relay. The plan is a
		// set for routing/reporting just as the FFI pump's dialed union is.
		controlSeen := make(map[string]struct{}, len(controlRelays))
		uniqueControl := controlRelays[:0]
		for _, relay := range controlRelays {
			if _, duplicate := controlSeen[relay]; duplicate {
				continue
			}
			controlSeen[relay] = struct{}{}
			uniqueControl = append(uniqueControl, relay)
		}
		stack.setPlan(uniqueControl, postRelays)
	}
	teardown := func() {
		for _, sub := range current {
			sub.Cancel()
		}
		current = nil
	}

	replan := func() {
		replanMu.Lock()
		defer replanMu.Unlock()
		teardown()
		// The connection recycle: the teardown cancelled this stand's
		// subscriptions, so every pooled relay is ref-zeroed. The ticket
		// 13 transport anomaly showed pooled sockets going deaf-but-
		// healthy under churn (CLOSE frames stuck un-ACKed in tx, hub
		// read loop stops servicing) — a REQ on such a conn is never
		// answered and no later replan fixes it because the conn looks
		// alive. The recycle's aggressiveness is a config knob: the
		// large-scale studies need it (dozens of connections under
		// sustained churn), the smaller tests don't churn enough to hit
		// the threshold. When off, no recycle — the pool persists across
		// replans, matching the pre-ticket-13 behavior.
		if recycleAll {
			for _, id := range stack.conn.ConnectedRelayIDs() {
				_ = stack.conn.Disconnect(id)
			}
		}
		stand()
	}
	replan()
	unhook := followMod.OnFollowsChanged(replan)
	retentionUnhook := func() {}
	if retentionMod != nil {
		retentionUnhook = retentionMod.OnInterestsChanged(replan)
	}
	unhookPins := func() {}
	if relayMod != nil {
		// relay.add/remove changes both the standing read plan and the
		// author's write set. World registers rendezvous.RelayListChanged
		// first, so this listener always plans against the fresh self list.
		unhookPins = relayMod.OnPinsChanged(replan)
	}
	// ADR 0036's second trigger, hooked here as well as in the app: a
	// followed author's kind:10002 arriving after the last follow change
	// grows the graph's hub set with no follow-set event at all, and
	// without this the sim's relay-mode runs — the very runs the fan-out
	// claim is measured with — would keep measuring the old plan.
	//
	// Debounced at 5s (the FFI root debounces at 5min). The original "no
	// debounce" posture was right about latency — a loopback rebuild costs
	// milliseconds — but wrong about cost: every signal fired a full
	// teardown-and-restand, and a run's convergence churn fires dozens of
	// them, each tearing down and re-dialing every hub connection. At a
	// 30-node world that was ~2800 dials and a goroutine population large
	// enough to starve the ingest loop's scheduler slot (the funnel
	// counters measured 0.36-0.7 notes/sec through the pump chain, the
	// rate at which replayed coordination evidence reached ingest). 5s
	// coalesces a burst of signals into one rebuild while keeping the
	// scenarios' 30-90s wait budgets comfortable.
	debouncedReplan := func() {
		replanMu.Lock()
		defer replanMu.Unlock()
		if replanTimer != nil {
			return // a rebuild is already scheduled inside the window
		}
		replanTimer = time.AfterFunc(5*time.Second, func() {
			replanMu.Lock()
			replanTimer = nil
			replanMu.Unlock()
			replan()
		})
	}
	unhookConvergence := stack.convergence.OnConverged(debouncedReplan)
	// Growth is not the only read-plan change: when the selected relay
	// degrades, an already-pooled fallback has no convergence growth to
	// report, but the standing REQs still need to move onto it.
	stack.failover.SetOnDegraded(debouncedReplan)
	// The harness seam (see relayStack.replanPump): the covered-set trim
	// is a shrinking plan change, and OnConverged fires on growth only —
	// scenarios and the claims-changed hook re-stand the pump through
	// this handle instead.
	stack.replanPump = replan
	var once sync.Once
	return ingest, func() {
		once.Do(func() {
			stack.replanPump = nil
			stack.failover.SetOnDegraded(nil)
			unhook()
			unhookPins()
			retentionUnhook()
			unhookConvergence()
			replanMu.Lock()
			defer replanMu.Unlock()
			teardown()
		})
	}
}
