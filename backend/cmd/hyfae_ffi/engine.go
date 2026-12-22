package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"golang.org/x/time/rate"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	v3engine "nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	v3calendar "nod3zer0/hyfae-v2/backend/pkg/v3/modules/calendar"
	v3follow "nod3zer0/hyfae-v2/backend/pkg/v3/modules/follow"
	v3identity "nod3zer0/hyfae-v2/backend/pkg/v3/modules/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	v3noticeforward "nod3zer0/hyfae-v2/backend/pkg/v3/modules/noticeforward"
	v3noticetrust "nod3zer0/hyfae-v2/backend/pkg/v3/modules/noticetrust"
	v3post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	v3profile "nod3zer0/hyfae-v2/backend/pkg/v3/modules/profile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	v3rendezvous "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	v3retention "nod3zer0/hyfae-v2/backend/pkg/v3/modules/retention"
	v3sharing "nod3zer0/hyfae-v2/backend/pkg/v3/modules/sharing"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network/repobridge"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"

	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/standard"
)

// This file is transport glue over *v3engine.Engine (ticket 17: the
// module system had never been driven by a real frontend transport
// before). The C ABI is inherently a process singleton, so keeping one
// package-level engine instance here is fine — the singleton is the
// shim, not the core. main.go's cgo exports call only InitEngine/
// EnqueueRequest/ShutdownEngine below and never touch the engine package
// directly, so this file is the only thing that changed to repoint the
// FFI shim from the old engine to pkg/v3/engine. (The package that
// sentence names, backend/pkg/engine, was deleted along with its HTTP
// frontend once the cutover was done; read it as history.)

