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
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/follow"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	v3relay "nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	v3retention "nod3zer0/hyfae-v2/backend/pkg/v3/modules/retention"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"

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
}

func (h simRelayHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: v3relay.HostID, New: func() module.Module { return h }}
}

func (h simRelayHost) View() *network.NetworkView       { return h.view }
func (h simRelayHost) Conn() *network.ConnectionManager { return h.conn }
func (h simRelayHost) Follows() *social.FollowGraph     { return h.follows }
func (h simRelayHost) Queue() *network.DeliveryQueue    { return h.queue }

// unreachableRelayID is the single pinned relay in every sim persona's
// view: never dialed (the FakeNetwork publisher is the wire), but
// present so any plan the ConnectionManager computes is non-empty and
// deterministic.
const unreachableRelayID = "wss://hyfsim.invalid/relay"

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
		stack, err = newRelayStack(id.Signer.Pubkey(), home, fabric.faults)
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
	modules[v3relay.HostID] = simRelayHost{view: view, conn: conn, follows: follows, queue: queue}.HyfaeModule()

	// On the relay fabric the sim's pump must rebuild its subscriptions
	// when self's follow set changes, so the persona needs the follow
	// module's own instance to hook — the media-module override's trick
	// (prebuild, hand the registry entry's New the same pointer).
	// Fake mode keeps the stock registry instance: nothing hooks it.
	var followMod *follow.Follow
	var relayMod *v3relay.Relay
	// The rendezvous instance is prebuilt for every relay-fabric persona
	// (the same override pattern follow uses): its relay-list publish leg counts
	// through a recorder the catchup installs below, matching the FFI root's
	// wire_coordination.go SetCoordRecorder wiring. The recorder is built below,
	// ahead of engine.New, so the module's boot editions count too.
	var rendezvousMod *rendezvous.Rendezvous
	var netState *network.NetState
	if stack != nil {
		followMod = &follow.Follow{}
		fInfo := modules["follow"]
		fInfo.New = func() module.Module { return followMod }
		modules["follow"] = fInfo

		relayMod = &v3relay.Relay{}
		relayInfo := modules["relay"]
		relayInfo.New = func() module.Module { return relayMod }
		modules["relay"] = relayInfo

		rendezvousMod = &rendezvous.Rendezvous{}
		rInfo := modules["rendezvous"]
		rInfo.New = func() module.Module { return rendezvousMod }
		modules["rendezvous"] = rInfo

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
		ingest, pumpStop := startSimPump(eng, stack, followMod, relayMod, retentionMod, id.Signer.Pubkey())
		if !cfg.NoBackfill {
			catchup, err = standSimCatchup(ingest, stack, store, id.Signer.Pubkey(), id.Signer, cfg, netState)
			if err != nil {
				unhookOwnRelayList()
				pumpStop()
				stack.stop()
				_ = eng.Shutdown(context.Background())
				store.Close()
				return nil, err
			}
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
		Name:      name,
		identity:  id,
		eng:       eng,
		store:     store,
		follows:   follows,
		media:     mediaMod,
		webrtcSrc: webrtcSrc,
		card:      cfg.Personas[idx].Card,
		stack:     stack,
		home:      home,
		stopNet:   stopNet,
		netState:  netState,
		catchup:   catchup,
	}, nil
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
}

func (s storeNotifier) Notify(ctx context.Context, n module.Notification) error {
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
