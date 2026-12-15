// Package hyfsim is the overnight social-simulation harness: it boots N
// real v3 engines — one per persona, per-user SQLite, FakeNetwork as the
// wire — and drives each persona through the same engine.Handle dispatch
// path the production frontend uses. It exists because the v1 testbench
// failed by reimplementing the system it claimed to test (zero pkg/v3
// imports, running the abandoned v1 service layer); this harness is
// structurally unable to fork the implementation, because every action it
// takes is an op call on a stock engine built from module.Registered().
//
// The package lives outside pkg/v3 on purpose: it is a consumer of the
// engine, never a dependency of it.
package hyfsim

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/follow"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/noticeforward"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/noticetrust"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/profile"
	v3relay "nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	v3retention "nod3zer0/hyfae-v2/backend/pkg/v3/modules/retention"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"

	// The full production manifest — the same module set the FFI root
	// runs, blank-imported the same way. hyfsim adds only the host
	// siblings (relayhost, suggesthost) the composition root always
	// registers on top of it.
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/standard"
)

// World is the running simulation: N personas, each a full engine with
// its own identity and SQLite store, all wired to one FakeNetwork. The
// wire is FakeNetwork rather than localrelay because the behaviors under
// test (feeds, WOT, flagging, ratings) never touch the network layer
// beyond Publish — and FakeNetwork is the same delivery path a relay
// would use, minus TCP.
type World struct {
	mu       sync.Mutex
	personas []*Persona
	net      *enginetest.FakeNetwork
	runDir   string

	// posts, keyed by lowercase persona name, holds this run's created
	// post ids in creation order — the @by:name scripted-reference
	// target (resolvePostRef, forcing.go): a script cannot know a post
	// id ahead of time (it is the event id of a create the script
	// itself causes), so it names posts by AUTHOR. Every successful
	// post.create — scripted action, beat, or brain — records here.
	// In-memory only: on a resume the registry starts empty, so #N
	// indices refer to posts created since the resume. The scripted
	// scenario runs this serves never resume (turn-budgeted, minutes
	// long), and the event log keeps the full create history for any
	// postmortem that needs the older ids.
	posts map[string][]string

	// claimByPost and authorByPost map post id → claim id and post id →
	// author persona name — the belief machinery's exposure lookup (W4,
	// Verenia SPEC): when a persona's viewport renders a post, the
	// driver needs to know which claim it belongs to and who wrote it
	// to record the exposure against the right claim. Populated by
	// noteClaimPost from the two paths that know a post's claim: beat
	// creates (the beat detail carries claimId) and offline
	// annotations. In-memory only; a resume re-populates from the beat
	// history the same way the @by:name registry's absence is tolerated.
	claimByPost  map[string]string
	authorByPost map[string]string

	// repostCountByPost tracks each post's repost count as observed at
	// the last viewport render — the belief update's reposts_seen term
	// reads the delta between renders per claim.
	repostCountByPost map[string]int

	// Relay-fabric state (net: relay); all zero on the default
	// FakeNetwork wire. fabric owns the localrelay hubs,
	// restoreBootstrap re-arms the internet relay defaults the world
	// disabled at boot (see neuterBootstrap).
	relayMode        bool
	fabric           *relayFabric
	restoreBootstrap func()
}

// simRelayHost is the relayhost sibling the relay, rendezvous, topic,
// follow, and post modules resolve at Provision — the same pseudo-module
// the FFI root registers, built over a NetworkView/ConnectionManager
// pair whose only relay is a permanently unreachable pin. The sim never
// dials it: every module's actual wire traffic rides the FakeNetwork
// publisher instead, and the ConnectionManager exists only to satisfy
// the host interfaces whose nil would abort Validate.
type simRelayHost struct {
	view    *network.NetworkView
	conn    *network.ConnectionManager
	follows *social.FollowGraph
	queue   *network.DeliveryQueue
	// store backs the noticestrust module's ResolvePost widening (the
	// hash-existence audit's local-first half). Always set on relay-mode
	// personas; the nil guard below keeps the seam's documented
	// inconclusive shape for any store-less construction.
	store repository.Store
	// backfill satisfies the post module's own backfillHost widening,
	// the FFI root's relayHost.Backfill (engine.go): post.feed's
	// askNetwork ask routes through this seam, and without it the
	// sim's explicit author ask silently no-ops — the feed's capped
	// local pull is the only leg that runs, the shelf walk never
	// starts, and a measurement waiting on the walk stalls (the
	// negentropy A500 wedge's root cause). The module resolves the host
	// face at Provision, before standSimCatchup builds the backfill, so
	// the pointer is a per-persona cell written at the catchup stand;
	// a nil-until-catchup window behaves like the FFI root's
	// nil-until-startBackfill window.
	backfillCell *backfillCell
}

// backfillCell is the one indirection the Provision-time resolution
// needs: the host face is read once, the backfill arrives later.
type backfillCell struct{ b *network.Backfill }

// Backfill satisfies the post module's own backfillHost widening — the
// same narrow opt-in face the FFI root's relayHost carries.
func (h simRelayHost) Backfill() *network.Backfill { return h.backfillCell.b }

func (h simRelayHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: v3relay.HostID, New: func() module.Module { return h }}
}

func (h simRelayHost) View() *network.NetworkView       { return h.view }
func (h simRelayHost) Conn() *network.ConnectionManager { return h.conn }
func (h simRelayHost) Follows() *social.FollowGraph     { return h.follows }
func (h simRelayHost) Queue() *network.DeliveryQueue    { return h.queue }

