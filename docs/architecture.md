# Hyfae architecture

This document describes the **current implementation**. Historical decisions
are indexed in [adr/README.md](adr/README.md); retired designs live in the
[archive](archive/). Type-level seams are drawn in
`backend/docs/v3-class-diagrams.md`, and the database is documented in
`backend/docs/ERD-notes.md`.

## System shape

```mermaid
flowchart TB
    subgraph Client[Flutter client]
        UI[Feature screens and Riverpod providers]
        EH[EngineHelper and event stream]
        UI --> EH
    end

    subgraph Engine[Go engine: native FFI or browser WASM]
        BUS[JSON ABI and request scheduler]
        REG[Module registry]
        MOD[Operations, subscriptions, workers]
        STORE[(Per-account SQLite + FTS5)]
        NET[Relay and media network planes]
        BUS --> REG --> MOD
        MOD --> STORE
        MOD --> NET
    end

    RELAY[Nostr relays]
    PEER[WebRTC peers]
    HTTP[HTTP / Blossom servers]

    EH <-->|Requests, results, events| BUS
    NET <-->|Signed events and wants| RELAY
    NET <-->|Media blob bytes| PEER
    NET <-->|Media fallback and mirror upload| HTTP
```

There is no HTTP server between Flutter and the engine. Native builds link a
C ABI; browser builds use a worker and JavaScript bridge around the same Go
engine compiled to WASM. Android, Linux, web, and Windows have build paths;
recorded runtime evidence is strongest on Linux and Chromium, not every
runner directory.

## Frontend

`frontend/lib/` is primarily presentation and platform integration
(ADR 0020):

- `lib/src/app/` — bootstrap, account gate, recovery, multiple account slots,
  and first-run tour.
- `lib/src/core/` — engine contracts, native FFI loading, browser worker
  bridge, and account storage.
- `lib/modules/` — feed, DM, notifications, profile/network map, search,
  settings, and trust surfaces.
- `lib/shared/` — `EngineHelper`, provider conventions, theme tokens,
  diagnostics, telemetry, and shared widgets.
- `lib/l10n/` — English and Czech localization sources.

Engine calls use `EngineHelper.sendQuery` or `sendCommand`; providers do not
call the low-level `engine.send` directly. See
`frontend/lib/shared/engine/README.md` for the provider contract.

## Engine boundary and request scheduling

`backend/cmd/hyfae_ffi/engine.go` is the composition root. It parses
`engineConfigSpec`, opens identity/storage, constructs the relay and media
planes, and registers modules.

The native C ABI exports ten entry points covering initialization, last
error, JSON send, cancellation, event callback registration, string release,
account slots, deterministic demo seeding, local account deletion, and
shutdown. Browser code exposes equivalent behavior through its worker bridge.

Requests use `{module, operation, payload}` envelopes with request IDs and a
query/command type. Results, asynchronous signals, logs, and notifications
return on the event stream. The scheduler prioritizes commands and
interactive work, supports latest-wins supersession, exact-request
coalescing, cancellation, and bounded admission. See
[request-scheduler.md](request-scheduler.md).

Important configuration includes `dataDir`, optional `dbDsn`,
`disabledModules`, `blossomServer`, `mediaCacheBudgetMB`,
`mediaWebrtc.stunUrls`, `mediaWebrtc.turnServers`, and `trustGating`. TURN
entries are structured `{url, username, credential}` objects. Test-only
options disable bootstrap relays or permit private HTTP sources; production
does not enable them.

## Modules

A module implements `module.Module` and opts into capabilities such as
`Handler`, `Provisioner`, `Subscriber`, `Worker`, `Validator`, and
`CleanerUpper`. It receives a narrow module context rather than the whole
engine. The standard manifest is
`backend/pkg/v3/modules/standard/standard.go`.

| Area | Operation-bearing modules |
|---|---|
| Identity and social graph | `identity`, `profile`, `follow` |
| Content and moderation | `post`, `comment`, `rating`, `moderation` |
| Discovery and network | `topic`, `rendezvous`, `relay`, `search`, `preview` |
| Media and local data | `media`, `retention`, `storage`, `sharing` |
| Communication | `dm`, `notification`, `noticetrust` |
| Events and private groups | `calendar`, `sync`, `circle`, `mailbox` |

The composition root also registers `noticeforward`, an internal subscription
module without public operations, and host service modules `relayhost`,
`suggesthost`, and `net`. `relayhost` shares network handles without operations;
`suggesthost` exposes `storeModel`; `net` exposes coordination, introspection,
request, and host-state operations. These host operations are intentionally
outside the generated standard-module API. The hosts are not additional
product modules.