// EngineRequest/EngineEvent are this shim's own wire envelope — kept
// byte-for-byte identical to the pre-cutover engine's ones (same field
// names/JSON tags) so the transport-level contract with the Dart side is
// unchanged even though the module/operation vocabulary carried inside
// Payload is now pkg/v3's, not the old engine's.
type EngineRequest struct {
	RequestID int             `json:"requestId"`
	Module    string          `json:"module"`
	Operation string          `json:"operation"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

type EngineEvent struct {
	Type      string          `json:"type"`
	Module    string          `json:"module"`
	Operation string          `json:"operation"`
	RequestID int             `json:"requestId"`
	Payload   json.RawMessage `json:"payload"`
}

// lifecycleMu serializes InitEngine/ShutdownEngine and guards every
// package-level field below: the C ABI is a process singleton, but
// nothing stops hy_init/hy_shutdown being invoked more than once (a
// duplicate lifecycle callback from the Dart side, or — as here — a test
// suite running many Init/Shutdown cycles in one process), and every
// field is nilled out once torn down so a second call is a safe no-op
// (Shutdown) or a clean re-init (Init) rather than a double-close panic
// or a silently leaked previous instance.
var lifecycleMu sync.Mutex

// netNoteCacheCapacity bounds the pump's raw-note cache. Persistence owns
// long-term content; the cache only supplies recent Raw bytes to
// serving/backfill, so an unbounded mobile/browser heap is not the price of
// retention.
const netNoteCacheCapacity = 10_000

var (
	eng        *v3engine.Engine
	store      *sqlstore.SQLStore
	netView    *network.NetworkView
	netConn    *network.ConnectionManager
	netFollows *social.FollowGraph
	netNotes   *network.NoteStore
	// netTrustCache memoizes the rehydrated WoT engine behind the
	// trust oracle, the notice-trust reader and the ack gate (the
	// funnel-crawl fix; see wotTrustEngineCache). Set at
	// newNetworkPublisher alongside netView, read-only afterwards.
	netTrustCache *wotTrustEngineCache
	netQueue      *network.DeliveryQueue
	netBackfill   *network.Backfill
	// netSinkPace is the background ingest pacer (startBackfill's sink
	// Pace) captured as a package var so the resource policy can
	// re-pace it at runtime — a posture change lands on the limiter's
	// SetLimit instead of a sink rebuild. Nil before the first
	// startBackfill and after shutdown; written once per init cycle.
	netSinkPace *rate.Limiter
	// ingestByteMeter is the resource policy's incoming-bytes charge,
	// read by the pump's delivery loop. Set by initResourcePolicy's
	// meter wiring; nil (no policy, no cap) skips charging.
	ingestByteMeter func(int64)
	// netSubPtr is the live read subscription, swapped in by
	// startBackfill's dial goroutine and swapped out by shutdown. Atomic:
	// the healer's RebalanceReads closure reads it from a listener
	// goroutine that must not take lifecycleMu — shutdown holds that lock
	// across netHealer.Stop(), which waits for exactly that goroutine.
	netSubPtr   atomic.Pointer[network.Subscriber]
	netFul      *network.Fulfiller
	netHealer   *network.Healer
	convergence *network.Convergence
	// netFailover is this init cycle's failover service
	// (relays-as-trackers ticket 03): the dial-result watcher, the
	// candidate prober and the set_profile op's target. Nil before the
	// relay-robustness start runs and after shutdown.
	netFailover *network.Failover
	// netFailoverPtr is netFailover's atomic mirror for the readers that
	// must not take lifecycleMu — the rendezvous publish goroutine's
	// automatic-relay closure fires from listener goroutines that can
	// outlive shutdown. Set alongside netFailover, nil'd with it.
	netFailoverPtr atomic.Pointer[network.Failover]
	// netServeQueue is this init cycle's fair serving queue
	// (relays-as-trackers ticket 06): the set_serve_capacity op's target.
	// Nil when the serving gate is off — the queue only exists wrapped
	// around a gate.
	netServeQueue *network.ServeQueue
	// netSharing is the preconfigured resource-aware policy shared by relay
	// and WebRTC serving. The same instance is registered as the sharing module.
	netSharing *v3sharing.Sharing
	// netState is this init cycle's coordination recorder and snapshot
	// source (relays-as-trackers ticket 08): the fulfiller, the backfill and
	// the rendezvous module report into it, and net.state reads it. Nil
	// before the network publisher is built and after shutdown, which the
	// op answers as an empty snapshot rather than an error.
	netState    *network.NetState
	reqQueue    chan *requestState
	done        chan struct{}
	netPumpDone chan struct{}
	// selfPubkey is this init cycle's identity pubkey, for callers that
	// run outside InitEngine's own scope (replanNetPump building the
	// follow-scoped posts sub) but still inside the cycle.
	selfPubkey string
	// currentAccountPtr is this init cycle's opened account: the identity
	// every module signs with, plus the recovery phrase the identity
	// module reveals on request and re-seals on a password change
	// (user-testing ticket 05). It is the decrypted half of the key, so it
	// exists exactly as long as the engine that needs it — shutdownLocked
	// drops it, which is what makes "log out" more than a flag: the
	// phrase, and with it the ability to sign, stops being reachable in
	// this process. WRITES happen under lifecycleMu (InitEngine,
	// forgetAccount) or via CAS (recordSealedKey); READS are lock-free —
	// module operations (identity.reveal, identity.changePassword, the
	// custody seams) read it from request threads that must not take
	// lifecycleMu, because shutdown holds that lock across eng.Shutdown,
	// the drain that waits for exactly those handlers: taking it there
	// deadlocked shutdown.
	currentAccountPtr atomic.Pointer[accountAnswer]
	// netPumpMarks is this cycle's pump cursors: where each watermarked
	// stream last read to, shared by every stand of the cycle's pump
	// (the first one and each replan) so a replan resumes where the
	// subscription it replaces left off. Built once per InitEngine, not
	// once per stand: rebuilt per stand, the in-memory half would reset
	// at exactly the moment it is needed.
	netPumpMarks *pumpWatermarkSet
	// netServeRead (ticket 12) is this cycle's serve-read gate: the
	// closure the pump's serve-read leg reads fresh at every replan —
	// the NIP-65 inbox relay IDs self's own list names, nil when the
	// noticeforward module has no forwarder (the leg's emptiness gate:
	// an empty inbox keeps the leg off the day-zero fallback). Read
	// under lifecycleMu like the other snapshot fields, nil'd at
	// shutdown with them.
	netServeRead func() []string
	// netObserveServeRead (the admission fix's pipeline boundary): the
	// noticeforward's pre-dispatch observation, captured at InitEngine
	// and niled at teardown with the rest of the cycle's handles. The
	// replan's standPump call reads the package var because
	// noticeforwardMod is local to InitEngine.
	netObserveServeRead func(string)
	// netRetentionTags is the tag plane's maintenance-turn roster (the
	// pinned tags), captured at InitEngine like the other cycle handles
	// and niled at teardown with them. The replan's standPump call reads
	// the package var because the retention module is local to InitEngine.
	netRetentionTags func() []string
	// pumpForgetNote is the local-loss recovery seam (the relay-amnesia
	// scenario's app-side debt): a row deletion must clear the pump's
	// seen-dedup entry with it — a dedup entry that outlives its row
	// makes re-fetching the deleted note impossible by construction.
	// startEventPump sets it (its closure owns the seen map); teardown
	// nils it with the cycle's handles. pumpForgetMu guards the function
	// value independently of pumpMu: shutdown holds pumpMu while waiting
	// for startEventPump to return, so that goroutine taking pumpMu to
	// install the callback would deadlock its own teardown. Readers copy
	// the function under the read lock and invoke it after unlocking; a
	// copied closure remains valid even after its cycle is forgotten.
	pumpForgetNote func(string)
	pumpForgetMu   sync.RWMutex
	// netSurface is this cycle's surface-legs manager: the screen-scoped
	// REQs (the tag slice, the profile archive, the post's context) whose
	// lifetime is the screen's, delivered through the pump's per-note
	// body. Niled at teardown with the rest of the cycle's handles.
	netSurface *network.SurfaceLegs
	// netSurfaceOriginsFor resolves a referenced note's provenance for
	// the surface legs' relay hints - the pump owns the store, and the
	// origins are the pump's own deliveries' rows.
	netSurfaceOriginsFor func(string) ([]string, error)
	// netSurfaceDeliverFor builds one leg's delivery closure: the leg's
	// own watermark cursor (persisted per surface id, so a re-opened
	// screen resumes where it left off) wrapped around the pump's shared
	// per-note body.
	netSurfaceDeliverFor func(id string) func(network.Note)
	// stopNetPump cancels the ingestion subscription started by this
	// init cycle's startEventPump. It is the only way the pump's Notes
	// channel ever closes — the pump's own deferred sub.Cancel runs only
	// after the range over Notes ends — so shutdown must call this
	// BEFORE waiting on netPumpDone, or it deadlocks on a live pump.
	stopNetPump func()
)

// relayHost is the sibling pseudo-module the relay and rendezvous modules
// resolve during Provision. It is not a real module — no operations, only
// the host handles those modules need that the module.Context contract
// does not carry. Registered under `relay.HostID` ("relayhost").
type relayHost struct{}

func (relayHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return relayHost{} }}
}

// View/Conn/Follows/Queue always read the package-level pointers, which
// newNetworkPublisher assigns fresh on every InitEngine call. Provisioning
// happens after that assignment (engine.New runs after newNetworkPublisher
// in InitEngine), so the modules see this init cycle's handles, never a
// stale pair from a previous Init.
func (relayHost) View() *network.NetworkView       { return netView }
func (relayHost) Conn() *network.ConnectionManager { return netConn }
func (relayHost) Follows() *social.FollowGraph     { return netFollows }
func (relayHost) Queue() *network.DeliveryQueue    { return netQueue }

// Backfill satisfies each module's own narrow backfillHost interface
// (relays-as-trackers ticket 21 — comment/post's own private widenings
// of relay.Host, the same opt-in pattern post.go's followsHost already
// uses), exposing the on-demand two-phase want-list path
// (RequestProfile/RequestReplies) without adding a method to relay.Host
// itself, which every test fake would then need to grow for free.
func (relayHost) Backfill() *network.Backfill { return netBackfill }

// SearchWants satisfies the search module's own searchWantHost widening
// (the standing-queries read's narrow seam): the want-ledger accessor
// the search module's search.standingQueries op reads. Without it the
// assertion at the search module's Provision fails, the seam stays nil,
// and the op answers an empty list while net.state still lists the very
// same wants — the owner's "every row errors: handle not standing".
func (relayHost) SearchWants() []network.SearchWantReadout {
	return netBackfill.SearchWants()
}

// Failover satisfies the relay module's own failoverHost widening
// (relays-as-trackers ticket 03): the set_profile op's write target, the
// same opt-in pattern Backfill above uses — a host without the service
// keeps relay.Host at four methods, and the op answers its documented
// error.
func (relayHost) Failover() *network.Failover { return netFailover }

// ServeQueue satisfies the same widening's second handle
// (relays-as-trackers ticket 06): the set_serve_capacity op's write
// target, the fair serving queue whose capacity the user's budget sets
// live.
func (relayHost) ServeQueue() *network.ServeQueue { return netServeQueue }

// ForgetIngestDedup satisfies the post module's noteForgetHost
// widening (the local-loss recovery seam, the relay-amnesia scenario's
// app-side debt): a row deletion must clear the delivery-side dedup
// entries with it — the pump's seen map and the netNotes delivery
// cache — or a replay of the deleted note is skipped forever and
// re-fetching the deleted note is impossible by construction. The
// pump's half is pumpForgetNote (startEventPump owns the seen map);
// the cache's half is a direct delete. Both are best-effort: a nil
// pump seam (the pump not stood) leaves only the cache entry, which
// the next pump replay re-ingests anyway.
func (relayHost) ForgetIngestDedup(eventID string) {
	if eventID == "" {
		return
	}
	pumpForgetMu.RLock()
	forget := pumpForgetNote
	pumpForgetMu.RUnlock()
	if forget != nil {
		forget(eventID)
	}
	if netNotes != nil {
		netNotes.Delete(eventID)
	}
}

// ResolvePost satisfies the noticestrust module's own resolverHost
// widening (post-notice forwarding ticket 02): the resolve half of the
// hash-existence audit. Three-valued by the seam's contract, and the
// three values are what make the penalty fair:
//
//   - local store hit → (note, true, nil): resolved; the signer check is
//     the verdict's input.
//   - local miss → a bounded historical query against the author's
//     outbox relays (the same relay-first read the relay-list fetch
//     uses). An answered-but-empty ask is definitive absence — the only
//     shape that can ever become a penalty, and only after the TTL. The
//     ask also kicks the on-demand fetch either way, so acting on the
//     notice still gets the reader the post.
//   - query error → inconclusive: an unreachable relay must not read as
//     a lie, so the error return is the seam's "never evidence" shape.
//
// The query is bounded by the connection layer's own request timeout.
// A notice matching a current person/tag/thread subscription resolves
// immediately, single-flighted per post ID; independent random audit
// sampling still covers notices that did not match a subscription. Every
// admission uses the pump's signed-event path and found means store-read,
// so resolver expenditure cannot create notifications to unread content.
func (relayHost) ResolvePost(ctx context.Context, author, postID string) (network.Note, bool, error) {
	if store == nil {
		return network.Note{}, false, fmt.Errorf("relayhost: no store configured")
	}
	note, err := store.Notes().Get(ctx, postID)
	if err == nil {
		return note, true, nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return network.Note{}, false, err
	}
	// Local miss: ask the network before concluding anything, and kick the
	// on-demand fetch regardless of the answer. found=true below is a
	// store-read contract, not merely raw bytes returned by a relay.
	if netBackfill != nil {
		netBackfill.RequestByID(postID)
	}
	if netConn == nil {
		return network.Note{}, false, err // no transport: inconclusive
	}
	results, qerr := netConn.Query(network.Filter{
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
	for _, n := range results {
		if n.ID != postID || n.Author.Node.Pubkey != author || len(n.Raw) == 0 {
			continue
		}
		discoverySink{store: store}.recordOrigins(n)
		if netNotes != nil {
			netNotes.Put(network.WithThreadRefs(n))
		}
		var evt nostr.Event
		if err := json.Unmarshal(n.Raw, &evt); err != nil || eng == nil {
			continue
		}
		// Same pipeline boundary and signature/admission path as pump
		// ingestion. The notification is not allowed to race a raw
		// network answer that ordinary module ingest never accepted.
		if netObserveServeRead != nil && (evt.Kind == network.KindTextNote || evt.Kind == network.KindComment) {
			netObserveServeRead(evt.PubKey)
		}
		if !eng.DeliverWireEvent(&evt) {
			continue
		}
		held, err := store.Notes().Get(ctx, postID)
		if err == nil {
			return held, true, nil
		}
		if !errors.Is(err, repository.ErrNotFound) {
			return network.Note{}, false, err
		}
	}
	// A relay returning bytes is different from proving absence. If none
	// could pass wire verification and ordinary ingestion, this attempt
	// is inconclusive and a later pump/audit retry can still succeed.
	return network.Note{}, false, fmt.Errorf("relayhost: post %s was returned but not ingested", postID)
}

var _ interface {
	ResolvePost(ctx context.Context, author, postID string) (network.Note, bool, error)
} = relayHost{}

var _ interface {
	View() *network.NetworkView
	Conn() *network.ConnectionManager
	Follows() *social.FollowGraph
	Queue() *network.DeliveryQueue
} = relayHost{}

// eventSink delivers serialized events. In production main.go sets this to the
// CGo callback path; tests replace it with a channel-based collector.
var eventSink func([]byte)

// postKind is the wire kind the post module publishes (kind:1). The
// pump treats it specially — the one kind scoped to followed authors
// on the wire (see startEventPump's doc comment) — and the FFI root
// names it here rather than importing the post module just for a
// constant the module manifest already guarantees is in SubscriptionFilters.
const postKind = 1

// discoveryRingSize is the bounded cold-start sample's budget
// (implicit-endorsement spec Q20: ~150 newest posts): the discovery
// sub's ring trim keeps this many stranger kind:1 posts, oldest
// dropped, no protection rules.
const discoveryRingSize = 150

// defaultMediaCacheBudget is the unpinned media cache's byte ceiling
// this composition root wires (2 GiB): enough that a day of feed
// browsing keeps its attachments warm, bounded enough that a month of
// it cannot eat the disk. Pinned blobs (user puts, explicit pins) are
// never subject to it; an explicit mediaCacheBudgetMB in the engine
// config overrides it (negative = unbounded, the disk-class tier's
// choice).
const defaultMediaCacheBudget int64 = 2 * 1024 * 1024 * 1024

// browserMediaCacheBudget is the wasm tier's default. Its cache lives in the
// wasm heap, not in a filesystem-backed store, so the native disk ceiling
// reads as "unbounded" to a browser tab; a fraction of it is already several
// sessions' worth of attachment previews.
const browserMediaCacheBudget int64 = 256 * 1024 * 1024

func mediaCacheBudget() int64 {
	if runtime.GOOS == "js" {
		return browserMediaCacheBudget
	}
	return defaultMediaCacheBudget
}

// Wire kinds that ride the follow-scoped authors sub alongside postKind
// (implicit-endorsement spec Q10): a NIP-18 repost (kind:6) and a NIP-25
// reaction (kind:7) are endorsement signals we only ever derive from
// graph members, so they belong on the author-scoped REQ, never the
// global one. Kept here for the same reason as postKind: the pump's
// kind split is transport policy, not module vocabulary.
const (
	KindRepost   = 6
	KindReaction = 7
)

// peerDialer is injectable so tests never make real outbound network
// connections: newNetworkPublisher registers whatever this returns as
// the relay dialer, and Convergence's own initial reconciliation pass
// dials real relays (network.DefaultBootstrapRelays) the moment it
// starts. Defaults to the real network.WSSDialer; test code in this
// package overrides it before calling InitEngine.
var peerDialer func() network.Dialer = func() network.Dialer { return &network.WSSDialer{} }

// SetDialerByteMeter installs the resource policy's outgoing-bytes meter
// on the dialer the seam provides: a WSS dialer gets its ByteMeter field
// set; any other dialer (the tests' noop, a future transport) charges
// nothing — a dialer that never touches the wire has no spend to count.
// Constructing a fresh WSSDialer here instead of wrapping the seam's
// answer bypassed the test suite's noopDialer override and made every
// FFI test dial real hosts; the seam is the one source of the dialer,
// and this setter edits it in place.
func SetDialerByteMeter(meter func(int64)) {
	if d, ok := peerDialer().(*network.WSSDialer); ok {
		d.ByteMeter = meter
	}
}

// InitEngine builds the live engine from a JSON config. It reports failure
// instead of exiting: this package is compiled into a `c-shared` library that a
// live Flutter isolate has already loaded, so a log.Fatalf here used to take the
// whole app down — no screen, no message, just a window that closes. Callers on
// the C ABI surface the error as a nonzero hy_init plus hy_last_error_json; the
// batch tools (hyfsim) are free to treat a returned error as fatal, which is the
// right answer for a run.
//
// A failure leaves no half-built engine behind: the three stages it can fail at
// (identity, store, engine construction) are exactly the ones where continuing
// would mean dereferencing a nil store or a nil engine further down.
func InitEngine(configJSON string) error {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()

	// Cleared before anything can fail, so hy_last_error_json never reports a
	// stale failure — or a stale reason for one — after a successful re-init.
	lastInitErr = nil
	lastInitStage = ""
	lastInitReason = ""

	if eng != nil {
		// A second hy_init before hy_shutdown must not silently orphan
		// the previous engine's store handle, network connections, and
		// goroutines — tear it down first.
		shutdownLocked()
	}

	var config engineConfigSpec
	if err := json.Unmarshal([]byte(configJSON), &config); err != nil {
		return initFailed("config", err)
	}

	// The verbose switch is applied here, unconditionally, on every boot: the
	// config's zero value is off, so a boot that did not ask is a boot that
	// turns it back off after one that did. Which build answers is decided by
	// the file the compiler picked (log_sink.go versus log_sink_debug.go), not
	// by a value in here.
	applyVerboseLoggingConfig(config.VerboseLogging)

	var err error
	var id *identity.Identity
	if config.Anonymous {
		id, err = identity.Generate()
		// Even a host that supplied an account DSN cannot turn an anonymous
		// boot into an account database. The session store is always volatile.
		config.DbDsn = ":memory:"
		currentAccountPtr.Store(nil)
	} else {
		account, accountErr := accountFor(config)
		err = accountErr
		if err == nil {
			currentAccountPtr.Store(&account)
			id = account.Identity
		}
	}
	if err != nil {
		// Named "identity" because it calls for a different user action than
		// the store failure below: this one is a key that cannot be read or
		// generated, and the answer is account recovery, not freeing disk.
		// InitFailure.Reason carries the half the lock screen branches on
		// (locked, wrong passphrase, no account, a legacy plaintext key).
		return initFailed("identity", err)
	}
	if config.Anonymous && config.Availability != nil {
		return initFailed("config", fmt.Errorf("hyfae: anonymous and availability modes are mutually exclusive"))
	}
	if config.Availability != nil {
		if err := verifyAvailability(config.Availability, id.Signer.Pubkey()); err != nil {
			return initFailed("identity", err)
		}
		availabilitySession = true
		availabilityFamily = config.Availability.Family
		config.DisabledModules = append(config.DisabledModules, "dm", "rating", "moderation", "notification")
	}
	// The opened account, when this is an identified boot, stays available for
	// the identity module's custody ops. Anonymous boots leave that handle nil.
	anonymousSession = config.Anonymous
	selfPubkey = id.Signer.Pubkey()

	dbDsn := config.DbDsn
	if dbDsn == "" {
		// Per account, not per device (multi-account ticket 02, design 01
		// decision: the node DB is written *by an identity* - trust opinions,
		// read state - so it lives in that identity's slot directory, and the
		// directory's existence is owed by the account open above: a create's
		// Persist made it, an unlock found it already there. Computed here and
		// not before, because the account's pubkey is only knowable after the
		// envelope opens.
		dbDsn = filepath.Join(config.DataDir, slotKey(id.Signer.Pubkey()), "hyfae_v3.db")
	}
	// Go's os.TempDir() on Android falls back to /data/local/tmp, which
	// the app's own UID cannot write — every blobfile temp (media put
	// staging, the webrtc fetcher's received bytes) died there with
	// "permission denied" and android media never worked in the app at
	// all (live 2026-11-23: the transfer completed and the write failed).
	// The engine's data dir is the one directory the host guaranteed, so
	// the blobfile temps live under it. The env-var route was tried
	// first and leaked across the process's other temp users.
	if config.DataDir != "" {
		blobfile.SetTempBase(filepath.Join(config.DataDir, "tmp"))
	}
	s, err := sqlstore.NewStore(dbDsn,
		// The blocked-tag gate's own-content exception (wayfinder
		// ticket 03): the local user's own posts survive their own
		// tag-block verdicts, keyed on the same identity the engine
		// signs with.
		sqlstore.WithLocalPubkey(id.Signer.Pubkey()),
		// The mirror's foreground stand-down (the name-save freeze
		// fix): the js tier's checkpoint copy holds the store's single
		// connection for its whole duration; consulting the same
		// foreground counter the ingest loops yield on lets the copy
		// wait out a UI op instead of sitting on the connection
		// across that op's whole retry budget. The counter is
		// incremented by handleRequest for every UI→engine call.
		sqlstore.WithForegroundWaitGate(func() bool {
			return foregroundOps.Load() > 0
		}, func() time.Time {
			end, _ := lastForegroundOpEnd.Load().(time.Time)
			return end
		}),
	)
	if err != nil {
		// A node that never came up has no business holding an open key.
		forgetAccount()
		return initFailed("store", err)
	}
	store = s
	// The mirror's idle beat (the narrow-pipe fix): js-only, a no-op
	// natively. Checkpoints the in-memory live database into the OPFS
	// snapshot every mirrorBeatInterval so a crash's loss window stays
	// seconds-scale.
	startMirrorBeat()

	// Carry the pre-v3 libp2p plane (identity, peers, routes, settings)
	// forward from the legacy hyfae.db on first boot (v2-retirement
	// ticket 03). Build-tagged: a no-op on js, where the legacy file
	// could only live in OPFS and os.Stat cannot reach it.
	if !config.Anonymous {
		migrateLegacyP2P(s, config.DataDir)
	}

	// The in-memory note cache the backfill lands fetched notes in; built
	// before newNetworkPublisher so startBackfill (called below, once the
	// store it bridges is live) sees it.
	netNotes = network.NewNoteStore(netNoteCacheCapacity)

	publisher := newNetworkPublisher(id.Signer.Pubkey(), s)

	// Post-notice forwarding (ticket 05): a pre-made noticeforward module
	// instance, the relay/follow/retention pattern, so the composition
	// root can wire the Subscriber's want-observation seam to it here —
	// before engine.New runs its Provision, which is when the module
	// builds the forwarder the seam will delegate to. The module is the
	// indirection on purpose: it survives an engine-side re-Provision,
	// which a captured forwarder pointer would not.
	noticeforwardMod := &v3noticeforward.Module{}

	// Ticket 12: the noticetrust module gets the same pre-made-instance
	// treatment, so this root can wire the delivery-recorder seam (the
	// viewer-local claimant ordering's In-counter) after engine.New —
	// a captured seam on a manifest-built instance would be wiped by the
	// re-Provision an identity restore runs.
	noticeTrustMod := &v3noticetrust.NoticeTrust{}

	// The resource policy (data saver): load the persisted policy and
	// usage, arm the meter, and wire the gates. BEFORE startBackfill so
	// the sweep's first tick reads an armed gate; the policy apply
	// closure is nil-tolerant (it no-ops for components that don't
	// exist yet), and the second apply after the components stand is
	// what actually lands the gates.
	initResourcePolicy(store.Settings())

	// Resource-aware sharing exists before the fulfiller and WebRTC leg start.
	// The same preconfigured instance later provisions as the sharing module.
	if !slices.Contains(config.DisabledModules, "sharing") {
		netSharing = &v3sharing.Sharing{}
		netSharing.Configure(store.Settings(), id.Signer.Pubkey())
		netSharing.SetAvailability(availabilityList)
	}

	// Historical fetch: gaps detected over the merged repo+cache source,
	// requests published through the delivery queue, as this node's identity.
	netBackfill = startBackfill(
		social.Contact{Node: social.NewNode(id.Signer.Pubkey(), "")},
		store,
		id.Signer,
		config,
		noticeforwardMod,
	)

	// On-demand request completion notifications (relays-as-trackers
	// ticket 21): a profile/replies ask fired from a user action
	// notifies the asker once content actually lands, so they can return
	// to a screen they may have navigated away from. A second
	// sinkNotifier value is cheap (it is stateless besides these two
	// fields) and reuses the exact persistence/dedup/live-push path the
	// module-originated notifications in WithNotifier below get —
	// constructed here rather than threaded in because these two
	// callbacks fire from Backfill's own goroutines/sweep, outside any
	// module's ctx.Notify.
	requestReadyNotifier := sinkNotifier{localPubkey: id.Signer.Pubkey(), store: store.Notifications()}
	netBackfill.SetProfileReadyNotifier(func(pubkey string, requestedAt time.Time) {
		_ = requestReadyNotifier.Notify(context.Background(), module.Notification{
			Module: "network",
			Type:   "content.requestReady",
			For:    id.Signer.Pubkey(),
			// requestedAt rides the payload specifically so the dedup
			// hash (module+type+payload bytes, sinkNotifier's own rule)
			// never collides two different asks for the same pubkey —
			// this notification is request-scoped, not content-keyed
			// like wiki.revised's author+dTag shape.
			Payload: map[string]any{"kind": "profile", "target": pubkey, "requestedAt": requestedAt},
		})
	})
	netBackfill.SetShelfReadyNotifierWithScope(func(queryID, author, tag string, requestedAt time.Time) {
		_ = requestReadyNotifier.Notify(context.Background(), module.Notification{
			Module: "network",
			Type:   "content.requestReady",
			For:    id.Signer.Pubkey(),
			Payload: map[string]any{
				"kind": "shelf", "target": author, "tag": tag,
				"queryId": queryID, "requestedAt": requestedAt,
			},
		})
	})
	netBackfill.SetRepliesReadyNotifierWithQuery(func(queryID, parentID string, requestedAt time.Time) {
		_ = requestReadyNotifier.Notify(context.Background(), module.Notification{
			Module:  "network",
			Type:    "content.requestReady",
			For:     id.Signer.Pubkey(),
			Payload: map[string]any{"kind": "replies", "target": parentID, "queryId": queryID, "requestedAt": requestedAt},
		})
	})
	// The standing search want's first answer (the search-answer
	// notification, 2026-12-09): a peer's FIRST Have against one of the
	// user's standing search wants rings the bell — the row moved from
	// "nobody is answering" to "someone is answering", which is the
	// moment the reader wants to know about. The handle keys the
	// standing-requests row, the query text renders in the title, the
	// responder pubkey is the evidence the row shows. Request-scoped
	// payload (handle + responder), so the dedup hash never collides
	// two different wants or two different responders.
	netBackfill.SetSearchWantAnsweredNotifier(func(handle, query, pubkey string) {
		_ = requestReadyNotifier.Notify(context.Background(), module.Notification{
			Module: "network",
			Type:   "search.wantAnswered",
			For:    id.Signer.Pubkey(),
			Payload: map[string]any{
				"handle": handle,
				"query":  query,
				"peer":   pubkey,
			},
		})
	})

	if config.DisableBootstrapRelays {
		for _, seed := range network.DefaultBootstrapRelays {
			_ = store.Relay().SetDisabled(context.Background(), seed.ID, true)
		}
	}

	// The relay module resolves its NetworkView/ConnectionManager from a
	// sibling module registered under "relayhost" — see relayHost above.
	// Registering it replaces (not adds to) the standard manifest's entry:
	// module.Registered()'s map is keyed by ID and the per-instance host
	// below is what holds the live pointers for this Init cycle.
	modules := module.Registered()
	// Focus mode (the focus-mode spec's kill-switch): a disabled
	// module is ABSENT, not disabled — its ops answer "unknown
	// module", its subscriptions never stand, and the frontend hides
	// its entry points via the registry introspection the engine
	// reports. The wiki and fact-check (community) modules are the
	// owner's focus experiment: proving the microblog flow stands
	// alone while keeping the module code shippable (the modularity
	// claim made visible). Default empty = every module stands.
	for _, id := range config.DisabledModules {
		delete(modules, id)
	}
	// Owner 2026-11-15: wiki and fact checks are no longer supported,
	// independently of focus mode. (Their modules are deleted outright
	// since the 2026-12-02 cutover; the wiki tables and their repository
	// reader stay so existing records remain on disk, unread.)
	modules["relayhost"] = relayHost{}.HyfaeModule()
	// Tag-suggestion host (tag-suggestion ticket 01/02): always
	// registered now — Embed lazily loads the disk artifact when one
	// exists (native tier), and the storeModel op is the browser
	// tier's delivery path for bytes this process cannot fetch
	// itself (its "/opfs" DataDir is nominal). The ID literal is the
	// post module's suggestHostID — documented there.
	modules["suggesthost"] = newSuggestHost(config.DataDir).HyfaeModule()
	// The coordination snapshot's read side (ticket 08): a host module
	// because the figures it reports belong to three owners, not one.
	modules["net"] = netStateHost{}.HyfaeModule()
	if netSharing != nil {
		sharingInfo := netSharing.HyfaeModule()
		sharingInfo.New = func() module.Module { return netSharing }
		modules["sharing"] = sharingInfo
	}

	// The identity module gets a custody handle (user-testing ticket 05): a
	// pre-made instance so this root can attach the opened account's key half
	// before the engine is built, the same override-the-manifest pattern the
	// relay, follow and media modules below use for their own host handles.
	// Nothing else about the module changes — whoami still answers from
	// module.Context's Signer, per ADR 0027 — and an instance built from the
	// plain registry instead (hyfsim's scripted personas, a unit test) keeps an
	// identity while answering state with custody "unavailable" and refusing
	// reveal, which is the honest answer about a key nobody sealed.
	identityMod := &v3identity.Identity{}
	identityMod.AttachCustody(accountCustody{dataDir: config.DataDir})
	identityMod.SetAnonymous(config.Anonymous)
	identityInfo := identityMod.HyfaeModule()
	identityInfo.New = func() module.Module { return identityMod }
	modules["identity"] = identityInfo

	// The pump replan hook (ticket 35): a pre-made relay module instance
	// so this composition root can register an OnPinsChanged listener
	// before the engine is built — the media module's pattern of
	// overriding the manifest entry with a configured instance, applied
	// to wiring the pump's re-establishment instead of a source chain.
	// The listener body reads the module-level vars; it only ever fires
	// while this Init cycle is live (shutdownLocked nils stopNetPump, and
	// replanNetPump is a no-op when that is already nil-safe-see its own
	// guard), so a torn-down cycle cannot resurrect its pump.
	relayMod := &relay.Relay{}
	relayInfo := relayMod.HyfaeModule()
	relayInfo.New = func() module.Module { return relayMod }
	modules["relay"] = relayInfo

	// The pre-made post module instance (the same pre-made pattern
	// relay/follow/retention carry): the interests-changed hook below
	// drives the module's BackfillTagHistory for newly pinned tags —
	// the subscription-time history pull (the owner's 2026-12-10
	// decision) — and the hook needs the module's handle, not a fresh
	// New() the registry would build.
	postMod := &v3post.Post{}
	postInfo := postMod.HyfaeModule()
	postInfo.New = func() module.Module { return postMod }
	modules["post"] = postInfo
	// The staleness widen's background task (the priority doctrine):
	// reads never network — they enqueue stale sets, one worker widens
	// them on its own cadence (bounded fetches, save bursts yielding to
	// foreground ops) and fires the throttled post.ingested signal on
	// completion so the feed's quiet re-read fills the screen.
	postMod.QueuedWiden = &v3post.QueuedWidenState{
		Pending:  make(map[string][]v3post.WidenJob),
		Inflight: make(map[string]bool),
		LastDone: make(map[string]time.Time),
	}
	// The backfill's pacing hook (the 21:31 storm fix): the tag-history
	// backfill runs on its own goroutine — never inside a foreground op
	// — so its save loop can safely yield while a foreground op runs
	// (a foreground op's own count is what killed the foreground
	// variant). Wired here at init, before any request is served.
	v3post.ForegroundYield = maybeYieldForForeground

	// Network-pooling ticket 11's consumer: a pre-made retention module
	// instance so this root can register an OnInterestsChanged listener
	// — the tags-scoped REQ reads the subscribed-tag set at replan time,
	// so a tag follow/unfollow re-plans the pump (the relayMod and
	// followMod pattern, applied to the feed's other delivery scope).
	retentionMod := &v3retention.Retention{}
	retentionInfo := retentionMod.HyfaeModule()
	retentionInfo.New = func() module.Module { return retentionMod }
	modules["retention"] = retentionInfo
	// The replan goroutines the retention ops spawn (interest.set,
	// subscription.set/remove) wait for the foreground op stream to
	// quiet down before they take the single connection — the same
	// foreground-first discipline the pool drain and the mirror
	// checkpoint follow. Without it the ungated replan of join N is
	// the reason join N+1's write burns its ladder (the 00:52 log).
	retentionMod.SetBackgroundGate(func() bool {
		if foregroundOps.Load() > 0 {
			return true
		}
		last, _ := lastForegroundOpEnd.Load().(time.Time)
		return !last.IsZero() && time.Since(last) < poolForegroundQuietWindow
	})

	// The follow module gets the same pre-made-instance treatment, for
	// the pump's follow hook: OnFollowsChanged re-scopes the standing
	// posts subscription the moment a follow lands or dies (the same
	// contract relayMod's OnPinsChanged gives a landing pin), so a
	// freshly-followed author's posts arrive this session, not after
	// the next restart.
	followMod := &v3follow.Follow{}
	followInfo := followMod.HyfaeModule()
	followInfo.New = func() module.Module { return followMod }
	modules["follow"] = followInfo

	// Profile and rendezvous get the same pre-made-instance treatment as
	// relay/follow above, for the relay-robustness state hook: re-seeding
	// a wiped relay re-pushes the current state events (profile kind-0,
	// follow list kind-3, watermark kind-30006), and those builders live
	// on the module instances this cycle runs — the redelivery hook below
	// closes over these exact instances, so it always reads the cycle's
	// live modules, never a manifest-fresh copy.
	profileMod := &v3profile.Profile{}
	// The slot-record cache (multi-account ticket 02): every time this engine
	// learns self's name or avatar - set by the reader, or fetched over ingest
	// - the open account's slot record learns it too, so the locked picker can
	// show it next boot. The registry default (no hook) stays the answer for
	// engines with no account store to cache into (hyfsim, unit tests).
	profileMod.AttachSelfProfileCache(func(name, avatarURL string) {
		cacheSlotProfile(config.DataDir, id.Signer.Pubkey(), name, avatarURL)
	})
	profileInfo := profileMod.HyfaeModule()
	profileInfo.New = func() module.Module { return profileMod }
	modules["profile"] = profileInfo

	rendezvousMod := &v3rendezvous.Rendezvous{}
	if availabilityList != nil {
		rendezvousMod.SetResourceBinder(func(note network.Note) (network.Note, error) {
			return availabilityResourceBinder(id.Signer, note)
		})
	}
	rendezvousInfo := rendezvousMod.HyfaeModule()
	rendezvousInfo.New = func() module.Module { return rendezvousMod }
	modules["rendezvous"] = rendezvousInfo
	// Install the recorder before engine.New starts the rendezvous worker;
	// the boot relay-list edition must not publish before it is counted.
	wireCoordinationTelemetry(rendezvousMod, netState, store)

	// Post-notice forwarding (ticket 05): the pre-made module instance
	// whose forwarder the want-observation seam above already points at.
	// Same override pattern as rendezvous — the registry entry's New
	// hands back this cycle's instance, so the engine's Provision fills
	// the exact object the composition root holds.
	noticeforwardInfo := noticeforwardMod.HyfaeModule()
	noticeforwardInfo.New = func() module.Module { return noticeforwardMod }
	modules["noticeforward"] = noticeforwardInfo

	// Ticket 12: the pre-made noticetrust instance rides the same
	// override pattern — the delivery-recorder seam below wires this
	// exact object.
	noticeTrustInfo := noticeTrustMod.HyfaeModule()
	noticeTrustInfo.New = func() module.Module { return noticeTrustMod }
	modules["noticetrust"] = noticeTrustInfo

	// Media source priority is a composition decision, not a module-internal
	// default: locally held bytes, then relay-signaled WebRTC, then HTTP.
	// The engine supplies the WebRTC fetch and candidate-discovery closures
	// after its managers are installed; the source itself remains a stable
	// module dependency across those configuration changes.
	mediaMod := &media.Media{}
	// WebRTC is attempted before HTTP when enabled; every decline falls
	// through to the HTTP source while the file hash remains authoritative.
	webrtcOn := webrtcTierEnabled(config)
	webrtcSource := &media.WebRTCSource{}
	if webrtcOn {
		mediaMod.AddSource(webrtcSource)
	}
	mediaMod.AddSource(media.HTTPSource{AllowPrivate: config.MediaHTTPAllowPrivate})
	// The write fan-out's HTTP leg (media-webrtc tickets 06/07): a
	// configured BUD-02 mirror receives composer-created attachments and
	// the resulting URL rides media.put's response into the post's
	// imeta — the plain-Nostr-compatibility path. The mirror resolves
	// reader-configured first (the transport.set persisted override),
	// then the module's built-in default; an explicitly configured
	// server wins. "off" (config or the persisted override) means
	// P2P-only: no mirror, no upload attempt.
	if config.BlossomServer == media.BlossomOff {
		// P2P-only: no mirror, no upload attempt.
	} else if config.BlossomServer != "" {
		mediaMod.SetBlossomServer(config.BlossomServer)
	} else if store != nil {
		if v, err := store.Settings().Get(context.Background(), "media.blossomServer"); err == nil && strings.TrimSpace(v) != "" {
			if trimmed := strings.TrimSpace(v); trimmed == media.BlossomOff {
				// Deliberately off, persisted by transport.set.
			} else {
				mediaMod.SetBlossomServer(trimmed)
			}
		} else {
			mediaMod.SetBlossomServer(media.DefaultBlossomServer)
		}
	}
	// The eviction budget is a composition decision the module stays
	// out of (SetCacheBudget exists exactly for this): without a wired
	// budget the cache tier is unbounded, and the LRU eviction the
	// store implements never runs. The default cache ceiling — pinned
	// blobs (user puts, explicit pins) are never subject to it. The
	// config's explicit MB override, when set, wins.
	if config.MediaCacheBudgetMB != 0 {
		mediaMod.SetCacheBudget(config.MediaCacheBudgetMB * 1024 * 1024)
	} else {
		mediaMod.SetCacheBudget(mediaCacheBudget())
	}
	mediaInfo := mediaMod.HyfaeModule()
	mediaInfo.New = func() module.Module { return mediaMod }
	modules["media"] = mediaInfo

	// The swarm module instance and its host wiring are platform-shaped:
	// Locally-held chunks are wired AFTER provisioning, so the media
	// module's chunk store exists. There is no Swarm module, no startup
	// transport hook, and no alternate listener behind this source view.
	var webrtcCandidates func(context.Context, string) []string

	e, err := v3engine.New(modules,
		v3engine.WithSigner(id.Signer),
		v3engine.WithPublisher(publisher),
		v3engine.WithStore(store),
		v3engine.WithDataDir(config.DataDir),
		// Push delivery (ticket 32): module notifications ride the same
		// eventSink as request/response events, as a fourth event type
		// ("notification") carrying no requestId — EngineHelper's
		// request/response waiters filter by type and never see them.
		v3engine.WithNotifier(sinkNotifier{localPubkey: id.Signer.Pubkey(), store: store.Notifications()}),
		// User-testing ticket 07: module Warn/Error lines ALSO ride
		// eventSink, as a "log" event same shape, so the app's diagnostics
		// buffer sees the failures stderr hides on every tier. Delivered
		// logged, not SetDefault'd — see log_sink.go for the deadlock that
		// rules out touching the global default in a codebase that also
		// calls log.Printf.
		v3engine.WithLogger(slog.New(newLogSinkHandler(slog.Default().Handler()))),
	)
	if err != nil {
		// Everything InitEngine started before this line (store, the
		// backfill dial goroutine, the publisher stack) has to go now:
		// leaving it alive leaked it until a later InitEngine happened
		// to run shutdownLocked. shutdownLocked is nil-safe by design and
		// forgetAccount is its last step.
		shutdownLocked()
		return initFailed("engine", err)
	}
	// Assign eng before wireMediaChunks: a media-wiring failure tears the
	// engine down through shutdownLocked, which needs eng set to reach
	// the module Provision teardown. The event loop is not running yet
	// (reqQueue is wired at the end of InitEngine), and InitEngine holds
	// lifecycleMu, so no op path can observe the interim assignment.
	eng = e
	// Focus mode's registry introspection (netstate_host.go's modules
	// op): the one engine the cycle built — set before any op can be
	// reached, nil'd by shutdown.
	moduleListRef = e
	candidates, err := wireMediaChunks(
		store,
		id.Signer.Pubkey(),
		config.DataDir,
		mediaMod,
		func(ctx context.Context, self string) []string {
			return rendezvousMod.MediaCandidatePeers(ctx, self, 16)
		},
	)
	if err != nil {
		// eng and moduleListRef are set above, so this tears the just-built
		// engine down along with the store and the network half-cycle.
		shutdownLocked()
		return initFailed("media chunks", err)
	}
	webrtcCandidates = candidates

	// Relay robustness (main-functions ticket 06), standing after the
	// engine because the redeliverer's state hook reads the live module
	// instances registered above: the Healer's canary watches every
	// relay this node published to, and a wiped verdict (3 consecutive
	// content misses) kicks convergence — routing around the relay
	// within the verdict's own minute, not the next 5-minute tick —
	// and re-seeds the relay with this node's own recent content plus
	// the current state events. Best-effort and logged, never
	// boot-fatal.
	startRelayRobustness(id.Signer.Pubkey(), store, followMod, profileMod, rendezvousMod, id.Signer)

	// The resource gates' second apply: startBackfill and
	// startRelayRobustness just stood the components the first apply
	// couldn't reach (the healer didn't exist yet). The re-pace is
	// idempotent and cheap; the comment on the first call explains the
	// ordering.
	applyResourcePolicy()

	// The relay-signaled WebRTC media tier (ADR 0038), standing after
	// the engine like the responder it also is: its 21006 subscription
	// dials inside a deferred goroutine (same cold-start reasoning as
	// the wantlist responder), and its candidate view is the swarm
	// module's live friend addresses — nil under nop2p, where the rung
	// then declines unseen and the media walk never notices it exists.
	if webrtcOn {
		startWebrtcTier(id.Signer, id.Signer.Pubkey(), mediaMod, webrtcSource, webrtcCandidates, config, store)
		// The tier's leg subscribed at boot — when the relay set was
		// empty (DisableBootstrapRelays, or simply no pin yet), so the
		// leg refused to stand ("no direct WebRTC media this session")
		// and STAYED refused: relay.add's replan rebuilt the pump's
		// subscriptions but never the media leg's. A hub added mid-
		// session (the e2e flow's own wiring, and every first-pin on a
		// fresh node) left media P2P dead until restart. The restart
		// closure rides the same OnPinsChanged listener: teardown
		// (Stop is idempotent) then a fresh stand against the by-then-
		// dialed set. Body lives at restartWebrtcTier (below).
		//
		// Pins listeners fire from module-op goroutines without the
		// lifecycle lock. Holding lifecycleMu across the liveness check and
		// the stop/stand pair keeps them from restarting the tier after
		// shutdown has closed the store (the relay round-trip's nil
		// store.Settings panic), or from interleaving two restart attempts.
		// A fire that outlived its cycle returns; the next cycle's own boot
		// stand owns the tier.
		restartWebrtcTier = func() {
			lifecycleMu.Lock()
			defer lifecycleMu.Unlock()
			if eng == nil || done == nil || store == nil || netConn == nil {
				return
			}
			stopWebrtcTier()
			startWebrtcTier(id.Signer, id.Signer.Pubkey(), mediaMod, webrtcSource, webrtcCandidates, config, store)
		}
	}

	_, mediaPresent := modules["media"]
	_, ratingPresent := modules["rating"]
	wireSharingStatus(mediaMod, mediaPresent, ratingPresent)

	purgeFirehose(id.Signer.Pubkey())

	reqQueue = make(chan *requestState, 100)
	requestRegistryMu.Lock()
	requestRegistry = make(map[int]*requestState)
	requestRegistryMu.Unlock()
	done = make(chan struct{})

	// Inbound ingestion (ticket 32's other leg, without which the notifier
	// above could never fire in production): standing subscriptions over
	// every kind any module declared interest in, pumped into the engine's
	// DeliverEvent. See startEventPump's own doc comment. The follow
	// module's Provision has already run inside engine.New above, so the
	// graph it seeded is what scopes the posts sub here.
	//
	// The claim on the pump vars is synchronous (pumpMu, in shutdownLocked's
	// lock order — lifecycleMu already held, pumpMu nested) so a previous
	// cycle's late replan cannot interleave with it; standing the pump is
	// not. standPump dials the plan on its own goroutine, exactly as
	// replanNetPump has always done: inline, this was the app's cold start,
	// because three subscriptions over a plan containing an unreachable
	// relay held hy_init — and with it the first frame — for every relay's
	// full timeout before it returned. Deferring it means the first frame
	// comes from the local store and posts arrive as the relays answer, the
	// same tradeoff the profile backfill and retention pass below already
	// make; the notes missed during the dial window are the same ones a
	// relay outage already drops.
	//
	// netPumpDone stays nil here, unlike the inline version, which built the
	// channel before starting the pump: shutdownLocked skips its pump wait
	// when it is nil, and standPump installs the real pair once the dials
	// land — or self-cancels, without ever installing, if this cycle is gone
	// by then. Pre-making it here would hand shutdown a channel nothing ever
	// closes.
	netPumpMarks = newPumpWatermarkSet(store)
	// Ticket 12's serve-read gate: the pump's volunteered firehose leg
	// stands only while the noticeforward module's forwarder exists, and
	// only onto relays self's own NIP-65 inbox list names. The planner
	// resolves InboxRelays(self); this closure is the emptiness gate that
	// keeps the leg from standing onto the day-zero fallback (pins plus
	// bootstrap seeds — an author-free firehose against public relays is
	// the one plan this leg must never degrade into). Read at every
	// replan through the package var the replan snapshot carries.
	netServeRead = func() []string {
		if noticeforwardMod.Forwarder() == nil || netView == nil {
			return nil
		}
		ids := make([]string, 0, 4)
		for _, r := range netView.InboxRelays(id.Signer.Pubkey()) {
			ids = append(ids, r.ID)
		}
		return ids
	}
	pumpMu.Lock()
	pumpGen++
	pumpGenClaimed := pumpGen
	pumpMu.Unlock()
	netObserveServeRead = noticeforwardMod.ObserveServeRead
	netSurfaceOriginsFor = func(ref string) ([]string, error) {
		return store.Notes().OriginsFor(context.Background(), ref)
	}
	// The tag plane's maintenance turn's roster (subscription-liveness
	// ticket 06): the pinned tags, read fresh at each sweep — the same
	// live-read contract netObserveServeRead keeps for its own roster.
	netRetentionTags = retentionMod.SubscribedTags

	standPump(pumpGenClaimed, done, e, netConn, e.SubscriptionFilters(), id.Signer.Pubkey(), netFollows, store, netPumpMarks, netServeRead, noticeforwardMod.ObserveServeRead, netRetentionTags)
	// Network-pooling ticket 11: the day-zero network-map backfill — one
	// query on the fallback fleet for the knowledge kinds strangers
	// published this month, delivered through the engine so every module
	// handler fires. Async on purpose: boot never waits on the network,
	// and a cold-boot browser tier or a night-long outage degrades to
	// today's live-only learning.
	go bootNetworkBackfill(netConn, func(evt *nostr.Event) { e.DeliverWireEvent(evt) })

	// The same pin set is what this node advertises (relays-as-trackers
	// ticket 01): every peer's list is ingested into nodeRelays and ours
	// lets a peer learn where our own notes live. Refresh that local list
	// BEFORE the pump listener below. Listeners run in registration order,
	// and replanning against the previous self-list would immediately
	// re-subscribe to a just-removed relay; those fresh subscriptions then
	// outrank handleRemove's disconnect and leave a permanent ghost.
	wireOwnRelayList(relayMod, rendezvousMod)
	// Ticket 35's live-replan half: when a user pin lands (relay.add) or
	// dies (relay.remove), tear this cycle's pump down and stand it up
	// again — the fresh Subscribe consults PinnedRelays() and the refreshed
	// self-list, so the new relay carries the standing subscription this
	// session, not after the next restart. Events observed between the old
	// subscription's cancel and the new one's dial are simply missed, the
	// same gap a relay outage leaves.
	relayMod.OnPinsChanged(replanNetPump)
	// The media leg's own replan: the pump's subscriptions re-plan on a
	// landing pin, and the tier's leg must follow or a session's first
	// relay.add leaves media P2P refused until restart (the e2e flow's
	// hub wiring hit exactly that). The closure is nil when the tier is
	// off (nowebrtc builds, config disabled) — a no-op then.
	if restartWebrtcTier != nil {
		mediaRestart := restartWebrtcTier
		relayMod.OnPinsChanged(func() {
			// handleRemove's post-replan SubCount check depends on this
			// Stop having run: an asynchronous restart leaves the old media
			// subscription alive, skips the final Disconnect, and keeps the
			// removed relay pooled forever. The leg's Stop/stand is one
			// quick Subscribe against the already-replanned connection set,
			// so it rides the same synchronous listener pass as the pump.
			mediaRestart()
		})
	}
	// The pump's follow hook: the posts sub's authors set is read at
	// subscribe time, so a follow change has to re-plan it — the same
	// replan, the same reasons (a listener body that only ever fires
	// while this Init cycle is live; shutdownLocked nils its guards).
	followMod.OnFollowsChanged(func() { replanNetPump() })
	// The freshness rotation's roster: the followed pubkeys read fresh
	// at each sweep, so a follow added mid-session joins the rotation
	// without a boot (the same live-read contract the pump's legs keep).

	// Network-pooling ticket 11's consumer: the tags delivery scope —
	// the same replan, the other half of the feed's standing scope.
	// The tag-history backfill (the owner's 2026-12-10 decision): diff
	// the subscribed-tag set against the last known one and fetch each
	// NEWLY pinned tag's existing posts — the since-cutoff means the
	// standing tags REQ never delivers pre-existing content, so without
	// this a freshly pinned tag's feed stays empty until opened. One
	// bounded fetch per tag (AnswerBudget 4s, maxFeedLimit cap), on its
	// own goroutine: it must never run inside a foreground op (the
	// relay wait + the save burst both ride the single connection), and
	// a slow hub must not block the pin's response. The prior-set
	// snapshot is hook-local: shutdown/re-init re-runs Provision, and a
	// replan with no new tags diffs empty — the fetch only ever fires
	// for a tag this hook saw arrive.
	var lastSubscribedTags []string
	var tagHistMu sync.Mutex
	retentionMod.OnInterestsChanged(func() {
		replanNetPump()
		tags := retentionMod.SubscribedTags()
		tagHistMu.Lock()
		previous := map[string]bool{}
		for _, t := range lastSubscribedTags {
			previous[t] = true
		}
		fresh := make([]string, 0, len(tags))
		for _, t := range tags {
			if !previous[t] {
				fresh = append(fresh, t)
			}
		}
		lastSubscribedTags = tags
		tagHistMu.Unlock()
		if len(fresh) == 0 || postMod == nil {
			return
		}
		for _, tag := range fresh {
			// Captured per iteration (Go pre-1.22 loop-var rule; the
			// go.mod declares a modern toolchain but the capture keeps
			// the closure honest regardless).
			tag := tag
			go func() {
				defer func() {
					// A panicked fetch must not take the worker down:
					// the backfill is best-effort by contract.
					if r := recover(); r != nil {
						log.Printf("tag history backfill: panic recovered for tag %s: %v", tag, r)
					}
				}()
				_, err := postMod.BackfillTagHistory(tag)
				// The hook only ENQUEUES now (the widen queue owns the
				// wire); the fetch's consulted report rides the next
				// read of the tag via LastConsulted, so this line is
				// the acceptance, not the fetch.
				if err != nil {
					log.Printf("tag history backfill: tag %s: %v", tag, err)
					return
				}
				log.Printf("tag history backfill: tag %s queued", tag)
			}()
		}
	})
	// Notice-subscription want projection (notification-forwarding ticket 03):
	// a subscribe/unsubscribe publishes or retracts its persistent want once,
	// immediately, instead of waiting the sweep out. backfillRef is captured
	// because reading the netBackfill package var here would race the next
	// InitEngine's reassignment, same rule as clearDiscoveryFor's listener;
	// RefreshSubscriptionWants is nil-receiver safe regardless.
	backfillRef := netBackfill
	retentionMod.OnSubscriptionsChanged(func() { backfillRef.RefreshSubscriptionWants() })
	// Post-notice forwarding (ticket 05): the forwarder's claim set drives
	// the negotiation loop's both halves. A claim published or retracted
	// re-plans the pump — the post-source legs re-evaluate their filters per
	// event anyway, so this keeps the wire plan honest about what the node
	// now serves, OnFollowsChanged's contract exactly; and a follow or
	// content-interest change re-reads the claimable set, retracting the
	// claims whose capability ended and making the new ones servable.
	// noticeforwardMod is this cycle's pre-made instance (its Provision has
	// run inside engine.New above, so the forwarder exists by here).
	followMod.OnFollowsChanged(func() { noticeforwardMod.RefreshClaims() })
	retentionMod.OnInterestsChanged(func() { noticeforwardMod.RefreshClaims() })
	// The serving plane's claim source feeds the storage plane's
	// admission (the same wiring the sim's composition carries): the
	// serve-read's observed authors are the content this node
	// volunteered to hold, and the retention's scopes alone refused to
	// admit them - the claimant ingested the post, the admission
	// refused the row, and the serve-read's value evaporated.
	retentionMod.SetObservedAuthors(noticeforwardMod.ObservedAuthorsList)
	if noticeFwd := noticeforwardMod.Forwarder(); noticeFwd != nil {
		noticeFwd.SetOnClaimsChanged(replanNetPump)
	}
	// Ticket 12's delivery recorder: one surfaced notice's forwarder
	// lands in the view's viewer-local counter — the claimant ordering's
	// In-counter (delivery count descending, seeds first). nil netView
	// keeps nothing recorded; the ordering then reads pubkey order.
	if netView != nil {
		noticeTrustMod.SetDeliveryRecorder(netView.RecordNoticeDelivery)
	}
	// ADR 0036's third trigger: the graph's relay set grows as followed
	// authors' kind:10002s arrive, and a control REQ planned against an
	// older set silently keeps reading the relays it first found. This is
	// the trigger ticket 03 had to fake — outbox knowledge arriving with
	// no follow-set change behind it — so a node that learns a new hub
	// re-stands the pump onto it within a session instead of at the next
	// init. Debounced, unlike the two hooks above: convergence can gain
	// relays on consecutive passes (a kick after a canary verdict, a
	// batch of relay lists landing at once), and each replan tears down
	// three subscriptions and re-dials their whole plan.
	pumpReplan := &pumpReplanDebouncer{done: done}
	convergence.OnConverged(pumpReplan.schedule)
	// A degraded route must also re-plan the standing subscriptions. The
	// fallback may already be connected, in which case OnConverged reports
	// no growth and would otherwise leave every REQ on the failed relay.
	netFailover.SetOnDegraded(pumpReplan.schedule)
	// ... and a follow change is also a retention scope change: the
	// newly followed author's cache is unbudgeted until a pass runs.
	// The startup pass below carries no subscribed tags (the pinned-tag
	// list lives frontend-side in SharedPreferences); the frontend
	// triggers the tag-scoped pass on pin/unpin with its tag list.
	followMod.OnFollowsChanged(func() { runRetentionPass(e, nil) })
	// ... and the follow flip (implicit-endorsement ticket 05): the
	// newly followed author's discovery-sampled posts become
	// first-class followed-author notes — the flag clears, so the
	// feeds that exclude discovery rows now surface them and the
	// ring trim stops owning their lifetime. Best-effort and logged:
	// a failed unflag leaves the rows ring-owned until the next follow
	// change, never a failed follow. The graph, pubkey, and store are
	// captured as locals: the listener fires on its own goroutine, and
	// reading the package vars there races the next InitEngine's
	// reassignments (a fast Shutdown→Init cycle would hand it a nil
	// graph or a foreign store).
	followsRef, selfRef, storeRef := netFollows, selfPubkey, store
	followMod.OnFollowsChanged(func() { clearDiscoveryFor(storeRef, followsRef, selfRef) })

	// Profile backfill (kind-0-profiles ticket 03): the pump's live
	// tail only sees kind-0s published after startup, so everyone
	// else's stored profile is history the fetch owns. One profile
	// .fetch per boot for self plus the followed set — a name set in
	// any standard Nostr client while this node was offline arrives
	// here, not after the next lucky publish. On its own goroutine
	// for the same reason every other boot-time network work is:
	// Init must not block on relay round trips (on a
	// relay-restricted host this is tens of seconds of WSS
	// timeouts), and a failed fetch degrades to "no profiles", never
	// a failed boot.
	//
	// The graph and pubkey are captured as locals, not read from the
	// package vars inside the goroutine: shutdownLocked nils
	// netFollows/selfPubkey, and a fast Shutdown→Init cycle (the test
	// suite's repeated init, or a user's quick restart) would otherwise
	// leave this goroutine dereferencing a nil graph.
	graphRef, ownerRef := netFollows, selfPubkey
	// The empty request derives the people set in the module itself
	// (network-map-v2 ticket 05): the inline self+follows list used to
	// leave trust targets — the graph's other half — nameless forever
	// (user report: "too much users without name"). Same goroutine
	// rules as every other boot leg: fire-and-forget, a failure
	// degrades to "names stay as last ingested", never a failed boot.
	// engRef/graphRef/ownerRef are captured as locals, not read from
	// the package vars inside the goroutines: shutdownLocked nils
	// netFollows/selfPubkey, and a fast Shutdown→Init cycle (the test
	// suite's repeated init, or a user's quick restart) would otherwise
	// leave them dereferencing a nil graph.
	go fireProfileFetch(e, "Profile backfill not started (%v) — names/avatars stay as last ingested\n")

	// Relay-list backfill (network-map-v2 ticket 04): the same history
	// gap as the profile backfill above, for NIP-65 kind-10002 lists —
	// a replaceable event published rarely, so the pump's since-cutoff
	// live tail almost never carries one. One rendezvous
	// relayList.fetch per boot over the map's own people set (the op
	// derives it itself when handed an empty request — no author list
	// to drift out of sync here). Off the request path and
	// best-effort for the same reasons as every other boot leg: a
	// failed fetch degrades to "no relay edges on the map", never a
	// failed boot. The engine handle is captured as a local for the
	// same shutdown race every other goroutine here guards against.
	engRef := e
	go fireRelayListFetch(engRef, "Relay-list backfill not started (%v) — relay edges stay as last ingested\n")

	// Friends-feed warm-up (user report: "the home feed is empty
	// although I have some friends in follows"): the feed op's authors
	// widen (post.feed's staleness gate) covers the read, but the
	// FIRST read after boot is also the read the UI shows as the
	// empty home screen — warming the store once per boot over the
	// followed set means the feed's first answer already carries the
	// follows' recent posts instead of an empty list with a spinner's
	// worth of latency. Best-effort, own goroutine, the same rules as
	// the profile backfill above.
	go func() {
		authors := graphRef.Following(ownerRef)
		if len(authors) == 0 {
			return
		}
		payload, err := json.Marshal(v3post.FeedRequest{Authors: authors, Limit: 1})
		if err != nil {
			return
		}
		if _, err := engRef.Handle(context.Background(), "post", "feed", payload); err != nil {
			log.Printf("Friends-feed warm-up failed: %v\n", err)
		}
	}()

	// Follow-change relay-list fetch: a newly followed person's relay
	// list is history the live tail cannot see (the pump's cutoff
	// again), so the follow flip itself triggers the fetch — the new
	// person's relays land without waiting for the next boot's
	// backfill. The boot leg above handles the initial sweep; this one
	// keeps the map current as the follow set grows. Same capture rule
	// as clearDiscoveryFor's listener above.
	followMod.OnFollowsChanged(func() {
		go fireRelayListFetch(e, "Relay-list fetch after follow change failed: %v\n")
		// The same flip's kind-0 leg (ticket 05's follow-change hook): a
		// new follow's stored profile is history too, so the same fire
		// brings their name without waiting for the next boot. Trust
		// targets change via the compass/trust settings — those already
		// outrank discovery on the map only when the name is held, which
		// the NEXT follow flip or boot refreshes; recorded in the ticket
		// as the accepted scope.
		go fireProfileFetch(e, "Profile fetch after follow change failed: %v\n")
		// The edition's audience changed (the outbox-migration finding,
		// relays-as-trackers ticket 09's showcase): a new follow is a new
		// ear whose own hub the next edition should reach. The follower's
		// edition publish plan gains the followed authors' outboxes, and
		// without a republish the author never learns where the new
		// follower listens — the follower-coverage leg of every later
		// publish plan stays blind. The audience variant forces the
		// edition past the body dedupe (the list did not change, the
		// audience did); the debounce bounds the cost at one scheduled
		// edition per flip.
		rendezvousMod.RelayListAudienceChanged()
	})

	// Retention (implicit-endorsement ticket 04): one opportunistic
	// eviction pass once the pump is standing — the per-friend budgets
	// trim the cache left by the previous session. Runs on its own
	// goroutine: Init must not block on store cleanup, and a failure
	// here degrades storage hygiene, never startup.
	go runRetentionPass(e, nil)

	// Passed as parameters, not read from the package-level vars inside
	// the loop: shutdownLocked nils reqQueue/done once torn down, and a
	// goroutine reading those package vars directly would race against
	// that reassignment. Parameters are copied once at this call, so this
	// goroutine keeps its own private reference to the exact channels it
	// was launched with, immune to whatever the package-level vars are
	// reassigned to afterward (by a Shutdown, or a subsequent Init).
	startEventLoop(reqQueue, done)
	return nil
}

// lastInitErr/lastInitStage are why the most recent InitEngine failed, or nil.
// They exist because the C ABI has no way to carry a string back in an int:
// hy_init reports the status, hy_last_error_json the reason. Guarded by
// lifecycleMu, the lock InitEngine already holds, so a reader cannot interleave
// with an init in progress and see a half-written failure.
var (
	lastInitErr    error
	lastInitStage  string
	lastInitReason string
)

// forgetAccount drops the decrypted account. Called on every path that opened a
// key and then did not end up with a running engine, and from shutdownLocked.
//
// It clears the Go-side reference; it cannot promise the bytes are gone from
// RAM, which Go gives no way to promise (the same honesty sealedkey.zero
// states). What it does buy is the property the ticket asks for: after a
// shutdown nothing in this process can still sign, or show the phrase, because
// nothing holds the object that knows it.
func forgetAccount() {
	currentAccountPtr.Store(nil)
	anonymousSession = false
	availabilitySession = false
	availabilityFamily = ""
	availabilityList = nil
}

// accountSnapshot copies this cycle's opened account, reading the atomic
// pointer without lifecycleMu.
//
// That is the opposite convention from forgetAccount, which callers reach with the
// lock already held, and the split is deliberate: these two are reached from module
// operations (identity.reveal, identity.changePassword) dispatched on request
// threads, which have no business knowing the lifecycle lock exists — and because
// they take no lock at all, a caller can safely keep using the copy while an
// unrelated shutdown happens, which is what a module operation should do (it either
// saw an open account or it did not). Never take lifecycleMu here: shutdown holds
// it across eng.Shutdown, the drain that waits for this handler — the old
// lock-and-copy shape deadlocked shutdown against any in-flight op.
func accountSnapshot() accountAnswer {
	if acc := currentAccountPtr.Load(); acc != nil {
		return *acc
	}
	return accountAnswer{}
}

// recordSealedKey points the live account at the envelope it now lives in, after
// a passphrase change installed a new one. Leaving the old blob here would mean
// the next change verified its "current passphrase" against an envelope that is no
// longer this device's key — which fails, and fails as "wrong passphrase", for a
// user who just typed correctly.
func recordSealedKey(blob string) {
	// Lock-free compare-and-swap: the changePassword handler runs on a
	// request thread that must not take lifecycleMu (shutdown holds it
	// across eng.Shutdown). The CAS loop keeps the update honest against
	// forgetAccount winning the race — if the account was dropped between
	// Load and Store, the retry sees nil and does not resurrect it.
	for {
		acc := currentAccountPtr.Load()
		if acc == nil {
			return // no live account to re-seal
		}
		next := *acc
		next.Blob = blob
		if currentAccountPtr.CompareAndSwap(acc, &next) {
			return
		}
	}
}

// initFailed records a boot failure for hy_last_error_json and returns it for
// the Go callers. The stage name leads the message because that is the half the
// user can act on: "identity" points at the key, "store" at the data directory,
// "engine" at a wiring bug worth reporting.
//
// The reason is derived rather than passed: an account failure carries its own
// (account.go attached it), and everything else is "storage" — the one word that
// tells a screen "this is not about your passphrase, and the user cannot fix it
// by typing".
func initFailed(stage string, err error) error {
	wrapped := fmt.Errorf("hyfae: %s: %w", stage, err)
	lastInitErr = wrapped
	lastInitStage = stage
	lastInitReason = AccountReason(err)
	// The verbatim message stays in the log because it is what a bug report
	// needs; it never contains the passphrase, which no path here prints (the
	// account errors are written without it, and redactedConfigJSON blanks the
	// config before the wasm tier logs one).
	log.Printf("hyfae: engine init failed: %v", wrapped)
	return wrapped
}

// InitFailure is the last boot failure in the shape the ABI carries: the stage
// that failed, the reason within it, and the full message. The stage travels
// separately because the two halves serve different readers — the UI branches on
// the stage to pick the explanation it shows (and localizes it), while the
// message is the verbatim text to paste into a bug report.
//
// Reason is the same split one level down, added for user-testing ticket 05:
// "identity" alone cannot tell a lock screen to ask for a passphrase, tell the
// create screen to appear, or tell a legacy plaintext key to be named and left
// alone, and those four cases are exactly what a first-run user hits. See the
// Reason* constants in account.go for the values.
type InitFailure struct {
	Stage   string `json:"stage,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

// LastInitErrorJSON is the payload hy_last_error_json returns on both tiers:
// the encoding of LastInitFailure, or "{}" when the last boot succeeded (or
// never ran). Marshaling three strings cannot fail; the fallback is there
// so the call a caller uses to find out what went wrong can never be the thing
// that goes wrong.
func LastInitErrorJSON() string {
	lifecycleMu.Lock()
	failure := InitFailure{}
	if lastInitErr != nil {
		failure = InitFailure{Stage: lastInitStage, Reason: lastInitReason, Message: lastInitErr.Error()}
	}
	lifecycleMu.Unlock()

	encoded, err := json.Marshal(failure)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}

// sinkNotifier is the FFI root's Notifier: it persists each module
// Notification for the notification center (lvp-finishing ticket 01),
// then forwards it onto the eventSink as a "notification" event. The
// stored row carries the module's own payload verbatim (what the
// center's renderer reads its keys from), while the forwarded event
// wraps it as {for, payload} — an object (never a bare value) so the
// Dart-side EngineEvent.fromJson keeps its Map payload path; module
// and operation carry the notification's source module and its own
// type name.
//
// Only notifications addressed to this node's own pubkey are stored and
// forwarded. Module ingest paths run on every node that sees an event,
// not just the interested party — bob's engine ingesting alice's merge
// request emits a notification For carol, and forwarding that onto bob's
// app would be a push-shaped leak of someone else's alert. The For check
// is the module contract's own author-awareness (CONTEXT.md's Notifier
// term), applied at the one place that knows whose device this is.
//
// Persistence failures are logged, not returned: a notification that
// fails to store must still reach the live app (the center is a
// convenience over the event, never a gate on it), and failing the
// emitting module's ingest over a badge-rows problem would trade a
// cosmetic loss for a data one.
type sinkNotifier struct {
	localPubkey string
	store       repository.NotificationRepository
}

// liveOnlyNotifications are the notification types that forward to
// the app's live event stream but never persist into the notification
// center: presentation events (cache patches, view refreshes), not
// alerts about something that happened to you. The identity gate's
// profile.updated patch (identity-presentation ticket 02) is the
// founding member — a kind-0 landing is a row refresh, not a bell
// ring, and a demo-seeded world would fill the center with every
// profile it ever ingested.
var liveOnlyNotifications = map[string]bool{
	"profile.profile.updated": true,
	// The follow set's live refresh (the staleness report): a changed
	// follow list is a row refresh on the network surfaces, not a bell
	// ring — same presentation class as the profile patch.
	"follow.follows.changed": true,
	// The own-write live refresh (the staleness report, the own
	// profile's Posts tab): self's own create is a row refresh on the
	// author-feed surfaces, not a bell ring — you authored it.
	"post.post.created": true,
	// The live-ingest signal (the "optimistic feed" ask): remote bytes
	// landing in the store are a row refresh on every open feed, not a
	// bell — and the type carries no single post id, so persisting it
	// would only fill the center with identical empty rows.
	"post.post.ingested": true,
	// Calendar arrival refreshes event feeds and quoted-event cards; it is
	// not a user-facing alert by itself.
	"calendar.event.ingested": true,
}

func (s sinkNotifier) Notify(ctx context.Context, n module.Notification) error {
	if n.For != s.localPubkey {
		return nil
	}
	liveOnly := liveOnlyNotifications[n.Module+"."+n.Type]
	inner, err := json.Marshal(n.Payload)
	if err != nil {
		return err
	}
	fresh := true
	if liveOnly {
		// Presentation events skip the store entirely: forwarded live
		// (the cache patch is the payload's whole job), never listed,
		// never counted, never deduped — they are not alerts.
		fresh = true
	} else if s.store != nil {
		// Content-derived id: module + type + the payload bytes mean the
		// same notification computed twice (a note re-ingested over a
		// second relay after a restart) stores one row, not two — the
		// same idempotence-by-construction the dm table keys on. The
		// stored bytes are the module's own payload: the center's list
		// reads its keys at the top level (notification.list passes the
		// row through verbatim and the renderer indexes payload keys
		// directly), while the forwarded event carries the {for,
		// payload} wrapper the Dart parser needs.
		digest := sha256.Sum256([]byte(n.Module + "\x00" + n.Type + "\x00" + string(inner)))
		stored, err := s.store.Save(ctx, repository.StoredNotification{
			ID:        hex.EncodeToString(digest[:]),
			Module:    n.Module,
			Type:      n.Type,
			ForPubkey: n.For,
			Payload:   string(inner),
			CreatedAt: time.Now().Unix(),
		})
		if err != nil {
			log.Printf("Failed to persist notification %s.%s: %v\n", n.Module, n.Type, err)
		}
		// The forward below is gated on the store's freshness verdict:
		// the pump's dedup map is wiped wholesale at 4096, and a note
		// re-observed after the wipe re-runs this whole ingest path —
		// the store correctly holds one row, but an unconditional
		// forward would re-alert the app for something the user already
		// saw. A persistence error keeps fresh=true: the live event is
		// the one thing a failed store must not also lose.
		fresh = stored || err != nil
	}
	if !fresh {
		return nil
	}
	wrapped, err := json.Marshal(struct {
		For     any `json:"for"`
		Payload any `json:"payload"`
	}{For: n.For, Payload: json.RawMessage(inner)})
	if err != nil {
		return err
	}
	evt := EngineEvent{
		Type:      "notification",
		Module:    n.Module,
		Operation: n.Type,
		Payload:   wrapped,
	}
	evtBytes, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	sinkEvent(evtBytes)
	return nil
}

// purgeFirehose runs the one-time cleanup of what the pump's old
// kinds-only REQ ingested (error-triage ticket 01): every kind:1 note
// from an author this node neither is nor follows. Runs after
// engine.New — the follow module's Provision has seeded the graph from
// follow_edges by then — and is guarded by a settings-row marker so it
// fires exactly once per database, ever. Failure is logged, not fatal:
// a failed purge leaves spam in the feed, which the scoping fix stops
// growing, and the next start retries it (the marker is written only
// on success).
//
// Runs synchronously in InitEngine on purpose: the posts feed's first
// query races the purge otherwise, and a purge concurrent with
// ingestion would need per-note coordination to avoid deleting a note
// a just-arrived followed-author post references.
func purgeFirehose(self string) {
	if _, err := store.Settings().Get(context.Background(), firehosePurgeFlag); err == nil {
		return // already purged
	} else if !errors.Is(err, repository.ErrNotFound) {
		log.Printf("Firehose purge: could not read marker: %v\n", err)
		return
	}
	keep := append([]string{self}, netFollows.Following(self)...)
	removed, err := store.Notes().DeleteByKindOutsideAuthors(context.Background(), postKind, keep)
	if err != nil {
		log.Printf("Firehose purge: %v (will retry next start)\n", err)
		return
	}
	if err := store.Settings().Save(context.Background(), firehosePurgeFlag, "done"); err != nil {
		// The purge itself succeeded; a marker we cannot write means the
		// next start re-runs it over an already-clean DB, which deletes
		// nothing (idempotent by the same authors set) — log and move on.
		log.Printf("Firehose purge: could not write marker: %v\n", err)
	}
	if removed > 0 {
		log.Printf("Firehose purge: removed %d ingested kind:1 notes from non-followed authors\n", removed)
	}
}

// firehosePurgeFlag is the settings key guarding the one-time purge.
const firehosePurgeFlag = "firehose_purge_done"

// runRetentionPass triggers one unique-object retention pass at startup
// and on follow changes. Exact-tag interests come from retention's backend
// registry; failures are logged, never fatal to network operation.
func runRetentionPass(e *v3engine.Engine, _ []string) {
	// The backend-owned active-interest registry is authoritative. Host
	// startup/follow passes intentionally omit the legacy tag-list field so
	// an empty host argument cannot erase pinned-tag retention signals.
	payload, err := json.Marshal(struct{}{})
	if err != nil {
		log.Printf("retention pass: %v\n", err)
		return
	}
	if _, err := e.Handle(context.Background(), "retention", "run", payload); err != nil {
		log.Printf("retention pass: %v\n", err)
	}
}

// startEventPump stands up the inbound half of push delivery: wire
// subscriptions covering every kind the modules declared (over-matching
// on purpose — each module's own Filter stays authoritative inside
// DeliverEvent), pumping each observed note into the engine so module
// subscriptions ingest it and their handlers run, exactly as a test's
// direct DeliverEvent call would. The pump's kind split: kind:1 posts,
// kind:6 reposts and kind:7 reactions ride the follow-scoped authors
// sub; everything else (follow lists, ratings, labels, wiki, comments,
// gift wraps) rides the global control sub. Untagged kinds share that
// kinds-only REQ; a kind whose every consumer declares tag constraints
// gets a separate tag-scoped REQ (FiltersWithTagConstraints). Kind 6/7
// never ride the global sub (spec Q10) — stranger reposts and reactions
// are not derivable signal.
//
// A third REQ is the discovery sub (implicit-endorsement spec Q20): a
// global, kind:1-only live tail whose events bypass the engine
// entirely and land in the discovery ring instead — the bounded
// cold-start sample (discoveryRingSize newest, oldest dropped, no
// protection rules) that makes an empty follow graph something other
// than silence. It reuses the same since-cutoff discipline as the
// other subs (live tail, not history pull) and the same shared dedup
// map, so a note that both a module sub and the discovery sub see is
// stored once by whichever sub got there first (Save's upsert makes
// the module path's re-save harmless; the ring's own flag stays set
// because SaveDiscoveryNote's ON CONFLICT forces it back on).
//
// Notes arrive as verbatim signed bytes (Note.Raw), so unmarshaling back
// into a nostr.Event preserves the signature a module handler like
// the DM gift-wrap opener verifies. Dedup is by note id before
// delivery: module stores are idempotent (Save is insert-or-ignore
// everywhere), but Notify is not, and the same note arriving on two
// relays would otherwise fire the same notification twice.
//
// The filter carries a startup cutoff (Since), not just kinds: a
// standing stream's job is events from now on — history missed while
// offline belongs to the backfill (ADR 0015) and the resume-time
// re-query, per ADR 0024's replay semantics. A kinds-only REQ with no
// since asks a relay for its entire stored history of those kinds, which
// a relay without its own max_limit answers by scanning and streaming
// its whole database at us (observed as a self-hosted relay melting down
// at every app start). The one-minute overlap behind "now" covers clock
// skew and the dial gap; a duplicate slipping through the overlap is
// harmless (the note-id dedup below).
//
// The posts sub is follow-scoped (ticket 01, error-triage): kind:1 is
// the one module kind where "any event from anyone, anywhere" is pure
// firehose — a kinds-only REQ on public relays streams the global feed
// (24k bot-JSON notes measured in a week of real use, ~8% from followed
// authors). Its authors set is self plus everyone self follows, read
// from the live graph the follow module's Provision seeded from
// follow_edges before this pump stands. The same sub also carries
// kind:6 reposts and kind:7 reactions from those authors
// (implicit-endorsement spec Q10): the endorsement signals we derive
// per-tag trust from are, by spec Q3, only ever graph members' — a
// stranger's repost is engagement noise we do not derive from — so
// they ride the author-scoped REQ, not the global one. Every other
// kind stays kinds-only on purpose: follow lists, ratings, labels,
// wiki events, comments and replies are stranger-legitimate (the people
// rating your posts and replying to you are, by definition, mostly not
// followed), and gift wraps are p-tagged to us on the wire anyway.
//
// The discovery sub deliberately drinks a bounded slice of exactly the
// firehose the posts sub's authors filter exists to avoid: cold start
// is the one state where "any event from anyone" is the feature, and
// the ring's count bound is what keeps it from being the 24k-note
// regression — the sub is kind:1 only, the ring trims to
// discoveryRingSize, and the discovery flag keeps the sample out of
// every ordinary feed (spec Q21: never silently mixed).
//
// Follow-scoping changes the plan shape: an authors filter selects the
// union of those authors' outbox relays, and a day-zero graph (or one
// where no followed author has a known outbox) selects nothing — the
// same empty plan the kinds-only REQ had — so the ConnectionManager's
// pinned+bootstrap fallback still carries the sub, now with an
// authors-scoped REQ that a public relay answers with only followed
// authors' posts instead of the whole world's.
//
// The control REQ plans from that same graph WITHOUT filtering on it
// (Filter.GraphScoped, ADR 0036): the endpoint set gains the relays
// covering the followed authors' outboxes — the ≤ BudgetCoverageRelays set
// Convergence already keeps connected — plus the pins. Untagged kinds
// remain kinds-only on the wire because the annotations worth having
// are authored by strangers; declared tag constraints narrow what they
// match without imposing an author restriction. Keeping relay selection
// and event matching apart is the design: Authors would plan the same
// relays AND throw away every stranger's
// check, which is the entire input the fact-check tiering reads.
//
// Continuity has three shapes and each has its own owner, because they are three
// different failures and not one: a socket dying inside a live session (the
// ConnectionManager re-dials and re-stands that leg from its own watermark,
// subscription_liveness.go — the pump cannot detect a dropped leg and never could,
// so it cannot be the one to heal it); the pump being torn down and stood again
// inside one session, which is what a pin, a follow or a convergence gain does
// (pumpWatermarks, read straight back from memory); and the process coming back
// after a restart, a crash, or a browser tab the OS reclaimed (the same cursor,
// persisted in the settings kv). None of them is a licence to pull history: the
// look-back is capped at network.DefaultSubscriptionCatchUpCap, shared with the
// network layer so the two cannot drift, and past that cap the missing span belongs
// to the pull path (want-list broadcast, backfill, ADR 0015) rather than to a
// standing REQ. Before this, all three cases asked for "the last minute" and lost
// everything in between — including DMs, whose only push path is this pump.
//
// Known limitations, deliberate (see the ticket 32 ADR): the authors set
// is fixed at subscribe time — a follow.add/remove fires
// OnFollowsChanged, which replans the pump, so it stays current within a
// session, but a follow acquired by another client between replans is
// invisible until the next replan. What is NOT a limitation any more: the
// pump is now re-established onto relays Convergence later adds, because
// Convergence.OnConverged fires the same debounced replan — the graph plan
// above is only true as long as it is re-planned as outbox knowledge
// arrives. Still out of reach, recorded rather than hidden: a hub where
// nobody the reader publishes-with lives delivers nothing to that reader,
// so a stranger's check sitting on an unrelated relay stays invisible.
// Closing that is the pull path (wantlist broadcast, backfill — relay-topology
// ticket 06), not a wider push.
// pumpSub pairs a stood subscription with the stream cursor it advances, so the
// reader loop that already knows which sub a note came from is also what records
// how far that stream has read.
type pumpSub struct {
	sub   *network.Subscription
	marks *pumpWatermarks
}

func startEventPump(conn *network.ConnectionManager, e *v3engine.Engine, kinds []int, self string, follows *social.FollowGraph, pumpDone chan struct{}, sink discoverySink, marks *pumpWatermarkSet, subscribedTags []string, noticeClaimants func() []string, serveRead func() []string, observeServeRead func(string), store *sqlstore.SQLStore) (stop func(), dialed func() []string) {
	// Every stand starts from the streams' own watermarks: the last event that
	// stream delivered, floored by the ordinary one-minute overlap and capped by
	// the catch-up bound (see pump_watermarks.go). A first-ever run has no
	// watermark and so asks for exactly what this pump always asked for.
	//
	// This is also what closes the gap a replan used to open. A pin, a follow, or a
	// convergence gain tears the pump down and stands it again, and until the
	// watermark existed each of those restarts the clock at "one minute ago" and
	// silently loses whatever arrived in between.
	now := time.Now()
	since := now.Add(-pumpStandOverlap)
	if err := conn.EnsureHomeAnchors(self); err != nil {
		log.Printf("Home relay anchors degraded: %v\n", err)
	}

	var postKinds, otherKinds []int
	for _, k := range kinds {
		if k == postKind || k == KindRepost || k == v3post.KindGenericRepost || k == KindReaction {
			postKinds = append(postKinds, k)
		} else {
			otherKinds = append(otherKinds, k)
		}
	}

	var subs []pumpSub
	var controlTags map[int][]nostr.TagMap
	if e != nil {
		controlTags = e.SubscriptionTagFilters()
	}
	// The discovery sub (spec Q20): a third REQ, global and kind:1
	// only, with the same since discipline as the others. Its notes go
	// to the ring, not DeliverEvent — see the doc comment above. A nil
	// discovery sink (the pump harness tests that assert wire shape
	// only) still stands the sub so the wire split stays observable,
	// but drops the events.
	//
	// It is also the one sub with no watermark, and not by omission: the ring
	// holds the newest discoveryRingSize strangers' posts precisely so a cold
	// graph is not silence, so resuming it from a week-old cursor would fill the
	// ring with the samples the reader has already forgotten and re-dial the
	// firehose the posts sub's authors filter exists to avoid.
	if sink.enabled() {
		if sub, err := conn.SubscribeRole(network.RoleMaintenance, network.Filter{Kinds: []int{postKind}, Since: since}); err != nil {
			log.Printf("Discovery sampling not started (relay subscription failed: %v) — the discovery tab stays empty this session\n", err)
		} else {
			subs = append(subs, pumpSub{sub: sub})
		}
	}
	if len(postKinds) > 0 {
		authors := []string{self}
		if follows != nil {
			authors = append(authors, follows.Following(self)...)
		}
		sub, err := conn.SubscribeRole(network.RoleAttention, network.Filter{Kinds: postKinds, Authors: authors, Since: marks.posts().since(now)})
		if err != nil {
			log.Printf("Push ingestion of posts not started (relay subscription failed: %v) — post pushes stay poll-only this session\n", err)
		} else {
			subs = append(subs, pumpSub{sub: sub, marks: marks.posts()})
		}
	}
	// Network-pooling ticket 11's consumer — the continuous mode's other
	// half: a tags-scoped REQ for every subscribed tag, so strangers'
	// posts carrying a followed tag arrive as ORDINARY rows (the ring's
	// discovered=1 exclusion never applies), and the feed's tag reads are
	// local-first instead of widen-on-open. The plan is the tags leg —
	// the atlas relays where the tags live, pins/bootstrap at day zero —
	// the same "few selected relays" the rest of the pump rides.
	if len(subscribedTags) > 0 {
		sub, err := conn.SubscribeRole(network.RoleAttention, network.Filter{Kinds: []int{postKind, v3calendar.KindEvent}, Tags: subscribedTags, Since: marks.tags().since(now)})
		if err != nil {
			log.Printf("Tags push ingestion not started (relay subscription failed: %v) — tag pushes stay widen-only this session\n", err)
		} else {
			subs = append(subs, pumpSub{sub: sub, marks: marks.tags()})
		}
	}
	if len(otherKinds) > 0 {
		// GraphScoped, not Authors: the control plane is stranger-
		// legitimate by design (ADR 0035's checks and labels, wiki
		// revisions, ratings, replies about a post the reader can
		// already see — usually authored by someone the reader does not
		// follow), so the REQ must stay author-free on the wire. What the
		// graph decides is where to ask (ADR 0036): the relays followed
		// authors publish to, which is exactly the set Convergence keeps
		// connected, plus the pins. Without the directive this filter
		// plans nothing and lands on the pinned+bootstrap fallback — home
		// hub only, for the whole session, which relayrun measured as 457
		// attached checks published across three hubs and none of them
		// reaching a reader homed elsewhere. Declared tag constraints are
		// different: relays can enforce those without hiding stranger
		// authorship, so they must survive the module-kind union.
		for _, filter := range network.FiltersWithTagConstraints(otherKinds, controlTags) {
			// NIP-59 gift wraps deliberately backdate their outer
			// created_at to obscure timing, so a since cutoff would
			// drop messages that were signed and stored moments ago.
			// A p-tagged gift-wrap REQ is already private to this
			// identity; leave it without Since.
			if slices.Contains(filter.Kinds, nostr.KindGiftWrap) {
				filter.Since = time.Time{}
			} else {
				filter.Since = marks.control().since(now)
			}
			filter.GraphScoped = true
			// A gift-wrap leg has no meaningful event-time cursor: the
			// backdated created_at would drag the ordinary control
			// watermark backward. Leave its mark nil (the discovery
			// reader's contract) and let the store's idempotence absorb
			// re-delivery.
			wrapMarks := marks.control()
			if slices.Contains(filter.Kinds, nostr.KindGiftWrap) {
				wrapMarks = nil
			}
			sub, err := conn.SubscribeRole(network.RoleHome, filter)
			if err != nil {
				log.Printf("Push ingestion not started (relay subscription failed: %v) — module pushes stay poll-only this session\n", err)
			} else {
				subs = append(subs, pumpSub{sub: sub, marks: wrapMarks})
			}
		}
	}
	// Post-notice forwarding (ticket 07): the notice reception leg — a REQ
	// for the claim-set's post notices on the relays the claimants publish
	// to. The claimants come from the covered-set gate (>=2 fresh trusted
	// claimants per subject); the ordinary author-outbox leg resolves their
	// relays, capped at BudgetNoticeLegRelays so scattered coverage across
	// many subjects cannot balloon the plan the way an uncapped union
	// would. The list is fixed at stand time, the same documented pump
	// limitation the posts leg's authors carry: a claim change replans the
	// pump through the forwarder's OnClaimsChanged hook, so the leg stays
	// current within a session the same way a follow does.
	if noticeClaimants != nil {
		if claimants := noticeClaimants(); len(claimants) > 0 {
			sub, err := conn.SubscribeRole(network.RoleNotice, network.Filter{Kinds: []int{network.KindPostNotice}, Authors: claimants, Since: marks.notices().since(now)})
			if err != nil {
				log.Printf("Notice push ingestion not started (relay subscription failed: %v) — notices stay poll-only this session\n", err)
			} else {
				subs = append(subs, pumpSub{sub: sub, marks: marks.notices()})
			}
		}
	}
	// Post-notice forwarding (ticket 12): the serve-read leg — the
	// claimant's volunteered firehose. Kinds [1, 1111], author-free,
	// planned onto self's OWN NIP-65 inbox relays (the relays the
	// forwarder names as where it reads), stood when the forwarder exists
	// and its inbox list names at least one relay, re-stood by the same
	// replan hooks every leg rides. What arrives here the noticeforward
	// module's serve-read leg records into the observed-authors set — the
	// claim source. The engine union impact is nil: kinds 1 and 1111
	// already ride the posts and control legs. The leg carries no
	// watermark on purpose, the gift-wrap leg's rule: a one-minute since
	// cutoff bounds the re-feed a replan costs, and the store's
	// idempotence absorbs re-delivery — a second cursor stream would add
	// state to checkpoint for a leg whose whole job is observing the
	// present.
	if serveRead != nil {
		if inbox := serveRead(); len(inbox) > 0 {
			sub, err := conn.SubscribeRole(network.RoleNotice, network.Filter{
				Kinds: []int{network.KindTextNote, network.KindComment}, ServeRead: true, Since: since,
			})
			if err != nil {
				log.Printf("Serve-read ingestion not started (relay subscription failed: %v) — no serve-read observations this session\n", err)
			} else {
				subs = append(subs, pumpSub{sub: sub})
			}
		}
	}
	if len(subs) == 0 {
		close(pumpDone)
		return func() {}, func() []string { return nil }
	}
	// The relays this pump's subs ended up live on — the subset of each
	// plan whose dial and REQ handshake succeeded, deduplicated across the
	// REQs. standPump uses it when this stand turns out to be superseded:
	// cancelling subscriptions releases the sub counts but never the pool,
	// and a superseded stand's pooled leftovers are how a relay the user
	// just removed reads back as "connected, discovered".
	dialedSeen := make(map[string]struct{}, 8)
	var dialedList []string
	for _, ps := range subs {
		for _, id := range ps.sub.Relays {
			if _, dup := dialedSeen[id]; !dup {
				dialedSeen[id] = struct{}{}
				dialedList = append(dialedList, id)
			}
		}
	}
	stopAll := func() {
		for _, ps := range subs {
			ps.sub.Cancel()
		}
		// A clean stop checkpoints both streams, so the write throttle below
		// cannot cost the next start more than pumpWatermarkWriteEvery of progress.
		marks.flush()
		// The forget seam dies with the cycle: the next stand owns a
		// fresh dedup map, and a stale closure over the old one would
		// forget into a map nobody reads. pumpForgetMu serializes this
		// nil-out with installation and readers without taking pumpMu,
		// which shutdown may hold while waiting for this goroutine.
		pumpForgetMu.Lock()
		pumpForgetNote = nil
		pumpForgetMu.Unlock()
	}

	go func() {
		defer close(pumpDone)
		defer stopAll() // belt to the stop() below: both are idempotent (sync.Once inside)
		seen := make(map[string]struct{}, 256)
		var mu sync.Mutex
		// The local-loss recovery seam's half: the deletion path (post
		// module's handleDelete, via pumpForgetNote) clears one dedup
		// entry here, so a replay of a locally deleted note re-ingests
		// instead of being skipped forever — a dedup entry that outlives
		// its row made re-fetching the deleted note impossible by
		// construction (the relay-amnesia scenario's sim proof). The
		// installation uses the same dedicated lock as stopAll's nil-out;
		// taking the lifecycle pumpMu here would deadlock shutdown's wait
		// for this goroutine to finish.
		pumpForgetMu.Lock()
		pumpForgetNote = func(eventID string) {
			if eventID == "" {
				return
			}
			mu.Lock()
			delete(seen, eventID)
			mu.Unlock()
		}
		pumpForgetMu.Unlock()
		var wg sync.WaitGroup
		// The per-note body every leg shares - the standing legs and the
		// surface legs. Extracted so the surface legs' delivery cannot
		// drift from the standing legs' (the dedup, the provenance, the
		// cache and the cursor are one stream's mechanics, not two).
		pumpNote := func(n network.Note, isDiscoverySub bool, marks *pumpWatermarks) {
			// The tag atlas's content half (the widen-routing fix): the
			// pump's legs are raw ConnectionManager subscriptions —
			// their notes never pass through Subscriber.ingest, the
			// only other RecordTagActivity caller — so without this,
			// the atlas believed every tag lived wherever the control
			// plane happened to hear about it, and the widen's relay
			// plan fell back to the bootstrap seeds: the feed's
			// cold-start fetch asked random internet relays for a tag
			// whose actual home hub this node had been reading from
			// all along. This node's own hub carries the tag's notes;
			// the planner should know that.
			//
			// Recorded BEFORE the dedup return: a re-seen note's
			// observation is a re-affirmation of the same routing
			// fact, and the map write is a mutex-protected increment,
			// not a store op. Discovery-ring notes (the strangers'
			// global firehose) record too — the atlas wants to know
			// where tags live whatever the reader's follow graph is.
			if netView != nil {
				for _, tag := range n.Tags {
					for _, relayID := range n.SeenOn {
						netView.RecordTagActivity(tag, relayID)
					}
				}
			}
			// The foreground yield (the firehose-priority fix): pause
			// while a UI request's op is running, before the dedup and
			// the delivery that would take the store's connection. The
			// yield sits at the TOP of the body rather than after the
			// dedup return so a dup burst also yields instead of
			// spinning past a paused foreground op — the loop's per-note
			// cost while paused is one atomic load, not one store op.
			maybeYieldForForeground()
			if n.ID != "" {
				mu.Lock()
				_, dup := seen[n.ID]
				if !dup {
					seen[n.ID] = struct{}{}
					if len(seen) > 4096 { // bound the map; a re-seen note re-delivers harmlessly (stores are idempotent)
						seen = make(map[string]struct{}, 256)
					}
				}
				mu.Unlock()
				if dup {
					return
				}
			}
			// Discovery-sub notes never reach the engine: the
			// ring is a bounded storage sample, not module
			// input (spec Q20 — the notes are flagged precisely
			// so no ordinary feed ever mixes them in). The one
			// exception is self or a followed author's note:
			// the discovery sub is global, so it sees those
			// too, and this reader races the authors sub's
			// reader on the shared dedup map — routing them to
			// the ring on a win would flag a followed author's
			// post out of every ordinary feed (the authors
			// sub's copy would then be dropped as a dup). They
			// take the ordinary path here instead; Save's
			// upsert makes the authors sub's later copy a
			// harmless no-op.
			followed := follows != nil && follows.IsFollowing(self, n.Author.Node.Pubkey)
			if isDiscoverySub && n.Author.Node.Pubkey != self && !followed {
				sink.ingest(n)
				return
			}
			// Relay provenance (i18n ticket 08): record which
			// relays served this note before the bare event
			// goes into the engine — the note's own storage
			// carries no SeenOn, so this write is the only
			// survival path. Every note that reaches
			// DeliverEvent gets it; discovery-ring notes
			// (routed above) never do, and their origins are
			// never asked for.
			sink.recordOrigins(n)
			// People-discovery ticket 01: every delivered
			// tagged note marks its author as active in that
			// tag — the posting half of the evidence the people read ranks.
			for _, tag := range n.Tags {
				// nil-guarded: startEventPump runs in tests
				// without an Init cycle, where the package-level
				// view is unset — and the tags REQ (network-
				// pooling ticket 11) makes tagged strangers'
				// notes reachable in exactly those runs.
				// Production always sets it.
				if netView != nil {
					netView.RecordPeerTagActivity(tag, n.Author.Node.Pubkey)
				}
			}
			// The pump retains what it delivered (relay-scale
			// ticket 01): the cache is the backfill's
			// observed-notes half — gap detection reads a dropped
			// comment's dangling ref here (WithThreadRefs supplies
			// the ReplyTo the module never got to store), and the
			// DispatchSink's replay re-feeds a refused
			// comment/rating once its post arrives. A note that
			// reached neither the store nor this cache is gone
			// from the node's memory with its since-mark behind
			// it. Discovery-ring notes branched above do not
			// land here: they never reach the engine, so they own
			// no refused class to replay.
			if netNotes != nil {
				netNotes.Put(network.WithThreadRefs(n))
			}
			var evt nostr.Event
			if err := json.Unmarshal(n.Raw, &evt); err != nil {
				return // not a signed event this engine could ever dispatch
			}
			// The serve-read's observation rides the pipeline
			// boundary, not the module dispatch: the admission
			// plane must know the author before the post
			// module's Save can ask about them (the dispatch's
			// module order is map iteration order; when the Save
			// fired first, the admission refused the row and the
			// funnel's replay dedup made the refusal permanent).
			if observeServeRead != nil && (evt.Kind == network.KindTextNote || evt.Kind == network.KindComment) {
				observeServeRead(evt.PubKey)
			}
			// The wire seam (the sweep's security M6): anything
			// arriving over a relay connection is untrusted bytes
			// until the id and signature check passes.
			e.DeliverWireEvent(&evt)
			// Incoming bytes charge the daily meter: the note was
			// received over the wire, which is spend whether or not
			// the pipeline keeps it.
			if ingestByteMeter != nil {
				ingestByteMeter(int64(len(n.Raw)))
			}
			// This stream has now read as far as this event, so the
			// next stand of THIS subscription asks from here instead of
			// from a minute ago. Recorded after delivery, not after
			// receipt: a note the engine never saw has not been read,
			// and moving the cursor past it would make the loss
			// permanent. (The discovery reader's cursor is nil by
			// design; pumpWatermarks.record answers nil.)
			marks.record(n.Timestamp)
		}
		// The per-leg delivery factory: the leg's own watermark cursor
		// (persisted per surface id, so a re-opened screen resumes where
		// it left off) wrapped around this stand's per-note body. Set
		// here because pumpNote is this stand's closure.
		netSurfaceDeliverFor = func(id string) func(network.Note) {
			legMarks := newPumpWatermarks(store, "surface:"+id)
			return func(n network.Note) { pumpNote(n, false, legMarks) }
		}
		for _, ps := range subs {
			// One reader per subscription, all sharing one dedup map:
			// both REQs overlap in nothing today, but the same note
			// arriving on two subs (or two relays under one sub)
			// delivers once.
			wg.Add(1)
			go func(sub *network.Subscription, marks *pumpWatermarks) {
				defer wg.Done()
				// The discovery sub's identity: kinds == [1] with no
				// authors set (the authors-scoped posts sub carries a
				// non-nil Authors even at day zero). A note the module
				// subs also saw is deduped above before this branch,
				// so the ring only ever receives the strangers' copy.
				// The tags-scoped REQ is also authors-free with kinds
				// [1] — the distinguishing bit is the tag constraint
				// (network-pooling ticket 11): only the UNCONSTRAINED
				// sub feeds the ring.
				isDiscoverySub := sink.enabled() && sub.Filter.Authors == nil &&
					len(sub.Filter.Tags) == 0 &&
					len(sub.Filter.Kinds) == 1 && sub.Filter.Kinds[0] == postKind
				for n := range sub.Notes {
					pumpNote(n, isDiscoverySub, marks)
				}
			}(ps.sub, ps.marks)
		}
		// The surface legs: the screen-scoped REQs whose lifetime is the
		// screen's. Delivery shares the pump's per-note body - one stream's
		// mechanics for both the standing legs and the surfaces. Built once
		// per stand; the replan's teardown of the standing legs never
		// touches it.
		if netSurface == nil {
			netSurface = network.NewSurfaceLegs(
				func(filter network.Filter) (*network.Subscription, error) {
					return conn.SubscribeRole(network.RoleAttention, filter)
				},
				func(sub *network.Subscription) { sub.Cancel() },
			)
		}
		if netSurfaceRelayListUnregister == nil {
			netSurfaceRelayListUnregister = watchSurfaceRelayLists(conn)
		}
		wg.Wait()
	}()

	// The stop handle for shutdown: cancelling the subscriptions is what
	// closes the Notes channels and ends the pump goroutine — nothing else
	// ever does, so without returning this, shutdown's wait on pumpDone
	// would deadlock on a live pump. dialed is static bookkeeping — the
	// union captured at stand time, safe to read any time afterwards.
	return stopAll, func() []string { return dialedList }
}

// clearDiscoveryFor unflags every discovery row authored by anyone
// self follows (the follow flip, implicit-endorsement ticket 05): their
// sampled posts are promoted to first-class notes the ordinary feeds
// surface. Runs on its own goroutine from the follow-changed callback
// so a follow.add's response never waits on the store.
func clearDiscoveryFor(store *sqlstore.SQLStore, follows *social.FollowGraph, self string) {
	if store == nil || follows == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, pk := range follows.Following(self) {
		if n, err := store.Notes().ClearDiscoveryForAuthor(ctx, pk); err != nil {
			log.Printf("Follow flip for %s: %v\n", pk[:min(8, len(pk))], err)
		} else if n > 0 {
			log.Printf("Follow flip: promoted %d discovery-sampled posts from %s\n", n, pk[:min(8, len(pk))])
		}
	}
}

// discoverySink is the discovery ring's ingest half (implicit-
// endorsement spec Q20): the bounded cold-start sample the pump's
// third REQ fills. It is a transport-glue type, not a module — the
// ring is storage-level sampling with no module vocabulary of its own
// (the spec's discovery.feed read op lives on the post module, which
// owns every feed-shaped read). Reads and the ring trim go through the
// same store; ingest is synchronous and best-effort: a Save failure
// is logged and the note is dropped, never propagated — the sample is
// lossy by design and a failed write is one stranger's post not shown.
// discoverySink is the pump's store-backed observation writer, with
// two roles: discovery routing (ingest) and relay provenance
// (recordOrigins). Both are pump observations about a note this
// process saw on the wire, written through the same store handle.
type discoverySink struct {
	store *sqlstore.SQLStore
}

// nil for the pump harness's wire-shape assertions: the caller passes
// discoverySink{} (a nil store) to stand the sub without a ring.
func (d discoverySink) enabled() bool { return d.store != nil }

// recordOrigins persists which relays a note was observed on (i18n
// ticket 08): the refinement ticket 05 recorded — "prefer where the
// original was seen" needs Note.SeenOn to survive the pump, because
// the engine's DeliverEvent carries the bare event and provenance
// dies there. Best-effort and logged, never a failed delivery: a
// hint that failed to record degrades to the edition fetch's
// bootstrap fallback, which still stands behind it.
func (d discoverySink) recordOrigins(n network.Note) {
	if d.store == nil || len(n.SeenOn) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := d.store.Notes().SaveOrigins(ctx, n.ID, n.SeenOn); err != nil {
		log.Printf("Note origin recording: %v\n", err)
	}
}

func (d discoverySink) ingest(n network.Note) {
	if d.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Rebuild through the same noteFromEvent the post module's
	// subscription path uses (via network.NoteFromEvent, the shared
	// mirror), so the ring's rows are tag-normalized exactly like a
	// module-ingested note's; a note without Raw is dropped — the
	// discovery feed renders from stored notes, and a Raw-less row
	// could never be re-served or reposted verifiably.
	if len(n.Raw) == 0 {
		return
	}
	var evt nostr.Event
	if err := json.Unmarshal(n.Raw, &evt); err != nil {
		return // not a signed event the ring could ever evaluate
	}
	if evt.Kind != postKind {
		return // the sub is kind:1-only, but the ring enforces it too
	}
	if err := d.store.Notes().SaveDiscoveryNote(ctx, network.NoteFromEvent(evt)); err != nil {
		// A blocked tag is a verdict, not a failure (wayfinder ticket
		// 03): the gate already recorded the tombstone, and the ring
		// simply never sees the note. Anything else is a real ingest
		// problem worth the log line.
		if !errors.Is(err, repository.ErrBlockedTag) {
			log.Printf("Discovery ring ingest: %v\n", err)
		}
		return
	}
	// The trim rides every ingest — the ring is bounded by
	// construction this way, not by a separate sweep cadence (spec
	// Q20: newest ~150, oldest first trim). Cheap at this scale: the
	// sub delivers at most a relay page's worth per event and the
	// DELETE's NOT IN subquery walks a ring that is already bounded.
	if _, err := d.store.Notes().TrimDiscoveryRing(ctx, discoveryRingSize); err != nil {
		log.Printf("Discovery ring trim: %v\n", err)
	}
}

// replanNetPump tears the live cycle's ingestion pump down and stands it
// up again with a fresh plan, so a pin that just landed (relay.add) joins
// the standing subscription immediately.
//
// The teardown half runs synchronously: relay.handleRemove's documented
// contract fires its pins-changed listeners expecting the replan (pump
// teardown included) to have completed before it re-reads SubCount for
// its disconnect decision — a deferred teardown left the pump's live
// subscriptions counted, the disconnect was skipped, and the removed
// relay lingered in the connected list forever. The teardown is safe to
// run synchronously precisely because it is fast: cancelling
// subscriptions and draining the pump involve no wire round trips (the
// slow part, startEventPump's serial relay dials, is what follows).
//
// The start half runs on its own goroutine: the dials take tens of
// seconds on a relay-restricted host, and the original freeze ("freeze
// then failed to load follows") was this whole replan running under
// lifecycleMu — EnqueueRequest takes that lock for every FFI request,
// so one follow's replan froze the entire request channel and every
// screen's reads timed out behind it. Nothing in the start path holds
// lifecycleMu or pumpMu across a dial (startMu below serializes starts
// only, and shutdown never takes it), so neither a follow's response
// nor ShutdownEngine can be parked behind a dial marathon.
//
// pumpMu guards stopNetPump/netPumpDone/pumpGen: the synchronous
// teardown here, the start goroutine's assignment, and shutdownLocked's
// own teardown all take it, so no two of them can interleave their
// reads and writes of the pair. pumpGen is bumped by every teardown —
// a start goroutine that wakes up superseded (a newer replan already
// tore down what it was about to stand, or stood its own pump since)
// recognizes the mismatch and cleans up after itself instead of
// assigning.
var (
	pumpMu  sync.Mutex
	pumpGen uint64
	startMu sync.Mutex // serializes pump starts; never taken by shutdown
)

var restartWebrtcTier func()

func replanNetPump() {
	// Teardown synchronously (see the doc comment above): the old
	// pump's subscriptions must be cancelled — and their SubCount
	// effects visible — before handleRemove's disconnect decision
	// re-reads them.
	pumpMu.Lock()
	pumpGen++
	gen := pumpGen
	if stopNetPump != nil {
		stopNetPump()
		stopNetPump = nil
	}
	if netPumpDone != nil {
		<-netPumpDone // the old pump has fully drained before the new one stands
		netPumpDone = nil
	}
	pumpMu.Unlock()

	// Snapshot this cycle's handles under lifecycleMu — taken AFTER
	// releasing pumpMu, never nested: shutdownLocked holds lifecycleMu
	// while it takes pumpMu, and taking them the other way around here
	// is a textbook AB-BA. A nil snapshot means the cycle is gone (torn
	// down while we drained); nothing to replan.
	lifecycleMu.Lock()
	engRef, connRef := eng, netConn
	var kinds []int
	if engRef != nil {
		kinds = engRef.SubscriptionFilters()
	}
	selfRef, followsRef, storeRef, marksRef, doneRef := selfPubkey, netFollows, store, netPumpMarks, done
	serveReadRef := netServeRead
	tagsRef := netRetentionTags
	lifecycleMu.Unlock()
	if engRef == nil || connRef == nil || doneRef == nil {
		return // torn down (or never started); nothing to replan
	}

	standPump(gen, doneRef, engRef, connRef, kinds, selfRef, followsRef, storeRef, marksRef, serveReadRef, netObserveServeRead, tagsRef)
}

// replanQuietPeriod is the minimum spacing between convergence-triggered
// pump rebuilds. Convergence reports once per pass that added a relay, and
// the passes that gain relays tend to come in runs — a batch of followed
// authors' kind:10002s arriving on the live tail, a canary verdict kicking a
// pass that reroutes onto a replacement hub. Every rebuild cancels the three
// standing subscriptions and re-dials their whole plan, so a run of gains
// costs one rebuild instead of one per hub.
const replanQuietPeriod = 30 * time.Second

// pumpReplanDebouncer coalesces Convergence.OnConverged signals into the
// single rebuild ADR 0036's graph-scoped plan needs: the first gain of a run
// replans immediately (that is the moment the new hub becomes readable), and
// any further gain inside the quiet period is folded into one trailing
// rebuild at the end of it.
//
// The debouncer is per Init cycle, retained by the listener registry inside
// that cycle's Convergence and holding that cycle's done channel: a trailing
// timer that outlives its cycle fires into a closed done and does nothing,
// rather than spending a rebuild on whichever cycle happens to be live. That
// is also why it needs no cancellation from shutdownLocked.
type pumpReplanDebouncer struct {
	done chan struct{}

	// quiet and replan are the test seams: zero values are the production
	// ones (replanQuietPeriod, replanNetPump). A timing gate nobody can
	// wait half a minute for is a gate nobody has tested.
	quiet  time.Duration
	replan func()

	mu       sync.Mutex
	last     time.Time   // when this cycle last rebuilt the pump on a gain
	trailing *time.Timer // rebuild armed for a signal inside the quiet period
}

func (d *pumpReplanDebouncer) period() time.Duration {
	if d.quiet > 0 {
		return d.quiet
	}
	return replanQuietPeriod
}

// rebuild is the debouncer's one effect on the world.
func (d *pumpReplanDebouncer) rebuild() {
	if d.replan != nil {
		d.replan()
		return
	}
	replanNetPump()
}

// schedule is the Convergence.OnConverged listener. The teardown half of a
// rebuild runs on the caller's goroutine exactly as the pin and follow hooks
// already do (it involves no wire round trips); the dial half is standPump's
// own goroutine, so a convergence pass is never parked behind a dial
// marathon.
func (d *pumpReplanDebouncer) schedule() {
	d.mu.Lock()
	if wait := d.period() - time.Since(d.last); wait > 0 {
		if d.trailing == nil {
			d.trailing = time.AfterFunc(wait, d.fire)
		}
		d.mu.Unlock()
		return
	}
	d.last = time.Now() // claimed before releasing mu, so a signal arriving mid-rebuild becomes the trailing one
	d.mu.Unlock()

	select {
	case <-d.done:
		return // cycle already shut down; replanning would churn its successor
	default:
	}
	d.rebuild()
}

// fire is the trailing rebuild's timer callback.
func (d *pumpReplanDebouncer) fire() {
	d.mu.Lock()
	d.trailing = nil
	d.last = time.Now()
	d.mu.Unlock()

	select {
	case <-d.done:
		return
	default:
	}
	d.rebuild()
}

// standPump starts an ingestion pump for the given plan on its own goroutine
// and installs it as this cycle's pump, provided the cycle is still the one it
// was planned for. gen is the pumpGen value the caller claimed when it tore the
// previous pump down, and doneRef is that cycle's shutdown signal; both are
// re-checked under pumpMu once the dials are done, so a pump stood into a
// superseded or shutting-down cycle cancels itself rather than leaking — and
// forgets the pooled connections its own dials left behind via
// network.ForgetIdle, so a relay the user removed mid-stand does not linger
// in the connected list until the next Convergence tick.
//
// Both callers need exactly this, for the same reason: standing a pump means
// dialing every planned relay, which is minutes of blocking work whenever a
// relay is merely slow and seconds even when one is down. replanNetPump has
// always done it off the caller's goroutine (a follow's response must not park
// behind a dial marathon); InitEngine now does the same, because that inline
// dial fan-out was the app's cold start — hy_init, and with it the first
// frame, waited for every bootstrap relay to answer or to time out.
func standPump(
	gen uint64,
	doneRef chan struct{},
	engRef *v3engine.Engine,
	connRef *network.ConnectionManager,
	kinds []int,
	selfRef string,
	followsRef *social.FollowGraph,
	storeRef *sqlstore.SQLStore,
	marksRef *pumpWatermarkSet,
	serveReadRef func() []string,
	observeServeRead func(string),
	retentionTags func() []string,
) {
	go func() {
		startMu.Lock()
		defer startMu.Unlock()

		// Superseded before we began? A newer replan's teardown already
		// ran (pumpGen moved on) — its own start goroutine is behind us
		// on startMu and will stand the newer plan; standing ours too
		// would only be torn right back down.
		pumpMu.Lock()
		if gen != pumpGen {
			pumpMu.Unlock()
			return
		}
		pumpMu.Unlock()

		// Stand the pump on the snapshot. This is the slow part — the
		// relay dials — and it deliberately holds no lock, so a hung
		// dial parks only this goroutine (and the next start behind
		// startMu), never a request or a shutdown.
		pumpDone := make(chan struct{})
		var stop func()
		var dialed func() []string
		// The subscribed-tag set, read fresh at each replan (network-
		// pooling ticket 11's consumer): the tags-scoped REQ's filter is
		// exactly this set, and a follow/unfollow of a tag re-plans the
		// pump through the retention module's OnInterestsChanged hook.
		var subscribedTags []string
		if storeRef != nil {
			interests, err := storeRef.Retention().ListActiveInterests(context.Background())
			if err == nil {
				for _, item := range interests {
					if item.Kind == "exact-tag" && item.Subscribed && item.Value != "" {
						subscribedTags = append(subscribedTags, strings.ToLower(item.Value))
					}
				}
			}
		}
		// The claim-set's forwarders, read fresh at each replan (post-
		// notice forwarding ticket 07): the covered-set gate's qualifying
		// claimants flattened across subjects — the notice REQ's Authors
		// list. A claim change replans the pump through the forwarder's
		// OnClaimsChanged hook, so the leg tracks the live claim set the
		// same way a follow does.
		noticeClaimantsRef := func() []string {
			if netView == nil {
				return nil
			}
			seen := make(map[string]struct{})
			var out []string
			for _, claimants := range netView.NoticeClaimants(time.Now()) {
				for _, pk := range claimants {
					if _, dup := seen[pk]; !dup {
						seen[pk] = struct{}{}
						out = append(out, pk)
					}
				}
			}
			return out
		}
		// The freshness rotation's roster rides the pump's own cycle
		// locals: the same followed set, the same self, read at sweep
		// time - the rotation and the live tail can never disagree about
		// who the reader follows.
		if netBackfill != nil {
			netBackfill.SetFollowSource(func() []string { return followsRef.Following(selfRef) })
			// The tag plane's maintenance turn (subscription-liveness
			// ticket 06): the pinned tags read fresh at each sweep from
			// the retention module — the same live-read contract the
			// follow source keeps, and the leg that re-fetches material
			// reaching a selected relay after the tags REQ stood.
			netBackfill.SetTagSource(retentionTags)
		}
		if len(kinds) > 0 {
			stop, dialed = startEventPump(connRef, engRef, kinds, selfRef, followsRef, pumpDone, discoverySink{store: storeRef}, marksRef, subscribedTags, noticeClaimantsRef, serveReadRef, observeServeRead, storeRef)
		} else {
			close(pumpDone)
		}

		// Assign only if still current: a newer replan or a shutdown
		// may have torn the cycle down while we dialed. If so, nobody
		// knows this pump exists to cancel it — so we cancel it
		// ourselves before returning. doneRef is the cycle's shutdown
		// signal (shutdownLocked closes it before its own pumpMu
		// teardown, so reading it here under pumpMu cannot miss a
		// teardown that already assigned its own cancellation).
		pumpMu.Lock()
		superseded := false
		select {
		case <-doneRef:
			superseded = true
		default:
			if gen != pumpGen {
				superseded = true
			}
		}
		if !superseded {
			stopNetPump = stop
			netPumpDone = pumpDone
		}
		pumpMu.Unlock()
		if superseded {
			if stop != nil {
				stop()
			}
			<-pumpDone
			// Cancelling the subs dropped this stand's subscription
			// counts but never the pooled connections: every relay the
			// dials reached is still in the pool, and if one of them is
			// the relay the user just removed, the pool is what answers
			// relay.list — "connected, discovered" — until Convergence's
			// five-minute tick reconciles it. Forget every relay this
			// stand stood on that is nobody's working connection now:
			// ForgetIdle keeps live subscriptions (the current stand may
			// ride the same relays), re-pins, and the fallback fleet;
			// anything wanted-but-idle is re-dialled on demand.
			if dialed != nil {
				for _, id := range dialed() {
					connRef.ForgetIdle(id)
				}
			}
		} else if len(kinds) > 0 && dialed != nil && len(dialed()) == 0 {
			// The stand came up with zero live subscriptions: every relay
			// the plan named failed its dial (the browser tier's cold boot
			// before the network is up, a VPN flap, the whole fleet down
			// for the night). Nothing else ever retries this state — the
			// liveness re-stand only covers legs a subscription STOOD, and
			// the replan triggers (pins, follows, convergence gains) all
			// need a live relay to fire — so without the timer the pump
			// sits poll-only until the next app restart, which is how a
			// transient boot failure becomes a session-permanent dead
			// feed. A stand that reached at least one relay is not this
			// case: its own legs re-stand through the liveness ladder.
			go restandDeadPump(gen, doneRef)
		}
	}()
}

// pumpRestandPeriod is how long a pump that stood with zero live
// subscriptions waits before asking for a replan. It is a plain period,
// not a backoff ladder: each retry is a full replan whose stand arms the
// next wait only if it dies the same way, so the ladder would live
// across standPump invocations with no owner. Thirty seconds bounds a
// persistently dead fleet at two dial fan-outs a minute — the same
// cadence class as the subscription liveness ladder's ceiling and
// replanQuietPeriod — while a pool that recovers (browser tab network
// up a second late) is caught on the first tick. A var so tests can
// shorten it; the debouncer's quiet seam is the same shape.
var pumpRestandPeriod = 30 * time.Second

// pumpRestandReplan is what the dead-pump retry fires; production wires
// it to replanNetPump, and a test stands its own harness pump instead —
// the same seam shape as pumpReplanDebouncer.replan. Assigned in init
// rather than at the declaration: the direct form closes a compile-time
// initialization cycle (pumpRestandReplan -> replanNetPump -> standPump
// -> restandDeadPump -> pumpRestandReplan).
var pumpRestandReplan func()

func init() { pumpRestandReplan = replanNetPump }

// restandDeadPump retries a pump stand that came up with zero live
// subscriptions (see standPump's failure branch for why nothing else
// would). One timer, one replan, exit: if the replanned stand dies the
// same way, its own failure path arms the next wait, so retries chain
// through the stands rather than loop here. The supersession check is
// the same one standPump makes: any replan that ran while we waited —
// a pin, a follow, a convergence gain, the previous dead stand's own
// retry — moved pumpGen past our gen, and that stand owns its own
// retry; firing ours anyway would tear its pump right back down.
func restandDeadPump(gen uint64, done chan struct{}) {
	t := time.NewTimer(pumpRestandPeriod)
	defer t.Stop()
	select {
	case <-done:
		return
	case <-t.C:
	}
	pumpMu.Lock()
	superseded := gen != pumpGen
	pumpMu.Unlock()
	if superseded {
		return
	}
	log.Printf("ingestion pump stood with no live relays; re-planning (dead-fleet retry)")
	pumpRestandReplan()
}

// engineConfigSpec is InitEngine's configuration wire shape. SealedKey
// and DbDsn exist for hosts with no writable filesystem — see
// accountFor and NewStore below. The four account fields (Password,
// CreateAccount, Restore, SealedKey) are user-testing ticket 05's, and the
// secret-bearing ones are blanked before a config is ever logged.
type engineConfigSpec struct {
	DataDir string `json:"dataDir"`
	// Anonymous boots a public-read-only, session-only node: an ephemeral
	// signer, an in-memory database, and the operation allowlist in anonymous.go.
	Anonymous bool `json:"anonymous,omitempty"`
	// Availability enables a family device's serving role. Roster is one
	// master-signed kind-11007 event; the booting device must be active in it.
	Availability *availabilitySpec `json:"availability,omitempty"`
	// MediaCacheBudgetMB overrides the default media cache ceiling
	// (the unpinned blob tier's byte cap). 0 keeps the built-in
	// default; negative disables eviction entirely (unbounded cache —
	// the disk-class tier's explicit choice).
	// BlossomServer is the BUD-02 mirror composer-created attachments
	// upload to in the put fan-out (media-webrtc tickets 06/07). Empty
	// (the default) keeps puts P2P-only: no HTTP URL in the post's
	// imeta, no upload attempt.
	BlossomServer      string `json:"blossomServer"`
	MediaCacheBudgetMB int64  `json:"mediaCacheBudgetMB"`
	// DisabledModules omits modules from the engine entirely (focus
	// mode): their ops answer "unknown module", their subscriptions
	// never stand, the frontend hides their entry points via the
	// registry introspection. This list disables OTHER optional modules;
	// wiki and community (fact checks) are always discontinued since
	// 2026-11-15, not an opt-out via an empty list here.
	DisabledModules []string `json:"disabledModules"`
	// DbDsn, when set, replaces the default DataDir/hyfae_v3.db store
	// path. The browser tier's worker passes the OPFS DSN
	// ("file:hyfae_v3.db?vfs=opfs" — the VFS the js build's driver
	// registers); test harnesses pass ":memory:". Native builds leave
	// it unset and keep the file path.
	DbDsn string `json:"dbDsn"`
	// DisableBootstrapRelays pre-seeds an off-verdict for every
	// DefaultBootstrapRelays seed before the engine starts (test
	// isolation, lvp-finishing ticket 02): the relay module's
	// Provision restores the verdicts into the view before the
	// standing pump stands, so a hermetic test engine dials nothing.
	// Production never sets it.
	DisableBootstrapRelays bool `json:"disableBootstrapRelays"`
	// MediaHTTPAllowPrivate lifts the HTTP fetch source's
	// public-address-only gate (media/http.go's AllowPrivate) for this
	// boot: a hermetic test harness serves its mirror on loopback —
	// the sim tier's documented posture, never a production one (a
	// wire-authored URL pointing at loopback is a probe of whatever
	// the host can reach). The same tier-scoped exception the sim
	// composition sets directly; production leaves it unset.
	MediaHTTPAllowPrivate bool `json:"mediaHttpAllowPrivate,omitempty"`
	// VerboseLogging asks for the widened log sink: every record, including
	// Info and Debug, forwarded with all its attrs, into the on-screen
	// diagnostics buffer and the console — and into nothing that leaves the
	// device (relays-as-trackers ticket 08, decision 11).
	//
	// hyfdebug builds only. A release build has no code that reads this field's
	// value — log_sink.go's applyVerboseLoggingConfig reports the request and
	// ignores it — so the field cannot widen a shipped build's output, and a
	// tester's config that asked for it is told it was not honoured rather than
	// quietly doing nothing.
	//
	// Off at boot in every build, this one included: InitEngine applies the
	// config on every boot and the zero value is off, so verbose is always a
	// deliberate, per-session choice rather than something a dev build drifted
	// into.
	VerboseLogging bool `json:"verboseLogging"`
	// MediaWebrtc configures ADR 0038's direct-peer media tier.
	// An absent section or an absent enabled flag both mean the default:
	// ON (the cohort ship posture — the runtime off-switch is this field,
	// not a code change). StunUrls replaces the default public STUN list;
	// an explicit empty list means host candidates only, a lab posture and
	// not a shipping one, and TURN is not a field here because TURN does
	// not exist in this design (no form of it — the ADR says so in
	// writing). A -tags nowebrtc build excludes the tier outright and says
	// so once in the boot log rather than obeying the flag.
	//
	MediaWebrtc *mediaWebrtcSpec `json:"mediaWebrtc"`
	// TrustGating is relays-as-trackers ticket 05's serving gate: whether this
	// node answers a peer it has no evidence about at all, and how many bytes it
	// hands a stranger inside a welcome window.
	//
	// An absent section or an absent enabled flag both mean the default: GATED.
	// That direction is the point — serving strangers is the thing that needs a
	// reason, so the gate ships on and this field is the way back, not the way in
	// (the shape webrtcTierEnabled established for the same reason).
	//
	// "enabled": false restores the pre-ticket node exactly: no policy installed,
	// every peer served, and the legacy "trust-gate" decline string on any refusal
	// rather than the new reasons — which is also how a snapshot tells an
	// un-migrated host from one that turned this flag off. It does not disable
	// relay subscriptions or ordinary sync, which the gate was never part of: a
	// fresh client still bootstraps from relays either way.
	TrustGating *trustGatingSpec `json:"trustGating"`
	// Password is the passphrase that opens (or creates) this device's sealed
	// key — user-testing ticket 05. It travels through the config because
	// InitEngine is synchronous: the tiers that would have to ask a human for
	// it asynchronously ask before calling hy_init, and the lock screen is the
	// screen that comes up when this field is empty and a key needs opening.
	// Never logged: redactedConfigJSON blanks it on the wasm tier, and nothing
	// else prints a config.
	Password string `json:"password"`
	// AccountPubkey is the picker's answer (multi-account ticket 02): which of
	// this device's accounts an unlock opens. Empty means "the only one there
	// is" - the pre-slots shape, kept so a host one ticket behind the picker
	// unlocks its single account exactly as before. Several slots and no
	// selector is choose-account, a selector naming nothing is no-such-account,
	// and both are the gate's cue to show the list rather than a field.
	AccountPubkey string `json:"accountPubkey"`
	// Slots is the js tier's account list (multi-account ticket 03): the
	// picker records the bridge keeps per pubkey in IndexedDB, public halves
	// only - the chosen slot's envelope crosses separately, as SealedKey,
	// because a synchronous hy_init cannot await one storage read per record.
	// Native builds ignore it: the slot directories under DataDir are their
	// picker, and a config that could restate that list would be a second
	// source of truth about the same fact.
	Slots []Slot `json:"slots"`
	// CreateAccount asks for a brand-new key, sealed under Password. The only
	// path that generates, and it refuses outright when this device already has
	// an account (see resolveAccount) rather than replacing it.
	CreateAccount bool `json:"createAccount"`
	// Restore is a recovery phrase the user typed, adopted as this device's
	// account and sealed under Password. It is the only way a legacy plaintext
	// key — the file, or the IndexedDB entry above — becomes an account.
	Restore string `json:"restore"`
	// SealedKey is the js tier's pre-loaded envelope: read out of IndexedDB by
	// the worker host before init, for the same synchronous reason the plaintext
	// key was passed that way. A newly sealed key leaves the same way, through
	// the hyfaeNewSealedKey global (identity_js.go). Native builds ignore it and
	// read DataDir/identity.sealed.json.
	SealedKey string `json:"sealedKey"`
	// Ncryptsec is a NIP-49 encrypted backup of a private key, offered once at
	// boot to adopt an account from a password manager or a file (ADR 0040,
	// key-custody ticket 01). Like Restore it is something the user supplied
	// rather than a device's own key, so both tiers accept it; unlike SealedKey it
	// is not this device's state, and it is never written back anywhere.
	Ncryptsec string `json:"ncryptsec"`
	// NcryptsecPassword opens Ncryptsec. A different secret from Password, on
	// purpose: Password can be re-seated by identity.changePassword while the
	// export password is baked into a backup the user keeps forever, so making
	// them the same string would date every backup the first time a passphrase
	// changes. One-shot; never stored; never logged.
	NcryptsecPassword string `json:"ncryptsecPassword"`
	// IdentityMode selects between the local-key identity ("local",
	// the default) and the browser extension identity ("extension",
	// ADR 0027/NIP-07: the engine signs and encrypts through
	// window.nostr, and Pubkey below carries the extension's key —
	// resolved by the bridge before init, because the extension
	// API is async and InitEngine is not). js-build only; native
	// builds ignore both fields and always use the local identity.
	IdentityMode string `json:"identityMode"`
	// Pubkey is the extension identity's public key when
	// IdentityMode is "extension" (ignored otherwise).
	Pubkey string `json:"pubkey"`
}

// mediaWebrtcSpec is the MediaWebrtc config section: three-state on/
// off (nil = default on), a STUN list override, and — ticket 07's
// resolved decision — an optional TURN relay list for the fraction of
// peers where direct ICE fails (ADR 0038's no-TURN posture amended:
// TURN serves only those pairs; HTTP/Blossom remains the final
// fallback). TURN entries are structured (url + username/credential
// fields) — the userinfo-in-URL shape turn:user:pass@host is rejected
// by the browser's RTCPeerConnection constructor and unparseable by
// pion's native ParseURI. WebRTC is exclusively the media-blob
// transport.
type mediaWebrtcSpec struct {
	Enabled     *bool              `json:"enabled"`
	StunUrls    []string           `json:"stunUrls"`
	TurnServers []media.TurnServer `json:"turnServers"`
}

// trustGatingSpec is the TrustGating config section: three-state on/off, nil
// meaning the default (on), and nothing else — the budget constants the gate
// spends live in pkg/v3/network/budgets.go and are not host-tunable, because a
// per-node budget is a protocol parameter the moment another node's behaviour
// depends on it. Field docs live on the config struct entry above.
type trustGatingSpec struct {
	Enabled *bool `json:"enabled"`
}

// accountFor (called below, at the one place boot needs an identity) is the
// build-tagged account seam: the native twin (identity_other.go) opens
// DataDir/identity.sealed.json with the config's passphrase; the js twin
// (identity_js.go) opens the envelope the worker pre-loaded from IndexedDB, or —
// when the config selects the extension identity (ADR 0027) — returns the
// extension signer bridging to window.nostr. The policy those two share
// (account.go) is what decides "locked" from "no account" from "wrong
// passphrase" from "a plaintext key we will not read", so the primary tier and
// the disk tiers cannot answer those questions differently. Both twins keep
// pkg/v3/identity storage-free — this composition root is its caller-side
// persistence, per that package's own contract.

// newNetworkPublisher builds the real relay-connected messaging.Publisher
// every module's Context.Publish/Seal sends through: a day-zero
// ConnectionManager that converges toward better-coverage relays as it
// learns which relays followed people use, starting from
// network.DefaultBootstrapRelays — exactly ticket 04's own established
// construction, reused here rather than re-invented. The
// ConnectionManager and Convergence are stored in package-level
// variables so ShutdownEngine can tear both down; without that, every
// InitEngine call (including in tests) would leak Convergence's
// goroutine and every relay connection it opened indefinitely.
//
// Convergence.Start() cannot currently fail (it only ever returns nil —
// see its own implementation), so the error check below is a defensive
// no-op today, kept so a future Start that can genuinely fail doesn't
// silently pass unnoticed here.
func newNetworkPublisher(self string, store repository.Store) network.EnginePublisher {
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)

	// The trust oracle (the sweep's security H1): peer relay signals
	// (congestion, migration, relay verdicts) are trust-gated — without
	// an oracle the gate accepts every stranger, letting a single
	// foreign congestion notice demote a relay and two colluding keys
	// mark relays wiped-content or dead. The oracle reads the WoT
	// engine's overall projected score (the same axis the moderation
	// module's trusted/untrusted split uses), thresholded at
	// ServingTrustLine — the same band TrustGated.Decide already uses
	// for ingest classification.
	netTrustCache = &wotTrustEngineCache{store: store}
	trustEngineCache := netTrustCache
	view.SetTrustOracle(wotTrustOracle{cache: trustEngineCache}, network.ServingTrustLine)
	// Notice-trust reader (post-notice forwarding ticket 02): the
	// covered-set gate adopts a forwarder claim only when the claimant's
	// fn:notifications standing clears ServingTrustLine — the same threshold
	// the oracle above uses for the global axis, applied to the notice
	// truthfulness axis the audit path accrues. Same rehydrate-per-call
	// shape: the read rides emission-gated signals, not a hot path, and a
	// nil-safe fail-closed 0 keeps an unreadable graph from adopting anything.
	view.SetNoticeTrustReader(wotNoticeTrustReader{cache: trustEngineCache}.NoticeTrust)

	// Network-pooling ticket 01: the NIP-11 facts fetcher, installed on
	// every tier but only usable where real HTTP sockets exist — the js
	// tier has no direct socket shape, and there a nil fetcher (the view's
	// default) keeps every dial-triggered fetch a no-op, the documented
	// browser-tier posture.
	if runtime.GOOS != "js" {
		view.SetNIP11Fetcher(network.NewHTTPNIP11Fetcher(15 * time.Second))
	}

	// The live follow graph — the audience coverage selection, convergence,
	// and the rendezvous module's coverage.get all read. Ticket 25 (follow
	// module) will populate it over the wire; today it starts empty, which
	// every consumer already handles (nil was the pre-24 state).
	follows := social.NewFollowGraph()

	conn := network.NewConnectionManager(network.NewRendezvous(view, self, follows), view)
	conn.EnableHomeAnchors()
	// The resource policy's outgoing-bytes charge rides the dialer the
	// seam provides: SetDialerByteMeter edits the WSS dialer's meter
	// field in place, so the tests' noopDialer (and any future
	// transport) keeps standing while a WSS dialer learns to charge.
	// initResourcePolicy ran before this line, so the meter is armed;
	// the closure reads the policy host's meter (nil when there is no
	// settings store — the cap-less default), and its nil-guard keeps a
	// nil meter a no-op either way.
	outMeter := func(n int64) {
		withResource(func(r *resourcePolicyHost) {
			if r.meter != nil && n > 0 {
				r.meter.Add(n, time.Now())
			}
		})
	}
	SetDialerByteMeter(outMeter)
	conn.RegisterDialer(peerDialer())
	if journal, ok := store.(network.ResponseJournal); ok {
		conn.SetResponseJournal(journal)
	}
	netView = view
	netConn = conn
	netFollows = follows
	// The recorder exists before any component that reports to it, so an
	// increment during boot lands somewhere instead of being lost — and
	// before netStateHost's op can be reached, which is the same instant the
	// engine map is built.
	netState = network.NewNetState(view, conn)

	// The durable tag-activity atlas (network-resilience ticket 02): a
	// client that previously found a tag on relays A, B and C must not
	// forget that evidence at restart. Seed happens here, at view
	// creation, before the first plan read; the flush rides the
	// healer's one-minute tick (wired at its construction below). A
	// store without the atlas keeps the pre-ticket in-memory-only
	// behavior.
	if atlas := tagActivityAtlas(store); atlas != nil {
		view.SeedTagActivity(context.Background(), atlas)
	}

	// The single outbound publish path with retry (DeliveryQueue's own
	// contract) that the rendezvous module's wantlist.broadcast sends
	// through, and the backfill's relay-coordination fetch requests re-use.
	queue := network.NewDeliveryQueue(conn)
	netQueue = queue
	if err := queue.Start(); err != nil {
		log.Printf("Failed to start delivery queue: %v\n", err)
	}

	convergence = network.NewConvergence(conn, view, self, follows)
	// The failover service (relays-as-trackers ticket 03) is wired here,
	// before any module Provision dials a pin: SetDialWatcher is
	// composition-time, and a dial that happened before the watcher was
	// installed is a failure the trigger never counted. The wiring is the
	// canary's shape — the watcher feeds the window, the window's
	// transition into degraded kicks convergence, and convergence reads
	// the service's profile budget and fallback ladder.
	netFailover = network.NewFailover(conn, view, self)
	netFailoverPtr.Store(netFailover)
	view.SetDialWatcher(netFailover)
	netFailover.SetKick(convergence.Kick)
	convergence.SetFailover(netFailover)
	if err := convergence.Start(); err != nil {
		log.Printf("Failed start relay convergence: %v\n", err)
	}
	if err := netFailover.Start(); err != nil {
		log.Printf("Failed start relay failover: %v\n", err)
	}

	return network.EnginePublisher{Conn: conn, Queue: queue}
}