// ResolvePost satisfies the noticetrust module's resolverHost widening —
// the sim's mirror of the FFI root's relayHost.ResolvePost (engine.go).
// Three-valued by the seam's contract, and the three values are what make
// the audit fair:
//
//   - local store hit → (note, true, nil): resolved; the signer check is
//     the verdict's input.
//   - local miss → a bounded historical query against the author's outbox
//     relays. An answered-but-empty ask is definitive absence — the only
//     shape that can ever become a penalty, and only after the TTL.
//   - query error → inconclusive: an unreachable relay must not read as
//     a lie, so the error return is the seam's "never evidence" shape.
//
// The query is bounded by the connection layer's own request timeout.
// Subscribed notices resolve immediately through this seam; the sampling
// audit is the fallback for unmatched notices. The sim's catchup stands
// after this host is registered, so the production adapter's extra
// RequestByID fetch-kick has no handle here; content arrives through the
// ordinary store-and-forward path. Only store hits report found.
func (h simRelayHost) ResolvePost(ctx context.Context, author, postID string) (network.Note, bool, error) {
	if h.store == nil {
		return network.Note{}, false, fmt.Errorf("relayhost: no store configured")
	}
	note, err := h.store.Notes().Get(ctx, postID)
	if err == nil {
		return note, true, nil
	}
	if h.conn == nil {
		return network.Note{}, false, err // no transport: inconclusive
	}
	results, qerr := h.conn.Query(network.Filter{
		IDs:     []string{postID},
		Authors: []string{author},
		Mode:    network.QueryHistorical,
	})
	if qerr != nil {
		return network.Note{}, false, qerr // could not ask: inconclusive
	}
	if len(results) == 0 {
		return network.Note{}, false, nil // asked and answered no: definitive absence
	}
	return network.Note{}, false, fmt.Errorf("relayhost: post %s was returned without a sim ingest path", postID)
}

// unreachableRelayID is the single pinned relay in every sim persona's
// view: never dialed (the FakeNetwork publisher is the wire), but
// present so any plan the ConnectionManager computes is non-empty and
// deterministic.
const unreachableRelayID = "wss://hyfsim.invalid/relay"

// simNoticeTrustReader adapts the persona's store-backed WoT engine's
// fn:notifications axis to the network layer's notice-trust reader —
// the sim's mirror of the FFI root's wotNoticeTrustReader (engine.go).
// Fail-closed by the same logic: an unreadable graph or a pubkey with no
// notice history reads 0, under ServingTrustLine, so nothing is
// adoptable on a maybe — a forwarder earns the axis through the audit
// path, not through absence of evidence against it. Rehydrates per call;
// the call frequency is bounded by the covered-set gate's own plan-time
// reads, never a hot path.
type simNoticeTrustReader struct {
	store repository.Store
	// computeScore is the cache test's deterministic store stand-in. Nil is
	// the production rehydrate path below.
	computeScore func(pubkey string) float64

	// cacheMu guards cache, the score cache. The reader runs inside the
	// covered-set gate, which holds the view's write lock — and the
	// gate is polled by every persona's replan loop, so an uncached
	// rehydrate (a full WoT graph read per call) serialized the entire
	// process behind the view lock. Scores change on the order of
	// seconds at the fastest (audit verdicts), so a short TTL keeps the
	// gate's reads effectively free without hiding a verdict for long.
	cacheMu sync.Mutex
	cache   map[string]simTrustEntry
}

type simTrustEntry struct {
	score      float64
	at         time.Time
	refreshing bool
}

// simTrustCacheTTL bounds the score cache. Short by design: a verdict
// lands and the gate should see it within a tick or two, not a run.
const simTrustCacheTTL = time.Second

func (w *simNoticeTrustReader) NoticeTrust(pubkey string) float64 {
	now := time.Now()
	w.cacheMu.Lock()
	hit, ok := w.cache[pubkey]
	if ok && now.Sub(hit.at) >= simTrustCacheTTL && !hit.refreshing {
		// Serve the cached score immediately — even stale — and allow one
		// background rehydrate per claimant. Without the in-flight mark,
		// every gate poll starts another full WoT read; older refreshes can
		// then finish after a newer penalty and overwrite it with the old
		// high score. The caller sits INSIDE the covered-set gate holding
		// the view's write lock, so synchronous refresh here would stall
		// every view operation behind the store read.
		hit.refreshing = true
		w.cache[pubkey] = hit
		go w.refresh(pubkey)
	}
	w.cacheMu.Unlock()
	if ok {
		return hit.score
	}
	// First-ever read for this pubkey: compute synchronously. The graph
	// is tiny at boot and the caller needs a real answer to seed the
	// cache; every later read is served from it.
	return w.refreshSync(pubkey)
}

func (w *simNoticeTrustReader) refresh(pubkey string) {
	w.refreshSync(pubkey)
}

func (w *simNoticeTrustReader) refreshSync(pubkey string) float64 {
	score := w.compute(pubkey)
	w.cacheMu.Lock()
	if w.cache == nil {
		w.cache = make(map[string]simTrustEntry, 64)
	}
	if len(w.cache) > 4096 {
		w.cache = make(map[string]simTrustEntry, 64)
	}
	w.cache[pubkey] = simTrustEntry{score: score, at: time.Now()}
	w.cacheMu.Unlock()
	return score
}

