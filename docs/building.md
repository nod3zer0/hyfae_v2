# Building, testing, and shipping Hyfae

One command per purpose, one stamp per tree. The stamp regime exists
because the failure mode it killed was real: artifacts days older than the
code they supposedly contain, carrying the fix nobody shipped. What each
test suite pins, in detail: [`testing.md`](testing.md).

- `make ci` — the local gate (everything a hosted CI job would run)
- `make testbuild` — all three tiers into `dist/testbuild-<stamp>/`, each
  verified to carry the stamp it claims
- `make engines` — just the engine binaries, for development

## Prerequisites

- Go 1.25+ — cgo-free backend (`modernc.org/sqlite`); no C toolchain needed
  for the desktop/web tiers.
- Flutter 3.9+ / Dart 3.9+ on PATH.
- `jj` for the stamp (the Makefile reads jj's change id + commit id; without
  it builds come out `unstamped`).
- Linux desktop builds need the GTK dev headers and ninja
  (`ninja-build libgtk-3-dev liblzma-dev libblkid-dev`), plus the plugin
  headers a fresh machine discovers only at the CMake generate step:
  `libsecret-1-dev` (flutter_secure_storage_linux), `libasound2-dev`
  (volume_controller, media_kit's transitive FindALSA), and
  `libmpv-dev` + `libepoxy-dev` (media_kit_video).
- Android SDK + NDK only for Android artifacts (paths in
  `backend/Makefile` and `frontend/android/local.properties`); Windows
  needs MinGW-w64 for the engine DLL (`gcc-mingw-w64-x86-64`) and
  Visual Studio for the Flutter runner.

## Backend tiers

```sh
cd backend
make build     # native library: libhyfae.so / .dylib / .dll
make android   # cross-compiled libhyfae.so for arm64-v8a + x86_64 (NDK)
make wasm      # browser tier: hyfae.wasm + wasm_exec.js into frontend/web/
make all android wasm   # = what `make engines` (repo root) runs
```

Fresh-machine traps the Makefiles encode:

- **`-tags sqlite_fts5`**: the store requires SQLite's FTS5 module, which
  the pure-Go driver builds only under that tag. Every test invocation that
  touches the store needs it; `make ci` passes it.
- **`-ldflags "-checklinkname=0"`** on the wasm target: a Go runtime
  internals check that fires on some toolchain versions.
- **`-tags nop2p`**: the browser tier compiles without the
  libp2p/Yggdrasil swarm; native builds include it but start it only when
  `swarm.enabled=true` in the engine config.

Every engine binary is gitignored — no tier's binary exists except as
whatever the last `make engines` left on this disk. That is the point: a
rebuild is forced by the stamp, not assumed.

## Running the app in development

```sh
cd frontend && flutter pub get && flutter run        # desktop/mobile
cd frontend && flutter run -d chrome                 # browser (wasm)
# Firefox is NOT a supported dev target for `flutter run --wasm`: the
# dev server emits a wasm-only build and Flutter's loader allowlists
# skwasm to Chromium, so Firefox throws "could not find a build
# compatible with configuration and environment". To test in Firefox,
# serve the built bundle instead — it carries both targets and Firefox
# falls back to the dart2js/canvaskit build automatically:
#   flutter build web --wasm && (cd build/web && python3 -m http.server 8082)
```

The engine initializes from a JSON config (see `engineConfigSpec` in
`backend/cmd/hyfae_ffi/engine.go`): `dataDir`, optional `dbDsn`, a Blossom
mirror (`blossomServer`), media-WebRTC settings (`mediaWebrtc.stunUrls` /
`mediaWebrtc.turnServers`, each `{url, username, credential}` — credentials
as fields, never userinfo in the URL: the browser's RTCPeerConnection
constructor rejects that shape), the trust gate, and `disabledModules`.

Development loop and its rules are in [`developing.md`](developing.md).

## Tests

```sh
make ci
```

runs, in order:

1. `backend`: `go build ./... && go vet ./... && go test -tags sqlite_fts5
   -p 1 ./...` — `-p 1` because the sqlite suites share temp state and race
   under parallel package execution.
2. `backend` browser gates: `GOOS=js GOARCH=wasm go vet -tags nop2p` on the
   js-contract packages, then a wasm build of `cmd/hyfae_ffi`, then
   `make wasmtest` (the js twins run under the wasm runtime itself — Node
   via `wasm_exec_node.js`, `-c` + node rather than `go test`).
3. `frontend`: `flutter analyze lib test integration_test
   --no-fatal-infos && flutter test`. The one pre-existing analyzer INFO
   (`library_private_types_in_public_api` in `hyfae_bindings.dart`, the FFI
   callback typedef) is deliberate; errors and warnings stay fatal.

Integration tests live in `frontend/integration_test/` (`relay_media_test`,
`screenshot_test`); run them with `flutter test integration_test` on a
target device.

Known caveats, deliberate:

- `go test -race` is blocked upstream in go-nostr v0.52.3 (reports inside
  the library's `ConnectWithTLS` vs `Relay.close`); the tree is race-run
  clean where the library permits.
- `TestRelayModuleFfiRoundTrip` has a known ~1-in-3 ghost-connection
  teardown flake (teardown design, ticketed); everything else is
  deterministic.
- A plain `flutter test` still needs one `make engines` against a fresh
  tree first — the ffi suites open `frontend/linux/libhyfae.so` directly
  (see the gitignored-binaries note above).

## Shipping a test build

### One-time release keystore (Android)

The release build signs with a project key, not with debug keys — the
debug-signing fallback `build.gradle.kts` used to carry is gone, and a
release task without the key **fails the build** instead of quietly
producing an untrusted artifact. Debug builds are unaffected.

Once per machine (or once per team, importing the same keystore):

```sh
cd frontend/android
mkdir -p keystore
keytool -genkeypair -keystore keystore/hyfae-release.keystore \
    -storetype PKCS12 -alias hyfae-release \
    -keyalg RSA -keysize 2048 -validity 10950 \
    -dname "CN=hyfae, OU=user-testing, O=hyfae, L=Brno"
# (you will be asked for a store password; pick one, do not paste it anywhere)
```

Then write `frontend/android/key.properties` — untracked, next to the
keystore, both already covered by `frontend/android/.gitignore`
(`key.properties`, `**/*.keystore`, `/keystore/`):

```properties
storeFile=keystore/hyfae-release.keystore
keyAlias=hyfae-release
keyPassword=<the password you chose>
storePassword=<the password you chose>
```

`chmod 600` both files. The keystore and the properties file are the
secret: they never get committed, never get pasted into issues, and a
leaked one means testers cannot tell a real build from a forged one.

### The command

From the repo root:

```sh
make testbuild
```

That runs, in order:

1. the engine for every tier (`make -C backend all android wasm`) — the
   complaint this target exists to kill was shipped binaries older than
   `backend/cmd/hyfae_ffi/engine.go`;
2. `flutter build apk --split-per-abi|linux|web --wasm`, all carrying the
   stamp define. `--split-per-abi` produces one APK per ABI instead of one
   APK bundling both native libraries; `build.gradle.kts`'s `abiFilters`
   caps the split at arm64-v8a and x86_64, the two ABIs
   `backend/Makefile`'s android target actually cross-compiles
   `libhyfae.so` for;
3. copies into `dist/testbuild-<stamp>/` (gitignored) named
   `hyfae-<stamp>-android-arm64-v8a.apk`, `-android-x86_64.apk`,
   `-linux/`, `-web/` + `STAMP.txt`;
4. `tool/verify_stamp.sh` against all four, failing the build if any
   artifact's bytes lack the stamp.

One build trap worth knowing: `GeneratedPluginRegistrant.java` under
`android/app/src/main/java/io/flutter/plugins/` is Flutter-generated and
gitignored, and after an integration-test run it registers the dev-only
`integration_test` plugin. A later `flutter build apk --release` then
compiles that stale file against the release classpath and dies with
"package dev.flutter.plugins.integration_test does not exist". Fix: delete
the file and rebuild; Flutter regenerates it per build type.

### Installing the artifacts

- **Android**: `adb install dist/testbuild-<stamp>/hyfae-<stamp>-android-<abi>.apk`,
  or sideload the matching ABI apk (arm64 phones: `arm64-v8a`; emulators/
  x86_64 devices: `x86_64`). The other split will refuse to install on a
  device without that ABI — that is the split working, not a bug.
- **Linux**: ship the `hyfae-<stamp>-linux/` bundle directory whole
  (executable + bundled libhyfae.so inside); run its binary directly. The
  bundle is self-contained for the same architecture it was built on.
- **Web**: serve `hyfae-<stamp>-web/` from any static file server. WASM
  needs the correct `application/wasm` MIME type (every mainstream static
  server has it; do not serve from `file://`). The browser tier runs the
  engine as WASM with no libp2p — relay + WebRTC + Blossom only.

## The stamp

Every artifact built by `make testbuild` bakes
`--dart-define=BUILD_STAMP=<change-id>+<commit-id>` into the Dart binary
(`frontend/lib/shared/app_stamp.dart` reads it; Settings → About shows it
under the version line). It is jj's pair: the **change id** names the unit
of work and matches what `jj log` prints; the **commit id** changes with
every snapshot, so two builds of one change with different contents get
different stamps. A build not made by the script (debug runs,
`flutter run`, CI) has no define and displays `dev` — an unstamped build
never impersonates a test build.

After producing artifacts, `tool/verify_stamp.sh` greps each one's compiled
Dart snapshot for the stamp string: the claim on screen is checked against
the bytes in the file, not against a variable in a script.

## CI (open owner decision)

`make ci` runs the local gate as one command, runnable before
`make testbuild`. Whether this also becomes a hosted workflow file is the
owner's open call (flagged, not guessed, in the ticket); the checks above
are the agreed content either way. A hosted job would additionally need the
keystore story resolved for release artifacts (hosted release signing means
a CI secret — deliberately not assumed here).

## Which build is this? (tester cheat sheet)

Settings → About → second line under "Hyfae version". Read it when
reporting anything; `dev` means "this is not one of the builds you gave
me", and that is worth knowing first.