// startBackfill builds and starts the historical-fetch machinery over the
// live network handles (ticket 24: it existed and was tested in
// pkg/v3/network, but nothing in this composition root ever instantiated
// it, so archive-mode backfill never fired). store/sink layering follows
// NewBackfill's own contract: gap detection and held-content checks see
// the merged view (repository first — its copy is the canonical one).
// The sink is a network.DispatchSink (relay-scale ticket 01): a fetched
// note lands in the cache AND reaches the engine through DeliverEvent —
// the same entry point the pump uses, so modules persist it the way they
// persist anything observed on the wire; the bare-cache sink this used to
// be informed serving and dedup but never healed a module (finding
// RL-S 6). The pump's cache writes put the refused classes (a comment
// dropped for a missing root, an FK-refused rating) into that same cache,
// and the sink's replay re-feeds them once the fetched parent lands.
//
// User-search ticket 01 also closes the production gap this root never
// filled on the responder side: the wantlist two-phase protocol's Fulfiller
// and Subscriber were likewise test-only (newNode in e2e_test.go was the
// only wiring that ever existed), so no production node answered anyone's
// want-list — tag-range backfills, cold wiki fetches, and name-searches
// alike broadcast into a network where every peer ignored them. The
// coordination leg here is that wiring: a Subscriber standing on the
// coordination kinds (30008/21001/21003/21004/21005 plus congestion and
// migration — the want-list leg moved from 21000 to 30008 under relays-as-
// trackers ticket 12), its Fulfiller answering over the same merged source the
// backfill reads, its Requester feeding Have answers back to the Backfill
// so a broadcast's own originator sees the responses. The Fulfiller's
// name-search hook resolves against the repository's node search — the
// peers-run-their-own-local-search half of the name-search variant.
//
// Main-functions ticket 05 adds the contribution ledger's writers: the
// Fulfiller's responder-side hook records this node's own serving (peer =
// the local pubkey), and the Backfill's requester-side hook attributes
// markers on our fetch handles to the serving peer. Both append to the
// store's contribution_ledger, the fn:contribution axis's raw material.
// wotTrustEngineCache memoizes the rehydrated engine behind the trust
// readers. The rehydrate-per-call assumption in the oracle's old doc
// ("the read rides emission-gated signals, not a hot path") was wrong
// about the coverage gate: wireClaimQualifiesLocked runs under v.mu —
// per claimant, per ingest — and one rehydrate is hundreds of
// synchronous store reads, so on the wasm tier every v.mu acquisition
// serialized behind a seconds-long graph rebuild and the whole pump
// chain drained at 0.3 notes/sec (the funnel counters' own trace note
// names "some v.mu holder taking seconds per acquisition"; the
// rehydrate bench in rehydrate_cost_test.go pinned the shape). A 1s
// TTL turns the hot path into one rehydrate per second: trust scores
// move through decay and rating writes at human pace, so a second of
// staleness is invisible, and a nil-safe fail-closed read keeps an
// unreadable graph from adopting anything.
type wotTrustEngineCache struct {
	store repository.Store

	mu       sync.Mutex
	engine   *wot.WoTEngine
	loadedAt time.Time
}

