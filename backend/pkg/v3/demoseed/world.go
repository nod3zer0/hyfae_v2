// Package demoseed builds the demo account's store deterministically:
// it boots the demo engine plus a small scripted cast on one
// FakeNetwork, replays a fixed scenario of real op calls (the same
// engine.Handle dispatch the frontend uses), ages the trust graph on a
// stepped module clock, and leaves exactly one surviving artifact — the
// demo persona's store, byte-shaped like any real account's
// hyfae_v3.db. Spec: .scratch/demo-account/spec.md.
//
// The package is a consumer of the engine, never a dependency of it —
// the same rule hyfsim's package doc states for itself
// (pkg/hyfsim/world.go:1-12). It deliberately does NOT import hyfsim:
// a production feature must not gain an import edge into the overnight
// harness, so the three small pieces it needs from there are copied
// here with citations (storeNotifier, host wiring, the swarm pre-seed).
package demoseed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	v3relay "nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network/repobridge"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"

	// The full production manifest — the same module set the FFI root
	// runs, blank-imported the same way hyfsim and cmd/hyfae_ffi do, so
	// the scenario drives the production ops, not a subset.
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/standard"
)

// unreachableRelayID is the single pinned relay in every seeded
// persona's view: never dialed (the FakeNetwork publisher is the wire),
// but present so any plan the ConnectionManager computes is non-empty
// and deterministic. Copied from pkg/hyfsim/world.go:107.
const unreachableRelayID = "wss://demoseed.invalid/relay"

// persona is one booted cast member: a full engine with its own
// identity and SQLite store, wired to the world's FakeNetwork.
type persona struct {
	name  string
	id    *identity.Identity
	eng   *engine.Engine
	store *sqlstore.SQLStore
}

func (p *persona) pubkey() string { return p.id.Signer.Pubkey() }

// host is the relayhost sibling the relay, rendezvous, topic, follow,
// and post modules resolve at Provision — the same pseudo-module the
// FFI root registers, over a NetworkView/ConnectionManager pair whose
// only relay is the pinned unreachable one. Copied from
// pkg/hyfsim/world.go:87-101 (simRelayHost): the sim never dials it,
// every module's actual wire traffic rides the FakeNetwork publisher,
// and the ConnectionManager exists only to satisfy the host interfaces
// whose nil would abort Validate.
type host struct {
	view     *network.NetworkView
	conn     *network.ConnectionManager
	follows  *social.FollowGraph
	queue    *network.DeliveryQueue
	backfill *network.Backfill
}

func (h host) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: v3relay.HostID, New: func() module.Module { return h }}
}

func (h host) View() *network.NetworkView       { return h.view }
func (h host) Conn() *network.ConnectionManager { return h.conn }
func (h host) Follows() *social.FollowGraph     { return h.follows }
func (h host) Queue() *network.DeliveryQueue    { return h.queue }

// Backfill satisfies rendezvous.Host (the user-search ledger fix made
// the method part of the interface; the FFI root's relayHost already
// carried it). The seeded world never runs a fetch — the persona's
// connection is pinned to a deliberately unreachable relay and every
// scenario act rides the FakeNetwork publisher — so the backfill is
// built with the persona's own store and queue and stays inert unless
// an op triggers it.
func (h host) Backfill() *network.Backfill { return h.backfill }

// noopNoteSink is the demo backfill's inert sink: a fetched note would
// have nowhere honest to land (the fake wire has no ingest leg), and
// nothing in the seeded scenarios fetches.
type noopNoteSink struct{}

func (noopNoteSink) Put(network.Note) {}

// storeNotifier persists module notifications into the persona's own
// store — copied from pkg/hyfsim/world.go:432-475, which is itself the
// FFI root's sinkNotifier minus the live-app forward. Without it the
// engine's default MemoryNotifier swallows every notification the
// ingest paths emit, and a seeded account's notification center is
// permanently empty. The For check keeps someone else's alert out of
// this store; the content-derived row id keeps re-ingested events
// single-row; persistence failures are dropped, never returned (the
// sinkNotifier contract).
type storeNotifier struct {
	pubkey string
	nots   repository.NotificationRepository
}

func (s storeNotifier) Notify(ctx context.Context, n module.Notification) error {
	if n.For != s.pubkey {
		return nil
	}
	// Presentation events never persist (the FFI root's
	// liveOnlyNotifications rule, the identity gate's profile.updated
	// patch the founding member): a kind-0 landing is a cache patch,
	// not a bell ring. The same rule covers the follow set's refresh,
	// the own-create refresh and the throttled ingest signal — the
	// multi-engine world emits them per persona now that identities
	// are correct, and persisting them would fill the seeded center
	// with row-refresh noise instead of the seven alerts the scenario
	// scripts.
	switch n.Module + "." + n.Type {
	case "profile.profile.updated", "follow.follows.changed",
		"post.post.created", "post.post.ingested":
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
		fmt.Fprintf(os.Stderr, "demoseed: persist notification %s.%s: %v\n", n.Module, n.Type, err)
	}
	return nil
}

