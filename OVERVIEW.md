# Hyfae — project overview

Hyfae is an experimental decentralized social-network prototype built on
[Nostr](https://github.com/nostr-protocol/nips). Tags act as global,
ownerless topic communities. A per-tag Web of Trust affects feed composition,
viewer-local moderation, and resource sharing; payments and zaps are
intentionally absent.

**Start here:** [reviewer guide](docs/reviewer-guide.md) ·
[evaluation](docs/evaluation.md) · [limitations](docs/limitations.md) ·
[rendered diagrams](backend/docs/rendered.html) ·
[custom protocols](docs/nips/README.md)

## Current system

- **Flutter client:** tagged feeds, NIP-22 comments, two-axis ratings,
  moderation, profiles, local search, notifications, and gift-wrapped DMs.
- **Shared Go engine:** native C FFI or browser WASM, with JSON requests and
  asynchronous events rather than a UI-local HTTP server.
- **Per-account SQLite:** FTS5 search, sealed identity custody, account slots,
  deterministic demo data, retention controls, and diagnostics.
- **Network:** Nostr relay discovery/convergence and two-phase event backfill.
- **Media:** verified local chunks, relay-signalled WebRTC, then
  HTTP/Blossom fallback.
- **Verification:** native, Node-WASM, Flutter, rendered Linux, real Chromium,
  and social-simulator layers.

The native Yggdrasil/libp2p/Bitswap transport and wiki/fact-check surfaces are
retired. NIP-10 thread reconstruction and full NIP-17 messaging are not
implemented. See [limitations](docs/limitations.md).

## Architecture in one paragraph

Flutter screens call `EngineHelper`, which sends typed JSON requests over the
native C ABI or browser worker bridge. A scheduler admits work for registered
Go modules. Modules use narrow host interfaces, per-account SQLite, and
relay/media planes. Results and notifications return on one event stream.
`frontend/BACKEND_API.md` and freshness/conformance tests keep the standard
operation contract synchronized. Trust stores positive/negative Quality
evidence; Agreement remains a stated opinion, never a synthetic consensus.
Feed composition uses trust and traction, while moderation flags have
viewer-specific effects rather than global deletion authority.

Read [architecture](docs/architecture.md) for the effective boundaries and
[diagrams](docs/diagrams.md) for the ERD and class-diagram verification model.

## Repository map

```text
backend/cmd/hyfae_ffi/    native/WASM composition root and C ABI
backend/cmd/hyfsim/       simulator CLI and scenarios
backend/pkg/v3/           modules, network, repository, feed, and WoT
backend/pkg/rtc/          native/browser WebRTC media sessions
backend/docs/             schema notes, generated ERDs, class diagrams, gallery
backend/runs/             preserved simulation evidence
frontend/lib/src/         boot, account gate, FFI/WASM integration
frontend/lib/modules/     user-facing feature surfaces
frontend/lib/shared/      engine access, providers, theme, diagnostics
docs/                     current guides, protocols, ADRs, historical archive
tool/e2e/                 real-Chromium local-relay test harness
```

## Quick start

- Browser: `make -C backend wasm`, then
  `cd frontend && flutter pub get && flutter run -d chrome`.
- Linux: `make -C backend all`, then
  `cd frontend && flutter pub get && flutter run -d linux`.

At the account gate, choose **Try the demo**. It is deterministic and local;
bootstrap relays are disabled, so it does not demonstrate live delivery.
Prerequisites and other targets: [building](docs/building.md).

For verification, build the native engine, fetch Flutter dependencies, then
run `make ci`. Test layers and their limits: [testing](docs/testing.md) and
[evaluation](docs/evaluation.md).

Licensed under **GNU AGPL v3.0**; see [LICENSE](LICENSE).