// wotTrustEngineTTL is the cached engine's freshness window. One real
// rehydrate per window, whatever the call rate.
const wotTrustEngineTTL = time.Second

func (w *wotTrustEngineCache) load() (*wot.WoTEngine, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.engine != nil && time.Since(w.loadedAt) < wotTrustEngineTTL {
		return w.engine, nil
	}
	e, err := wot.Rehydrate(context.Background(), w.store.WoT())
	if err != nil {
		return nil, err
	}
	w.engine = e
	w.loadedAt = time.Now()
	return e, nil
}

// wotTrustOracle adapts the WoT engine's overall projected score to the
// network layer's TrustOracle interface. The engine rides the shared
// cache: a rehydrate-per-call read under v.mu was the pump chain's
// 0.3-notes/sec drain (see wotTrustEngineCache).
type wotTrustOracle struct {
	cache *wotTrustEngineCache
}

func (w wotTrustOracle) Trust(pubkey string) float64 {
	engine, err := w.cache.load()
	if err != nil {
		return 0
	}
	score, _ := engine.GetScore("", pubkey)
	return score
}

// wotNoticeTrustReader adapts the WoT engine's fn:notifications axis to
// the network layer's notice-trust reader (the covered-set gate's
// adoption threshold, ticket 02 of the forwarding ticket). Fail-closed by
// the same logic as the oracle above: an unreadable graph or a pubkey
// with no notice history reads 0, under ServingTrustLine, so nothing is
// adoptable on a maybe — a forwarder earns the axis through the audit
// path, not through absence of evidence against it.
type wotNoticeTrustReader struct {
	cache *wotTrustEngineCache
}

