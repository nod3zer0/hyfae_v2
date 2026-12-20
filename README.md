# Hyfae

Hyfae is an experimental decentralized social-network prototype built on
[Nostr](https://github.com/nostr-protocol/nips). Its research question is
whether a **topic-scoped Web of Trust and voluntary resource sharing** can
improve discovery and moderation without a platform operator or payments.
The implementation is a thesis prototype, not a production-ready network or
a claim that the social hypothesis has been proven.

> **Reviewing the thesis implementation? Start with the
> [reviewer guide](docs/reviewer-guide.md).** It gives a demo walkthrough,
> source map, evidence guide, and explicit limitations. The account gate's
> **Try the demo** action needs no keys or public relays.

## Current implementation

- **Client:** Flutter/Dart, with Riverpod and English/Czech localization.
- **Shared engine:** Go, linked through a native C FFI or compiled to WASM;
  the UI and engine communicate through JSON messages, not a local server.
- **Local data:** per-account SQLite with FTS5 search; native files or
  browser OPFS, with sealed identity keys and multiple account slots.
- **Event network:** Nostr relays, relay discovery/convergence, and a
  two-phase want/fetch backfill protocol.
- **Media:** content-addressed local chunks, relay-signaled WebRTC, then
  HTTP/Blossom fallback. The old native Yggdrasil/libp2p/Bitswap transport
  is retired; `pkg/rtc`'s “swarm” names refer to multi-source WebRTC fetch.
- **Product surfaces:** tagged feeds, NIP-22 comments, two-axis ratings,
  viewer-local moderation, gift-wrapped direct messages, profiles, local
  search, notifications, and network/storage diagnostics.

Protocol and interoperability boundaries matter: comments use NIP-22 rather
than reconstructing NIP-10 threads, and direct messages use a Hyfae-specific
rumor rather than full NIP-17. See [limitations](docs/limitations.md).

## Demo gallery

These images come from the real Flutter integration harness during the recorded demo sweep. They show the seeded local account, not live relay traffic or production user data.

| Tagged home feed and trust indicators | Thread with the two-axis rating compass |
|---|---|
| ![Hyfae home feed with tags, ratings, and local conversations](docs/images/feed-home.png) | ![Thread with agreement summary and the two-axis rating compass](docs/images/thread-rating.png) |

| Viewer-local moderation | Follow and resource-sharing network map |
|---|---|
| ![Moderation sheet with scoped flags and content warnings](docs/images/moderation.png) | ![Desktop network map with follow and resource-sharing relations](docs/images/network-map.png) |

The deterministic demo is described in the [reviewer guide](docs/reviewer-guide.md#2-run-the-deterministic-demo).

## Run the demo

Install the [prerequisites](docs/building.md#prerequisites), then choose one
tier. Android and Windows are not needed for the review walkthrough.

```sh
# Browser: build the Go engine as WASM, then start Flutter.
make -C backend wasm
cd frontend && flutter pub get && flutter run -d chrome
```

```sh
# Linux desktop: build the native engine, then start Flutter.
make -C backend all
cd frontend && flutter pub get && flutter run -d linux
```

At the account gate, select **Try the demo**. This creates a separate,
deterministic local account with seeded feeds, tags, trust evidence,
moderation, media, and notifications. Bootstrap relays are disabled for this
account. It demonstrates local behavior, not live delivery between devices.

## Use a regular account

The demo is not required. At the account gate, choose **Create account**, set
a passphrase, and save the recovery phrase shown to you. You can instead
restore a NIP-06 recovery phrase, import a NIP-49 encrypted key backup, or use
a compatible NIP-07 extension signer in the browser.

Regular accounts use the configured/bootstrap Nostr relays for live
signed-event delivery, rather than the demo's in-memory seeded network.
Delivery still depends on reachable relays and their operators. Compose a
post with one or more tags and subscribe to tags to shape your feed; every
post requires at least one tag. Tags are global topic communities, while a
follow concerns a person rather than a content subscription.

See [Creating or restoring an identity](docs/using.md#create-or-restore-an-identity)
and [Feeds and tags](docs/using.md#feeds-and-tags) for the full workflows.

## Verify the source

From the repository root:

```sh
make -C backend all                 # native library used by Flutter FFI tests
cd frontend && flutter pub get && cd ..
make ci
```

`make ci` runs Go build/vet/tests, JS/WASM contract tests under Node, Flutter
analysis, and Flutter unit/widget tests. It does not build release packages
or replace device/browser end-to-end tests. See [testing](docs/testing.md)
and [evaluation](docs/evaluation.md) for those layers and their limits.

`make testbuild` creates stamped Android, Linux, and web artifacts under
`dist/`; it additionally requires the Android NDK and a local release key.
`dist/`, engine binaries, and the full generated screenshot set are ignored
build artifacts, not tracked submission files.

## Repository map

```text
backend/
  cmd/hyfae_ffi/       native/WASM composition root and C ABI
  cmd/hyfsim/          simulator CLI and scenario configurations
  pkg/v3/              engine, modules, network, trust, SQLite repository
  pkg/rtc/             WebRTC media sessions (native and browser)
  pkg/chunking/        UnixFS-compatible content addressing
  docs/                type diagrams and generated schema documentation
frontend/
  lib/modules/         feed, chat, profile, search, settings, trust, …
  lib/shared/engine/   engine request/provider conventions
  integration_test/    real-engine and rendered Linux scenarios
  BACKEND_API.md       generated operation contract; do not hand-edit
docs/                  current guides, protocols, ADRs, and historical archive
tool/e2e/              real Chromium + local-relay browser harness
backend/runs/          preserved simulation reports and selected raw evidence
```

## Documentation

| Read | Purpose |
|---|---|
| **[Reviewer guide](docs/reviewer-guide.md)** | Thesis-oriented tour and reading order |
| [Vision](VISION.md) and [glossary](CONTEXT.md) | Research motivation and precise vocabulary |
| [Architecture](docs/architecture.md) | Current implementation boundaries and data flow |
| [Diagrams and ERD](docs/diagrams.md) | Canonical diagrams, schema, and verification levels |
| [Protocols and custom NIPs](docs/nips/README.md) | Active kinds, wire specifications, reused NIPs, retired assignments |
| [Evaluation](docs/evaluation.md) | Test, browser, simulation, and performance evidence |
| [User study dashboard](docs/user-study-dashboard.md) | Public collector, survey, dashboard, backups, and privacy controls |
| [Limitations](docs/limitations.md) | Correctness, interoperability, privacy, and validation boundaries |
| [Using](docs/using.md) | User-facing behavior |
| [Building](docs/building.md) and [Testing](docs/testing.md) | Reproduction commands |
| [Documentation index](docs/README.md) | Current, generated, protocol, and historical material |

Licensed under **GNU AGPL v3.0**; see [LICENSE](LICENSE).
