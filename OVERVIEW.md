# Hyfae — project overview

Hyfae is an experimental decentralized social-network prototype built on
[Nostr](https://github.com/nostr-protocol/nips). Tags act as global,
ownerless topic communities. A per-tag Web of Trust affects feed composition,
viewer-local moderation, and resource sharing; payments and zaps are
intentionally absent.

The research argument and scope live in [VISION.md](VISION.md). Thesis
reviewers should use [docs/reviewer-guide.md](docs/reviewer-guide.md) as the
main path. This page is only the implementation map.

## What exists

- A Flutter client with tagged Home/Friends/Discover/Subscription feeds,
  composition, NIP-22 threads, two-axis ratings, moderation controls,
  profiles, network maps, local search, notifications, and gift-wrapped DMs.
- A shared Go engine linked through native FFI or compiled to WASM. The UI
  does not reimplement business logic and does not talk to a local HTTP API.
- Per-account SQLite storage with FTS5, sealed identity custody, multiple
  account slots, deterministic demo data, retention controls, and diagnostics.
- Nostr relay discovery/convergence and two-phase event backfill.
- Content-addressed media through local chunks, relay-signaled WebRTC, and
  HTTP/Blossom fallback.
- Native, Node-WASM, Flutter, rendered Linux, real Chromium, and social-
  simulator verification layers.

Wiki/fact-check surfaces and the native Yggdrasil/libp2p/Bitswap transport
are retired. Current Nostr interoperability is partial: NIP-10 thread
reconstruction and full NIP-17 messaging are not implemented. See
[docs/limitations.md](docs/limitations.md).

## Architecture in one paragraph

Flutter screens call `EngineHelper`, which sends typed JSON requests over the
native C ABI or browser worker bridge. A scheduler admits and orders work for
registered Go modules. Modules use narrow host interfaces, a per-account
SQLite repository, and relay/media network planes. Results and asynchronous
notifications return on one event stream. The generated
`frontend/BACKEND_API.md` and conformance/freshness tests keep the operation
contract synchronized with the standard module registry.

Trust stores positive and negative Quality evidence rather than a universal
reputation score. Agreement remains a person's stated opinion and is never
synthesized from others. Feed composition uses trust and traction; moderation
flags have viewer-specific effects rather than global deletion authority.

Read [docs/architecture.md](docs/architecture.md) for the effective transport,
module, identity, and storage boundaries.

## Repository layout

```text
backend/
  cmd/hyfae_ffi/       native/WASM composition root and C ABI
  cmd/hyfsim/          simulator CLI and scenarios
  pkg/v3/              modules, network, repository, feed, and WoT
  pkg/rtc/             native/browser WebRTC media sessions
  pkg/chunking/        UnixFS-compatible chunking and CIDs
  docs/                class diagrams, schema notes, generated ERD
  runs/                preserved simulation evidence
frontend/
  lib/src/             boot, account gate, FFI/WASM integration
  lib/modules/         user-facing feature surfaces
  lib/shared/          engine access, providers, theme, diagnostics
  integration_test/    real-engine and rendered Linux scenarios
  BACKEND_API.md       generated operation contract
docs/                  current guides, protocols, ADRs, historical archive
tool/e2e/              real-Chromium local-relay test harness
```

## Quick start

Build one engine tier, start Flutter, then choose **Try the demo** at the
account gate:

- Browser: `make -C backend wasm`, then
  `cd frontend && flutter pub get && flutter run -d chrome`.
- Linux: `make -C backend all`, then
  `cd frontend && flutter pub get && flutter run -d linux`.

The demo is local and deterministic; bootstrap relays are disabled. It does
not demonstrate live two-device delivery. Prerequisites and every other build
target are in [docs/building.md](docs/building.md).

For the full local verification gate, first build the native engine and fetch
Flutter dependencies, then run `make ci` from the root. See
[docs/testing.md](docs/testing.md).

## Documentation map

| Read | For |
|---|---|
| [docs/reviewer-guide.md](docs/reviewer-guide.md) | Thesis review route and source tour |
| [VISION.md](VISION.md) and [CONTEXT.md](CONTEXT.md) | Motivation and domain vocabulary |
| [docs/architecture.md](docs/architecture.md) | Effective system design |
| [docs/evaluation.md](docs/evaluation.md) | Measured results and their meaning |
| [docs/limitations.md](docs/limitations.md) | What is unfinished or unproven |
| [docs/using.md](docs/using.md) | User manual |
| [docs/building.md](docs/building.md) | Builds, releases, and stamps |
| [docs/testing.md](docs/testing.md) | Test layers and commands |
| [docs/hyfsim.md](docs/hyfsim.md) | Social simulator |
| [docs/adr/README.md](docs/adr/README.md) | Decision history |
| [docs/README.md](docs/README.md) | Complete documentation index |

Licensed under **GNU AGPL v3.0**; see [LICENSE](LICENSE).