func (w wotNoticeTrustReader) NoticeTrust(pubkey string) float64 {
	engine, err := w.cache.load()
	if err != nil {
		return 0
	}
	score, _ := engine.GetScore(v3noticetrust.NoticeTrustTag, pubkey)
	return score
}

// contentSearchIDs is one content-search pass, split out of the
// SetContentSearcher closure in startBackfill so that closure's retry
// loop stays readable. The want selects one primary content kind.
func contentSearchIDs(store repository.Store, query string, kind int, limit int) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if !network.IsPrimaryContentKind(kind) {
		return nil, nil
	}
	var posts []network.Note
	var err error
	if reader, ok := store.Notes().(repository.KindContentSearchRepository); ok {
		posts, err = reader.SearchPostsKind(ctx, query, kind, limit)
	} else {
		posts, err = store.Notes().SearchPosts(ctx, query, limit)
	}
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(posts))
	for _, post := range posts {
		if post.Kind == kind {
			ids = append(ids, post.ID)
		}
	}
	return ids, nil
}

func startBackfill(self social.Contact, store repository.Store, signer network.SignerOfEvents, config engineConfigSpec, noticeWants network.NoticeWantObserver) *network.Backfill {
	source := network.NewMultiSource(repobridge.New(store), netNotes)
	// One source answers every relay request, so serving and fetching observe the
	// same view of what this node holds.
	// The engine is built after this function runs, so the delivery leg
	// reads the global at dispatch time, not capture time — a fetched
	// note can only arrive once a relay connection exists, which is well
	// after init assigned eng.
	sink := &network.DispatchSink{
		Store: netNotes,
		// The background ingest pacer (the 2026-11-24 live-relay
		// measurement): a fresh account's backfill drove the pipeline at
		// 70-106% of a core for minutes. The budget's rate meters the
		// sweep's own loop — usefulness (the backfill still drains) at a
		// resource cost a laptop can idle through.
		Pace: rate.NewLimiter(rate.Limit(network.BudgetBackgroundAdmitPerSecond), network.BudgetBackgroundAdmitBurst),
		Deliver: func(evt *nostr.Event) {
			if eng != nil {
				// The wire seam (the sweep's security M6): backfill
				// answers are wire bytes like any other — verified here,
				// not assumed verified upstream.
				eng.DeliverWireEvent(evt)
			}
		},
	}
	// The resource policy's re-pacing target: the limiter itself, not a
	// copy — a posture change SetLimits this instance in place.
	netSinkPace = sink.Pace
	b := network.NewBackfill(netConn, source, sink, self, netQueue)
	// The coordination events this node sends (want-lists, fetch requests)
	// are nostr events like any other: unsigned, the WSS publish path
	// refuses them and every relay-coordination request dies before it leaves the process.
	// Same device identity as every event this node signs — the From an
	// answering peer stamps is the verified signer.
	b.Signer = signer
	// Completed requests persist beside the content that satisfied them.
	// optional capability assertion keeps repository.Store's test fakes narrow;
	// production SQLStore exposes RequestHistoryStore explicitly.
	if historyStore, ok := store.(repository.RequestHistoryStore); ok {
		b.SetRequestHistory(historyStore.RequestHistory())
	}
	// Notice-subscription want projection (notification-forwarding ticket 03):
	// the persisted ledger of subscribed notice scopes Backfill publishes
	// wants from — once per subscription change, retracted on unsubscribe —
	// same capability-assertion posture as RequestHistoryStore.
	if subWants, ok := store.(interface {
		SubscriptionWants() network.SubscriptionWantLedger
	}); ok {
		b.SetSubscriptionWants(subWants.SubscriptionWants())
	}
	// The want lease's release half (subscription-liveness ticket 08): a
	// retracted want clears its durable response-journal rows and listener
	// interest at the same moment the retraction leaves, so a restart never
	// reattaches a listener for a want that no longer stands.
	b.SetWantResponseLease(netConn.PrepareWantResponse, netConn.CompleteResponse)
	// The thread-home routing half (subscription-liveness ticket 03): a
	// RefEvents-shaped want (the durable thread watch) rides the root's
	// own origins — the hub the replies actually live on.
	b.SetWantOrigins(func(ctx context.Context, noteID string) ([]string, error) {
		return store.Notes().OriginsFor(ctx, noteID)
	})
	// The follow-roster batch's peer source (subscription-liveness
	// ticket 09): the mutual follow edges from the live graph — the
	// co-followers who both read this node and are known to it. The
	// batch rides the sweep at most once per FollowReconcileWindow.
	b.SetCofollowers(func() []string { return netFollows.Mutuals(self.Node.Pubkey) })
	// Incoming follow editions ride the ordinary sweep, not an extra startup
	// dial or relay subscription that would hold boot/shutdown open.
	b.SetFollowerSource(func() string { return self.Node.Pubkey })
	if err := b.Start(); err != nil {
		log.Printf("Failed to start backfill: %v\n", err)
	}

	recordContribution := func(peer string, ids []string, kind string, requester string) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		raw, err := json.Marshal(ids)
		if err != nil {
			return
		}
		entry := repository.ContributionEntry{Peer: peer, NoteIDs: string(raw), Weight: 1, Kind: kind, Requester: requester}
		if err := store.Contributions().RecordContribution(ctx, entry); err != nil {
			log.Printf("Contribution ledger write: %v\n", err)
		}
	}
	// recordParticipation is the participation ledger's writer
	// (relays-as-trackers ticket 05): the verified event lands in its UTC
	// day bucket — upsert-add, retention and peer cap inside the write.
	// A store without the ledger (a test fake) records nothing: the
	// optional capability assertion keeps the fakes narrow.
	recordParticipation := func(rec network.ParticipationRecord) {
		if rec.At.IsZero() {
			rec.At = time.Now()
		}
		participation, ok := store.(repository.ParticipationStore)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := participation.Participation().Record(ctx, repository.ParticipationEntry{
			Peer:      rec.Peer,
			Direction: string(rec.Direction),
			Plane:     string(rec.Plane),
			Day:       repository.ParticipationDay(rec.At),
			Items:     int64(rec.Items),
			Bytes:     rec.Bytes,
			Requests:  int64(rec.Requests),
			Answered:  int64(rec.Answered),
			Declined:  int64(rec.Declined),
		}); err != nil {
			log.Printf("Participation ledger write: %v\n", err)
		}
	}
	// Measured usefulness (relays-as-trackers ticket 03): the relay credit that
	// breaks ties in coverage selection, and the peer credit ticket 04's direct
	// fetcher will rank candidates by. The peer leg hangs off the requester hook
	// alone — the responder side below files our own serving under our own
	// pubkey, which says nothing about a peer we might ask.
	peerRank, relayRank := wireUsefulness(netView, b, netState, store.Contributions(), netFollows, self.Node.Pubkey)
	if netFailover != nil {
		// The failover service's 5% route-rank term reads the same relay
		// credit the coverage tie-break reads (relays-as-trackers ticket
		// 03): one measurement, not a second opinion. The ranker's own
		// saturation cap is the normalizer's 1.0.
		netFailover.SetParticipation(func(relayID string) float64 {
			s := relayRank.Score(relayID)
			if s >= network.UsefulnessCredit {
				return 1
			}
			return s / network.UsefulnessCredit
		})
		// A convergence pass that gains a relay — a failover fallback
		// that just made the node reachable again — also sweeps for the
		// content missed while the old plan was down (relays-as-trackers
		// ticket 03's re-stand rule): the same growth signal the pump
		// replans on tells the backfill to fill the gap the outage
		// opened.
		convergence.OnConverged(func() {
			if netBackfill != nil {
				netBackfill.Kick()
			}
		})
	}
	b.SetServedRecorder(func(peer string, ids []string) {
		recordContribution(peer, ids, repository.ContributionKindEvent, "")
		peerRank.RecordServed(network.PeerID(peer), ids)
		recordIncomingEvents(peer, ids)
	})
	// People-discovery ticket 01: a Have answering one of this node's
	// tag-shaped wants records the answering peer as serving that tag
	// — the evidence the people read outranks plain posting on.
	b.SetPeerServeRecorder(netView.RecordPeerServe)
	// Name-search completion (user-search fix 2026-11-22): a Have answering
	// one of OUR name-search wants names the kind-0 authors. The fetch
	// handshake's verbatim publish dies on our own pump watermark for any
	// profile older than this session, so the profiles come through the
	// recent-mode metadata query profile.fetch established — the no-since
	// shape the relay-list backfill rides — and ingest into the nodes
	// table the searcher's re-query reads.
	b.SetNameSearchProfileFetcher(func(query string, authors []string) {
		if eng == nil {
			return // pre-boot Have: the engine dispatch does not exist yet
		}
		payload, err := json.Marshal(v3profile.FetchRequest{Pubkeys: authors})
		if err != nil {
			return
		}
		if _, err := eng.Handle(context.Background(), "profile", "fetch", payload); err != nil {
			log.Printf("Name-search profile fetch: %v\n", err)
		}
	})
	// The same reason the ledger gets a recorder: this component's emissions
	// and answers are the "reading" panel of net.state, and nobody else sees
	// them (ticket 08).
	b.SetCoordRecorder(netState)

	ful := network.NewFulfiller(netConn, source, self)
	// Answers (Have, FulfillmentMarker, FetchReject) are nostr events too —
	// unsigned, the relay refuses them and the requester never hears back.
	ful.Signer = signer
	ful.SetNameSearcher(func(query string, limit int) []string {
		// The lookup rides the store's single pooled connection. An
		// ingest burst (a backfill's event storm, a relay reconnect's
		// replay) holds that connection for seconds, the search waits
		// for it, and its context dies mid-wait — modernc surfaces the
		// ctx cancel as SQLITE_INTERRUPT. One bounded retry: the burst
		// is finite, and a second attempt lands after it. A search that
		// dies twice answers no-hits (the honest answer it can still
		// give), and the log line says so — a want that always misses
		// because of contention must not look like an empty index.
		for attempt := 1; ; attempt++ {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			ids, err := store.Nodes().SearchEventIDs(ctx, query, limit)
			cancel()
			if err == nil {
				return ids
			}
			log.Printf("Name-search answer (attempt %d): %v\n", attempt, err)
			if attempt >= 2 || !strings.Contains(err.Error(), "interrupted") {
				return nil
			}
			time.Sleep(time.Second)
		}
	})
	// Content search is the same discovery protocol with a different local
	// index selected by Kinds. Only this peer's own cached posts/revisions
	// can answer; the ordinary Have/fetch exchange remains responsible for
	// moving the signed originals to the requester (full-text-search 02).
	// Same single-connection contention as the name searcher above: one
	// bounded retry on SQLITE_INTERRUPT, honest no-hits after that.
	ful.SetContentSearcher(func(query string, kind int, limit int) []string {
		// contentSearchIDs owns the per-attempt context; this loop owns
		// only the retry discipline around it.
		for attempt := 1; ; attempt++ {
			ids, err := contentSearchIDs(store, query, kind, limit)
			if err == nil {
				return ids
			}
			log.Printf("Content-search answer (attempt %d): %v\n", attempt, err)
			if attempt >= 2 || !strings.Contains(err.Error(), "interrupted") {
				return nil
			}
			time.Sleep(time.Second)
		}
	})
	// The serving gate (relays-as-trackers ticket 05): who this node answers at
	// all, and how much of each. The adapter is in wire_coordination.go with the
	// rest of the seam — the inputs are the follow graph, the contribution
	// ledger and the trust store, and none of them belong to pkg/v3/network.
	// "trustGating": {"enabled": false} installs nothing and leaves the node
	// serving every peer that asks, as it did before the ticket.
	wireServePolicy(ful, netState, netFollows, peerRank, store.WoT(), self.Node.Pubkey, config)
	// responder-side ledger row: node served peer's fetch, so the row
	// carries the local identity's own pubkey — "own serving" is what the
	// visible contribution summary counts — and, since ticket 09, the
	// requester who asked (the digest's "served N peers" is a count of
	// distinct requesters, both planes).
	ful.SetServeRecorder(func(requester string, ids []string) {
		recordContribution(self.Node.Pubkey, ids, repository.ContributionKindEvent, requester)
	})
	// The participation sink (relays-as-trackers ticket 05): the same
	// delivered fetch as an event-plane out row rides the ledger's own
	// writer, and the fulfiller's want-list outcomes land as relay-plane
	// rows — answered or declined, the service ratio's inputs.
	ful.SetParticipationSink(recordParticipation)
	// blob-plane twin (media-webrtc ticket 09): the WebRTC leg's
	// contribution/participation recorders and its ServeChunks trust gate
	// attach in startWebrtcTier, AFTER relayleg.Stand — this wiring ran
	// while the leg did not exist yet, so the old `netWebrtcLeg != nil`
	// guards here were dead on every boot: the rtc manager kept no gate
	// (allowChunk ungated for every peer) and the blob plane was invisible
	// to both ledgers.
	// The requester-side participation rows (relays-as-trackers ticket
	// 05): the backfill's marker attribution (event plane, in) and the
	// verified Haves that answered this node's own wants (relay plane,
	// in) — the in-direction half of the exchange ratios.
	b.SetParticipationSink(recordParticipation)
	// The serving panel of net.state: wants received, answers sent, and the
	// reason for every refusal (ticket 08).
	ful.SetCoordRecorder(netState)
	// The snapshot reads the backfill's outstanding work through this
	// pointer; the recorder above is the write half of the same object.
	netState.SetBackfill(b)

	sub := network.NewSubscriber(netConn)
	sub.SetSelf(self.Node.Pubkey)
	sub.SetFulfiller(ful)
	sub.SetRequester(b)
	// The negotiation loop's two subscriber-side seams (post-notice
	// forwarding ticket 05): peers' wants reach the forwarder matcher on
	// the path they already take to the fulfiller, and forwarders' acks
	// land on this backfill — the component that owns the want ledger
	// the renegotiation rotations rewrite. noticeWants is the module
	// indirection (it survives an engine-side re-Provision); nil keeps
	// the matcher unwired, which only a composition root without the
	// noticeforward module ever is.
	sub.SetNoticeWantObserver(noticeWants)
	sub.SetSubscriptionAckHandler(b)
	// Ack freshness borrows the family's presence rule: the view's
	// last-seen presence edition per claimant is what keeps an ack
	// credible past its own receipt, so the designated set tracks
	// liveness instead of re-acking on a timer.
	b.SetNoticePresenceReader(netView.ForwarderPresenceAt)
	// Ticket 12's ack bootstrap: every ack the designated set records
	// mirrors into the view's ack-backed claim evidence, so the
	// covered-set gate counts the forwarder the subscriber demand-picked
	// without waiting on claims-and-presence ingestion that can starve
	// (the static-overlay study's finding). The audit path holds an
	// ack-backed claimant accountable, which is why the cross-check is
	// not required here.
	if netView != nil {
		b.SetNoticeAckSink(netView.RecordNoticeAck)
		netView.SetOnNoticeAcksChanged(replanNetPump)
	}
	// The ack ingest gate's trust half: the same overall WoT projection
	// the trust oracle reads, classified through ClassifyTrust — a
	// trusted forwarder's acks are uncapped, a distrusted one's are
	// refused, a stranger's are metered. Rehydrate-per-call cost rides
	// the same bounded path the oracle above documents.
	b.SetNoticeAckTrust(func(pubkey string) network.Verdict {
		return network.ClassifyTrust(wotTrustOracle{cache: netTrustCache}.Trust(pubkey), true)
	})
	// The coordination subscription rides the same handoff as the ingestion
	// pump (see InitEngine's pump block): Subscriber.Subscribe dials every
	// planned relay before it returns, so inline it was a second copy of the
	// app's cold start behind hy_init. Deferring it only delays the moment
	// this node starts answering other people's want-lists by the dial window
	// — the same window in which this node's own pump is not yet standing
	// either — and a peer whose broadcast lands inside it is served by the
	// next one or by the requester's own backfill sweep.
	//
	// The assignment is the delicate part: netSub/netFul are package state
	// that shutdownLocked reads and nils, so it happens under lifecycleMu
	// (which this function's caller holds across InitEngine, hence the
	// goroutine), and only while connRef is still the live ConnectionManager.
	// That comparison is the cycle-identity check — shutdown nils netConn and
	// a later Init replaces it — and standing a responder into a gone cycle
	// would leak a subscription nobody owns, so it is torn down instead.
	connRef := netConn
	go func() {
		if _, err := sub.Subscribe(network.CoordinationFilter()); err != nil {
			log.Printf("Wantlist responder not started (%v) — this node answers no peer requests this session\n", err)
			return
		}
		if err := sub.Start(); err != nil {
			log.Printf("Wantlist responder not started: %v\n", err)
			return
		}
		lifecycleMu.Lock()
		defer lifecycleMu.Unlock()
		if netConn != connRef {
			_ = sub.Stop() // superseded or shut down while we dialed
			_ = ful.Stop() // and the fulfiller it would have owned
			return
		}
		netSubPtr.Store(sub)
		netFul = ful
	}()
	return b
}

