# v3 class diagrams

The engine's type-level architecture: what a module implements, what the host
hands it, how a request reaches a handler and a handler reaches SQLite, how a
note reaches a relay and comes back, and where the Go process ends and the
Flutter one begins.

One seam per diagram, never one big diagram: the point of a class diagram here
is to make the contract legible, and a single canvas with the registry, the
store, sqlc, cgo, the relay pool and Riverpod on it makes nothing legible.

**These are checked, but not generated.** `TestArchitectureDoc_AnchorsResolve`
(`pkg/v3/archdoc_test.go`) fails if any `%% @src` anchor below names a file that
does not exist, or a symbol that file never mentions as a word of its own (a
qualified use like `sqlstore.SQLStore` is the other file's claim, so anchoring
must name the file that declares it).
`TestArchitectureDoc_ModuleCensus` fails if the module table disagrees with the
live registry — including which capabilities each module actually satisfies,
checked by interface satisfaction rather than by reading code. So a symbol
cannot survive here after it is renamed, and a module cannot be added or lose a
capability without this page failing. What no test can check is whether the
SEAMS chosen for drawing are the ones worth drawing: that is a judgement call,
and it is the part to argue with.

Anchor lines hide in whichever comment form surrounds them — `%%` inside a
diagram (mermaid never renders them), `<!-- -->` in prose (markdown never
renders them) — so the page reads as diagrams and explanation only. Read them
with `grep -n '@src' docs/v3-class-diagrams.md`.

**Relationship to the 2025 diagrams.** `../../docs/v2/p2p_class_diagrams.md`
(and its siblings, outside this repository) describes the pre-v3 engine and is
left exactly as it was: it is history, and it is the record of a design that was
replaced rather than evolved. It is not a second view of this system. Of the
class names it draws, most have no declaration anywhere in `backend/` any more,
and the handful a name-search does find are unrelated types that happen to share
the name — `pkg/v3/identity.Identity` and `pkg/v3/network.PeerManager`. Draw
nothing from it about the current system, and change nothing in it.

For the data model rather than the type model, see `ERD.mmd`. It IS
generated, from `pkg/v3/repository/sql/schema.sql`, by `cmd/erddocgen` —
the legacy swarm store's second diagram went away when v2-retirement
ticket 04 deleted that schema.

## 1. The module contract

Everything mandatory is one method. The six capability interfaces are opt-in and
detected by interface satisfaction, which is why `pkg/v3/engine` compiles
against modules it has never heard of and why adding one touches no host file.

```mermaid
classDiagram
    direction LR

    class Module {
        <<interface>>
        +HyfaeModule() ModuleInfo
    }
    class ModuleInfo {
        +string ID
        +New() Module
    }
    class Provisioner {
        <<interface>>
        +Provision(Context) error
    }
    class Validator {
        <<interface>>
        +Validate() error
    }
    class Handler {
        <<interface>>
        +Operations() []Operation
    }
    class Subscriber {
        <<interface>>
        +Subscriptions() []Subscription
    }
    class Worker {
        <<interface>>
        +Run(ctx) error
    }
    class CleanerUpper {
        <<interface>>
        +Cleanup() error
    }
    class Operation {
        +string Name
        +Invoke(ctx, payload)
        +reflect.Type ReqType
        +reflect.Type RespType
    }
    class Subscription {
        +string Name
        +string Namespace
        +Filter(Context) Filter
        +Handle(Context, Event) error
    }
    class Context {
        <<struct>>
        +Signer Identity
        +Sealer Seal
        +Publisher Publish
        +Store Store
        +string DataDir
        +Notifier Notify
        +Logger Log
        +Now() time.Time
        +Module(id)
    }
    class Notifier {
        <<interface>>
        +Notify(ctx, Notification) error
    }

    ModuleInfo o-- Module : New constructs
    Module ..> ModuleInfo : HyfaeModule returns

    %% Three real modules, chosen because they sit at opposite ends of the
    %% opt-in design: Bazaar implements the mandatory method plus nothing else,
    %% Post is the busiest shape, Swarm is the only resource holder.
    class Bazaar {
        +Operations() []Operation
    }
    class Post {
        +Provision(Context) error
        +Validate() error
        +Operations() []Operation
        +Subscriptions() []Subscription
        +Run(ctx) error
    }
    class Swarm {
        +Provision(Context) error
        +Operations() []Operation
        +Run(ctx) error
        +Cleanup() error
    }
    Module <|.. Bazaar
    Module <|.. Post
    Module <|.. Swarm
    Provisioner <|.. Post
    Provisioner <|.. Swarm
    Validator <|.. Post
    Handler <|.. Bazaar
    Handler <|.. Post
    Handler <|.. Swarm
    Subscriber <|.. Post
    Worker <|.. Post
    Worker <|.. Swarm
    CleanerUpper <|.. Swarm

    Provisioner ..> Context : Provisioned with
    Context --> Notifier : Notify pre-bound to module ID
    Context ..> Module : Module(id) resolves a sibling

    %% @src pkg/v3/module/module.go Module ModuleInfo Provisioner Validator Handler Subscriber Worker CleanerUpper Operation Subscription Op
    %% @src pkg/v3/module/context.go Context Notifier NewContext ContextParams
    %% @src pkg/v3/modules/bazaar/bazaar.go Bazaar HyfaeModule
    %% @src pkg/v3/modules/post/post.go Post Provision Validate Operations Subscriptions
    %% @src pkg/v3/modules/swarm/swarm.go Swarm Cleanup Provision
```