func (w *simNoticeTrustReader) compute(pubkey string) float64 {
	if w.computeScore != nil {
		return w.computeScore(pubkey)
	}
	engine, err := wot.Rehydrate(context.Background(), w.store.WoT())
	if err != nil {
		return 0
	}
	score, _ := engine.GetScore(noticetrust.NoticeTrustTag, pubkey)
	return score
}

// NewWorld boots one engine per configured persona into runDir. Each
// persona gets a fresh identity (or restores the one its config
// mnemonic carries — the resume path), a per-user directory under
// runDir/stores/, and the full standard manifest plus the sim's host
// siblings — the production module set, the production boot path, a
// fake wire.
func NewWorld(cfg *Config, runDir string) (*World, error) {
	if err := os.MkdirAll(filepath.Join(runDir, "stores"), 0o755); err != nil {
		return nil, fmt.Errorf("hyfsim: create stores dir: %w", err)
	}

	// The relay-list edition's debounce is the app's 5-minute stability
	// window; the sim compresses every cadence it compresses
	// (BackfillSweep, the healer's tick) and this one rides the same
	// rule — an edition that answers a follow flip or a promotion in
	// 200ms is the same edition, timed for a run measured in seconds.
	if cfg.relayMode() {
		rendezvous.RelayListPublishDebounce = 200 * time.Millisecond
	}

	net := &enginetest.FakeNetwork{}
	if !cfg.relayMode() {
		// Subscriptions-up boot barrier (relay-robustness ticket 04): the
		// bus has no retention, so a boot-time fan-out reaches only the
		// engines registered so far and a late persona's missed ancestry
		// is permanent — the radek artifact's shape. Buffering from here
		// means the first delivery to any engine happens at ReleaseBoot,
		// after every persona's engine (and every module subscription
		// engine.New installed) is on the bus.
		net.ArmBootBuffer()
	}
	w := &World{net: net, runDir: runDir, posts: map[string][]string{}}

	if cfg.relayMode() {
		fabric, err := startRelayFabric(cfg.relayCount())
		if err != nil {
			return nil, err
		}
		w.relayMode = true
		w.fabric = fabric
		w.restoreBootstrap = neuterBootstrap()
	}

	for i := range cfg.Personas {
		p, err := newPersona(cfg, i, runDir, net, w.fabric)
		if err != nil {
			w.Shutdown()
			return nil, err
		}
		if !w.relayMode {
			// On the relay fabric the persona registers nothing here:
			// FakeNetwork must stay out of the wire entirely, which is
			// what makes the cross-relay tests measure rendezvous
			// rather than a broadcast bus.
			net.Register(p.eng)
		}
		w.personas = append(w.personas, p)
	}
	if !w.relayMode {
		// Every persona is booted and registered: the barrier's buffered
		// boot publishes now land on every engine exactly once, and the
		// wire goes live. NewWorld returning is what "first turn sees a
		// fully attached bus" means — the driver only acts through a
		// returned World.
		net.ReleaseBoot()
	}
	return w, nil
}