The generated [API contract](../frontend/BACKEND_API.md) is the canonical
operation and field list. Regeneration commands are in
[developing.md](developing.md#backend-adding-or-changing-a-module).

A module listed in `disabledModules` is **absent** from the running registry:
its operations answer “unknown module,” its subscriptions do not stand, and
the frontend hides its entry points. Wiki and fact-check source/modules are
deleted, not merely disabled.

## Event network

### Relays and convergence

Nostr relays carry all event traffic: posts, comments, ratings, trust shares,
moderation labels, DMs, backfill coordination, and WebRTC signaling.
`go-nostr` provides the protocol primitives.

The network plane maintains relay health and coverage, converges on useful
relay sets from social/topic evidence, preserves manually pinned relays, and
coordinates subscriptions across shared leases. Relevant decisions include
ADR 0013, 0048, 0054, and 0056.

### Backfill and notices

Backfill uses two phases (ADR 0015 and
[content-requests](nips/content-requests.md)):

1. discover which event IDs peers hold;
2. fetch original signed events through relay fulfillment.

Responses are bound to relay provenance rather than requester-supplied
destinations. Notice planes use the same transport primitives but maintain
separate liveness and policy scopes. Direct WebRTC transfer of arbitrary
Nostr events is retired (ADR 0051).

## Account synchronization

Interactive account devices hold the same social key and synchronize protected
state through self-addressed encrypted records (ADR 0058). Profile kind-0 and
follow kind-3 mutations also enter this outbox as exact signed events, in addition
to ordinary relay publication, so account sync can forward them when ordinary
profile/follow relay ingest misses them. Boot also replays the current metadata
and follow edition; exact signed-event deduplication keeps replay idempotent.
Replay runs in the post-provision worker phase, and self-authored editions from
another account device are accepted by timestamp rather than dropped as echoes.
`sync.devices` lists the current installation and devices discovered from accepted
records, with a one-time legacy backfill and live updates for new/conflicting
revisions. Last seen means the newest accepted sync record, not online presence.
Recent, stale, registered, and conflict states are shown separately; identical
relay replays do not refresh activity. `sync.conflicts` exposes canonical and
conflicting payloads for inspection; `conflict.review` only marks evidence reviewed
locally and clears its warning without choosing or deleting content. Resource-only
availability nodes remain independently keyed and appear in the sharing roster instead.

## Resource sharing

The `sharing` module owns ordered, persisted resource/audience rules for
discovery, event serving, and media serving. Relay fulfillment, reconciliation,
and WebRTC chunk gates evaluate the same resource-aware policy. Rule allowances
are rolling item/byte budgets with optional shared outer pools; verified family
devices consume one family allowance. `sharing.policy.get`, `policy.set`, and
`policy.simulate` expose the policy and its explanation without a UI-local
fallback. `policy.reset` restores sharing rules and upload bandwidth without
changing retention, storage, or device traffic policy. The Flutter console keeps
Overview, Storage, Network, and a simple Devices tab: per-person/per-tag post-age
defaults and overrides, a combined signed-event-content/evictable-media MiB cap,
total daily traffic, sharing upload bandwidth, and metered/battery posture. The
advanced rule editor is disabled in the UI for now. `sharing.device.proof` signs
only with the running device key; `device.enroll` and `device.revoke` use the
interactive social signer and publish the roster, so enrollment needs no master
mnemonic or unauthenticated daemon API. `status.get`, `content.list`, and
`activity.list` expose the same availability snapshot, per-resource state, and
bounded local observations to the Flutter console and to
`hyfaed status [-watch] [-json]`. Status inspection does not trigger re-mirroring.
Availability devices bind the existing kind-11006 presence and kind-11004
capabilities documents to their current kind-11007
family roster and mirror that already-signed roster verbatim. `creator.get`
verifies those documents at read time, tolerates roster-after-presence delivery,
and reports fresh presence, advertised event/media support, and locally measured
successful retrieval separately. Protected private/circle records remain on
their specialized paths.

## Media plane

Media resolution follows **local bytes → relay-signaled WebRTC →
HTTP/Blossom**. Relay events carry discovery and encrypted session signaling,
never the media body itself. HTTP may also receive mirror uploads.

`backend/pkg/chunking/` provides UnixFS-compatible chunk layout and CID
identity. `backend/pkg/rtc/` implements native and browser WebRTC sessions,
including multi-source transfer logic. `backend/pkg/v3/chunkstore/` persists
local chunks through repository interfaces. Retrieved bytes must match the
expected SHA-256 before adoption.

The native Yggdrasil/libp2p host and Bitswap exchange were retired on
2026-11-16 (follow-up in ADR 0051). Surviving `p2p_*` table names, legacy
migration code, and “swarm” names inside `pkg/rtc` do not reintroduce that
transport.

A default Blossom mirror and public TURN configuration exist; settings can
override them, and `off` disables the mirror. These defaults involve third-
party network services and are not privacy-neutral. Background attachment
precaching and remote-request limits are covered in
[limitations.md](limitations.md#remote-media-retrieval-has-privacy-and-hardening-limits).

## Storage

Each account has its own SQLite database, normally `hyfae_v3.db` in its slot.
Native storage uses the pure-Go `modernc` driver with WAL and FTS5; the
browser uses its JS SQLite/OPFS path. Store-touching native tests and builds
need the `sqlite_fts5` tag; `backend/go.mk` supplies it through the Makefiles.

Queries are sqlc-generated under `repository/sql/db/`. The schema includes
content, trust evidence, moderation, retention, network, media, DM, and
notification records. The `p2p_*` prefix is partly historical: chunk records
remain active while native swarm transport records are legacy.

The ERD's many unconnected tables are not necessarily unrelated. Labels,
ratings, follows, and provenance can arrive before their target posts or
profiles, so those links stay soft instead of rejecting valid out-of-order
evidence. Derived projections and local settings also sit outside the central
content graph. The documented soft references are not an exhaustive map of
repository joins.

The schema is not application-layer encrypted. Identity keys have a separate
sealed-custody path; cached content and DM bodies do not inherit that
protection.

## Trust, feed, and moderation

- **Per-tag, two-axis ratings:** Agreement remains a rater's stated opinion;
  Quality contributes evidence about people (ADR 0009, 0039).
- **Subjective-logic representation:** positive/negative evidence counts,
  uncertainty, decay, and bounded damped propagation. Derived scores are
  viewer-local views, not global facts.
- **Feed composition:** trust-weighted inputs and traction determine pool
  ordering; read state is viewer-local and impression-reported
  (ADR 0031–0033).
- **Moderation:** signed flags and votes are proposals. Each viewer's trust
  and thresholds determine display and effects; there is no global moderator
  verdict (ADR 0022, 0030).
- **Two verdict tiers:** block can gate ingest and purge local records; mute
  hides from reads without the same purge semantics (ADR 0052).
- **Standing:** structural observations, roles/vouches, and flagging skill
  contribute additional moderation evidence (ADR 0055).

The simulator shows both effects and failure modes. Do not infer social
success from these mechanisms alone; see [evaluation.md](evaluation.md).

## Identity and telemetry

Native identity uses a NIP-06-derived Nostr key sealed with a passphrase;
NIP-49 encrypted backup and multiple local account slots are supported. The
browser additionally supports IndexedDB/OPFS custody, wrapped “stay signed
in” state, and a NIP-07 extension signer. The old dual Nostr/Yggdrasil key
model is retired.

Telemetry sends nothing unless `TELEMETRY_URL` is compiled in. With an
endpoint, field-study telemetry starts on and can be disabled in Diagnostics;
turning it off drops pending events. Enabled graph snapshots add pseudonymous
follow structure, relay hosts, trust tags/scores, and local activity counts.
A separate named first-cohort channel also includes public display names,
pubkeys, follows, the newest 100 post/comment texts and IDs per participant,
tags, and relay provenance; the invitation and Diagnostics must disclose it.
Searches, DM text, private keys, and the alias salt are excluded. Allowlisted
diagnostic text can still contain dynamic identifiers or user-influenced
content; “content-free by construction” is not an accurate current claim. See
ADR 0047's amendments and [limitations.md](limitations.md).

## Source invariants

1. **No UI-local server.** Flutter and Go communicate in process/through the
   browser worker, not through an unauthenticated loopback API.
2. **Carry, do not transcode.** Signed events and verified content bytes keep
   their identity (ADR 0006).
3. **Every post has a tag.** Tags are the communities on which trust and
   discovery operate (ADR 0029).
4. **Modules own capability.** Operations and subscriptions stay behind the
   registry and generated contract.
5. **Agreement is never fabricated.** Only real stated positions are shown;
  Quality evidence may propagate under damping.
6. **Relays carry events; WebRTC carries media bytes.** Direct event sessions
  and native Bitswap are not alternate current transports.
7. **No wire/storage compatibility shims.** Producers and consumers change
   together under the repository's no-backward-compatibility rule.