`Context` is the whole dependency surface, concretely typed rather than a bag:
`Identity` to sign, `Seal` for gift-wrapped delivery and `Publish` for public
events (two fields on purpose — which one a module touches is the only thing
that decides whether content is world-readable, so the choice is made visible at
the call site), `Store`, `DataDir`, `Notify` and `Log` both pre-tagged with the
owning module's ID, `Now` as the host's clock. `Context.Module(id)` is the one
dynamic lookup in the contract and the only sanctioned alternative to one module
importing another's package.

Two rules the diagram cannot show, both stated because breaking them is silent:
`HyfaeModule()` and `New()` must have no side effects (all real setup lives in
`Provision`), and a module never starts its own goroutine for events — declaring
a `Subscription` or implementing `Worker` is how a module gets CPU.

## 2. The composition root, and the five boot phases

`pkg/v3/engine.New` takes a plain `map[string]ModuleInfo` — usually
`module.Registered()`, sometimes that map with entries replaced. Phases run
across every module before the next phase starts for any of them, so a module's
`Provision` may resolve a sibling that exists but is not yet provisioned.

```mermaid
classDiagram
    direction TB

    class standard {
        <<package>>
    }
    class registry {
        <<package>>
        +Register(Module)
        +Registered() map
    }
    class ModuleInfo {
        +string ID
        +New() Module
    }
    class Engine {
        -map instances
        -map ops
        -map subs
        +Handle(ctx, moduleID, operation, payload)
        +DeliverEvent(Event)
        +SubscriptionFilters() []int
        +Restart(ctx, moduleID) error
        +SetSigner(Signer)
        +SetPublisher(Publisher)
        +Shutdown(ctx) error
    }
    class Option {
        <<func>>
        +WithSigner(Signer)
        +WithPublisher(Publisher)
        +WithStore(Store)
        +WithDataDir(string)
        +WithNotifier(Notifier)
        +WithLogger(Logger)
        +WithNow(func)
    }
    class installedSubscription {
        <<struct>>
        string moduleID
        Subscription sub
        Context modCtx
    }

    standard ..> registry : init registers
    registry ..> ModuleInfo : catalogue
    ModuleInfo ..> Engine : New's map
    Option ..> Engine : configures
    Engine o-- ModuleInfo : one instance per ID
    Engine o-- installedSubscription : keyed module/name
```

The FFI shim is the other half of this root, and it is where the registry stops
being a pure catalogue. `InitEngine` takes `module.Registered()` and overrides
entries with pre-made instances so that wiring can happen before the engine is
built: two pseudo-modules the manifest cannot express (`relayhost`, which the
relay and topic modules resolve for the live `NetworkView`, and `suggesthost`,
the tag-suggestion model host), and pre-made instances of `identity`, `relay`,
`follow`, `profile`, `rendezvous` and `media` — each because the composition
root must hand that specific instance a live handle or a listener. Overriding is
a map assignment, not a hook: the engine still sees one flat `ModuleInfo` map.

