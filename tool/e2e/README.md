# Browser end-to-end harness

This harness verifies the **built web application in real Chromium**. It
starts a local Nostr relay hub and Blossom fixture, serves the Flutter/WASM
bundle over HTTP, and drives page-visible behavior through Puppeteer. Public
relays are not part of the assertions.

Node-WASM tests remain useful but different: they do not exercise real OPFS,
IndexedDB, worker lifecycle, CORS, browser WebRTC policy, or rendered UI.

## Prerequisites

- Go matching `backend/go.mod`
- Flutter and Dart on `PATH`
- Chrome/Chromium; the default executable is `/usr/bin/google-chrome`
- This repository's engine and frontend build prerequisites

Set `E2E_CHROME=/path/to/chrome` when the executable differs.

## Build the relay fixture once

```sh
cd backend
go build -o bin/relayhub ./cmd/relayhub
```

The harness expects that binary at `backend/bin/relayhub`.

## Run the core flows

```sh
cd tool/e2e
dart pub get
dart run bin/wasm_e2e.dart \
  --flow transport_defaults,unlock_twice,compose_image,avatar_reload
```

Without `--no-build`, the harness runs `make -C backend wasm` and
`flutter build web --wasm -o build/web-e2e`. After a successful build, reuse
it with:

```sh
dart run bin/wasm_e2e.dart \
  --flow transport_defaults,unlock_twice,compose_image,avatar_reload \
  --no-build
```

Each selected flow prints `PASS` only after its page-level assertions finish;
any failed assertion exits the harness with an error. Put
`transport_defaults` first when it shares an account with other flows because
its initial assertion expects untouched transport settings.

## Available flows

| Flow | Coverage |
|---|---|
| `transport_defaults` | Resolved Blossom/TURN defaults and persisted transport settings |
| `unlock_twice` | Account creation/unlock and identity persistence across reload |
| `account_delete` | Browser account deletion and its effect on other local state |
| `passkey_vault` | NIP-49 export saved into a passkey's largeBlob (virtual authenticator), full profile wipe, and recovery from the blob to the same pubkey |
| `compose_image` | Image attachment, post composition, and feed visibility |
| `avatar_reload` | Avatar upload and rendering after reload/unlock |
| `cors_image` | Rendering an image served without CORS permission |
| `p2p_two_tabs` | Two browser identities transferring media over local-relay-signaled WebRTC |
| `widen_saves` | Backfill/widen results persisted across the browser storage plane |
| `interactions` | Two-account follow, comment, rating, repost, quote, profile, and person-flag behavior |
| `pin_bench` | Pin-related operation timings through the real engine bridge |
| `scroll_perf` | Feed scrolling and frame/op timing under a seeded delayed relay |

Select one or a comma-separated list with `--flow`. Repeated `--flow` flags
also work. With no `--flow`, the harness attempts the full registry; use the
scenario inputs below where required rather than treating an unseeded full run
as a universal gate.

## Scenario inputs

Environment overrides:

| Variable | Purpose |
|---|---|
| `E2E_CHROME` | Chrome/Chromium executable path |
| `E2E_HUB_SEED` | Number of bench-tagged kind-1 notes the local relay seeds before the flow |
| `E2E_RELAY_DELAY` | Artificial relay delay in milliseconds |
| `E2E_PROFILE_TAG` | Tag used by profiling/seed scenarios |

For example, the delayed-feed shape used by the recorded submission profile:

```sh
E2E_HUB_SEED=300 E2E_RELAY_DELAY=100 \
  dart run bin/wasm_e2e.dart --flow scroll_perf
```

Use fresh temporary browser profiles per run (the harness creates them).
Timing output is a local observation, not a portable performance guarantee.

## Tagged-release use

`.github/workflows/wasm-pages.yml` builds the web artifact, unpacks it into
`frontend/build/web-e2e`, builds the relay hub, and runs the four core flows
with `--no-build`. Browser E2E must pass before the GitHub Release and Pages
deployment. The workflow does not run the complete local `make ci` gate; run
that separately before tagging.
