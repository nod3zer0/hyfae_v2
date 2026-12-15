# hyfae design notes & TODO

Design decisions from the architecture consultation. Each section ends with
`TODO` checkboxes: diagram fixups (`docs/archive/diagrams/class_diag.drawio`) and follow-up docs
to write. Nothing here is code yet — it's the map for the redesign.

## Philosophy (the invariant everything serves)

hyfae is an experimental proof-of-concept decentralized social network.
Core thesis: **voluntary resource sharing** — "each according to their needs,
each according to their ability", but for software. Every node matters; the
network is the antithesis of the capitalist, extraction-driven networks.
Consequences that show up architecturally:

- **WoT is the economics layer.** Trust replaces payment as the anti-free-rider
  mechanism. `SharingPolicy = f(WoT.Score(peer) × DeviceCapabilities)`.
- **NIP-57 (zaps) is intentionally omitted** — no money rail.
- Must run as: (a) headless hyfae relay, (b) reusable library components others
  embed in their own apps (e.g. the WoT system), (c) in-browser social network.

---

## 1. Package structure

Driven by the import graph and the reference-by-id principle (leaf data types
stay pure; behavior lives in services).

- `social/` — `Node`, `Identity`, `Contact` (people/relationship types)
- `content/` — `Note`, `Media`, `Tag` (content types, pure data)
- `signer/` — the `Signer` **interface** + `LocalSigner` (see §7 — the port lives
  here, adapters may live elsewhere)
- `circle/` — `Circle`, `CircleConfig` (pure data; `CirclePolicy` implementations
  are services, see §14)
- `crypto/` (or `seal/`) — the `Sealer` boundary (gift-wrap / MLS, see §7a)
- `modules/` — feature modules (twitter, wiki, bazaar, stories, ...)
- primitives depend on **interfaces**, never on modules or services.

Rule: **pure construction on data types; network I/O and crypto on services.**
Leaf types never import transport/store. This split applies uniformly: `Note`
(§4), `Circle`/`CircleConfig` vs `CirclePolicy` (§14) all follow it.

**Follow vs friend (established project distinction):** these are separate
relationships and the `Contact`/social model must reflect both — `follow` =
one-way public interest (NIP-02 kind-3); `friend` = bilateral, consented, backs
trust-data sharing & SharedCircle membership (the friendship protocol, NIP-59
gift wrap). Don't collapse them into one edge.

### TODO
- [ ] Diagram: group cells into the package clusters above (visual swimlanes/containers)
- [ ] Diagram: `Contact` distinguishes `follows` (one-way) from `friends` (bilateral)
- [ ] Doc: `docs/packages.md` — final import-graph diagram + allowed-dependency direction

---

## 2. Router pattern (why it's "not a GoF pattern")

The router (`Router.Register(name, module)` / `Handle(module, op, payload)`) is
not in GoF because it's an *architectural* pattern, not an object-design one.
It's the same shape as `http.ServeMux`. Names for it: **Front Controller**,
**Command dispatch**, **Registry / Service Locator**, **Message Dispatcher**,
**API Gateway**. Keep it.

### TODO
- [ ] Diagram: keep `Router`(92); annotate it as "Front Controller / Dispatcher"
- [ ] Confirm modules self-register at `init()` (parallel to `KindRegistry`, below)

---

## 3. Serialization (JSON now, protobuf later)

- JSON is a **dev-only convenience**; replace with protobuf later.
- **Protobuf is LOCAL/P2P only — never for Nostr relays.** Nostr requires
  canonical JSON serialization for signatures (NIP-01).
- **"Carry, don't transcode":** wrap verbatim canonical-JSON Nostr events inside
  proto frames for P2P transport. Never re-serialize a signed event.
- `Codec` interface at the envelope boundary; per-module `.proto` (no central
  `oneof`). `json.RawMessage` == `[]byte` for pass-through.

### TODO
- [ ] Doc: `docs/serialization.md` — Codec interface, carry-don't-transcode rule, per-module proto layout
- [ ] Diagram: add `Codec` interface at the transport/envelope boundary

---

## 4. Circular dependency: where send/reply live

Problem: `Contact.send(Note)` and `Note.Reply(Note)` create a cycle (data type
reaching back into transport).

Resolution — the split rule:
- **Data types (`Note`) keep only pure builders/constructors** — `Reply()`,
  `Rate()`, `Patch()`, `Repost()` return new `Note` values, do **no** I/O.
- **Network I/O lives on services** — `Sender.Publish(note)`, `Fetcher.Fetch()`.
- **Ergonomic API is a `Session` facade at the composition root** that wires the
  two together, so callers get `session.Post(...)` without leaf types importing
  transport.

So the twitter module builds a `Note` (pure) and hands it to `Sender` — it does
**not** call a method on `Note` that sends.

### TODO
- [ ] Diagram: **remove `Contact.send(Note)`** (cell 23) — cycle
- [ ] Diagram: `Note`(26) keeps `Reply/Rate/Patch/Repost` but they're marked "pure builder, returns Note"
- [ ] Diagram: add `Session` facade at the composition root
- [ ] Diagram: dedupe `Sender`(56) vs `Fetcher`(37) — `Sender` = write/Publish, `Fetcher` = read/Subscribe (currently byte-identical duplicates)

---

## 5. Primitives: Post / Comment / Rating are NOT subtypes

There is **one wire `Note` type**, differentiated by `Kind`. `Post`, `Comment`,
`Rating`, `Article` are **constructors / Go embedding**, not inheritance
subtypes. Use composition (embedding), never an inheritance hierarchy.

### TODO
- [ ] Diagram: change `Comment`(42)/`Post`(43)/`Article`(103)/`Rating`(55) arrows to `Note` from "inherit" to "constructs / embeds"
- [ ] Doc: note that expertise ratings should reuse **NIP-32 (labeling)**

---

## 6. New kinds without coupling the core again: `KindRegistry`

Never `switch n.Kind` in the core. Instead a **`KindSpec` registry** that modules
populate at `init()` (parallel to `Router.Register`):

```
KindSpec {
  Kind      int
  Reach     Broadcast | Targeted        // static *intent* declared by the module
  Scope     Public | Circle             // orthogonal to Reach (see §13)
  Cacheable bool                         // is this kind cacheable *in principle*
}
```

Two-axis note (resolves the earlier `Broadcast|Targeted|Both|CircleScoped`
conflation): `Reach` and `Scope` are independent — a circle post can be
broadcast-within-circle or targeted. Keep them separate fields, not one flat enum.

**`KindSpec` is static intent; `SharingPolicy` (§10) is the dynamic decision.**
Distinct axes — do not merge:
- `KindSpec` = what a *kind* wants (declared once, at module init).
- `SharingPolicy` = what *I* actually do for *this peer* right now
  (`f(WoT.Score × DeviceCapabilities)`). `Cacheable` says a kind *may* be cached;
  whether I cache it for a peer is a SharingPolicy/capacity decision.

Content routing consults the registry, so a new module adds a new kind without
touching the core.

### TODO
- [ ] Diagram: add `KindRegistry` box + `KindSpec` fields
- [ ] Diagram: wire modules → `KindRegistry.Register()` at init
- [ ] Doc: `docs/kinds.md` — kind table, Distribution semantics

---

## 7. Ports & adapters (the unifying answer for 3 deployment targets)

Hexagonal architecture is what lets the same core run headless / as a library /
in-browser. Define ports as interfaces; swap adapters per target:

- `Store` — badger (native) / IndexedDB (browser)
- `Transport` — Yggdrasil/libp2p (native) / WebRTC (browser)
- `BlobProvider` — local FS / Blossom / remote
- `Signer` — **interface** (`Sign(payload) → sig`); adapters: `LocalSigner`
  (holds privkey) / `RemoteSigner` (NIP-46, holds **no** key, delegates).
  The diagram's `Signer`(118) with a `privkey` field is really `LocalSigner`.
- `Sealer` — see §7a (encryption boundary; depends on `Signer`, not the reverse)

sqlc over GORM: sqlc's driver-agnostic `database/sql` survives the
pure-Go/IndexedDB swap better; keep it behind the `Store` port regardless.

**Naming clarity (fixes an earlier contradiction):** `Signer` is the *port*, not
a key-holding primitive. Only `LocalSigner` holds a privkey. "The `signer/`
package holds the privkey" is wrong — it holds the interface; the key lives in the
`LocalSigner` implementation.

### TODO
- [ ] Diagram: draw the ports (`Store`, `Transport`, `BlobProvider`, `Signer`, `Sealer`) as interfaces
- [ ] Diagram: split `Signer`(118) → `Signer` interface + `LocalSigner`(privkey) + `RemoteSigner`(NIP-46)
- [ ] Diagram: show adapters per target (native vs browser)
- [ ] Doc: `docs/ports_and_adapters.md`

---

## 7a. Sealer — the encryption/decryption boundary

Encryption (gift-wrap NIP-59, NIP-44, MLS/NIP-104) is **neither** a pure builder
(§4) **nor** network I/O — it's a transform that consumes a `Signer` and produces
new events. It needs its own home so circles (§13/§14) have somewhere to live.

```
Sealer interface {
  GiftWrap(inner Note, to []pubkey) ([]Note, error)   // §13 Type 1 / §14 config
  Unwrap(outer Note) (Note, error)
  SealTo(inner Note, key GroupKey) (Note, error)        // NIP-44 shared key
  Open(outer Note, key GroupKey) (Note, error)
  // MLS group ops (NIP-104) behind the same boundary or a sub-interface
}
```

- Depends on `Signer` (to sign inner/outer events); `Signer` never depends on it.
- Sits between the module (which builds a pure `Note`) and `Sender` (which
  publishes): module builds → `Sealer` wraps → `Sender` publishes. Keeps `Note`
  pure and keeps transport ignorant of crypto.
- The `Codec` (§3) is orthogonal: `Sealer` operates on `Note` semantics
  (encrypt/wrap); `Codec` handles wire bytes (JSON/proto). Seal first, then encode.

### TODO
- [ ] Diagram: add `Sealer` interface between modules/`Session` and `Sender`
- [ ] Diagram: `Sealer → Signer` dependency edge (one direction only)
- [ ] Doc: fold into `docs/serialization.md` or a new `docs/crypto.md` — Sealer vs Codec ordering

---

## 8. Engine + Profile (the composition root)

`pkg/engine.Engine` already exists as the composition root (the FFI/HTTP
frontends are thin glue over it) but is **not in the diagram yet**.

- `Engine` wires ports + modules + services.
- `Profile` selects which modules/services/adapters are active per deployment
  target (headless relay / full app / browser).

### TODO
- [ ] Diagram: add `Engine` (composition root) — connect to Router, ports, modules
- [ ] Diagram: add `Profile` (replaces the dead empty `Profile`(88)) with real fields: active modules/services/adapters per target
- [ ] Diagram: **delete** the dead empty `Profile`(88) leftover

---

## 9. Background services vs request-driven modules

Two distinct execution shapes — this answers "where do loops live":

- **`Module`** — request-driven, `Handle(op, payload)` (called by Router).
- **`BackgroundService`** — `Start(ctx)`, owns a loop (Fetcher subscribe loop,
  Gossip sync, Healer, Notifier).

### TODO
- [ ] Diagram: add `BackgroundService` interface (`Start(ctx)`)
- [ ] Diagram: mark `Fetcher`(37) loop, `Healer`(110), `Signaling`(69), Gossip as `BackgroundService`

---

## 10. WoT as the resource-allocation layer

- Trust = the anti-free-rider mechanism (replaces payment).
- `SharingPolicy = f(WoT.Score(peer) × DeviceCapabilities)`.
- Capability tiers: browser(mobile) < browser(desktop) < native app;
  `DeviceCapabilities.Stable` gates who hosts/relays.

### TODO
- [ ] Diagram: add `SharingPolicy` — inputs `WoT.Score` + `DeviceCapabilities`
- [ ] Diagram: keep `DeviceCapabilities`(99); wire into `SharingPolicy`
- [ ] Doc: `docs/wot_economics.md` — trust-as-economics, sharing policy formula

---

## 11. Transports (native vs browser reality)

- **Yggdrasil** — L3 IP overlay; self-certifying IPv6 derived from ed25519 key;
  reliable via outbound-peering + mesh relaying; **no hole-punch dependency**.
  Strongest for **native** (stability + NAT). Exposes L3 → browsers can't join
  (needs TUN/raw sockets).
- **libp2p** — PeerID/DHT/Circuit Relay v2/DCUtR; hole-punch ~70–80%, **fails
  symmetric NAT**; relay v2 is transient by design.
- **WebRTC** — rendezvous, not addressing; browsers can't listen inbound; needs
  signaling + TURN.