```mermaid
classDiagram
    direction LR

    class InitEngine {
        <<function>>
    }
    class SQLStore {
        <<struct>>
    }
    class Engine {
        <<struct>>
    }
    class relayHost {
        +HyfaeModule() ModuleInfo
    }
    class suggestHost {
        +HyfaeModule() ModuleInfo
    }
    class engineConfigSpec {
        <<struct>>
    }
    class accountAnswer {
        <<struct>>
    }

    engineConfigSpec ..> InitEngine : config JSON
    accountAnswer ..> InitEngine : identity stage
    InitEngine ..> SQLStore : NewStore(dsn, WithLocalPubkey)
    InitEngine ..> Engine : v3engine.New(modules, opts)
    relayHost ..> Engine : injected as modules["relayhost"]
    suggestHost ..> Engine : injected as modules["suggesthost"]
```

`Shutdown` is the mirror: in-flight `Handle`/`DeliverEvent` calls are awaited
before any `Cleanup` runs, worker goroutines are waited on, and cleanup happens
in reverse boot order — so the module that grabbed a resource last releases it
first.

<!-- @src cmd/hyfae_ffi/engine.go InitEngine relayHost newSuggestHost engineConfigSpec accountAnswer relayhost suggesthost -->
<!-- @src pkg/v3/engine/engine.go Engine Option New Handle DeliverEvent SubscriptionFilters Restart SetSigner SetPublisher Shutdown WithSigner WithPublisher WithStore WithDataDir WithNotifier WithLogger installedSubscription beginCall -->
<!-- @src pkg/v3/module/registry.go Register Registered -->
<!-- @src pkg/v3/modules/standard/standard.go standard -->
<!-- @src pkg/v3/modules/relay/relay.go HostID -->
<!-- @src pkg/v3/modules/post/suggest.go suggestHostID Run -->

## 3. The data path

One request, end to end. The load-bearing line is the realisation edge from
`SQLStore` to `Store`: modules depend on the 18-accessor interface and the
concrete SQLite store is a composition decision, which is what lets a test build
an engine over an in-memory or fake store without a module noticing.

```mermaid
classDiagram
    direction TB

    class Engine {
        +Handle(ctx, moduleID, operation, payload)
    }
    class Operation {
        +Invoke(ctx, payload)
    }
    class Store {
        <<interface>>
        +Nodes() NodeRepository
        +Notes() NoteRepository
        +WoT() WoTRepository
        +Friendship() FriendshipRepository
        +Ratings() RatingRepository
        +Reposts() RepostRepository
        +Disputes() DisputeRepository
        +Wiki() WikiRepository
        +Relay() RelayRepository
        +Media() MediaRepository
        +Follows() FollowRepository
        +NodeRelayLists() NodeRelayListRepository
        +DMs() DMRepository
        +Mutes() MuteRepository
        +Settings() SettingsRepository
        +Notifications() NotificationRepository
        +PostReads() PostReadRepository
        +Contributions() ContributionRepository
        +WithTx(ctx, fn) error
        +Close() error
    }
    class NoteRepository {
        <<interface>>
    }
    class SQLStore {
        -sql.DB pool
        -Queries q
        +WithTx(ctx, fn) error
    }
    class Queries {
        <<generated>>
        +WithTx(DBTX) *Queries
    }
    class DBTX {
        <<interface>>
    }
    class withTx {
        <<func>>
    }

    Engine ..> Operation : op.Invoke
    Handler --> Operation : Operations lists
    Handler ..> Store : through Context.Store
    Store <|.. SQLStore
    Store o-- NoteRepository : one accessor each
    SQLStore --> Queries : bound to the pool
    SQLStore ..> Queries : WithTx rebinds to db.New(tx)
    Queries --> DBTX : sql.DB or sql.Tx
    NoteRepository <|.. sqlNoteRepo
    sqlNoteRepo ..> Queries : typed methods
    sqlNoteRepo ..> withTx : its multi-statement writes
    withTx ..> Queries : db.New(tx)
```

`withTx`'s nil-pool rule is the part worth memorising. A repository that owns a
multi-statement write runs it through `withTx(ctx, pool, q, fn)`, and
`newTxStore` — the view `SQLStore.WithTx` hands its callback — builds itself by
handing exactly those repositories a nil pool: `sqlNoteRepo`, `sqlWoTRepo`,
`sqlWikiRepo`, `sqlFollowRepo`, `sqlNodeRelayListRepo`, `sqlMuteRepo`,
`sqlPostReadRepo`. So inside a transaction their helper sees `pool == nil`,
means "already inside one, run straight against `q`", and returns. That single
check is why transactions never nest and why a repository method cannot silently
start a second one inside someone else's. The repositories that only ever issue
single statements keep a non-nil pool, because they have no helper to
neutralise.