// startRelayRobustness stands the relay-robustness machinery
// (main-functions ticket 06): the Healer — whose 1-minute tick now
// carries the per-relay canary — and the Redeliverer its wiped
// verdict triggers. The verdict hook fires both halves: one
// Convergence.Kick (route around the relay now, not on the next
// 5-minute tick) and one Redeliver (re-seed the relay with the last
// month of own posts plus the current state events).
//
// The Healer existed (tested in pkg/v3/network since the connection
// health work) but nothing in this composition root ever started it —
// wiring it here is this ticket's own production gap closed, exactly
// the way ticket 24's startBackfill once was.
//
// The Redeliverer's source is the same merged repo+cache view the
// fireRelayListFetch runs one best-effort rendezvous relayList.fetch
// over the map's people set (the empty request's convention). Both
// FFI-root call sites — the boot-time backfill and the follow-change
// hook — are the same leg, one shared shape instead of two copies.
// errFormat carries the site's log line ("... (%v)" for the boot leg,
// a bare "%v" for the hook), so the two keep their distinct messages
// without distinct bodies.
func fireRelayListFetch(e *v3engine.Engine, errFormat string) {
	payload, err := json.Marshal(v3rendezvous.RelayListFetchRequest{})
	if err != nil {
		return
	}
	if _, err := e.Handle(context.Background(), "rendezvous", "relayList.fetch", payload); err != nil {
		log.Printf(errFormat, err)
	}
}