Conclusion: **native tier uses Yggdrasil** (validated: more reliable than
libp2p's NAT traversal); **browser tier uses WebRTC/libp2p + a gateway**.

### Globally-routable device-based address
- pubkey = self-certifying / stable / device-based identifier.
- Inbound routability via a signed **Reachability event** (Nostr event binding
  `pubkey → [ygg addr, webrtc/relay info]`), resolved via Nostr relays instead
  of a global DHT.

### Browser reaches the mesh via a gateway
- A native node **proxies** mesh access for browsers (reuses the
  proxy-device / `DeviceLink.Delegate` path, NIP-46-style).

### What a browser can and cannot do (resolves the "browser as relay" tension)
The philosophy says browsers spin up relays/caches, but a browser **cannot accept
inbound connections** (no listen socket; WebRTC needs signaling + is peer-scoped).
So precisely:
- A browser **is not** a dialable `EmbeddedRelay`. Do **not** draw a
  browser → EmbeddedRelay-serving-strangers edge.
- A browser **can** be a **caching/serving peer**: it serves cached content over
  WebRTC data channels it already has, to peers it's already connected to. That's
  a `DeviceCapabilities` flag (`CanServeCache`), not a relay role.
- "Browser relay" in the philosophy = this serving-peer behavior, not a public
  relay. Native (stable) nodes run the real `EmbeddedRelay` (§11a).

### Multi-device identity (referenced across §7/§11, needs a home)
The `Identity`/`Signer` split, `DeviceLink.Delegate`, and the NIP-46 proxy path
all imply one identity across many devices:
- One `Identity` (pubkey) ← many `Device`s, each with its own `DeviceCapabilities`.
- A device may sign directly (`LocalSigner`) or delegate to another device's
  signer (`RemoteSigner` / NIP-46) — e.g. browser delegates to a native node.
- `DeviceLink` records the delegation; `Reachability` (above) lists per-device
  addresses under the one pubkey.

### TODO
- [ ] Diagram: add `Transport` port with adapters: `YggdrasilTransport`, `WebRTCTransport`, `Libp2pTransport`
- [ ] Diagram: add `Reachability` event type (pubkey → addresses), resolved via relays
- [ ] Diagram: add `Gateway` (native node proxies mesh for browser); connect to `Device`/`DeviceLink`
- [ ] Diagram: add `DeviceCapabilities.CanServeCache`; clarify browser is serving-peer, not relay
- [ ] Diagram: `Identity` 1←→N `Device`; `DeviceLink` delegation edge to `Signer`
- [ ] Doc: `docs/transports.md` — tier matrix, why Yggdrasil for native, reachability event
- [ ] Doc: `docs/identity_devices.md` — one identity / many devices, delegation, NIP-46
- [ ] Decide: is Yggdrasil embedded in-process or sidecar? (see §15)

---

## 11a. EmbeddedRelay (load-bearing — used by §11, §13, §14)

An in-process Nostr relay a node can run for itself and others. It's referenced
everywhere (circle-private relay §13, `RelayPolicy` §14, native serving §11) so it
gets a real definition.

```
EmbeddedRelay {
  AllowedPubkeys []pubkey?   // nil = open; set = access-controlled (circle-private)
  Store          Store       // reuses the §7 port
  scope          Public | Circle
}
```

- **Public mode**: open relay (or WoT-gated by `SharingPolicy`) — the headless
  hyfae relay deployment.
- **Circle-private mode**: `AllowedPubkeys` = circle members; existence/volume of
  circle traffic never touches public relays (§13 Type 1).
- **Only stable nodes run it** (native tier). Browsers do **not** — see §11
  "serving-peer, not relay." `DeviceCapabilities.Stable` gates hosting.
- Persists via the `Store` port; consulted by `RelayPolicy` (§14) and advertised
  via `Reachability`/NIP-65 (§11/§12).

### TODO
- [ ] Diagram: add `EmbeddedRelay` (fields above); wire `Circle → EmbeddedRelay` (circle mode) and `Profile`/`Engine → EmbeddedRelay` (headless mode)
- [ ] Diagram: `EmbeddedRelay → Store` (§7); gate on `DeviceCapabilities.Stable`
- [ ] Doc: fold into `docs/transports.md` or `docs/circles.md`

---

## 11b. Relay tiers: permanent inbox/outbox + temp rendezvous

Two relay tiers with different jobs — extends the NIP-65 inbox/outbox model with
an ephemeral rendezvous layer:

- **Permanent inbox/outbox (NIP-65)** — durable, slowly-changing, discoverable.
  The always-reachable async mailbox: "where I publish" (outbox) / "where people
  reach me" (inbox).
- **Temp relays** — ephemeral rendezvous for *active* interaction. A low-latency
  meeting point two+ peers converge on for the duration of a session/conversation.
  Session-scoped, TTL'd.

**Key invariant: temp relays are an optimization layer, never a replacement.**
Durability always falls back to the permanent inbox/outbox — if a temp relay dies
or a peer goes offline, delivery reverts to NIP-65. Temp = latency/rendezvous
optimization; permanent = the source of truth for reachability.

Mechanics:
- **Host** — usually a stable node's `EmbeddedRelay` (§11a), open or circle-private
  mode. `DeviceCapabilities.Stable` + `SharingPolicy` gate who hosts (voluntary
  resource sharing — a well-resourced friend hosts the meeting point).
- **Announce** — `TempRelayAnnounce` (§15 new P2P kind): signed, short TTL,
  heartbeat to stay alive; gift-wrapped if circle-scoped.
- **Select** — `Rendezvous`(54, `GetOptimalRelays`) picks the optimal temp relay by
  latency + mutual reachability + host stability.
- **Discover** — propagated via routing gossip (§12), scope-aware (circle temp
  relays gossiped only within the circle). `Device.temp-nostr`(46) and the
  `Reachability` event (§11) carry the current temp relay.
- **Lifecycle** — TTL + heartbeat; expiry handled by §12 freshness/churn
  (TTL + decay). No heartbeat → dropped, callers fall back to NIP-65.

Already seeded in the diagram (`Device.temp-nostr`, `Rendezvous`,
`TempRelayAnnounce`) — this section makes it first-class.

### TODO
- [ ] Diagram: add temp-relay tier — `Rendezvous`(54) → temp `EmbeddedRelay`(§11a); mark `Device.temp-nostr`(46) as "current temp relay"
- [ ] Diagram: `TempRelayAnnounce` (TTL + heartbeat) flowing through `Gossip`(§12); scope-aware
- [ ] Diagram: annotate fallback edge temp → permanent inbox/outbox (NIP-65)
- [ ] Doc: fold into `docs/transports.md` + `docs/routing_gossip.md` — two-tier relay model, temp lifecycle

---

## 12. Routing / discovery gossip layer

Trust-scoped app-layer routing protocol. Friends exchange where relays / forums /
posts / people exist, plus inbox/outbox/temp-relay updates → more resilient and
responsive network.

Components:
- `RoutingTable` — state, badger-backed (who/what is where, relay hints).
- `Gossip` / `RoutingSync` — `BackgroundService` doing anti-entropy exchange.
- Consumers: `Rendezvous`, `Fetcher`, `Healer`.

Reuse + new kinds:
- Reuse **NIP-65** (inbox/outbox relay lists), **NIP-66** (relay liveness).
- New: `TempRelayAnnounce`, `RoutingDigest` (gift-wrapped).

Four hard problems + defenses:
1. **Poisoning / eclipse** → hints are *soft & verifiable* against signed events;
   "misdirect ≠ forge" (a bad hint wastes a fetch, can't forge content).
2. **Freshness / churn** → TTL + decay on entries.
3. **Privacy leakage** → Bloom-filter digests, WoT-scoped, gift-wrapped.
4. **Convergence / loops** → version-per-origin anti-entropy.

### TODO
- [ ] Diagram: add `RoutingTable`, `Gossip`/`RoutingSync` (BackgroundService)
- [ ] Diagram: wire consumers `Rendezvous`(54), `Fetcher`(37), `Healer`(110) → `RoutingTable`
- [ ] Diagram: add scope field to routing entries: `scope: public | circle` (see §13)
- [ ] Doc: `docs/routing_gossip.md` — protocol, kinds, 4 defenses, Bloom digest format

---

## 13. Circles — privacy models (metadata non-leakage) — TWO distinct security models

**Critical rule: type the two models distinctly so the weak one can never borrow
the strong one's confidence.** The `type`/`enforcement` field must flow through
routing, sharing policy, and UI.

|  | **SharedCircle** (Type 1, aware/crypto) | **PersonalLens** (Type 2, one-sided guardrail) |
|---|---|---|
| Members know? | Yes, mutual consent | No, unilateral |
| Shared key? | Yes (group key / MLS) | No |
| Protects against | outsiders **and** relays (metadata) | accidental over-broadcast only |
| Metadata privacy | strong (with plumbing) | weak — leaks timing/interest |
| Membership mgmt | rotation, forward secrecy | none |
| Nostr mapping | MLS/NIP-104 **or** NIP-44 shared key + NIP-59 gift wrap | NIP-51 private list + gift-wrap-to-set |

### Type 1 — SharedCircle (the hard part is *metadata*, not content)
Encrypting content is trivial; hiding metadata on a public relay network is the
work. Naive "encrypt + publish" still leaks author pubkey, timing, group
existence, volume. Stack three things:
1. **Gift wrap (NIP-59)** — ephemeral author key; relay sees unlinkable pubkeys.
2. **Circle-private `EmbeddedRelay`** (`AllowedPubkeys` = members) — existence &
   volume never touch public relays. (This is the "spin up a relay for friends"
   idea, scoped to a circle.)
3. **Membership + forward secrecy** — **MLS/NIP-104** for real FS/PCS; MVP =
   shared NIP-44 key with manual rotation (caveat: removed members read
   pre-rotation history).

Still leaks: **traffic analysis** (if using public relays) and — always —
**insiders** (crypto never stops a member copying plaintext out).
NIP-29 is the WRONG tool here (relay sees everything) — that's for public forums.

### Type 2 — PersonalLens (a lens, really a materialized WoT query)
- A **NIP-51 private list** (encrypted to self), used as a *view filter* and/or a
  *targeting set* (gift-wrap-to-N).
- "Trust in some aspect" = a saved **WoT/expertise query** over
  `Contact.GetExpertise` → PersonalLens can **auto-populate from WoT**.
- Honest guarantee: content can be encrypted to the set, but no consensus, no
  rotation, members unaware & can leak, more metadata leaks. **It's a guardrail,
  not a boundary.** Name it exactly that in the UI.

### Integration ripple (easy to miss)
1. **Gossip must be circle-aware** — circle subjects must NOT enter the public
   `RoutingTable`; they route only within the circle (private relay / gift-wrap).
   → routing entries need `scope: public | circle`.
2. **`KindSpec.Scope = Circle`** (§6) — the *static* signal that a note is
   circle-bound. The *dynamic* write-path enforcement (encrypt to circle + route
   only to circle endpoints) is `SharingPolicy` reading that Scope. Keep the two
   axes separate: Scope = intent (on the kind), SharingPolicy = enforcement
   (per-peer). Do not add a `CircleScoped` value to SharingPolicy.
3. **Insider defection applies to both** — surface it so users calibrate. Circles
   bound the outsider/relay threat, never the member threat.

### Three visibility tiers (net result)
- **public** — Twitter/wiki/forums (NIP-29 / tags)
- **SharedCircle** — metadata-private (gift-wrap + private relay + MLS)
- **PersonalLens** — soft WoT-derived guardrail

### TODO
- [ ] Diagram: refine `Circle`(59) — promote `local: bool` to `type: SharedCircle | PersonalLens`
- [ ] Diagram: `Circle` fields → `id, type, members[], aspect, key/mlsGroup (SharedCircle only), relay: EmbeddedRelay?`
- [ ] Diagram: add `EmbeddedRelay` box (with `AllowedPubkeys`); wire `Circle → EmbeddedRelay`
- [ ] Diagram: wire `PersonalLens → WoT` (derives from expertise)
- [ ] Diagram: annotate `RoutingTable`/`Gossip` + `SharingPolicy` "respect circle scope"
- [ ] Doc: `docs/circles.md` — two models, threat table, NIP mapping, insider caveat

---

## 14. Circles — governance (governed, configurable spaces via pluggable policies)

A Circle is not just a privacy scope (§13) — it's a **space** that configures its
own governance, module set, relays, and moderation. **This must be modular**:
never a fixed struct (`votingEnabled bool; modules []string; relays []string`).
Instead reuse the registry pattern (parallel to `Router`/`KindRegistry`): a Circle
carries an extensible **policy bag**, and new policy types register themselves so
new modules add circle-level settings without coupling the core again.

**Data/service split (same rule as §4):** `Circle` and `CircleConfig` are **pure
data** (live in `circle/`, import nothing but primitives). `CirclePolicy`
implementations are **services** (they act, read WoT, touch relays) and live under
`modules/` or `circle/policy/`. `Circle` never imports a policy implementation.

```
Circle {
  ...(§13 fields)...
  config: CircleConfig            // versioned, governed (see distribution below)
}

CircleConfig {
  policies: map[PolicyType]PolicyValue   // opaque configs, keyed by type
}

CirclePolicy interface {           // pluggable; registered at init()
  Type() PolicyType
  Validate(CircleConfig) error
  Apply(ctx) ...
}

CirclePolicyRegistry.Register(type, factory)   // modules add new policy kinds
```

Concrete policies (each a pluggable implementation, ship a few, allow more):

- **GovernancePolicy** — *meta-policy*: decides how the other policies may change.
  Implementations: `OwnerOnly` (admin/dictator), `Majority`, `Quorum`,
  `WoTWeighted` (vote weight = WoT score). Only meaningful for **SharedCircle**
  (needs shared membership/identity); PersonalLens has no governance.
- **ModuleSetPolicy** — which content modules are active in the space (feed / wiki
  / bazaar / stories). A circle is effectively a "space with an app set."
- **RelayPolicy** — the circle's own `EmbeddedRelay`, chosen public relays,
  rendezvous strategy, public-relay fallback yes/no. Ties to §11/§12.
- **ModerationPolicy** — who may post, block/mute rules, content gating.
- **MembershipPolicy** — join/invite/removal flow, key rotation trigger (§13).

### Voting system
Voting is a `GovernancePolicy` implementation, not a bolt-on. Mechanics:
- Votes are **events** (a poll/vote `Kind`; reuse NIP-32 labels / a poll kind).
- Tally is **deterministic and verifiable** by every member from the event log —
  no trusted counter.
- A passed vote **mutates `CircleConfig`** (e.g. enable a module, swap a relay),
  producing a new signed config version.

### Config distribution & versioning
- **SharedCircle**: `CircleConfig` is a signed, encrypted, **versioned** event.
  Changes flow through the active `GovernancePolicy` (owner action or vote).
  Distribute over the circle's private channel (gift-wrap / private relay), never
  public — same scoping rule as §13.
- **PersonalLens**: config is **local-only** (your view/targeting settings). No
  governance, no distribution.

### TODO
- [ ] Diagram: add `CircleConfig` + `CirclePolicy` interface + `CirclePolicyRegistry`
- [ ] Diagram: wire `Circle` → `CircleConfig` → policies (`GovernancePolicy`, `ModuleSetPolicy`, `RelayPolicy`, `ModerationPolicy`, `MembershipPolicy`)
- [ ] Diagram: wire modules → `CirclePolicyRegistry.Register()` at init (parallel to KindRegistry §6)
- [ ] Diagram: show `WoTWeighted` governance consuming `WoT.Score` (§10)
- [ ] Diagram: `RelayPolicy` → `EmbeddedRelay`/`RoutingTable` (§11/§12)
- [ ] Doc: fold into `docs/circles.md` — policy registry, governance/voting, config versioning & distribution

---

## 15. Reuse a NIP vs. build a new P2P API (the original question)

Default posture: **reuse a NIP whenever the data touches public relays or other
Nostr clients; invent a new API only for hyfae-local P2P concerns no NIP covers.**
New APIs are protobuf/local (§3) and must never be required to read the public
network.

| Concern | Decision | What |
|---|---|---|
| Follows | **Reuse** | NIP-02 (kind-3) |
| Comments / threads | **Reuse** | NIP-22 |
| Reactions | **Reuse** | NIP-25 |
| Expertise / ratings / labels | **Reuse** | NIP-32 (labeling) |
| Lists (PersonalLens, mutes) | **Reuse** | NIP-51 |
| Encryption | **Reuse** | NIP-44 |
| Remote signing (multi-device) | **Reuse** | NIP-46 |
| Private groups / SharedCircle | **Reuse** | NIP-59 gift wrap + NIP-104 MLS |
| Inbox/outbox relays | **Reuse** | NIP-65 |
| Relay liveness/discovery | **Reuse** | NIP-66 |
| Set reconciliation | **Reuse** | NIP-77 (Negentropy) |
| Media | **Reuse** | NIP-94/96 / Blossom |
| Wiki | **Reuse** | NIP-54 (shipped) |
| Public forums/communities | **Reuse** | NIP-29 (relay-based groups) |
| Zaps / payments | **Omit** | intentionally none (philosophy) |
| Temp-relay announce (§11b) | **New (P2P)** | `TempRelayAnnounce` (TTL + heartbeat) — hyfae rendezvous |
| Routing digests | **New (P2P)** | `RoutingDigest` (gift-wrapped, §12) |
| Device reachability | **New (P2P)** | `Reachability` event (§11) |
| Circle config/governance | **New (on top of NIP-59/104)** | `CircleConfig` versioned event (§14) |
| Friend content bridge (§17) | **Reuse** | rebroadcast the author's signed event verbatim; no new kind |
| Bridge pointer (optional, §17) | **New (P2P)** | lightweight "fetch X from R1" for heavy media |
| Notifications (§17) | **New (local)** | `NotificationRegistry`/`NotificationSpec`; local, not on-wire |
| Carry frame for events | **New (P2P)** | proto envelope, carry-don't-transcode (§3) |

Rule of thumb: if a stock Nostr client should be able to read it → NIP. If it's
hyfae nodes coordinating among themselves → new local API, kept optional.

### TODO
- [ ] Doc: `docs/nip_reuse.md` — this table + exact kind numbers once assigned
- [ ] Assign kind numbers for the four new event types (pick unused ranges)

---

## 16. Open decisions (pending forks)

- [ ] **Yggdrasil: embedded in-process vs sidecar?** (§11) — embedding simplifies
  deploy but bloats the binary and complicates the browser build; sidecar is
  cleaner but adds an ops dependency.
- [ ] **SharedCircle: MLS/NIP-104 now vs shared-key-with-rotation MVP?** (§13) —
  MLS gives forward secrecy/PCS but is heavy; shared-key ships faster with the
  documented pre-rotation-history caveat.
- [ ] **sqlc migration timing** (§7) — keep current store, migrate behind the
  `Store` port before or after browser tier?
- [ ] **New-kind numbering** (§15) — reserve a range for hyfae P2P kinds.
- [ ] **Circle package placement** (§1/§14) — dedicated `circle/` vs under `social/`.
- [ ] **Public-tier abuse defense** — is WoT alone enough for the public tier, or
  is a minimal moderation/spam story needed beyond per-circle `ModerationPolicy`?
- [ ] **Bridge default: full-event rebroadcast vs pointer-notify?** (§17) —
  rebroadcast is self-authenticating & simplest; pointer saves bandwidth for
  heavy media but needs the friend to reach the source.
- [ ] **Bridge hop limit: 1 (direct friends) vs 2 (friend-of-friend)?** (§17) —
  wider reach vs amplification risk.

---

## 17. Friend-assisted notifications / content bridging

Scenario: I follow Alice on relay R1 (I'm connected to R1). My friend Bob also
follows Alice but is on R2, not R1. I'm on **both** R1 and R2. When Alice posts,
my client bridges her event to R2 so Bob sees it — even though Bob never reached
R1. A friend-assisted gap-filler for the outbox model: a resilience + latency +
censorship-resistance win, strongest for resource-poor peers (browser/mobile) and
partitioned networks. Directly serves the philosophy — well-connected nodes carry
content for friends who can't reach it.

**What actually moves:** Alice's *original signed event*, rebroadcast verbatim to
R2 (carry-don't-transcode §3). Because it's self-authenticating (Alice's
signature), I'm a courier who **can't forge** — same "misdirect ≠ forge" guarantee
as §12. Bob's normal follow-feed subscription on R2 matches it → it surfaces as a
new post. The notification is **emergent**; no special event type needed for the
common case. (Optional lightweight *pointer* mode — "Alice posted X, fetch from
R1" — for heavy media.)

**Trigger conditions (all must hold)** so it fires only on a real gap:
1. A friend (WoT-scoped) follows the author (their NIP-02 kind-3).
2. That friend can't already see it — not reachable on any relay they use
   (NIP-65 + routing gossip §12).
3. I share a relay with that friend that the author isn't on.

**Guardrails:**
- **Dedup** — relays dedup by event id; skip if the friend already has it.
- **Gap-only** — don't bridge what the outbox model already delivers (if the
  author's outbox ∩ friend's relays ≠ ∅, do nothing).
- **Hop limit** — bridge at most 1–2 hops (friend, maybe friend-of-friend); no
  unbounded flooding.
- **Rate limit / SharingPolicy** — WoT-scoped and capability-gated; you spend
  upload only for friends.
- **Circle safety (critical)** — **public-tier content only.** Never bridge circle
  content to a public relay or to anyone outside the circle. `KindSpec.Scope`
  (§6/§13) gates this hard.

**Where it lives:** a `FriendBridge` (a.k.a. `Propagator`) `BackgroundService` (§9)
— watches events on my connected relays, evaluates the trigger against routing
state, rebroadcasts. This **formalizes/reworks `Signaling`(69)** ("Notify new
messages from common contacts", "bridge relays" — which carries a TODO-rework
note). Suggest splitting `Signaling`(69) into (a) WebRTC signaling (transport) and
(b) this content bridge — unrelated concerns sharing an overloaded name.

### Extensible Notifier (modules define their own notifications)
The `Notifier`(105) must be **extendable by any module** — same registry idiom as
`Router`/`KindRegistry`/`CirclePolicyRegistry`. The core dispatches; modules
declare what is notifiable, how it's matched, and how it's delivered.

```
NotificationSpec {
  Type      NotificationType   // "new-post", "wiki-edit", "bazaar-offer", ...
  Match(event) bool            // module decides what triggers it
  Render(event) Notification   // module shapes the payload
  Channels  []Channel          // in-app / push / bridged-to-friend (§17 above)
}

NotificationRegistry.Register(spec)   // modules register at init()
```

- `FriendBridge` (above) is itself one registered source (bridged-to-friend
  channel); the twitter module registers "new post from follow"; wiki registers
  "watched article edited"; bazaar registers "offer on your listing"; etc.
- Core `Notifier` owns dedup, rate-limiting, delivery fan-out to `Channels`, and
  respects `KindSpec.Scope`/`SharingPolicy` uniformly so no module can leak circle
  content by accident.
- New module → new notification types with **zero core changes**.

### TODO
- [ ] Diagram: add `FriendBridge`/`Propagator` `BackgroundService`(§9); inputs = connected relays + routing gossip(§12) + friends' NIP-02/NIP-65; output = rebroadcast to friend's relay
- [ ] Diagram: rework `Signaling`(69) — split WebRTC-signaling vs content-bridge; wire bridge → `Notifier`(105)
- [ ] Diagram: make `Notifier`(105) registry-driven — add `NotificationRegistry` + `NotificationSpec`; modules → `Register()` at init (parallel to §6/§14)
- [ ] Diagram: mark bridge + notifier "respect `KindSpec.Scope`" (public-only bridging) (§6/§13)
- [ ] Doc: fold into `docs/routing_gossip.md` (bridge triggers/guardrails) + a `docs/notifications.md` (registry, specs, channels)

---

## 18. Diagram organization — where to put what

The single class diagram is now too dense. **Split `class_diag.drawio` into 5
linked pages (drawio tabs), one per layer.** A box lives on the page of its layer;
cross-page relationships are drawn as a "reference" box (same name, dashed) on the
consuming page. This maps 1:1 to the §1 package structure, so the diagram doubles
as the package map.

Legend for the tables below: **keep** = existing cell, leave as-is;
**edit** = existing cell, change fields/arrows; **new** = add a box;
**move** = existing cell belongs on this page.

### Page 1 — Core domain & ports (the stable skeleton)
Pure data + the port interfaces. This page should almost never change.
- `social/`: `Identity`(21) edit, `Node`(22) keep, `Contact`(23) edit (add
  `follows` vs `friends`, remove `send(Note)`)
- `content/`: `Note`(26) edit (methods marked "pure builder"), `Media`(27) keep,
  `Tag`(58) move
- constructors → `Note`: `Comment`(42) / `Post`(43) / `Article`(103) /
  `Rating`(55) — edit arrows to «constructs» (not inherit)
- **ports** (interfaces, one column): `Store` new, `Transport` new,
  `BlobProvider` new, `Signer`(118) edit→interface, `Sealer` new, `Codec` new
- `KindRegistry` + `KindSpec` new (Reach × Scope × Cacheable)
- store/blob adapters can sit here or Page 2: `database`(70)/`repository`(73)→
  `Store` adapter; `Provider`(66)/`remote`(29)/`local`(64)→`BlobProvider` adapter
- key edges: constructors →«constructs» `Note`; `Sealer → Signer` (one-way)

### Page 2 — Transport & relays
Everything about reaching peers.
- Signer adapters: `LocalSigner`(from 118) edit, `RemoteSigner` new (NIP-46)
- Transport adapters: `YggdrasilTransport` / `WebRTCTransport` / `Libp2pTransport`
  new (implement `Transport` ref)
- devices: `Device`(46) edit (mark `temp-nostr` = current temp relay),
  `Address`(50) keep, `Relay`(47) keep, `DeviceCapabilities`(99) edit
  (+`Stable`, +`CanServeCache`), `User device`(107) keep
- `EmbeddedRelay` new (§11a); `Gateway` new (§11); `Reachability` event new (§11)
- rendezvous/temp tier: `Rendezvous`(54) move; temp `EmbeddedRelay` selected by it;
  `Connections manager`(82) move
- key edges: `Identity` 1←N `Device`; `DeviceLink`→`Signer` (delegation);
  `EmbeddedRelay → Store`; temp relay --fallback--> permanent inbox/outbox (NIP-65)

### Page 3 — Routing, propagation & background services
The moving parts that keep the network fresh.
- `BackgroundService` interface new — tag: `Fetcher`(37) loop, `Healer`(110),
  `Gossip`, `FriendBridge`
- `RoutingTable` new (→`Store` ref); `Gossip`/`RoutingSync` new
- consumers → `RoutingTable`: `Rendezvous`(54 ref), `Fetcher`(37), `Healer`(110)
- `FriendBridge`/`Propagator` new (§17) — **rework `Signaling`(69)**: split into
  (a) WebRTC-signaling (Page 2) and (b) this content bridge (here)
- `Notifier`(105) edit→registry-driven: add `NotificationRegistry` +
  `NotificationSpec` new
- `Sender`(56) edit = write/Publish; `Fetcher`(37) = read/Subscribe (dedupe the
  duplicate)
- `SharingPolicy` new — reads `KindSpec.Scope` + `WoT.Score` + `DeviceCapabilities`
- `WoT` new (score/expertise; backs `Contact` expertise + `SharingPolicy`)
- `Bloom`(31) move (used for gossip digests)
- key edges: `FriendBridge` inputs = connected relays + `RoutingTable` +
  friends' NIP-02/NIP-65; bridge + notifier «respect KindSpec.Scope» (public only)

### Page 4 — Circles (privacy + governance)
- `circle/`: `Circle`(59) edit (`type: SharedCircle|PersonalLens`, `members`,
  `aspect`, `key/mlsGroup`, `relay`), `CircleConfig` new
- `CirclePolicy` interface + `CirclePolicyRegistry` new
- policies new: `GovernancePolicy` (`OwnerOnly`/`Majority`/`Quorum`/`WoTWeighted`),
  `ModuleSetPolicy`, `RelayPolicy`, `ModerationPolicy`, `MembershipPolicy`
- `Sealer` ref (gift-wrap/MLS is how circles stay private)
- key edges: `Circle → CircleConfig → policies`; `Circle → EmbeddedRelay`
  (circle-private); `PersonalLens → WoT`; `RelayPolicy → EmbeddedRelay`/
  `RoutingTable`; `WoTWeighted → WoT.Score`

### Page 5 — Composition root & modules (the wiring)
Shows how everything is assembled per deployment target.
- `Engine` new (composition root) — wires ports + registries + services + modules
- `Profile` new — selects active modules/services/adapters per target
  (**replaces the dead empty `Profile`(88)** — delete that cell)
- `Session` new — ergonomic facade (§4)
- `Router`(92) move (Front Controller / Dispatcher)
- registries (registration surfaces): `KindRegistry`, `CirclePolicyRegistry`,
  `NotificationRegistry` (refs)
- `modules/`: `Twitter`(36), `Wiki`(41), `Bazaar`(61), `Stories`(60) move
- key edges: each module --Register at init--> `Router` + `KindRegistry` +
  `NotificationRegistry` + `CirclePolicyRegistry`; `Engine` → Profile-selected
  ports/adapters; `Session` → `Sender`/`Fetcher`/`Sealer`

### Suggested order of work
1. Page 1 first (data + ports) — the contract everything else references.
2. Page 5 next (Engine/Profile/registries) — proves the wiring closes.
3. Pages 2–4 in any order — they hang off the Page 1 ports and Page 5 registries.

### TODO
- [ ] Split `class_diag.drawio` into 5 pages per the layout above
- [ ] Add a top-level "index" note on Page 1 linking the 5 pages
- [ ] Use dashed "reference" boxes for cross-page relationships (don't duplicate real definitions)

---

## 19. Concrete diagram placement (anchored to current cells)

The abstract TODOs ("add X at the Y boundary") don't say *where* on the actual
single-page `class_diag.drawio`. This section grounds every change in real cell
IDs: what it anchors to, roughly where to place it, and which edges to draw.
Coordinates are suggestions (the diagram spans ~x[-480..2125], y[-490..1650]).

**Your diagram already has three implicit subsystems — anchor new infra to the
matching one:**
- **Persistence**: `database`(70) → `repository`(73)
- **Blobs**: `Provider`(66) → `remote`(29) / `local`(64) / `p2p`(33) / `Bloom`(31)
- **Relays+transport**: `Connections manager`(82) ↔ `Relay`(47) / `Rendezvous`(54)
  / `Sender`(56) / `Fetcher`(37) / `Device`(46) / `Address`(50)

Edge-style convention already in your diagram: open diamond = aggregation,
plain line (endArrow=none) = association, `classic` arrow = directional/"is-a".
Use **dashed** for new «uses»/dependency edges.

### Worked example — the `Codec` (the one you asked about)
There is no envelope box because **the envelope boundary is the seam between
`Sender`(56)/`Fetcher`(37) and `Connections manager`(82)** — where a `Note`
becomes bytes for a relay/peer.
- Add `Codec` «interface» at ~(1650, 650), between `Sender`(56)@(1400,1000) and
  `Connections manager`(82)@(1510,150).
- Edges: `Sender`(56) --«uses» (dashed)--> `Codec`; `Fetcher`(37) --«uses»-->
  `Codec`. For P2P proto framing, `Codec` sits on the path
  `Connections manager`(82) → `p2p`(33).

### Ports — mostly *promote existing cells*, don't add from scratch
- **`Store`**: edit `repository`(73) → title «interface» Store (Put/Get/Query).
  `database`(70) is already its adapter. Add `IndexedDB` adapter ~(-410,130)
  below `database`(70); edge → `repository`(73).
- **`BlobProvider`**: edit `Provider`(66) → title «interface» BlobProvider.
  `remote`(29)/`local`(64) are already adapters. Optional `Blossom` adapter
  ~(-120,590) → `Provider`(66).
- **`Transport`**: new «interface» ~(1750,-30) next to `Connections manager`(82);
  `Connections manager`(82) --«uses»--> `Transport`. New adapters below it:
  `YggdrasilTransport` ~(1750,80), `WebRTCTransport` ~(1950,80),
  `Libp2pTransport` ~(2150,80) — each → `Transport`. (Note: `p2p`(33) is a *blob*
  adapter, not transport — don't reuse it here.)
- **`Signer`**: split `Signer`(118)@(1000,220) → `Signer` «interface» (Sign) at
  (1000,220); `LocalSigner`(privkey/pubkey) ~(870,380); `RemoteSigner` (NIP-46,
  no key) ~(1130,380). Both → `Signer` interface. `Identity`(21) aggregates the
  `Signer` interface (re-point existing edge 119).
- **`Sealer`**: new «interface» ~(900,515) between `Note`(26)@(630,515) and
  `Sender`(56). Edges: `Sealer` --«uses»--> `Signer` interface; write path becomes
  `Session`/module → `Sealer` → `Sender`(56).

### Core-domain edits (existing cells)
- `Contact`(23): delete the `+ send(Note): Type` line (the cycle).
- `Note`(26): relabel `Reply/Rate/Patch/Repost` as "pure builder → Note".
- constructors `Comment`(42)/`Post`(43)/`Article`(103)/`Rating`(55): their edges
  to `Note`(26) already exist (80/ classic / 79) — just relabel to «constructs».
- `Sender`(56): it's currently a byte-copy of `Fetcher`(37). Rewrite its methods to
  `Publish/Send`; leave read methods on `Fetcher`(37).
- `Signaling`(69)@(1070,1250): split — keep it for WebRTC signaling only; move
  "notify common contacts / bridge relays" into the new `FriendBridge` (below).

### New services (relays+transport / routing cluster)
- **`EmbeddedRelay`**: ~(1000,-220) near `Relay`(47). Edges: `EmbeddedRelay`
  --«uses»--> `repository`(73)/Store; `Circle`(59) --> `EmbeddedRelay`; gate note
  from `DeviceCapabilities`(99) `Stable`.
- **`Reachability`** (event): ~(2150,-490) near `Address`(50). Edges: `Identity`(21)
  --> `Reachability`; `Reachability` aggregates `Address`(50).
- **`Gateway`**: ~(1300,-350) near `Device`(46). Edge: `Device`(46)/DeviceLink -->
  `Gateway`.
- **`SharingPolicy`**: ~(2150,-160) near `DeviceCapabilities`(99). Edges:
  `SharingPolicy` --«uses»--> `DeviceCapabilities`(99) and --«uses»--> `WoT`.
- **`WoT`**: ~(400,150) near `Contact`(23). Edges: `WoT` reads `Contact`(23)
  expertise; `WoT` --> `SharingPolicy`; `PersonalLens` --> `WoT`.
- **`RoutingTable`**: ~(1840,320) below `Rendezvous`(54). Edges: `Rendezvous`(54),
  `Fetcher`(37), `Healer`(110) --> `RoutingTable`; `RoutingTable` --> `repository`(73).
- **`Gossip`/`RoutingSync`**: ~(2050,320) next to `RoutingTable`. Edges: -->
  `RoutingTable`; --«uses»--> `Bloom`(31) (digests).
- **`FriendBridge`**: ~(1300,1250) next to (split) `Signaling`(69). Edges: -->
  `Notifier`(105); --«uses»--> `RoutingTable`, `Fetcher`(37), `Sender`(56).
- **`BackgroundService`** «interface»: small marker ~(1620,740) near `Healer`(110);
  dashed «implements» from `Fetcher`(37), `Healer`(110), `Gossip`, `FriendBridge`.

### New registries + composition root
- **`KindRegistry`+`KindSpec`**: ~(350,1040) left of `Router`(92). Edges: modules
  (`Twitter`36/`Wiki`41/`Bazaar`61/`Stories`60) --Register--> `KindRegistry`;
  `Sender`(56)/`Fetcher`(37) consult it.
- **`NotificationRegistry`+`NotificationSpec`**: ~(-480,1050) above `Notifier`(105).
  Edges: modules --Register--> it; `Notifier`(105) --> `NotificationRegistry`.
- **`Session`**: ~(760,1040) right of `Router`(92). Edges: `Session` -->
  `Sender`(56)/`Fetcher`(37)/`Sealer`.
- **`Profile`**: fill the dead `Profile`(88)@(-250,1225) with real fields
  (active modules/adapters per target).
- **`Engine`**: ~(-480,900) as the top-level box. Edges: `Engine` --> `Router`(92),
  `Profile`(88), and the ports (`Store`/`Transport`/`BlobProvider`/`Signer`/`Sealer`).

### Circles cluster (around `Circle`(59)@(1900,480))
- `Circle`(59): edit fields → `type`, `members`, `aspect`, `key/mlsGroup`, `relay`.
- **`CircleConfig`**: ~(2100,480) next to `Circle`(59); edge `Circle`(59) -->
  `CircleConfig`.
- **`CirclePolicy` «interface» + `CirclePolicyRegistry`**: ~(1900,780) below
  `Circle`(59). Policies (`Governance`/`ModuleSet`/`Relay`/`Moderation`/
  `Membership`) ~(2100,780) implementing it. Edges: `CircleConfig` --> policies;
  modules --Register--> `CirclePolicyRegistry`; `RelayPolicy` --> `EmbeddedRelay`;
  `GovernancePolicy(WoTWeighted)` --«uses»--> `WoT`.

> Note: this maps everything onto the **current single page**. If/when you split
> per §18, carry these anchors into their target pages and replace cross-page
> anchors with dashed reference boxes.

---

## Diagram cleanup checklist (consolidated)

- [ ] Delete dead empty `Profile`(88) leftover (replace with real Profile, §8)
- [ ] Remove `Contact.send(Note)`(23) — cycle (§4)
- [ ] Dedupe `Sender`(56) vs `Fetcher`(37) into write vs read roles (§4)
- [ ] `Contact` distinguishes `follows` (one-way) from `friends` (bilateral) (§1)
- [ ] Add `Engine` composition root (§8)
- [ ] Add ports: `Store`, `Transport`, `BlobProvider`, `Signer`, `Sealer` (§7/§7a)
- [ ] Split `Signer`(118) → `Signer` interface + `LocalSigner` + `RemoteSigner` (§7)
- [ ] Add `Sealer` interface between modules/`Session` and `Sender`; `Sealer → Signer` (§7a)
- [ ] Add `KindRegistry` + `KindSpec` (Reach × Scope, Cacheable) (§6)
- [ ] Add `BackgroundService` interface; tag the loops (§9)
- [ ] Add `SharingPolicy` (dynamic; reads KindSpec.Scope) (§10/§13)
- [ ] Add `RoutingTable` + `Gossip`/`RoutingSync` (§12)
- [ ] Add `Reachability` event + `Gateway` (§11)
- [ ] Add `DeviceCapabilities.CanServeCache`; `Identity` 1←→N `Device`; `DeviceLink`→`Signer` (§11)
- [ ] Add transport adapters (Yggdrasil/WebRTC/libp2p) (§11)
- [ ] Add `EmbeddedRelay` (AllowedPubkeys/scope/Store); gate on `Stable` (§11a)
- [ ] Add temp-relay tier: `Rendezvous`(54)→temp `EmbeddedRelay`, `Device.temp-nostr`(46), `TempRelayAnnounce`, fallback→NIP-65 (§11b)
- [ ] Add `FriendBridge`/`Propagator` BackgroundService; rework `Signaling`(69) into signaling vs bridge (§17)
- [ ] Make `Notifier`(105) registry-driven: `NotificationRegistry`+`NotificationSpec`; modules Register at init (§17)
- [ ] Refine `Circle`(59) into SharedCircle/PersonalLens + `EmbeddedRelay` (§13)
- [ ] Add `CircleConfig` + `CirclePolicy`/`CirclePolicyRegistry` + policy implementations (§14)
- [ ] Add `Codec` interface at envelope boundary (§3)
- [ ] Fix inheritance arrows on Post/Comment/Rating/Article → "constructs" (§5)
- [ ] Group cells into package swimlanes incl. `circle/`, `crypto/`/`seal/` (§1)

## Docs to write — with contents brief (what goes in each)

Each doc below has an outline so you know what to put where. Source material is
already in the referenced sections — these docs *expand* them into standalone
references. Rough size in parentheses.

### [ ] `docs/packages.md` (§1) — small
- One import-graph diagram: boxes = packages, arrows = allowed imports (all point
  *inward* toward primitives).
- Per-package responsibility one-liner (`social`, `content`, `signer`, `circle`,
  `crypto`/`seal`, `modules`, `engine`, `ports`, `adapters`).
- The dependency rule + the **forbidden edges** (leaf → transport/store), and how
  you'll enforce it (e.g. an import-lint or a `go vet`/`depguard` check).
- Reference-by-id example: `Note` stores `author pubkey`, not `*Identity`.

### [ ] `docs/serialization.md` (§3) — small
- `Codec` interface definition + where it sits (envelope boundary).
- JSON-now / protobuf-later; why Nostr stays JSON (NIP-01 canonical signing).
- **Carry-don't-transcode**: a diagram of a proto frame wrapping a verbatim
  canonical-JSON event; the "never re-serialize a signed event" rule.
- Per-module `.proto` convention (no central `oneof`); `json.RawMessage` passthrough.
- Ordering vs `Sealer`: **seal then encode** (cross-ref `crypto.md`).

### [ ] `docs/crypto.md` (§7a) — medium
- `Sealer` interface + methods; the one-way `Sealer → Signer` dependency.
- Pipeline placement: build (pure) → seal → encode → send.
- The three modes and what each protects: gift-wrap NIP-59 (author+content),
  shared-key NIP-44 (content), MLS NIP-104 (content + forward secrecy).
- Metadata vs content; the **insider caveat** (crypto never stops a member leaking).
- Key management / rotation → defer details to `circles.md` membership.

### [ ] `docs/kinds.md` (§6) — medium
- `KindSpec` fields (`Kind`, `Reach`, `Scope`, `Cacheable`) + the init-time
  registry mechanism.
- The **full kind table**: kind number → module → Reach/Scope/Cacheable → NIP ref.
- Static-intent (`KindSpec`) vs dynamic (`SharingPolicy`) separation restated.
- **"How to add a new kind"** checklist for module authors (the payoff doc).

### [ ] `docs/ports_and_adapters.md` (§7) — medium
- The 6 port interfaces (`Store`, `Transport`, `BlobProvider`, `Signer`, `Sealer`,
  `Codec`), each with its method signatures.
- **Adapter matrix**: port × deployment target (native / browser / headless).
- sqlc-behind-`Store` rationale.
- How `Profile` (§8) selects which adapter is wired per target.
- Rule: the core depends only on ports, never on a concrete adapter.

### [ ] `docs/wot_economics.md` (§10) — medium
- Trust-as-economics thesis (the philosophy, made concrete).
- `WoT.Score` model: inputs (follows NIP-02, expertise labels NIP-32, friend graph)
  → a score; how it decays/updates.
- `SharingPolicy = f(WoT.Score × DeviceCapabilities)`: the decision table — for a
  given peer, do I host / cache / bridge / relay?
- `DeviceCapabilities` fields + the capability tiers.
- Free-rider defense; why no zaps.

### [ ] `docs/transports.md` (§11 / §11a / §11b) — large
- Transport tier matrix (Yggdrasil / libp2p / WebRTC × native / browser) + why
  Yggdrasil for native (NAT reliability).
- `Reachability` event schema (pubkey → per-device addresses).
- `Gateway`/proxy path for browser; browser = **serving-peer, not relay**.
- `EmbeddedRelay` definition + Public / Circle-private modes.
- **Two-tier relay model**: permanent NIP-65 inbox/outbox + temp rendezvous;
  temp lifecycle (announce / heartbeat / TTL / fallback-to-NIP-65).

### [ ] `docs/identity_devices.md` (§11) — small
- One `Identity` ← many `Device`s model.
- `Signer` split: `LocalSigner` vs `RemoteSigner` (NIP-46).
- `DeviceLink` delegation flow (browser delegates to native node).
- Pairing/onboarding flow; per-device addresses under one pubkey via `Reachability`.

### [ ] `docs/routing_gossip.md` (§12 + §11b + §17) — large
- `RoutingTable` entry schema: subject → location, `scope` (public/circle),
  version, TTL.
- Gossip protocol: anti-entropy, version-per-origin, Bloom-filter digests.
- The **4 hard problems + defenses** (poisoning / churn / privacy / convergence).
- Temp-relay lifecycle (from §11b) as a routing consumer.
- `FriendBridge` trigger conditions + guardrails (from §17).
- **Staleness-tolerance requirement**: bridge + rendezvous must degrade safely
  when gossip is stale (misfire = wasted fetch, never a leak).

### [ ] `docs/circles.md` (§13 / §14) — large
- Two privacy models table + threat model; Type 1 stack (gift-wrap + private relay
  + MLS); Type 2 PersonalLens (NIP-51 + WoT); the insider caveat.
- Governance: `CirclePolicy` registry + the 5 policies (Governance / ModuleSet /
  Relay / Moderation / Membership).
- Voting mechanics (events, deterministic tally, config mutation).
- `CircleConfig` distribution & versioning (SharedCircle signed/encrypted vs
  PersonalLens local-only).
- How circle **scope** is enforced across routing / sharing / notifier.

### [ ] `docs/nip_reuse.md` (§15) — small
- The reuse-vs-new table + the rule of thumb.
- For each **new** API (`TempRelayAnnounce`, `RoutingDigest`, `Reachability`,
  bridge pointer): purpose, schema sketch, why no NIP fits.
- Assigned kind numbers once chosen (§16 open decision).

### [ ] `docs/notifications.md` (§17) — small
- `NotificationSpec` / `NotificationRegistry` + `Channels` (in-app / push /
  bridged-to-friend).
- "How a module registers a notification" walkthrough.
- Core responsibilities: dedup, rate-limit, scope enforcement.
- `FriendBridge` as one registered source.

### Suggested writing order
Mirror the diagram order (§18): `packages.md` + `ports_and_adapters.md` first
(the contract), then `kinds.md` + `serialization.md` + `crypto.md` (the wire),
then the feature docs (`transports`, `routing_gossip`, `circles`, rest) last.