The pool is `SetMaxOpenConns(1)` on purpose: SQLite has one writer regardless,
and a bare `:memory:` DSN creates a fresh empty database per connection, so a
second pooled connection would silently see none of the schema the first wrote.

<!-- @src pkg/v3/repository/repository.go Store NoteRepository WithTx ContributionRepository -->
<!-- @src pkg/v3/repository/sql/store.go SQLStore NewStore StoreOption WithLocalPubkey newTxStore -->
<!-- @src pkg/v3/repository/sql/tx.go withTx -->
<!-- @src pkg/v3/repository/sql/db/db.go DBTX Queries New WithTx -->
<!-- @src pkg/v3/repository/sql/notes.go sqlNoteRepo -->

## 4. The app seam

The Go side exports seven C functions and nothing else; the Dart side has one
abstract engine with two implementations chosen by build target, and everything
above that seam talks to the interface. Requests and responses are correlated by
a monotonic `requestId` — a counter, never a timestamp, because a feed refresh
fires several `module.operation` pairs in one millisecond and two waiters
matching the same response each consume the other's data.

```mermaid
classDiagram
    direction LR

    class hy_init {
        <<export>>
    }
    class hy_send_json {
        <<export>>
    }
    class hy_set_event_callback {
        <<export>>
    }
    class hy_poll_event_json {
        <<export>>
    }
    class hy_shutdown {
        <<export>>
    }
    class EngineRequest {
        <<struct>>
        +int RequestID
        +string Module
        +string Operation
        +string Type
        +json.RawMessage Payload
    }
    class EngineEvent {
        <<struct, JSON>>
        +string Type
        +int RequestID
        +json.RawMessage Payload
    }
    class eventSink {
        <<function>>
    }

    hy_init ..> EngineRequest : config only
    hy_send_json ..> EngineRequest : decoded
    EngineRequest ..> eventSink : handleRequest emits
    eventSink ..> EngineEvent : result ack error notification log
    EngineEvent ..> hy_poll_event_json : drained (js tier)
    EngineEvent ..> hy_set_event_callback : pushed (native tier)
```

```mermaid
classDiagram
    direction LR

    class HyfaeEngine {
        <<abstract>>
        +events() Stream~EngineEvent~
        +initialize() Future~void~
        +shutdown() Future~void~
        +send(EngineRequest) Future~int~
    }
    class FfiHyfaeEngine {
        +initialize() Future~void~
        +send(EngineRequest) Future~int~
    }
    class WasmHyfaeEngine {
        +initialize() Future~void~
        +send(EngineRequest) Future~int~
    }
    class HyfaeBindings {
        +init(String) int
        +sendJson(String) int
        +setEventCallback(cb) int
        +shutdown() int
    }
    class EngineHelper {
        <<static>>
        +sendRequest(...) Future~EngineEvent~
        +sendQuery(...) Future~T~
        +sendCommand(...) Future~void~
    }
    class engineProvider {
        <<provider>>
    }
    class EngineRequest {
        <<class>>
    }

    HyfaeEngine <|-- FfiHyfaeEngine
    HyfaeEngine <|-- WasmHyfaeEngine
    FfiHyfaeEngine ..> HyfaeBindings : dlopen'd symbols
    EngineHelper ..> HyfaeEngine : send, then await the matching event
    engineProvider --> HyfaeEngine : overridden once by app.dart
```

The asymmetry between the two implementations is a real constraint, not a
cleanup left undone: `hy_init` is synchronous, and a worker blocked inside it
cannot answer the reverse calls init makes back into JS — so the browser tier
runs the engine in a worker behind `hyfae_worker_bridge.dart` and pushes events
with `postMessage`, while the native tier gets the C callback directly.
`hy_poll_event_json` exists because a wasm guest cannot be called back into at
all.

Notifications ride the same sink as request responses, as an event type carrying
no `requestId`; `EngineHelper`'s waiters filter by type and never see them, and
the app's `events` stream is what a provider listens to for push delivery (the
DM provider's unread badge is the live example).