// newPersona boots one persona's engine. The composition mirrors the
// FFI root's own choices (engine.go's InitEngine), reduced to what a
// no-relay, no-P2P sim needs:
//
//   - relayhost sibling with WSS marked unusable, so no module ever
//     attempts a real dial — the ConnectionManager exists for the
//     interfaces, the FakeNetwork is the actual wire;
//   - suggesthost with no artifact (tag suggestion simply answers
//     empty, its documented off state);
//   - the media module with its HTTP source only (no Bitswap tier —
//     the swarm never starts);
//   - swarm.enabled=false pre-seeded into the P2P store before the
//     engine boots, the live e2e suite's own idiom for running many
//     engines in one process.
//
// When fabric is non-nil (net: relay) the persona instead gets the FFI
// root's real composition — relayStack plus the sim event pump — on its
// pinned home hub, and the relayhost sibling hands the modules those
// live handles, so every module plan, publish, and subscription rides
// actual websockets.
func newPersona(cfg *Config, idx int, runDir string, net *enginetest.FakeNetwork, fabric *relayFabric) (*Persona, error) {
	name := personaName(cfg, idx)
	dir := filepath.Join(runDir, "stores", name)

	var id *identity.Identity
	var err error
	if m := cfg.Personas[idx].Mnemonic; m != "" {
		id, err = identity.RestoreMnemonic(m)
		if err != nil {
			return nil, fmt.Errorf("hyfsim: persona %s: restore identity: %w", name, err)
		}
	} else {
		id, err = identity.Generate()
		if err != nil {
			return nil, fmt.Errorf("hyfsim: persona %s: generate identity: %w", name, err)
		}
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("hyfsim: persona %s: data dir: %w", name, err)
	}
	if err := preSeedSwarmDisabled(dir); err != nil {
		return nil, fmt.Errorf("hyfsim: persona %s: %w", name, err)
	}

	store, err := sqlstore.NewStore(filepath.Join(dir, "hyfae_v3.db"),
		sqlstore.WithLocalPubkey(id.Signer.Pubkey()))
	if err != nil {
		return nil, fmt.Errorf("hyfsim: persona %s: open store: %w", name, err)
	}

	var (
		stack *relayStack
		home  network.Relay
		view  *network.NetworkView
		conn  *network.ConnectionManager
		queue *network.DeliveryQueue
	)
	follows := social.NewFollowGraph()
	if fabric != nil {
		home = fabric.homeFor(cfg, name, idx)
		stack, err = newRelayStack(id.Signer.Pubkey(), home, fabric.faults, follows)
		if err != nil {
			store.Close()
			return nil, fmt.Errorf("hyfsim: persona %s: relay stack: %w", name, err)
		}
		// The pinned home enters the store's relay table — the row a
		// production session persists when a relay is added (relay.add
		// -> Upsert). The sim has no relay module to issue the op, and
		// the rendezvous relay-list leg advertises exactly this table:
		// with it empty the boot leg builds no list, and everything
		// downstream stays silent — the NIP-65 directory the outbox
		// pours into — which is what ticket 07's 2026-11-02 milestone
		// run measured: zero kind-10002s over 615 turns of full peer
		// traffic. The one-row seed is the state the op produces, not a
		// fixture; every leg from here is the module's own session
		// logic.
		if err := store.Relay().Upsert(context.Background(), repository.RelayConfig{
			URL:       home.Addresses[0].Addr,
			RelayType: network.RelayOutbox,
		}); err != nil {
			stack.stop()
			store.Close()
			return nil, fmt.Errorf("hyfsim: persona %s: seed pinned relay row: %w", name, err)
		}
		view, conn, queue, follows = stack.view, stack.conn, stack.queue, stack.follows
		// Post-notice forwarding ticket 02's covered-set adoption gate, the
		// FFI root's wiring (engine.go SetNoticeTrustReader): the gate reads
		// the persona's own fn:notifications axis, fail-closed 0 on an
		// unreadable graph. Without it no claim is ever adoptable and no sim
		// scenario can close a covered set.
		reader := &simNoticeTrustReader{store: store}
		view.SetNoticeTrustReader(reader.NoticeTrust)
	} else {
		view = network.NewNetworkView()
		view.SetTransportUsable(network.TransportWSS, false)
		view.PinRelay(network.Relay{
			ID:        unreachableRelayID,
			Addresses: []network.Address{{Transport: network.TransportWSS, Addr: unreachableRelayID}},
		})
		conn = network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), follows), view)
		// The DeliveryQueue rendezvous.Validate demands. Unstarted on
		// purpose: a Start would arm the retry Loop, and with WSS unusable
		// nothing this queue enqueues can leave the process anyway — the
		// FakeNetwork publisher is the actual wire. Enqueued notes simply
		// accumulate as pending retries, bounded by the run's lifetime.
		queue = network.NewDeliveryQueue(conn)
		// No dialer registered: with WSS marked unusable the manager has
		// nothing to dial with anyway, which is exactly the offline shape
		// every module's error paths already handle.
	}

	modules := module.Registered()
	relayHostCell := &backfillCell{}
	modules[v3relay.HostID] = simRelayHost{view: view, conn: conn, follows: follows, queue: queue, store: store, backfillCell: relayHostCell}.HyfaeModule()

	// On the relay fabric the sim's pump must rebuild its subscriptions
	// when self's follow set changes, so the persona needs the follow
	// module's own instance to hook — the media-module override's trick
	// (prebuild, hand the registry entry's New the same pointer).
	// Fake mode keeps the stock registry instance: nothing hooks it.
	var followMod *follow.Follow
	var relayMod *v3relay.Relay
	// The profile module rides the same pre-made-instance pattern: the
	// healer's redeliverer (stood in the catchup below) rebuilds the
	// state bundle from the live module instances, and the profile's
	// CurrentMetadata is the kind-0 entry of that bundle.
	var profileMod *profile.Profile
	// The rendezvous instance is prebuilt for every relay-fabric persona
	// (the same override pattern follow uses): its relay-list publish leg counts
	// through a recorder the catchup installs below, matching the FFI root's
	// wire_coordination.go SetCoordRecorder wiring. The recorder is built below,
	// ahead of engine.New, so the module's boot editions count too.
	var rendezvousMod *rendezvous.Rendezvous
	var noticeforwardMod *noticeforward.Module
	var noticeTrustMod *noticetrust.NoticeTrust
	var netState *network.NetState
	if stack != nil {
		followMod = &follow.Follow{}
		fInfo := modules["follow"]
		fInfo.New = func() module.Module { return followMod }
		modules["follow"] = fInfo

		profileMod = &profile.Profile{}
		pInfo := modules["profile"]
		pInfo.New = func() module.Module { return profileMod }
		modules["profile"] = pInfo

		relayMod = &v3relay.Relay{}
		relayInfo := modules["relay"]
		relayInfo.New = func() module.Module { return relayMod }
		modules["relay"] = relayInfo

		rendezvousMod = &rendezvous.Rendezvous{}
		rInfo := modules["rendezvous"]
		rInfo.New = func() module.Module { return rendezvousMod }
		modules["rendezvous"] = rInfo

		// Post-notice forwarding (ticket 05): the same pre-made-instance
		// pattern, so the catchup wiring below can point the Subscriber's
		// want-observation seam at the module (which delegates to whatever
		// forwarder its Provision built). The module's own Provision
		// resolves the queue and follow graph from the sim relayhost, so
		// the persona's forwarder claims what this persona actually
		// follows and subscribes — no extra wiring beyond the seams.
		noticeforwardMod = &noticeforward.Module{}
		if stack != nil {
			stack.noticeforward = noticeforwardMod
		}
		nfInfo := modules["noticeforward"]
		nfInfo.New = func() module.Module { return noticeforwardMod }
		modules["noticeforward"] = nfInfo

		// Ticket 12: the noticetrust module rides the same pre-made
		// pattern — the catchup wiring below points its delivery recorder
		// (the claimant ordering's In-counter) at this persona's view.
		noticeTrustMod = &noticetrust.NoticeTrust{}
		ntInfo := modules["noticetrust"]
		ntInfo.New = func() module.Module { return noticeTrustMod }
		modules["noticetrust"] = ntInfo

		// The coordination recorder must exist BEFORE engine.New: the
		// rendezvous boot legs publish inside module start, so a
		// post-boot install counts nothing of the boot edition — which
		// is exactly how the first milestone run (ticket 07, 2026-11-02)
		// read live address books next to a zero coordination-event count.
		// The catchup adopts this same state below (its fulfiller and
		// backfill count into it too), so the whole persona reads one
		// accounting, the FFI root's wire_coordination.go parity.
		netState = network.NewNetState(stack.view, stack.conn)
		rendezvousMod.SetCoordRecorder(netState)

		// The promotion→edition leg, mirrored from the FFI root's
		// startRelayRobustness: a fallback that earns its three uses
		// republishes the relay-list edition (kind-10002 now carries the
		// automatic set), which is how a migrated node's followers learn
		// where it went. Without this the sim's failover recovers reads
		// and leaves every write aimed at a dead hub, a shape the app
		// does not have.
		rendezvousMod.SetAutomaticRelays(func(_ context.Context) []network.StableRoute {
			return stack.failover.StableAutomatic()
		})
		stack.failover.SetOnPromoted(rendezvousMod.RelayListChanged)
		// The edition's audience changed on a follow flip, mirrored from
		// the FFI root's own hook: a new follow is a new ear whose hub
		// the next edition should reach, so the follower-coverage legs
		// stay sighted. The audience variant forces the edition past the
		// body dedupe — the list did not change, the audience did.
		followMod.OnFollowsChanged(func() {
			if os.Getenv("HYFSIM_PLAN_TRACE") != "" {
				fmt.Fprintln(os.Stderr, "audience-flip: follow change fired")
			}
			rendezvousMod.RelayListAudienceChanged()
		})
	}

	// Network-pooling ticket 11's consumer: a pre-made retention module
	// instance — the sim pump's tags REQ reads the subscribed-tag set
	// through it and re-plans on change, the followMod/relayMod pattern.
	retentionMod := &v3retention.Retention{}
	rInfo := modules["retention"]
	rInfo.New = func() module.Module { return retentionMod }
	modules["retention"] = rInfo
	mediaMod := &media.Media{}
	// The webrtc rung joins before HTTP, in the production ladder order
	// (local → bitswap → webrtc → http) — AddSource appends and handleGet
	// walks in append order, so an install-after-HTTP test could never
	// assert the shipped order. It is inert until a test stands a relay
	// leg on it: unwired, the source declines with os.ErrNotExist and
	// the walk is the pre-feature walk, so LLM runs and every other
	// fabric test see exactly the behaviour they measured before.
	var webrtcSrc *media.WebRTCSource
	if stack != nil {
		webrtcSrc = &media.WebRTCSource{}
		mediaMod.AddSource(webrtcSrc)
	}
	// The sim's stand-in origins bind loopback, so its HTTP tier fetches
	// under the AllowPrivate opt-out (the sweep's security M3, ticket 04):
	// production keeps the strict public-address posture.
	mediaMod.AddSource(media.HTTPSource{AllowPrivate: true})
	mediaInfo := mediaMod.HyfaeModule()
	mediaInfo.New = func() module.Module { return mediaMod }
	modules["media"] = mediaInfo

	publisher := engine.WithPublisher(net)
	if stack != nil {
		publisher = engine.WithPublisher(stack.publisher)
	}
	closed := &atomic.Bool{}
	eng, err := engine.New(modules,
		engine.WithSigner(id.Signer),
		publisher,
		engine.WithStore(store),
		engine.WithDataDir(dir),
		// The store-backed notifier (the FFI root's sinkNotifier minus
		// the live-app forward): without it the engine's default
		// MemoryNotifier swallowed every notification the persona's
		// ingest paths emitted, and fame6 and fame7 both measured zero
		// notifications for all 50 personas — a harness gap, not an
		// engine gap.
		engine.WithNotifier(storeNotifier{
			pubkey: id.Signer.Pubkey(),
			nots:   store.Notifications(),
			closed: closed,
		}),
	)
	if err != nil {
		store.Close()
		if stack != nil {
			stack.stop()
		}
		return nil, fmt.Errorf("hyfsim: persona %s: boot engine: %w", name, err)
	}

	// The pump last: it delivers into a fully provisioned engine, and
	// its stop closes the persona's network half (subscriptions first,
	// then the stack's background services) before engine shutdown.
	// The catchup legs ride the pump's delivery path (simIngest) and the
	// stack's conn/queue, so they stand after the pump and stop before
	// it — no sweep mid-query when the subscriptions go away.
	var stopNet func()
	var catchup *simCatchup
	if stack != nil {
		// Match the FFI listener order: refresh self's advertised outbox
		// before the pump replans, or relay.remove re-adds the removed hub.
		unhookOwnRelayList := relayMod.OnPinsChanged(rendezvousMod.RelayListChanged)
		// The automatic advertisement wiring (relays-as-trackers ticket
		// 04), the sim's mirror of the FFI root's: promotions and rollbacks
		// tell the module to republish, and a migration of one of our own
		// advertised relays emits the kind-11002 peers' ingest applies.
		if stack.failover != nil {
			stack.failover.SetOnPromoted(rendezvousMod.RelayListChanged)
			stack.failover.SetOnMigration(func(oldRelayID string, replacement network.Relay, role network.RelayType) {
				if replacement.ID == "" {
					return
				}
				m := network.RelayMigration{
					OldRelay:  oldRelayID,
					NewRelay:  replacement.ID,
					Type:      role,
					Addresses: replacement.Addresses,
				}
				stack.view.ApplyMigration(network.RelayMigration{
					From: id.Signer.Pubkey(), OldRelay: oldRelayID, NewRelay: replacement.ID,
					Type: role, Addresses: replacement.Addresses,
				})
				signed, err := network.SignNote(id.Signer, m.ToNote(social.Contact{Node: social.NewNode(id.Signer.Pubkey(), "")}))
				if err != nil {
					return
				}
				go stack.queue.Enqueue(signed)
			})
			rendezvousMod.SetAutomaticRelays(func(ctx context.Context) []network.StableRoute {
				return stack.failover.StableAutomatic()
			})
		}
		// The covered-set gate's qualifying claimants, read fresh at every
		// pump stand (post-notice forwarding): the notice REQ leg's
		// Authors list. The forwarder's claims-changed hook replans the
		// pump, so the leg tracks the live claim set.
		noticeClaimants := func() []string {
			seen := make(map[string]struct{})
			var out []string
			for _, claimants := range view.NoticeClaimants(time.Now()) {
				for _, pk := range claimants {
					if _, dup := seen[pk]; !dup {
						seen[pk] = struct{}{}
						out = append(out, pk)
					}
				}
			}
			return out
		}
		// Ticket 12's serve-read gate: the persona's own pump stands the
		// volunteered firehose leg only while the noticeforward module's
		// forwarder exists, and only onto relays the persona's own NIP-65
		// inbox list names. The planner resolves InboxRelays(self); this
		// closure is the emptiness gate that keeps the leg from standing
		// onto the day-zero fallback.
		serveRead := func() []string {
			if noticeforwardMod.Forwarder() == nil {
				return nil
			}
			ids := make([]string, 0, 4)
			for _, r := range view.InboxRelays(id.Signer.Pubkey()) {
				ids = append(ids, r.ID)
			}
			return ids
		}
		ingest, pumpStop := startSimPump(eng, stack, store, followMod, relayMod, retentionMod, id.Signer.Pubkey(), noticeClaimants, serveRead, noticeforwardMod.ObserveServeRead, cfg.AggressiveRecycle)
		if !cfg.NoBackfill {
			catchup, err = standSimCatchup(ingest, stack, store, id.Signer.Pubkey(), id.Signer, cfg, netState, noticeforwardMod, noticeTrustMod, followMod, profileMod, rendezvousMod, retentionMod)
			if err != nil {
				unhookOwnRelayList()
				pumpStop()
				stack.stop()
				_ = eng.Shutdown(context.Background())
				store.Close()
				return nil, err
			}
			// The negotiation loop's change hooks (post-notice forwarding
			// ticket 05), the FFI root's listener shape: a subscription
			// change publishes or retracts its want immediately, and a
			// follow or content-interest change re-reads the forwarder's
			// claimable set. No claims-changed → replan hook: the sim
			// pump's legs are kinds the module's filters already ride and
			// the filters re-evaluate per delivered event, so routing is
			// live without a rebuild.
			catchupRef := catchup.backfill
			// The host's backfill cell fills now: the module resolved the
			// host face at Provision, before this backfill existed — the
			// FFI root's package-var indirection, mirrored with a cell.
			relayHostCell.b = catchupRef
			noticeforwardMod.RefreshClaims()
			followMod.OnFollowsChanged(func() { noticeforwardMod.RefreshClaims() })
			retentionMod.OnInterestsChanged(func() { noticeforwardMod.RefreshClaims() })
			// The serving plane's claim source feeds the storage plane's
			// admission (the maintenance planes' shared primitives): the
			// serve-read's observed authors are the content this node
			// volunteered to hold, and the retention's scopes alone
			// refused to admit them - the claimant ingested the post,
			// the admission refused the row, and the serve-read's value
			// evaporated (the offline-recovery scenario's serve-read
			// hold).
			retentionMod.SetObservedAuthors(noticeforwardMod.ObservedAuthorsList)
			// The claims-changed → replan hook, the FFI root's own wiring
			// (startBackfill's SetOnClaimsChanged(replanNetPump)): a claim
			// published or retracted changes the covered set the control
			// plan reads, and the trim direction needs the explicit
			// replan — OnConverged fires on growth only.
			if fwd := noticeforwardMod.Forwarder(); fwd != nil {
				fwd.SetOnClaimsChanged(func() {
					if stack.replanPump != nil {
						stack.replanPump()
					}
				})
			}
			// The ack arrival's replan hook: an inbound subscription ack
			// can close the covered set, and the notice REQ leg's Authors
			// read the covered set only at a pump stand — without this
			// the leg stays skipped until some unrelated replan fires
			// (the static-overlay study's delivery shortfall).
			view.SetOnNoticeAcksChanged(func() {
				if stack.replanPump != nil {
					stack.replanPump()
				}
			})
			// The coordination subscription's re-plan hook (post-notice
			// forwarding): the REQ's plan reads the node's NIP-65 inbox
			// list, and that list grows after boot (a forwarder's served
			// hubs are relay-added mid-session). Without a re-stand the
			// leg keeps its boot-time endpoints and wants landing on the
			// newly-added hubs never reach the forwarder. The relay
			// module's pins-changed signal is the same one the
			// rendezvous's relay-list publish rides.
			catchupSub := catchup.sub
			unhookCoordReplan := relayMod.OnPinsChanged(func() {
				if catchupSub != nil {
					catchupSub.ReplanCoordination()
				}
			})
			_ = unhookCoordReplan
		}
		if catchup != nil {
			// The catchup adopts the pre-engine state, so the exported
			// counters and the rendezvous legs' are one accounting.
			netState = catchup.netState
		} else {
			// No catchup legs stood (--no-backfill): keep the ticket-08
			// contract that such a persona exports nothing rather than a
			// partial, rendezvous-only snapshot.
			netState = nil
		}
		stopNet = func() {
			if catchup != nil {
				catchup.stop()
			}
			unhookOwnRelayList()
			pumpStop()
			stack.stop()
		}
	}

	return &Persona{
		Name:        name,
		feedRank:    cfg.Controls.FeedRank == nil || *cfg.Controls.FeedRank,
		identity:    id,
		eng:         eng,
		store:       store,
		closed:      closed,
		follows:     follows,
		media:       mediaMod,
		webrtcSrc:   webrtcSrc,
		card:        cfg.Personas[idx].Card,
		stack:       stack,
		home:        home,
		stopNet:     stopNet,
		netState:    netState,
		catchup:     catchup,
		memoryLimit: memoryLimitFor(cfg),
		belief:      newBeliefIfConfigured(cfg),
	}, nil
}

