# Reviewer guide

This is the shortest reliable path through the Hyfae thesis implementation.
It separates three kinds of statement: **implemented in source**, **exercised
by a recorded test or run**, and **still a research hypothesis**. For the
latter distinction, read [evaluation](evaluation.md) together with
[limitations](limitations.md).

## 1. Orientation: ten minutes

1. Read [VISION.md](../VISION.md) for the motivation and current scope.
2. Use the glossary in [CONTEXT.md](../CONTEXT.md) when terms such as
   *Agreement*, *Quality*, *Trust*, *flag*, or *traction* need precision.
3. Read [architecture.md](architecture.md) for the Flutter ↔ Go boundary,
   module registry, network planes, and storage model.
4. Use this page's source tour and the evidence tables in
   [evaluation.md](evaluation.md).

The central design is not “a blockchain social network” or a paid incentive
system. It is a local-first Nostr client whose per-tag trust evidence affects
feed composition, moderation effects, and peer-serving decisions. Payments
and zaps are deliberately absent.

## 2. Run the deterministic demo

Build either the browser or Linux tier using the two commands in
[README.md](../README.md#run-the-demo), or use a separately supplied tagged
build. No Android toolchain is needed.

At the account gate:

1. Select **Try the demo**.
2. Wait for the separate scripted account to be seeded and opened.
3. Explore **Home**, **Discover**, and **Subscriptions**; open a tag and then
   a post thread.
4. Inspect the two-axis rating compass, reply flow, and the post's moderation
   sheet. Distinguish *Agreement* (a stated opinion) from *Quality* (evidence
   used for person trust).
5. Open a profile and the **Network map**, then Settings → Diagnostics,
   Network, Media, and Web of Trust.
6. Read seeded conversations and notifications. Creating another post or
   comment changes only the demo account's local data.

The demo uses real engine modules and a real SQLite store, populated through
an in-memory fake network before the account opens. Bootstrap relays are
disabled. It therefore demonstrates local reads, writes, ranking,
moderation, and seeded content—not public-relay availability, two-device DM
delivery, or WebRTC between live peers. Resetting or deleting the demo slot
does not delete another account.

### Selected UI evidence

These images are tracked copies of scenarios rendered by the Linux Flutter
integration harness during the recorded submission sweep. They are examples,
not claims about every platform or the current data on a reviewer's device.

| Feed and trust presentation | Thread and two-axis rating |
|---|---|
| ![Seeded home feed with tags and trust indicators](images/feed-home.png) | ![Thread with agreement summary and rating compass](images/thread-rating.png) |

| Viewer-local moderation | Network map |
|---|---|
| ![Report sheet showing scoped flags and content warnings](images/moderation.png) | ![Desktop network map with follow and resource-sharing relations](images/network-map.png) |

The full screenshot output remains a generated, ignored artifact; these four
images are the durable review set.

## 3. Follow one request through the system

A typical operation follows this path:

```text
Flutter surface
  → EngineHelper.sendQuery / sendCommand
  → JSON request over native FFI or the browser worker/WASM bridge
  → request scheduler
  → registered Go module operation
  → SQLite repository and/or relay/network plane
  → JSON result, plus asynchronous events on the callback stream
```

The generated [backend API](../frontend/BACKEND_API.md) is the standard-module
operation contract. The [diagram guide](diagrams.md) indexes and verifies the architecture, class, ERD, and protocol diagrams. The [rendered gallery](../backend/docs/rendered.html) opens the schema overview, nine domain ERDs, and all eight class diagrams.
The [protocol index](nips/README.md) covers every active custom kind and the
upstream NIPs Hyfae reuses.

## 4. Source tour

| Question | Start here | What to look for |
|---|---|---|
| How does the app boot and load an account? | `frontend/lib/src/app/`, `frontend/lib/src/core/ffi/` | Account gate, native/WASM loaders, demo seeding, account slots |
| How does the engine compose modules? | `backend/cmd/hyfae_ffi/engine.go`, `backend/pkg/v3/modules/standard/standard.go` | Config parsing, host services, runtime registry overrides |
| How is a feed built? | `backend/pkg/v3/modules/post/feed_builder.go`, `feed_composed.go`, `feedpool/` | Pool inputs, trust-aware composition, traction, pagination |
| How do ratings become trust? | `backend/pkg/v3/modules/rating/`, `backend/pkg/v3/wot/wot.go` | Evidence counts, decay, damped propagation, first-person Agreement |
| How does moderation remain viewer-local? | `backend/pkg/v3/modules/moderation/`, ADR 0030/0052/0055 | Labels, votes, thresholds, block/mute scopes, standing |
| How do comments work? | `backend/pkg/v3/modules/comment/` | NIP-22 root/parent references and required social ratings |
| How are events found and backfilled? | `backend/pkg/v3/network/`, `docs/nips/README.md` | Relay convergence, subscriptions, discovery/fetch, notices, reconciliation |
| How are media bytes moved? | `backend/pkg/v3/modules/media/`, `backend/pkg/rtc/`, `backend/pkg/chunking/` | Hash verification, chunk identity, WebRTC sources, HTTP fallback |
| What is persisted? | `backend/pkg/v3/repository/sql/schema.sql`, `backend/docs/ERD-notes.md` | Per-account records, cache/protected state, legacy table names |
| How is private messaging implemented? | `backend/pkg/v3/modules/dm/`, `backend/pkg/v3/messaging/` | NIP-44/59 sealing and the Hyfae-specific rumor boundary |
| How are social scenarios evaluated? | `backend/pkg/hyfsim/`, `backend/cmd/hyfsim/*.yaml` | Real engine instances, scripted/LLM personas, reports and controls |

For implementation conventions rather than review, continue to
[developing.md](developing.md). For every operation and its typed fields, use
the generated API rather than copying examples from historical tickets.

## 5. Evidence and research findings

| Evidence | Where | What it supports |
|---|---|---|
| Native Go tests and contract gates | [testing.md](testing.md) | Module behavior, persistence, network edge cases, API/schema freshness |
| Node-WASM tests | `make -C backend wasmtest` | Behavior of JS-specific engine twins under the WASM runtime |
| Real Chromium E2E | [tool/e2e/README.md](../tool/e2e/README.md) | OPFS/IndexedDB flows, composition, media, interaction paths through the built site |
| Rendered Linux scenarios | `frontend/integration_test/` | Real-engine demo behavior and actual rasterized UI |
| Social simulation | [evaluation.md](evaluation.md), `backend/runs/` | Controlled mechanism probes, mixed/negative results, simulator limitations |
| Build stamps | [building.md](building.md#build-stamps) | Which source revision produced an artifact |

The headline research result is deliberately mixed: trust and moderation
mechanisms change visibility and can reduce the simulator's synthetic belief
metric, but sustained propaganda remains effective, counter-speech is often
under-visible, and no tested remedy meets every pre-registered criterion.
Do not summarize the work as “the Web of Trust solves misinformation.”

## 6. Boundaries to keep in mind

- **Interoperability:** Hyfae uses Nostr primitives but does not reconstruct
  NIP-10 threads or implement full NIP-17 direct messaging.
- **Privacy:** keys are sealed, but the SQLite content cache—including DM
  bodies and notification payloads—is not application-layer encrypted.
  Public trust evidence is public; HTTP/TURN/WebRTC expose network metadata.
- **Correctness:** the current DM implementation has documented identifier
  and delivery-state limitations. See [limitations.md](limitations.md).
- **Validation:** Linux, Android, and Chromium have recorded runtime evidence;
  iOS has no equivalent validation, and the final sweep did not produce a
  signed, updateable release APK. External-relay availability, production
  scale, and human social outcomes are not established.
- **Transport history:** native Yggdrasil/libp2p/Bitswap and the wiki/fact-check
  product surfaces are retired. Historical ADRs and design studies explain
  them; they are not current build instructions.

## 7. Submission contents

This checkout contains implementation source, current documentation, ADRs,
selected rendered images, generated contracts/schema diagrams, and preserved
simulation evidence. Release binaries, engine binaries, local databases, and
the full screenshot output are reproducible artifacts rather than tracked
source. The thesis manuscript itself is not included in this checkout; this
repository is the implementation and evidence companion.

Continue with **[evaluation.md](evaluation.md)** for measured results and
**[limitations.md](limitations.md)** before citing any capability as proven.