<!-- @src cmd/hyfae_ffi/main.go hy_init hy_send_json hy_set_event_callback hy_poll_event_json hy_shutdown hy_free_string hy_last_error_json -->
<!-- @src cmd/hyfae_ffi/engine.go EngineRequest EngineEvent EnqueueRequest handleRequest eventSink sinkEvent emitError -->
<!-- @src cmd/hyfae_ffi/main_js.go hy_init hy_send_json hy_poll_event_json -->
<!-- @src ../frontend/lib/src/core/ffi/hyfae_engine.dart HyfaeEngine BootRequest EngineInitException -->
<!-- @src ../frontend/lib/src/core/ffi/ffi_hyfae_engine.dart FfiHyfaeEngine -->
<!-- @src ../frontend/lib/src/core/ffi/wasm_hyfae_engine.dart WasmHyfaeEngine -->
<!-- @src ../frontend/lib/src/core/ffi/hyfae_bindings.dart HyfaeBindings sendJson setEventCallback -->
<!-- @src ../frontend/lib/shared/engine/engine_helper.dart EngineHelper sendRequest sendQuery sendCommand -->
<!-- @src ../frontend/lib/shared/engine_provider.dart engineProvider -->
<!-- @src ../frontend/lib/src/core/contracts/backend_contracts.dart EngineRequest EngineEvent -->

## 5. The network stack

Diagram 2 stopped at the line where `InitEngine` hands a publisher to
`v3engine.New`. That publisher is one object out of the dozen drawn here, and
the least interesting of them: `EnginePublisher` is a struct wrapping a
`*ConnectionManager` so that a `nostr.Event` becomes a `network.Note` on its way
out.

The stack is the app's only egress. Notes leave through it, notes arrive through
it, and everything the engine knows about which relay holds what lives in one
object. The split between the three central types is the design decision worth
recording: `NetworkView` is mutable state that many writers push into,
`Rendezvous` is pure ranking policy over that state which never dials, and
`ConnectionManager` is the only thing in the package that owns a socket.

```mermaid
classDiagram
    direction LR

    class NetworkView {
        <<struct>>
        +PinRelay(relay)
        +SetRelayList(pubkey)
        +SelectByCoverage(audience)
        +RecordDial(endpoint)
        +BestAlternative(exclude)
        +SetTrustOracle(oracle)
    }
    class Rendezvous {
        <<struct>>
        +GetOptimalRelays(filter)
        +GetHistoricalRelays(filter)
        +GetPublishRelays(note)
        +GetMirrorRelays(note)
    }
    class ConnectionManager {
        <<struct>>
        +RegisterDialer(d)
        +Publish(note)
        +Query(filter)
        +Subscribe(filter)
        +Fulfill(notes)
        +Connect(relay)
        +Disconnect(relayID)
        +Plan(filter)
        +Mirror(note)
    }
    class EnginePublisher {
        <<struct>>
        +Conn
        +Publish(ctx, event)
    }
    class Subscriber {
        <<struct>>
        +Subscribe(filter)
        +Drain()
        +SetFulfiller(f)
        +SetRequester(r)
    }
    class Backfill {
        <<struct>>
        +RecordHave(note)
        +RecordReject(note)
        +RecordMarker(note)
        +RequestReplies(parent)
        +RequestByID(id)
        +RequestProfile(pubkey)
    }
    class Fulfiller {
        <<struct>>
        +OnDiscovery(request)
        +OnFetch(request)
        +SetNameSearcher(fn)
        +SetDTagSearcher(fn)
    }
    class DeliveryQueue {
        <<struct>>
        +Enqueue(note)
        +Start()
        +Stop()
    }
    class Healer {
        <<struct>>
        +TickCanary()
        +SetWipedCallback(fn)
    }
    class Convergence {
        <<struct>>
        +Tick(ctx)
        +Kick()
        +OnConverged(fn)
    }
    class Redeliverer {
        <<struct>>
        +Redeliver(relayID)
    }
    class NoteStore {
        <<struct>>
        +Put(note)
        +Get(id)
        +Snapshot()
    }
    class MultiSource {
        <<struct>>
        +Has(id)
        +Get(id)
        +Snapshot()
    }
    class DispatchSink {
        <<struct>>
        +Store
        +Deliver
        +Put(note)
        +Keep(note)
    }
    class Source {
        <<repobridge>>
    }
    class FollowGraph {
        <<struct>>
        +Follow(follower)
        +Unfollow(follower)
        +Following(pubkey)
        +Followers(pubkey)
    }

    ConnectionManager --> Rendezvous : asks where to dial
    Rendezvous --> NetworkView : ranks what it holds
    ConnectionManager --> NetworkView : reports dials and sub counts
    EnginePublisher --> ConnectionManager
    Subscriber --> ConnectionManager : the fan-in channel
    Subscriber --> Fulfiller : what arrived that we can serve
    Subscriber --> Backfill : as Requester
    Backfill --> MultiSource : two-layer fetch
    Fulfiller --> MultiSource
    MultiSource o-- Source : the repository first
    MultiSource o-- NoteStore : then what was seen on the wire
    Backfill --> DispatchSink : delivered into the engine
    DispatchSink --> NoteStore
    DeliveryQueue --> ConnectionManager : retry through Publish
    Healer --> ConnectionManager : probes the pool
    Healer ..> Convergence : Kick on a wiped relay
    Healer ..> Redeliverer : refill a wiped relay
    Convergence --> NetworkView : target relay set
    Convergence --> FollowGraph : whose relays matter
```