// The js seam (demo-account ticket 06): the web tier's wasm build has no
// filesystem, so these two package vars stand between the seeder and the
// OS. The native defaults keep the ticket-01 shape verbatim; the js twin
// (cmd/hyfae_ffi/demo_seed_js.go) reassigns both before calling Seed —
// the demo persona's DSN names the OPFS file the boot will open, the
// scripted personas get private in-memory databases (seed-scratch either
// way; only the demo store survives), and the mkdir is a no-op.
var (
	defaultStoreDSN = func(dir string) string {
		return filepath.Join(dir, "hyfae_v3.db")
	}
	defaultMkdir = func(dir string) error { return os.MkdirAll(dir, 0o755) }
	storeDSNFor  = defaultStoreDSN
	mkdirDataDir = defaultMkdir
)

// StoreSeams installs the js tier's store wiring for one Seed run —
// exported because the assignment lives in cmd/hyfae_ffi (the one binary
// the web tier ships), while the seeder must not know about DSN schemes.
// RestoreStoreSeams puts the native defaults back; both are the js
// twin's own dance, and a native build never calls either.
func StoreSeams(dsn func(string) string, mkdir func(string) error) {
	storeDSNFor = dsn
	mkdirDataDir = mkdir
}

// RestoreStoreSeams undoes StoreSeams, so a second Seed in the same
// process (a test suite runs many) meets the same state as the first.
func RestoreStoreSeams() {
	storeDSNFor = defaultStoreDSN
	mkdirDataDir = defaultMkdir
}

// bootPersona boots one cast member, copying the FakeNetwork branch of
// hyfsim's newPersona (pkg/hyfsim/world.go:189-366) minus the relay
// fabric: a fake-view relayhost sibling, the production media source
// ladder, the store-backed notifier, and the engine itself built from
// module.Registered() — the production module set on the production
// boot path.
func bootPersona(name, mnemonic, dir string, net *enginetest.FakeNetwork) (*persona, error) {
	var id *identity.Identity
	var err error
	if mnemonic != "" {
		id, err = identity.RestoreMnemonic(mnemonic)
		if err != nil {
			return nil, fmt.Errorf("demoseed: persona %s: restore identity: %w", name, err)
		}
	} else {
		id, err = identity.Generate()
		if err != nil {
			return nil, fmt.Errorf("demoseed: persona %s: generate identity: %w", name, err)
		}
	}

	if err := mkdirDataDir(dir); err != nil {
		return nil, fmt.Errorf("demoseed: persona %s: data dir: %w", name, err)
	}

	store, err := sqlstore.NewStore(storeDSNFor(dir),
		sqlstore.WithLocalPubkey(id.Signer.Pubkey()))
	if err != nil {
		return nil, fmt.Errorf("demoseed: persona %s: open store: %w", name, err)
	}
	// swarm.enabled=false lands on the persona's OWN store before the
	// engine exists, so the swarm module's Worker blocks instead of
	// auto-starting. hyfsim seeds the flag through a separate open
	// (pkg/hyfsim/world.go:679's preSeedSwarmDisabled); under js the
	// store lives in memory and a separate open would be a separate,
	// already-forgotten database, so this package writes to the store it
	// hands the engine instead — one open, same flag before boot.
	if err := store.Settings().Save(context.Background(), "swarm.enabled", "false"); err != nil {
		store.Close()
		return nil, fmt.Errorf("demoseed: persona %s: pre-seed swarm config: %w", name, err)
	}
	// The durable and in-memory views describe the same deterministic
	// relay advertisement. Seeding the row directly avoids dialing the
	// deliberately unreachable endpoint through relay.add.
	if err := store.Relay().Upsert(context.Background(), repository.RelayConfig{URL: unreachableRelayID}); err != nil {
		store.Close()
		return nil, fmt.Errorf("demoseed: persona %s: pre-seed relay config: %w", name, err)
	}

	follows := social.NewFollowGraph()
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, false)
	view.PinRelay(network.Relay{
		ID:        unreachableRelayID,
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: unreachableRelayID}},
	})
	conn := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), follows), view)
	// Relay-list publication uses the DeliveryQueue rather than the
	// engine publisher. Adapt its already-signed note onto the same fake
	// wire as every other seeded module; no retry Loop or real WSS dial.
	queue := network.NewDeliveryQueueFunc(func(note network.Note) error {
		var evt nostr.Event
		if err := json.Unmarshal(note.Raw, &evt); err != nil {
			return fmt.Errorf("demoseed: decode queued note: %w", err)
		}
		return net.Publish(context.Background(), evt)
	})

	modules := module.Registered()
	modules[v3relay.HostID] = host{
		view:     view,
		conn:     conn,
		follows:  follows,
		queue:    queue,
		backfill: network.NewBackfill(conn, network.NewMultiSource(repobridge.New(store)), noopNoteSink{}, social.Contact{Node: social.NewNode(id.Signer.Pubkey(), "")}, queue),
	}.HyfaeModule()

	// The post module's catalogue entry returns the RECEIVER — the
	// composition root's pre-built instance holds the widen queue's
	// pre-wired state, and the FFI root boots one engine, so the
	// shared pointer is fine there. A multi-engine world is not:
	// every persona's engine would provision THE SAME instance, the
	// last boot's Provision would win, and every persona's posts
	// would sign with the last persona's identity (the seed's
	// everything-is-ren failure). A fresh instance per engine is what
	// every other module's New does; the demo pre-wires no post state,
	// so the fresh instance loses nothing.
	postInfo := (&post.Post{}).HyfaeModule()
	postInfo.New = func() module.Module { return &post.Post{} }
	modules["post"] = postInfo

	mediaMod := &media.Media{}
	mediaMod.AddSource(media.HTTPSource{})
	mediaInfo := mediaMod.HyfaeModule()
	mediaInfo.New = func() module.Module { return mediaMod }
	modules["media"] = mediaInfo

	eng, err := engine.New(modules,
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
		engine.WithDataDir(dir),
		engine.WithNotifier(storeNotifier{
			pubkey: id.Signer.Pubkey(),
			nots:   store.Notifications(),
		}),
	)
	if err != nil {
		store.Close()
		return nil, fmt.Errorf("demoseed: persona %s: boot engine: %w", name, err)
	}
	return &persona{name: name, id: id, eng: eng, store: store}, nil
}