// fireProfileFetch runs one best-effort profile fetch over the map's
// people set (network-map-v2 ticket 05: the EMPTY request derives
// self + follows ∪ trust targets in the module, so this root never
// carries a copy of the rule). Both FFI-root call sites — the
// boot-time backfill and the follow-change hook — are the same leg,
// one shared shape instead of two copies; errFormat carries the
// site's log line, the fireRelayListFetch convention.
func fireProfileFetch(e *v3engine.Engine, errFormat string) {
	payload, err := json.Marshal(v3profile.FetchRequest{})
	if err != nil {
		return
	}
	if _, err := e.Handle(context.Background(), "profile", "fetch", payload); err != nil {
		log.Printf(errFormat, err)
	}
}

// backfill reads, and its state hook rebuilds the current state
// events from the live module instances (follow list, profile,
// watermark, own relay list) rather than any stored raw: those kinds are
// replaceable, and the builder path signs the *current* edition, so a
// re-push always carries freshest-or-equal content to whatever the
// wiped relay lost. Best-effort and logged throughout, per the
// module layer's own degradation rule.
func startRelayRobustness(self string, store repository.Store,
	followMod *v3follow.Follow, profileMod *v3profile.Profile, rendezvousMod *v3rendezvous.Rendezvous,
	signer network.SignerOfEvents) {
	source := network.NewMultiSource(repobridge.New(store), netNotes)
	redeliverer := network.NewRedeliverer(netConn, source, self, func() []network.Note {
		var revisions []network.Note
		// The state events, newest-replaceable all: each builder signs
		// the current edition fresh, and a missing one (no profile set,
		// no follows, a quiet watermark week) is skipped, not an error —
		// there is nothing to re-push for that kind.
		if evt, ok := profileMod.CurrentMetadata(); ok {
			revisions = append(revisions, network.NoteFromEvent(evt))
		}
		if evt, ok := followMod.CurrentEdition(); ok {
			revisions = append(revisions, network.NoteFromEvent(evt))
		}
		if note, err := rendezvousMod.CurrentWatermark(context.Background()); err == nil {
			revisions = append(revisions, note)
		}
		// Our own relay list too (relays-as-trackers ticket 01): a wiped
		// relay loses the directory entry that says where to find us, and
		// the builder signs the current edition fresh, so the re-push
		// cannot resurrect a set the user has since changed.
		if note, ok := rendezvousMod.CurrentRelayList(context.Background()); ok {
			revisions = append(revisions, note)
		}
		return revisions
	})

	healer := network.NewHealer(netConn, social.Contact{Node: social.NewNode(self, "")}, netQueue)
	// The healer's migration/congestion notices are coordination events
	// like the backfill's requests: unsigned, the WSS publish path
	// refuses them and the heal never reaches a peer (finding RL-S 8).
	healer.Signer = signer
	// The durable tag-activity flush rides the healer's one-minute tick
	// (network-resilience ticket 02): one flush cadence, one place a
	// crash can lose evidence — the minute the store's restart window
	// is not, which is the ticket's own bounded-lossiness decision.
	if atlas := tagActivityAtlas(store); atlas != nil {
		healer.SetTagActivityAtlas(atlas)
	}
	// Read-subscription rebalancing (relays-as-trackers ticket 20, fixing
	// ticket 11): wired through a func adapter, not netSub directly,
	// because netSub is set by startBackfill's own dial goroutine on a
	// separate, later-settling timeline (see its own comment) — by the
	// time this fires (a live congestion tick), netSub is set in every
	// realistic run; a tick that lands in the dial window itself just
	// skips rebalancing once, same posture as emission being disabled.
	healer.SetReadRebalancer(network.ReadRebalancerFunc(func(congested, alt network.Relay) {
		// Lock-free read: this fires from the healer's listener goroutine,
		// and netHealer.Stop() waits for that goroutine while shutdown
		// holds lifecycleMu — taking the lock here deadlocked shutdown.
		sub := netSubPtr.Load()
		if sub != nil {
			sub.RebalanceReads(congested, alt)
		}
	}))
	healer.SetWipedCallback(func(relayID string) {
		convergence.Kick()
		if err := redeliverer.Redeliver(relayID); err != nil {
			log.Printf("Relay robustness: re-seed of wiped relay %s failed: %v\n", relayID, err)
		}
	})
	if err := healer.Start(); err != nil {
		log.Printf("Relay robustness not started: %v\n", err)
		return
	}
	// The automatic advertisement wiring (relays-as-trackers ticket 04):
	// the failover service's promoted set feeds the rendezvous edition, a
	// promotion or rollback tells the module to republish (its debounce is
	// the stability rule), and a migration of one of our own advertised
	// relays emits the kind-11002 the peers' ingest expects — the healer's
	// migration branch's shape, applied on the failure trigger rather than
	// the congestion one. Every closure re-reads the package var through a
	// local: these fire from listener goroutines that can outlive
	// shutdown, and shutdown nils the service — the wiring-time nil check
	// above proves nothing about the call instant.
	if netFailover != nil {
		netFailover.SetOnPromoted(rendezvousMod.RelayListChanged)
		netFailover.SetOnMigration(func(oldRelayID string, replacement network.Relay, role network.RelayType) {
			if replacement.ID == "" {
				return // no resolvable address yet: the local demotion stands, the wire event waits
			}
			m := network.RelayMigration{
				OldRelay:  oldRelayID,
				NewRelay:  replacement.ID,
				Type:      role,
				Addresses: replacement.Addresses,
			}
			view := netView
			queue := netQueue
			if view == nil || queue == nil {
				return // shutdown owns the handles now; the wire event waits
			}
			view.ApplyMigration(network.RelayMigration{
				From: self, OldRelay: oldRelayID, NewRelay: replacement.ID,
				Type: role, Addresses: replacement.Addresses,
			})
			note := m.ToNote(social.Contact{Node: social.NewNode(self, "")})
			signed, err := network.SignNote(signer, note)
			if err != nil {
				log.Printf("Relay migration sign: %v\n", err)
				return
			}
			// Same handoff rule as wantlist.broadcast: Enqueue's immediate
			// attempt can block on an unreachable relay, and this call is
			// best-effort.
			go queue.Enqueue(signed)
		})
		rendezvousMod.SetAutomaticRelays(func(ctx context.Context) []network.StableRoute {
			if f := netFailoverPtr.Load(); f != nil {
				return f.StableAutomatic()
			}
			return nil // shutdown took the service; the edition is pin-only
		})
	}
	netHealer = healer
}