`FollowGraph` is the one type here that is not in `pkg/v3/network`: `pkg/v3/social`
owns it, and it is the reason relay choice follows the social graph rather than
a random walk — `Rendezvous` and `Convergence` both take it at construction.
`repobridge.Source` is the opposite direction, an adapter that lets a
`repository.Store` answer the same `ContentSource` interface as the in-memory
`NoteStore`, so a fetch can be served from either without the caller choosing.

Construction is not in this diagram because it is a sequence, not a shape, and
the sequence is the part that breaks. `cmd/hyfae_ffi` builds the stack in three
passes around the engine itself:

| pass | function | what it builds | needs |
|---|---|---|---|
| before `v3engine.New` | `newNetworkPublisher` | view, follows, rendezvous, connection manager, queue, convergence | nothing but the pubkey |
| before `v3engine.New` | `startBackfill` | multi-source, dispatch sink, backfill, fulfiller, subscriber | the store, and `netNotes` |
| after `v3engine.New` | `startRelayRobustness` | redeliverer, healer | live modules, to read current editions |
| after `v3engine.New` | `startWebrtcTier` | the `relayleg` leg | the media module and `netConn` |
| last | `standPump` → `startEventPump` | up to three subscriptions | `eng.SubscriptionFilters()` |

The third pass is why `startRelayRobustness` cannot run earlier: the redeliverer
is handed a closure that reads `profileMod.CurrentMetadata()`,
`followMod.CurrentEdition()` and `rendezvousMod.CurrentWatermark(ctx)` — three
live module instances that only exist once the engine has provisioned them.

`startEventPump` opens at most three subscriptions on one connection: discovery
(kind 1, no watermark, because it is a sample), posts authored by self and by
follows, and the control plane with `GraphScoped` set. Nothing polls for changes
to that set. `relayMod.OnPinsChanged` and `followMod.OnFollowsChanged` both call
`replanNetPump`, and so does `convergence.OnConverged` through a debouncer —
because a first connect settles into the right relays and the initial
subscription set was chosen before there were any relays to choose.

```mermaid
classDiagram
    direction LR

    class relayHost {
        <<pseudo-module>>
        +View() NetworkView
        +Conn() ConnectionManager
        +Follows() FollowGraph
        +Queue() DeliveryQueue
    }
    class relayModule {
        +Provision(ctx)
    }
    class rendezvousModule {
        +Provision(ctx)
    }
    class followModule {
        +Provision(ctx)
    }
    class topicModule {
        +Provision(ctx)
    }
    class postModule {
        <<module>>
    }
    class wikiModule {
        <<module>>
    }
    class profileModule {
        <<module>>
    }

    relayModule ..> relayHost : View Conn
    rendezvousModule ..> relayHost : View Conn Follows Queue
    followModule ..> relayHost : Follows, hard-fail if absent
    topicModule ..> relayHost : View Conn
    postModule ..> relayHost : optional assert
    wikiModule ..> relayHost : optional assert
    profileModule ..> relayHost : optional assert
```

The seam is one struct in the composition root with four getters and no
operations, injected as the pseudo-module `relayhost` (diagram 2). Each consumer
declares its *own* narrowed `Host` interface: `follow` asks only for the graph,
`rendezvous` asks for all four, `relay` and `topic` ask for the view and the
connection pool — so widening `relayhost` never widens what a module is allowed
to call. The ID they resolve is a string convention rather than one shared
constant: `relay` and `topic` each declare their own `HostID = "relayhost"`, and
the other five import `relay.HostID`. `post`, `wiki` and `profile` reach it the
other way, an optional type assertion in `Provision` that leaves them
store-only when it is absent. Nothing else in `pkg/v3/modules` holds a network
type; the modules that import the package at all (`comment`, `rating`,
`retention`, `search`, `community`) import value types like `Note` and
`AnchorFromEvent`.