// newBeliefIfConfigured builds the persona's belief vector when the run
// config turns the machinery on (Config.Beliefs non-nil); nil otherwise —
// the phase-1 behavior, bit for bit.
func newBeliefIfConfigured(cfg *Config) *beliefVector {
	if cfg.Beliefs == nil {
		return nil
	}
	return newBeliefVector()
}

// storeNotifier persists module notifications into the persona's own
// store — the harness's mirror of the FFI root's sinkNotifier, minus
// the live-app event forward (hyfsim has no push consumer; the
// notification center's rows are the whole story here). Without it the
// engine's default MemoryNotifier swallows every notification the
// ingest paths emit, and the notification center measures nothing.
//
// The For check is the same author-awareness the FFI root applies:
// module ingest runs on every engine that sees an event, and bob's
// engine ingesting a comment on alice's post emits a notification For
// alice — persisting that into bob's store would be someone else's
// alert. The row id is content-derived (module + type + payload
// bytes), the same idempotence-by-construction the FFI keys on, so a
// re-ingested note stores one row, not two. Persistence failures are
// dropped, never returned: a badge row must not fail the emitting
// module's ingest (the sinkNotifier contract).
type storeNotifier struct {
	pubkey string
	nots   repository.NotificationRepository
	closed *atomic.Bool
}

