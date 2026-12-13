# Hyfae

Experimental decentralized social network built on [Nostr](https://github.com/nostr-protocol/nips),
whose core thesis is **voluntary resource sharing**: a Web of Trust
replaces payment as the anti-free-rider mechanism — peers who serve
content accrue trust, and trust decides who gets served.

- **Frontend**: Flutter/Dart (mobile + browser)
- **Backend**: Go library compiled as an FFI binary (no sockets — the
  engine links directly into the host app; the browser tier runs the
  same Go code compiled to WASM)
- **Storage**: per-device SQLite (pure-Go `modernc` driver; FTS5
  full-text search)
- **Protocols**: Nostr relays for events, relay-signaled WebRTC for
  media bytes, Blossom (BUD-02) for HTTP media mirrors, IPFS/UnixFS
  chunking for content addressing

Licensed under **GNU AGPL v3.0** — see [LICENSE](LICENSE).

## Repository layout

```
backend/               Go engine (FFI library + wasm build)
  cmd/hyfae_ffi/       FFI entry point, composition roots (engine.go)
  pkg/v3/              the engine: modules, network plane, repository
  pkg/rtc/             WebRTC media sessions (pion, native + js)
  pkg/chunking/        UnixFS DAG chunking shared by Bitswap + WebRTC
frontend/              Flutter app
  lib/modules/         feature modules (feed, chat, settings, …)
  BACKEND_API.md       generated engine contract (do not edit by hand)
docs/
  nips/                Hyfae's cooperation-protocol specs (NIP-HR etc.)
  adr/                 56 architecture decision records
  architecture.md      how the system is put together
  developing.md        developer guide: extend & maintain
  building.md          build, test, ship (stamp regime)
  using.md             the user manual
.scratch/<feature>/    per-feature ticket trackers (see docs/agents/)
```

## Building

The backend is a cgo-free Go module (`modernc.org/sqlite` — no C
toolchain needed for the desktop/web tiers; Android cross-builds use
the NDK only for Flutter's runner).

```sh
# Desktop library (produces libhyfae.so / .dylib / .dll)
cd backend && make build

# Browser tier (WASM + nop2p: no libp2p in the browser)
cd backend && make wasm

# Android (requires ANDROID_NDK_ROOT; see backend/Makefile)
cd backend && make android
```

Notes the Makefiles encode but a fresh machine trips on:

- **FTS5**: the repository layer requires SQLite's FTS5 module, which
  the pure-Go driver builds only under `-tags sqlite_fts5`. Every test
  invocation that touches the store needs it — `make ci` passes it.
- **`-checklinkname=0`**: the browser build passes
  `-ldflags "-checklinkname=0"` for a Go runtime internals check that
  fires on some toolchain versions (see backend/Makefile's wasm
  target).
- **`-tags nop2p`**: the browser tier compiles without the
  libp2p/Yggdrasil swarm; native builds include it but start it only
  when `swarm.enabled=true` in the engine config.
- **`BACKEND_API.md` / `frontend/BACKEND_API.md`** are generated
  (`go run ./cmd/apidocgen`); a test-enforced freshness gate keeps
  them in sync with the module registry.
- **Engine binaries are gitignored and exist only where the last
  `make engines` left them** — run it after any backend change before
  trusting frontend tests (the ffi suites load the built `.so`).

## Running the app

```sh
cd frontend && flutter pub get && flutter run          # desktop/mobile
cd frontend && flutter run -d chrome                    # browser (wasm)
```

The engine initializes from a JSON config (see `engineConfigSpec` in
`backend/cmd/hyfae_ffi/engine.go`): `dataDir`, optional `dbDsn`, a
blossom mirror (`blossomServer`), media-WebRTC settings
(`mediaWebrtc.stunUrls` / `turnUrls`), and the trust gate.

## Tests

```sh
make ci          # the full local gate: build, vet, native suite (fts5), wasm suite, analyze
```

Known caveats, deliberate:

- `go test -race` is blocked upstream in go-nostr v0.52.3 (all reports
  inside the library's `ConnectWithTLS` vs `Relay.close`) — the tree
  is race-run clean where the library permits.
- `TestRelayModuleFfiRoundTrip` has a known ~1-in-3 ghost-connection
  teardown flake (teardown design, ticketed); everything else is
  deterministic.
- The tree is **not** formatter-clean by policy (`CLAUDE.md`): format
  only files you edit — whole-tree `gofmt`/`dart format` runs bury
  review diffs under whitespace noise.

## Documentation map

| Read… | for… |
|---|---|
| [OVERVIEW.md](OVERVIEW.md) | the one-page project map |
| [VISION.md](VISION.md) | the thesis in plain words |
| [CONTEXT.md](CONTEXT.md) | the domain language |
| [docs/architecture.md](docs/architecture.md) | how the system is put together |
| [docs/request-scheduler.md](docs/request-scheduler.md) | interactive reads, feed priority, cancellation and admission |
| [docs/developing.md](docs/developing.md) | conventions, extending, maintaining |
| [docs/building.md](docs/building.md) | build, test, ship, stamp |
| [docs/testing.md](docs/testing.md) | what the suites pin and how to run them |
| [docs/hyfsim.md](docs/hyfsim.md) | the social simulator and campaigns |
| [docs/using.md](docs/using.md) | the user manual |
| [docs/adr/](docs/adr/) | every hard decision, with rejected alternatives |
| [docs/nips/](docs/nips/) | the cooperation protocols on top of Nostr |
| `backend/docs/` | ERD notes + class diagrams (test-anchored to source) |
| `.scratch/<feature>/` | per-feature spec + ticket history (`docs/agents/issue-tracker.md`) |