That is also why the media module is absent from these diagrams, which surprises
people: `pkg/v3/modules/media` uses `pkg/v3/network` for exactly one function,
`MediaFromEvent`. Its WebRTC path touches the connection manager from the
outside — `startWebrtcTier` passes `Conn: netConn` into `relayleg.Deps`, and the
leg calls `Subscribe` and `Fulfill` on it — and its Bitswap path touches no
network type at all, because it hangs off the swarm module's host.

Two honest gaps, both verified rather than assumed:

- **The peer plane is unshipped.** `PeerManager`, `SourceSelector` and
  `DirectFetcher` implement fetching a note directly from a peer over
  `PeerConn`, and `Backfill.SetDirectFetcher` is the seam — but none of the
  three is constructed anywhere outside their own tests, so the two-layer fetch
  in the diagram above is relay-query then nothing. `Mirror` and `Signaler`, and
  with them `Subscriber`'s `SetMirror` and `SetStore`, are in the same state.
- **Serving is not trust-gated in production.** `NewFulfiller` takes a
  `TrustOracle` and a minimum trust, and the composition root passes `nil, 0`.
  The mechanism exists and is exercised in tests; the running engine answers
  every fetch from anyone.

Teardown mirrors construction in reverse, which is the only reason the
goroutines are safe to stop: pump first (and wait on its `done` channel), then
subscriber, fulfiller, backfill, healer, queue, convergence, then
`eng.Shutdown`, then `DisconnectAll`, then the three leaf pointers.

<!-- @src pkg/v3/network/netview.go NetworkView NewNetworkView PinRelay SetRelayList SelectByCoverage RecordDial BestAlternative SetTrustOracle -->
<!-- @src pkg/v3/network/relay.go Rendezvous NewRendezvous GetOptimalRelays GetHistoricalRelays GetPublishRelays GetMirrorRelays -->
<!-- @src pkg/v3/network/connection_manager.go ConnectionManager NewConnectionManager RegisterDialer Publish Query Subscribe Fulfill Connect Disconnect Plan Mirror -->
<!-- @src pkg/v3/network/enginepublisher.go EnginePublisher Conn -->
<!-- @src pkg/v3/network/subscriber.go Subscriber NewSubscriber Drain SetFulfiller SetRequester Requester -->
<!-- @src pkg/v3/network/backfill.go Backfill NewBackfill RecordHave RecordReject RecordMarker RequestReplies RequestByID RequestProfile SetDirectFetcher -->
<!-- @src pkg/v3/network/fulfiller.go Fulfiller NewFulfiller OnDiscovery OnFetch SetNameSearcher SetDTagSearcher -->
<!-- @src pkg/v3/network/delivery_queue.go DeliveryQueue NewDeliveryQueue Enqueue -->
<!-- @src pkg/v3/network/healer.go Healer NewHealer -->
<!-- @src pkg/v3/network/canary.go SetWipedCallback TickCanary CanaryMissThreshold -->
<!-- @src pkg/v3/network/convergence.go Convergence NewConvergence Kick OnConverged -->
<!-- @src pkg/v3/network/redelivery.go Redeliverer NewRedeliverer Redeliver -->
<!-- @src pkg/v3/network/notestore.go NoteStore NewNoteStore Put Get Snapshot -->
<!-- @src pkg/v3/network/contentsource.go ContentSource NoteSink MultiSource NewMultiSource -->
<!-- @src pkg/v3/network/dispatchsink.go DispatchSink Put Keep ReferencesNote -->
<!-- @src pkg/v3/network/repobridge/repobridge.go Source New -->
<!-- @src pkg/v3/social/follows.go FollowGraph NewFollowGraph Follow Unfollow Following Followers -->
<!-- @src pkg/v3/network/peermanager.go PeerManager NotHeldError -->
<!-- @src pkg/v3/network/sourceselector.go SourceSelector -->
<!-- @src pkg/v3/network/directfetch.go DirectFetcher ErrNoDirectSource -->
<!-- @src pkg/v3/network/mirror.go Mirror NewMirror -->
<!-- @src pkg/v3/network/signaler.go Signaler NewSignaler -->
<!-- @src pkg/v3/modules/relay/relay.go HostID Host View Conn Provision -->
<!-- @src pkg/v3/modules/rendezvous/rendezvous.go Host View Conn Follows Queue Provision -->
<!-- @src pkg/v3/modules/follow/follow.go Host Follows Provision -->
<!-- @src pkg/v3/modules/topic/topic.go HostID Host View Conn Provision -->
<!-- @src pkg/v3/modules/post/post.go relay Provision -->
<!-- @src pkg/v3/modules/wiki/wiki.go relay Provision -->
<!-- @src pkg/v3/modules/profile/profile.go relay Provision -->
<!-- @src pkg/v3/network/media.go MediaFromEvent MediaAttachment -->
<!-- @src pkg/rtc/relayleg/leg.go Deps Conn ManagerFactory Stand -->
<!-- @src pkg/v3/modules/media/media.go Media -->
<!-- @src pkg/v3/modules/media/webrtc.go WebRTCSource -->
<!-- @src cmd/hyfae_ffi/engine.go relayHost newNetworkPublisher startBackfill startRelayRobustness startEventPump standPump replanNetPump View Conn Follows Queue -->
<!-- @src cmd/hyfae_ffi/wire_webrtc.go startWebrtcTier -->