func (s storeNotifier) Notify(ctx context.Context, n module.Notification) error {
	if s.closed != nil && s.closed.Load() {
		return nil
	}
	if n.For != s.pubkey {
		return nil
	}
	// Presentation events never persist (the FFI root's
	// liveOnlyNotifications rule): the identity gate's profile.updated
	// patch is a cache patch, not a bell ring, and a sim world would
	// fill every persona's center with each profile it ingested.
	if n.Module+"."+n.Type == "profile.profile.updated" {
		return nil
	}
	inner, err := json.Marshal(n.Payload)
	if err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(n.Module + "\x00" + n.Type + "\x00" + string(inner)))
	_, err = s.nots.Save(ctx, repository.StoredNotification{
		ID:        hex.EncodeToString(digest[:]),
		Module:    n.Module,
		Type:      n.Type,
		ForPubkey: n.For,
		Payload:   string(inner),
		CreatedAt: time.Now().Unix(),
	})
	if err != nil {
		// Logged, not returned (the sinkNotifier contract): a failed
		// badge row must not fail the emitting module's ingest.
		fmt.Fprintf(os.Stderr, "hyfsim: persist notification %s.%s: %v\n", n.Module, n.Type, err)
	}
	return nil
}

// Personas returns the live personas (order = config order).
func (w *World) Personas() []*Persona {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]*Persona, len(w.personas))
	copy(out, w.personas)
	return out
}

