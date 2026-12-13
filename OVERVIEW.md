# Hyfae — project overview

A decentralized social network built on [Nostr](https://github.com/nostr-protocol/nips).
Every tag is a global topic-community — a subreddit with no admins,
moderated by a **per-tag distributed Web of Trust** instead of a moderation
team. The core thesis is **voluntary resource sharing**: peers who serve
content accrue trust, and trust decides who gets served — payment and zaps
are deliberately absent.

The full argument lives in [VISION.md](VISION.md); this page is the map.

## What exists today

Two surfaces: a **feed** (tags as communities, traction-ranked) and
**chat** (gift-wrapped DMs), with trust, moderation-by-flags, search, a
network map, and relay/media plumbing around them. The wiki and
fact-checking modules were retired by owner decision (2026-11): their
source directories and UI surfaces are gone.

- **Frontend**: Flutter/Dart (Android, Linux desktop, browser/WASM)
- **Backend**: Go engine compiled as an FFI library — no sockets between
  UI and engine; the browser tier runs the same Go code as WASM
- **Storage**: one per-device SQLite store (pure-Go `modernc` driver,
  WAL, FTS5 full-text search)
- **Network**: Nostr relays for events (also the peer-discovery backbone),
  relay-signaled WebRTC for media bytes, Blossom (BUD-02) HTTP mirrors as
  fallback, optional libp2p/Yggdrasil swarm behind a config flag

## Architecture in one paragraph

The Flutter app is presentation only. It talks to the Go engine over a
JSON-on-FFI bus (`hy_send_json` + event callback; the C ABI also covers
lifecycle, account slots, demo seeding and local account deletion). Inside
the engine, a **module registry** owns all capability:
each module implements the module contract, declares its operations and its
Nostr subscription filters, and receives narrow host interfaces — never the
whole engine. Requests and events are typed structs whose documentation is
generated (`backend/pkg/v3/API.md`, mirrored at `frontend/BACKEND_API.md`)
and kept honest by a freshness test. Trust is per-tag and two-axis
(quality propagated with damping; agreement only ever shown as the stated
opinion); the feed ranks by traction; moderation is flags-as-proposals —
nobody hides anything on your behalf.

Details: [docs/architecture.md](docs/architecture.md).

## Repository layout

```
backend/               Go engine (FFI library + wasm build)
  cmd/hyfae_ffi/       FFI entry point, composition roots (engine.go)
  pkg/v3/              the engine: modules, network plane, repository, wot
  pkg/rtc/             WebRTC media sessions (pion, native + js)
  pkg/chunking/        UnixFS DAG chunking shared by Bitswap + WebRTC
  pkg/hyfsim/          scripted-persona simulator for overnight campaigns
frontend/              Flutter app
  lib/modules/         feature surfaces (feed, chat, settings, …)
  BACKEND_API.md       generated engine contract (do not edit by hand)
docs/
  adr/                 56 architecture decision records
  nips/                cooperation-protocol specs (NIP-HR, media signaling, …)
  architecture.md      system architecture
  developing.md        developer guide (extend & maintain)
  building.md          build, test, ship
  using.md             user manual
.scratch/<feature>/    per-feature spec + ticket trackers (docs/agents/)
```

## Quick start

```sh
make ci          # the full local gate: build, vet, native suite (fts5), wasm suite, analyze
make engines     # engine binaries for all tiers (needed before frontend tests too)
cd frontend && flutter run -d chrome   # or: flutter run (desktop/mobile)

make testbuild   # stamped release artifacts of all three tiers into dist/
```

Prerequisites and per-tier details: [docs/building.md](docs/building.md).

## Documentation map

| Read… | for… |
|---|---|
| [VISION.md](VISION.md) | the thesis in plain words |
| [CONTEXT.md](CONTEXT.md) | the domain language (one page) |
| [docs/architecture.md](docs/architecture.md) | how the system is put together |
| [docs/developing.md](docs/developing.md) | conventions, extending, maintaining |
| [docs/building.md](docs/building.md) | build, test, ship, stamp |
| [docs/testing.md](docs/testing.md) | what the suites pin and how to run them |
| [docs/hyfsim.md](docs/hyfsim.md) | the social simulator and campaigns |
| [docs/using.md](docs/using.md) | the user manual |
| [docs/adr/](docs/adr/) | every hard decision, with rejected alternatives |
| [docs/nips/](docs/nips/) | the cooperation protocols on top of Nostr |
| `backend/docs/` | ERD notes + class diagrams (test-anchored to source) |

Licensed under **GNU AGPL v3.0** — see [LICENSE](LICENSE).