// requestState is registered before its request enters reqQueue, so a cancel
// can never pass an ID the event loop has not made cancellable yet. The
// delivery lock also orders cancellation against the final event: once
// CancelRequest returns, that request cannot emit a late answer.
type requestState struct {
	request     EngineRequest
	ctx         context.Context
	cancel      context.CancelFunc
	intentKey   string
	interactive bool
	dedupeKey   string
	enqueuedAt  time.Time

	deliveryMu sync.Mutex
	cancelled  bool
	completed  bool
	finished   bool
	waiters    []*requestState
}

var (
	requestRegistryMu sync.Mutex
	requestRegistry   = make(map[int]*requestState)
)

func newRequestState(req EngineRequest) *requestState {
	ctx, cancel := context.WithCancel(context.Background())
	return &requestState{request: req, ctx: ctx, cancel: cancel, enqueuedAt: time.Now()}
}

// requestMeta is parsed once per request: `_intent` scopes latest-wins
// foreground reads, `_priority: "interactive"` marks latency-sensitive
// queries that must outrun visible feed reads. Both are wire metadata,
// ignored by module handlers.
func requestMeta(req EngineRequest) (intentKey string, interactive bool) {
	if req.Type != "query" || len(req.Payload) == 0 {
		return "", false
	}
	var meta struct {
		Intent   string `json:"_intent"`
		Priority string `json:"_priority"`
	}
	if json.Unmarshal(req.Payload, &meta) != nil {
		return "", false
	}
	return strings.TrimSpace(meta.Intent), strings.TrimSpace(meta.Priority) == "interactive"
}

// requestDedupeKey identifies an exact intent-scoped read. Different cursor
// or filter payloads intentionally produce different keys and supersede rather
// than share execution. Raw payload equality is sufficient for one producer's
// canonical request encoding and never coalesces merely similar reads.
func requestDedupeKey(req EngineRequest, intentKey string) string {
	if req.Type != "query" || intentKey == "" {
		return ""
	}
	digest := sha256.New()
	_, _ = digest.Write([]byte(req.Module))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write([]byte(req.Operation))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write(req.Payload)
	return hex.EncodeToString(digest.Sum(nil))
}

// EnqueueRequest parses and registers a request before handing it to the event
// loop. It returns false for malformed JSON, a duplicate outstanding ID, a
// torn-down engine, or a full 100-slot buffer.
func EnqueueRequest(reqJSON string) bool {
	var req EngineRequest
	if err := json.Unmarshal([]byte(reqJSON), &req); err != nil {
		log.Printf("Failed to parse request: %v\n", err)
		return false
	}
	intentKey, interactive := requestMeta(req)
	state := newRequestState(req)
	if anonymousSession && !anonymousOperationAllowed(req.Module, req.Operation) {
		emitError(state, "anonymous: this action needs an account")
		state.finish()
		return true
	}
	if availabilitySession && !availabilityOperationAllowed(req) {
		emitError(state, "availability: operation is outside this node's serving role")
		state.finish()
		return true
	}
	state.intentKey = intentKey
	state.interactive = interactive
	state.dedupeKey = requestDedupeKey(req, intentKey)

	// Keep the lifecycle lock through the non-blocking send. Shutdown therefore
	// cannot retire the queue between its snapshot and acceptance.
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()
	q := reqQueue
	if q == nil {
		state.cancel()
		return false
	}
	requestRegistryMu.Lock()
	defer requestRegistryMu.Unlock()
	if _, exists := requestRegistry[req.RequestID]; exists {
		state.cancel()
		log.Printf("Request ID %d is already outstanding, refusing duplicate", req.RequestID)
		return false
	}
	if state.dedupeKey != "" {
		for _, outstanding := range requestRegistry {
			if outstanding.dedupeKey == state.dedupeKey && outstanding.attach(state) {
				requestRegistry[req.RequestID] = state
				return true
			}
		}
	}
	if intentKey != "" {
		for _, outstanding := range requestRegistry {
			if outstanding.intentKey == intentKey {
				outstanding.stop()
			}
		}
	}
	requestRegistry[req.RequestID] = state
	select {
	case q <- state:
		return true
	default:
		delete(requestRegistry, req.RequestID)
		state.cancel()
		log.Println("Request queue full, dropping request")
		return false
	}
}

// CancelRequest is idempotent. Unknown and already-completed IDs are no-ops.
func CancelRequest(requestID int) {
	requestRegistryMu.Lock()
	state := requestRegistry[requestID]
	requestRegistryMu.Unlock()
	if state != nil {
		state.stop()
	}
}

func (r *requestState) attach(waiter *requestState) bool {
	r.deliveryMu.Lock()
	defer r.deliveryMu.Unlock()
	if r.cancelled || r.completed || r.finished {
		return false
	}
	r.waiters = append(r.waiters, waiter)
	return true
}

func (r *requestState) stop() {
	r.deliveryMu.Lock()
	if !r.finished {
		r.cancelled = true
	}
	r.deliveryMu.Unlock()
	r.cancel()
}

func (r *requestState) deliverEvent(evt EngineEvent) error {
	r.deliveryMu.Lock()
	if r.cancelled || r.completed || r.finished {
		r.deliveryMu.Unlock()
		return nil
	}
	r.completed = true
	recipients := append([]*requestState{r}, r.waiters...)
	r.waiters = nil
	r.deliveryMu.Unlock()

	var firstErr error
	for _, recipient := range recipients {
		evt.RequestID = recipient.request.RequestID
		evtBytes, err := json.Marshal(evt)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		recipient.sinkEvent(evtBytes)
		if recipient != r {
			recipient.finish()
		}
	}
	return firstErr
}

func (r *requestState) finish() {
	r.deliveryMu.Lock()
	r.finished = true
	waiters := r.waiters
	r.waiters = nil
	r.deliveryMu.Unlock()
	r.cancel()
	for _, waiter := range waiters {
		waiter.stop()
		waiter.finish()
	}

	requestRegistryMu.Lock()
	if requestRegistry[r.request.RequestID] == r {
		delete(requestRegistry, r.request.RequestID)
	}
	requestRegistryMu.Unlock()
}

func cancelOutstandingRequests() {
	requestRegistryMu.Lock()
	states := make([]*requestState, 0, len(requestRegistry))
	for _, state := range requestRegistry {
		states = append(states, state)
	}
	requestRegistry = make(map[int]*requestState)
	requestRegistryMu.Unlock()
	for _, state := range states {
		state.stop()
	}
}

func (r *requestState) sinkEvent(jsonBytes []byte) {
	r.deliveryMu.Lock()
	defer r.deliveryMu.Unlock()
	if r.cancelled || r.finished {
		return
	}
	sinkEvent(jsonBytes)
}

func ShutdownEngine() {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()
	shutdownLocked()
}

// shutdownLocked tears down every resource InitEngine started and nils
// each field afterward, so a second call (double hy_shutdown, or
// InitEngine re-entering before a prior shutdown) is a safe no-op rather
// than a double-close panic. Callers must hold lifecycleMu.
func shutdownLocked() {
	cancelOutstandingRequests()
	if done != nil {
		close(done)
		done = nil
	}
	// Take pumpMu before the pump teardown: an in-flight replan holds it
	// across its drain-and-redial, so this waits for the replan to finish
	// standing its pump (and then tears that pump down below) rather than
	// racing it — a replan that grabbed the cycle snapshot before shutdown
	// began would otherwise stand a pump onto a cycle this function is
	// about to nil out. The replan's own post-drain liveness re-check
	// (under lifecycleMu, which this caller holds) is the other half of
	// the handshake; either order ends with no live pump.
	pumpMu.Lock()
	defer pumpMu.Unlock()
	if netPumpDone != nil {
		// Cancel first, THEN wait: the pump's range over sub.Notes only
		// ends when the subscription is cancelled, and this is the only
		// external caller that ever cancels it — waiting without
		// cancelling would deadlock a live pump (DisconnectAll below is
		// deliberately ordered after, so teardown never races a
		// mid-delivery DeliverEvent).
		if stopNetPump != nil {
			stopNetPump()
			stopNetPump = nil
		}
		<-netPumpDone
		netPumpDone = nil
	}
	// Checkpoint the cursors and drop them. The pump's own stop handle
	// flushed on its way out when a pump was installed; this also covers the
	// cycle that was torn down while its pump was still dialing, whose cursors
	// were advanced by a stand nobody installed. They belong to the store and
	// the next cycle from here on.
	netPumpMarks.flush()
	netPumpMarks = nil
	netServeRead = nil
	netObserveServeRead = nil
	netRetentionTags = nil
	if netSurfaceRelayListUnregister != nil {
		netSurfaceRelayListUnregister()
		netSurfaceRelayListUnregister = nil
	}
	if netSurface != nil {
		netSurface.DropAll()
		netSurface = nil
	}
	// Swap the subscriber out atomically, then stop it: a rebalance
	// closure running concurrently now reads nil (no rebalance) instead
	// of deadlocking on lifecycleMu, and the swap-then-stop shape cannot
	// lose a Stop to the race the old read-then-nil had.
	if sub := netSubPtr.Swap(nil); sub != nil {
		sub.Stop()
	}
	// The fulfiller the October review flagged as "written, nil'd, never
	// stopped": it owns jitter goroutines answering other peers'
	// want-lists, so shutdown stops it the same instant the subscriber
	// it rides is stopped.
	if netFul != nil {
		_ = netFul.Stop()
	}
	netFul = nil
	// The media signaling leg tears with the other subscriptions: it
	// publishes through netConn, which DisconnectAll drops further down.
	stopWebrtcTier()
	if netBackfill != nil {
		netBackfill.Stop()
		netBackfill = nil
	}
	if netHealer != nil {
		_ = netHealer.Stop()
		netHealer = nil
	}
	// The pacer dies with its sink; the resource policy's gate closures
	// hold no component references (they read the posture source only),
	// so they stay valid — the next init re-wires them. The pace handle
	// itself must not survive: a posture change against a dead limiter
	// would be a silent no-op.
	netSinkPace = nil
	// The failover service probes relays on its own minute, so it stops
	// beside the healer — before the connection manager's dials are torn
	// down below. The atomic mirror closes first: an automatic-relay read
	// already in flight may finish against the stopped service, but no new
	// read can begin while teardown drops the package handles.
	netFailoverPtr.Store(nil)
	if netFailover != nil {
		_ = netFailover.Stop()
		netFailover = nil
	}
	// The fair serving queue dies with its gate: the closures the
	// wiring installed read the package var through locals, so the nil
	// here is what makes them degrade instead of dereference.
	if netServeQueue != nil {
		netServeQueue = nil
	}
	if netQueue != nil {
		netQueue.Stop()
		netQueue = nil
	}
	if convergence != nil {
		convergence.Stop()
		convergence = nil
	}
	// The engine goes down BEFORE the connections: an in-flight module
	// handler that publishes through the network (the fulfiller answering
	// a peer fetch, a delivery queue flush) silently loses its send path
	// the moment DisconnectAll runs, and Shutdown is the drain that
	// waits for exactly those handlers to finish. Order swapped from the
	// historical DisconnectAll-first.
	if eng != nil {
		// Most cycles drain immediately. A relay publish or query can,
		// however, be inside a dialer that has no cancellation context;
		// waiting forever here would make shutdown hostage to that socket.
		// The v3 engine keeps the timed-out drain running in the background,
		// so transport teardown can proceed without abandoning module cleanup.
		drainCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if err := eng.Shutdown(drainCtx); err != nil {
			log.Printf("engine: shutdown drain: %v; continuing transport teardown", err)
		}
		cancel()
		moduleListRef = nil
		eng = nil
	}
	netSharing = nil
	netServeGate = nil
	if netConn != nil {
		netConn.DisconnectAll()
		netConn = nil
	}
	netView = nil
	netFollows = nil
	netNotes = nil
	// The serve triple and the peer ranking go with the Fulfiller they were built
	// for: the next cycle's tier must not hand a fresh leg a pool-sized window from
	// an identity that logged out, nor rank candidates by a previous cycle's
	// ledger.
	// The recorder goes with the network it recorded: after logout, net.state
	// answers the empty snapshot rather than a previous identity's counters.
	netState = nil
	selfPubkey = ""
	netTrustCache = nil
	// The mirror beat dies before the pool it checkpoints through: a tick
	// landing mid-teardown must not race the close.
	stopMirrorBeat()
	// Logging out is this line, not a flag: the engine is gone above, every
	// module's cached pubkey with it, and now the opened key is unreachable too
	// (user-testing ticket 05). What remains on disk is the sealed envelope,
	// which needs the passphrase again to mean anything.
	forgetAccount()
	if store != nil {
		// The mirror's final checkpoint (the narrow-pipe fix): the last
		// durability beat before the in-memory database dies with the
		// process. Errors are logged, not fatal — the shutdown must
		// complete, and the next boot's restore finds whatever the
		// earlier beats captured.
		if err := store.CheckpointMirror(context.Background()); err != nil {
			log.Printf("mirror: shutdown checkpoint failed: %v", err)
		}
		store.Close()
		store = nil
	}
	reqQueue = nil
}

// startEventLoop launches the request pump. A package var (not a bare
// `go eventLoop(...)` call) so tests that need exclusive ownership of
// reqQueue — filling it to capacity to pin the refusal boundary — can
// swap in a no-op and keep the live loop from draining the filler out
// from under them.
var startEventLoop = func(reqQueue chan *requestState, done chan struct{}) {
	go eventLoop(reqQueue, done)
}

func eventLoop(reqQueue chan *requestState, done chan struct{}) {
	var scheduler requestScheduler
	for {
		select {
		case <-done:
			return
		default:
		}
		// Drain the arrival buffer before choosing: the newest visible
		// intent must be visible to lane selection, not stranded behind
		// an ordinary request that arrived one slot earlier.
		for {
			select {
			case req := <-reqQueue:
				scheduler.add(req)
			default:
				goto dispatch
			}
		}
	dispatch:
		req := scheduler.next(time.Now())
		if req == nil {
			select {
			case <-done:
				return
			case req := <-reqQueue:
				scheduler.add(req)
			}
			continue
		}
		if req.ctx.Err() != nil {
			req.finish()
			continue
		}
		go handleRequest(req)
	}
}

// foregroundConcurrentCap is the admission bound on concurrent
// foreground ops (the 16:31 log's fg=47: every visible card fires
// getContext + postLabels + profile.fetch at once, and each queued
// op's 4s ladder burns while it WAITS — 45 of the 47 would never be
// read even if served). Overflow answers "queue full" immediately and
// the client does not retry it: the providers' failure shapes render
// the nameless/labelless row, the next scroll re-fires a fresh,
// still-on-screen ask. The cap keeps what IS serving within a few ops
// of the connection instead of behind a storm.
const foregroundConcurrentCap = 8

// foregroundWaitReapAge is how long a queued op may wait for its turn
// before the reaper answers it with an error and frees the slot. Below
// the client's 4s ladder so the server's cancel and the client's
// timeout agree about which requests died; above the honest service
// time of a real read (hundreds of ms) so nothing legitimate is
// reaped.
const foregroundWaitReapAge = 3 * time.Second

// foregroundWaitStarted records when each in-flight op was admitted —
// the reaper's age clock. Keyed by a per-op serial (the map never
// outgrows the cap; the reaper scans it whole).
var (
	foregroundSerial atomic.Int64
	foregroundStarts sync.Map // serial -> time.Time (per-op admission age)
)

// admitForeground takes one foreground slot, waiting up to maxWait for the
// executing count to drop under the cap. Cancellation abandons the wait without
// taking a slot; false means either cancellation or the reap deadline.
func admitForeground(ctx context.Context, maxWait time.Duration) bool {
	deadline := time.Now().Add(maxWait)
	for {
		if ctx.Err() != nil {
			return false
		}
		for {
			cur := foregroundOps.Load()
			if cur >= foregroundConcurrentCap {
				break
			}
			if foregroundOps.CompareAndSwap(cur, cur+1) {
				return true
			}
		}
		wait := time.Until(deadline)
		if wait <= 0 {
			return false
		}
		if wait > ingestYieldPause {
			wait = ingestYieldPause
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return false
		case <-timer.C:
		}
	}
}

var callEngineHandle = func(ctx context.Context, e *v3engine.Engine, moduleID, operation string, payload []byte) ([]byte, error) {
	return e.Handle(ctx, moduleID, operation, payload)
}

func handleRequest(state *requestState) {
	defer state.finish()
	req := state.request
	if state.ctx.Err() != nil {
		return
	}

	// Snapshot eng under lifecycleMu: a dispatched request can outlive the
	// engine cycle that accepted it.
	lifecycleMu.Lock()
	e := eng
	lifecycleMu.Unlock()
	if e == nil {
		emitError(state, "engine is shut down")
		return
	}

	admitStarted := time.Now()
	if state.enqueuedAt.IsZero() {
		state.enqueuedAt = admitStarted
	}
	if !admitForeground(state.ctx, foregroundWaitReapAge) {
		if state.ctx.Err() == nil {
			emitError(state, "engine busy: queue full")
		}
		return
	}
	admittedAt := time.Now()

	respPayload, err := func() ([]byte, error) {
		// Cancellation can arrive between admission and execution. The slot is
		// still released, but Engine.Handle is never entered for cancelled work.
		if state.ctx.Err() != nil {
			return nil, state.ctx.Err()
		}
		serial := foregroundSerial.Add(1)
		foregroundStarts.Store(serial, time.Now())
		start := time.Now()
		defer func() {
			foregroundOps.Add(-1)
			foregroundStarts.Delete(serial)
			lastForegroundOpEnd.Store(time.Now())
			if d := time.Since(start); d > 250*time.Millisecond {
				log.Printf("engine: slow op %s.%s queue=%v admission=%v exec=%v total=%v (fg=%d)",
					req.Module, req.Operation,
					admitStarted.Sub(state.enqueuedAt).Round(time.Millisecond),
					admittedAt.Sub(admitStarted).Round(time.Millisecond),
					d.Round(time.Millisecond),
					time.Since(state.enqueuedAt).Round(time.Millisecond),
					foregroundOps.Load())
			}
		}()
		return callEngineHandle(state.ctx, e, req.Module, req.Operation, req.Payload)
	}()
	if err != nil {
		emitError(state, err.Error())
		return
	}

	if respPayload != nil {
		evt := EngineEvent{
			Type:      "result",
			Module:    req.Module,
			Operation: req.Operation,
			RequestID: req.RequestID,
			Payload:   respPayload,
		}
		if err := state.deliverEvent(evt); err != nil {
			emitError(state, "Failed to encode response JSON")
		}
	} else if req.Type == "command" {
		evt := EngineEvent{
			Type:      "ack",
			Module:    req.Module,
			Operation: req.Operation,
			RequestID: req.RequestID,
		}
		_ = state.deliverEvent(evt)
	}
}

func sinkEvent(jsonBytes []byte) {
	if eventSink != nil {
		eventSink(jsonBytes)
	}
}

func emitError(state *requestState, msg string) {
	req := state.request
	errPayload, _ := json.Marshal(map[string]string{"message": msg})
	evt := EngineEvent{
		Type:      "error",
		Module:    req.Module,
		Operation: req.Operation,
		RequestID: req.RequestID,
		Payload:   errPayload,
	}
	_ = state.deliverEvent(evt)
}