// close tears the persona down: engine first (Shutdown drains workers
// and in-flight calls), then the store. Before the store closes, the
// mirror plane checkpoints: on the js tier the demo persona's store is
// the OPFS-backed mirrored pair, and the seed worker dies right after
// Seed returns — no pagehide, no idle beat, no shutdown hook would
// ever run — so a close without a checkpoint loses the whole seed (the
// demo account booted empty). A native or in-memory store's mirror is
// nil and the call is a no-op.
func (p *persona) close(ctx context.Context) {
	_ = p.eng.Shutdown(ctx)
	_ = p.store.CheckpointMirror(ctx)
	p.store.Close()
}

// The FFI pump's cold-start stream never runs in this in-memory network, but
// its storage arm is reusable: it parses a signed kind-1 note with
// NoteFromEvent and calls SaveDiscoveryNote for an unfollowed author. Persist
// those exact inputs without a FakeNetwork publish, which would route the
// same notes into every persona's ordinary post subscription instead.
func seedDiscoveryRing(ctx context.Context, demo *persona, cast map[string]*persona) error {
	followed, err := demo.store.Follows().List(ctx, demo.pubkey())
	if err != nil {
		return fmt.Errorf("demoseed: verify discovery strangers: %w", err)
	}
	samples := []struct {
		who     string
		content string
		tags    []string
	}{
		{
			who:     "kit",
			content: "An old compact camera found in a charity shop: every cat photograph is blurry and every street photograph is accidental art.",
			tags:    []string{"photography", "cats"},
		},
		{
			who:     "liv",
			content: "Repair café today: one radio, two lamps, and a kettle saved from the tip. The owner stayed to learn how the kettle switch works.",
			tags:    []string{"repair", "diy"},
		},
		{
			who:     "noa",
			content: "Book club swapped novels on the station platform tonight. I arrived with one battered mystery and left with a poetry collection and three recommendations.",
			tags:    []string{"books", "reading"},
		},
		{
			who:     "jo",
			content: "Finally watched the animated film everyone at rehearsal kept quoting. The background paintings alone deserved the big screen.",
			tags:    []string{"movies", "film"},
		},
		{
			who:     "ren",
			content: "The science museum's simple pendulum room kept us busy for an hour: change one length, watch a completely different pattern appear.",
			tags:    []string{"science", "education"},
		},
		{
			who:     "elm",
			content: "Pickup football in the park welcomed three complete beginners today. Nobody kept score, everyone learned a name, and the rematch is next Saturday.",
			tags:    []string{"sports", "football"},
		},
	}
	for i, sample := range samples {
		author := cast[sample.who]
		if author == nil || author.pubkey() == demo.pubkey() {
			return fmt.Errorf("demoseed: discovery author %q is not a stranger", sample.who)
		}
		for _, follow := range followed {
			if follow == author.pubkey() {
				return fmt.Errorf("demoseed: discovery author %q became a direct follow", sample.who)
			}
		}
		evt := nostr.Event{
			PubKey:    author.pubkey(),
			Kind:      1,
			Content:   sample.content,
			CreatedAt: nostr.Timestamp(time.Now().Add(time.Duration(i) * time.Second).Unix()),
		}
		for _, tag := range sample.tags {
			evt.Tags = append(evt.Tags, nostr.Tag{"t", tag})
		}
		if err := author.id.Signer.Sign(&evt); err != nil {
			return fmt.Errorf("demoseed: sign discovery sample: %w", err)
		}
		note := network.NoteFromEvent(evt)
		if len(note.Raw) == 0 {
			return fmt.Errorf("demoseed: discovery sample has no signed bytes")
		}
		if err := demo.store.Notes().SaveDiscoveryNote(ctx, note); err != nil {
			return fmt.Errorf("demoseed: persist discovery sample: %w", err)
		}
	}
	return nil
}