## Module census

The whole running system is this table plus the two composition-root
pseudo-modules above. `TestArchitectureDoc_ModuleCensus` builds this set from
the live registry — every blank import in `pkg/v3/modules/standard`, `Register`
panicking on a duplicate ID — and checks each capability cell against interface
satisfaction on a freshly constructed instance, so a module that gains or drops
a `Worker` shows up here as a test failure rather than as a quietly wrong table.

The 20 IDs are also the operation namespaces in `pkg/v3/API.md`, which is
generated from the same registry.

<!-- @module-census -->
| ID | Provision | Validate | Operations | Subscriptions | Worker | Cleanup |
|---|---|---|---|---|---|---|
| bazaar | - | - | yes | - | - | - |
| comment | yes | yes | yes | yes | - | - |
| community | yes | yes | yes | yes | - | - |
| dm | yes | yes | yes | yes | - | - |
| follow | yes | yes | yes | yes | - | - |
| friendship | yes | yes | yes | yes | - | - |
| identity | yes | yes | yes | - | - | - |
| media | yes | yes | yes | yes | yes | - |
| moderation | yes | yes | yes | yes | - | - |
| notification | yes | yes | yes | - | - | - |
| post | yes | yes | yes | yes | yes | - |
| profile | yes | yes | yes | yes | - | - |
| rating | yes | yes | yes | yes | yes | - |
| relay | yes | yes | yes | - | - | - |
| rendezvous | yes | yes | yes | yes | yes | - |
| retention | yes | - | yes | - | - | - |
| search | yes | yes | yes | - | - | - |
| swarm | yes | - | yes | - | yes | yes |
| topic | yes | yes | yes | yes | - | - |
| wiki | yes | yes | yes | yes | - | - |

`retention` and `swarm` are the two shapes worth noticing: retention provisions
and exposes operations but validates nothing (it has no dependency that could be
missing — no signer, no publisher, no store requirement), and swarm runs a libp2p
host it must close, which makes it the only `CleanerUpper` in the tree. Every
module exposes operations; only `bazaar` does it with no `Provision` at all.

## What these diagrams deliberately leave out

- **The stack's wire vocabulary.** The coordination notes it exchanges — kinds
  21001 to 21005 and 11002, the want-list's 30008, the 30006 watermark, the
  21006 media signal, each with its `ToNote`/`Parse…` pair — are a protocol, and a class diagram of ten
  payload structs would state less than the struct definitions do. Diagram 5
  names the objects that speak it, which is the architecture-relevant part.
- **The transports under `Conn`.** `WSSDialer` and its js twins, and the pion
  `Manager` behind the WebRTC leg, all sit behind the one `Dialer`/`Conn` pair
  that diagram 5 already shows as the chokepoint.
- **Repository internals.** The 18 interfaces and their `sql*Repo`
  implementations are uniform; the interesting facts about them are which
  columns and constraints exist, and that lives in `ERD.mmd`, generated from the
  DDL rather than restated here.
- **sqlc.** `pkg/v3/repository/sql/db` is generated code. Naming it in diagram 3
  is the useful part; its method list is not worth a diagram that would need
  regenerating on every `sqlc generate`.