// WipeRelays deletes every event the relay fabric's hubs hold — the
// relay-amnesia fault (the reconciliation-continuity scenario): the
// hubs survive as processes with their sockets up, but their stored
// history is gone. Returns the number of events deleted across all
// hubs; nil fabric (the FakeNetwork wire) errors, there is nothing to
// wipe.
func (w *World) WipeRelays() (int, error) {
	w.mu.Lock()
	f := w.fabric
	w.mu.Unlock()
	if f == nil {
		return 0, fmt.Errorf("hyfsim: no relay fabric on this wire")
	}
	return f.Wipe()
}

// Persona looks up one persona by name.
func (w *World) Persona(name string) *Persona {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range w.personas {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// personaName maps a pubkey back to its persona's name ("" when the
// key belongs to no persona — used by prompts to render readable
// authors).
func (w *World) personaName(pubkey string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range w.personas {
		if p.Pubkey() == pubkey {
			return p.Name
		}
	}
	return ""
}

// personaPubkey is personaName's inverse ("" for an unknown name): the
// repair for actions the engine keys by pubkey but the model can only
// name — a moderation.vote's labeler, since every surface the model
// reads renders flaggers by name. A case-insensitive fallback catches
// the model capitalizing a name the feed renders lowercase ("Vera"
// for vera, the 2026-10-22 run's shape); exact matches keep priority
// so a deliberately cased name still wins.
func (w *World) personaPubkey(name string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range w.personas {
		if p.Name == name {
			return p.Pubkey()
		}
	}
	for _, p := range w.personas {
		if strings.EqualFold(p.Name, name) {
			return p.Pubkey()
		}
	}
	return ""
}

// notePost records one created post under its author's persona name.
// Called from the two posting paths (runTurn's dispatch of post.create,
// firePostBeat) after a successful create — a failed create never arms
// a reference, honest as the force-post clock staying success-only.
func (w *World) notePost(authorName, postID string) {
	if authorName == "" || postID == "" {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.posts == nil {
		w.posts = map[string][]string{}
	}
	w.posts[strings.ToLower(authorName)] = append(w.posts[strings.ToLower(authorName)], postID)
	// The belief machinery's exposure lookup (W4): every created post's
	// author is known here, claim or not.
	if w.authorByPost == nil {
		w.authorByPost = map[string]string{}
	}
	w.authorByPost[postID] = authorName
}

// noteClaimPost records one post's claim id — the beat path (the beat
// detail carries claimId) and the annotation path call it. Claim-less
// posts record nothing: the belief update skips them by construction.
func (w *World) noteClaimPost(postID, claimID string) {
	if postID == "" || claimID == "" {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.claimByPost == nil {
		w.claimByPost = map[string]string{}
	}
	w.claimByPost[postID] = claimID
}

// claimOfPost returns the post's claim id ("" when unaffiliated).
func (w *World) claimOfPost(postID string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.claimByPost[postID]
}

// authorOfPost returns the post author's persona name ("" unknown).
func (w *World) authorOfPost(postID string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.authorByPost[postID]
}

// postBy reports the named persona's recorded post: index -1 (or out of
// range negative) is the newest, index 0.. is the Nth in creation
// order. "" for an unknown author or an out-of-range index — the
// resolver passes a placeholder through untouched, and the request
// fails honestly at the engine like any other unresolvable reference.
func (w *World) postBy(authorName string, index int) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	list := w.posts[strings.ToLower(authorName)]
	if len(list) == 0 {
		return ""
	}
	if index < 0 {
		return list[len(list)-1]
	}
	if index >= len(list) {
		return ""
	}
	return list[index]
}

// repairPubkey is personaPubkey's second chance for inputs that are
// clearly meant to be pubkeys but arrived garbled: models copying a
// 64-character hex key into JSON drop or flip a character now and then
// (factcheck2, 2026-10-22 — jana attached by her own key spelled one
// digit off, lucas's arrived truncated to 40 chars), and the engine
// then refuses the action because the author resolves to nobody. A
// candidate recovers when it lies within edit distance 2 of exactly
// one persona key (one substitution or deletion covers every observed
// typo, with one spare) or is a prefix of at least 12 characters of
// exactly one (a truncated copy). A real name, garbage, or a near
// match on two different keys returns "" — the request fails on
// through, honest as any other unresolvable reference.
func (w *World) repairPubkey(s string) string {
	if len(s) < 12 {
		return ""
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	var found string
	for _, p := range w.personas {
		k := p.Pubkey()
		if strings.HasPrefix(k, s) || editDistanceUpTo(s, k, 2) {
			if found != "" && found != k {
				return ""
			}
			found = k
		}
	}
	return found
}

// editDistanceUpTo reports whether a and b are within Levenshtein
// distance max. The row-min early bail keeps a hopeless pair from
// paying the full table on every turn's reshaping pass.
func editDistanceUpTo(a, b string, max int) bool {
	d := len(a) - len(b)
	if d < 0 {
		d = -d
	}
	if d > max {
		return false
	}
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		rowMin := cur[0]
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(cur[j-1]+1, prev[j]+1, prev[j-1]+cost)
			if cur[j] < rowMin {
				rowMin = cur[j]
			}
		}
		if rowMin > max {
			return false
		}
		prev, cur = cur, prev
	}
	return prev[len(b)] <= max
}

// RunDir is the directory this world's run state lives in.
func (w *World) RunDir() string { return w.runDir }

// Shutdown tears every persona's engine down and closes its store, in
// reverse order. Safe to call more than once; a failed persona boot
// calls it mid-construction for cleanup.
func (w *World) Shutdown() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for i := len(w.personas) - 1; i >= 0; i-- {
		w.personas[i].close()
	}
	w.personas = nil
	if w.fabric != nil {
		w.fabric.Close()
		w.fabric = nil
	}
	if w.restoreBootstrap != nil {
		w.restoreBootstrap()
		w.restoreBootstrap = nil
	}
}

// personaName is the persona's stable identifier: the config's Name if
// given, else persona-<idx>. It names the store directory, so it must
// be unique and filesystem-safe — validated at config load.
func personaName(cfg *Config, idx int) string {
	if n := cfg.Personas[idx].Name; n != "" {
		return n
	}
	return fmt.Sprintf("persona-%d", idx)
}

// preSeedSwarmDisabled writes swarm.enabled=false into the persona's v3
// store before the engine exists, so the swarm module's Worker blocks
// instead of auto-starting — the live e2e suite's exact idiom
// (preSeedSwarmDisabled there), applied per sim persona. Post-v2-retirement
// the key lives in the v3 settings table; the legacy hyfae.db this used to
// write is gone -- ticket 04 deleted it with pkg/store.
func preSeedSwarmDisabled(dataDir string) error {
	db, err := sqlstore.NewStore(filepath.Join(dataDir, "hyfae_v3.db"))
	if err != nil {
		return fmt.Errorf("pre-seed swarm config: open db: %w", err)
	}
	defer db.Close()
	if err := db.Settings().Save(context.Background(), "swarm.enabled", "false"); err != nil {
		return fmt.Errorf("pre-seed swarm config: set: %w", err)
	}
	return nil
}
