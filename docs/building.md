# Building and shipping Hyfae

For a thesis walkthrough, only the browser **or** Linux build is necessary.
After either starts, choose **Try the demo** at the account gate. For test
commands see [testing.md](testing.md); for evidence and platform limits see
[evaluation.md](evaluation.md) and [limitations.md](limitations.md).

## Prerequisites

- **Go 1.26.0 or a compatible newer toolchain**, matching `backend/go.mod`.
  The native store is pure Go; no desktop C SQLite library is needed.
- **Flutter 3.47.9** for the closest reproduction of the tagged-release
  workflow. `frontend/pubspec.yaml` permits Dart `^3.9.2`; the recorded
  toolchain is newer, so do not treat an old Flutter 3.9 installation as the
  reference environment.
- **Node.js** for `make -C backend wasmtest`.
- **jj** for normal repository work and change/commit build stamps.
- **Chromium/Chrome** for the real-browser E2E harness.
- **Linux desktop builds:** GTK/ninja and plugin development packages. On
  Debian/Ubuntu the workflow installs:

  ```sh
  sudo apt-get install --no-install-recommends \
    ninja-build libgtk-3-dev liblzma-dev libblkid-dev \
    libsecret-1-dev libasound2-dev libmpv-dev libepoxy-dev
  ```

- **Android only:** Android SDK and an NDK. `backend/Makefile` auto-detects
  the highest version under `~/Android/Sdk/ndk/`; set `NDK_ROOT` to override
  that choice. Android engine builds use cgo through the NDK clang.
- **Windows engine only:** MinGW-w64 (`x86_64-w64-mingw32-gcc`); the Flutter
  Windows runner itself requires Visual Studio on Windows.

## Build one development tier

### Browser

```sh
make -C backend wasm
cd frontend
flutter pub get
flutter run -d chrome
```

`make wasm` writes `frontend/web/hyfae.wasm` and the matching Go
`wasm_exec.js`. The `nop2p` tag excludes obsolete native-peer code from the
browser build; event transport is relays and media uses WebRTC/HTTP.

Firefox is not a supported target for `flutter run --wasm`: the development
server's loader allowlists skwasm to Chromium. To verify Firefox, serve the
built bundle instead; it includes both targets and Firefox selects the
dart2js/canvaskit build:

```sh
cd frontend
flutter build web --wasm
(cd build/web && python3 -m http.server 8082)
```

### Linux desktop

```sh
make -C backend all
cd frontend
flutter pub get
flutter run -d linux
```

`make all` builds `libhyfae.so` and copies it to `frontend/linux/`. Flutter
FFI tests also load this file, so rebuild it after backend changes.

### Other engine targets

```sh
make -C backend android         # arm64-v8a + x86_64; needs NDK_ROOT
make -C backend windows-engine  # hyfae.dll; needs MinGW-w64
make engines                   # native + Android + WASM, not Windows
```

Engine binaries are ignored. Their presence only means a previous local build
left them there; rebuild rather than assuming they match the source.

The tag-suggestion model is tracked in backend testdata and both frontend
asset locations. Runtime absence remains supported and produces empty
suggestions. To regenerate it from a local Model2Vec checkpoint, set
`M2V_DIR` and run `make -C backend model model-frontend`.

## Local verification gate

On a fresh checkout:

```sh
make -C backend all
cd frontend && flutter pub get && cd ..
make ci
```

The root target runs:

1. `go build ./...`, `go vet ./...`, and
   `go test -tags sqlite_fts5 -p 1 ./...` in `backend/`;
2. JS/WASM vet and engine build checks, followed by `make wasmtest` under
   Node;
3. `flutter analyze lib test integration_test --no-fatal-infos` and
   `flutter test` in `frontend/`.

`-p 1` avoids shared-state SQLite package races. Analyzer INFO findings are
non-fatal; errors and warnings remain fatal. `make ci` does not run rendered
Linux integration tests, real Chromium E2E, device tests, or release builds.

## Stamped test builds

`make testbuild` builds the engines and then Android, Linux, and web release
artifacts into `dist/testbuild-<stamp>/`. It requires the Android NDK and the
local signing setup below.

```sh
make testbuild
```

Outputs:

- `hyfae-<stamp>-android-arm64-v8a.apk`
- `hyfae-<stamp>-android-x86_64.apk`
- `hyfae-<stamp>-linux/`
- `hyfae-<stamp>-web/`
- `STAMP.txt`

The script verifies that the compiled artifacts contain the stamp they claim.
`dist/` is ignored and can be large; it is not included in a source submission.

### One-time local Android release key

Release packaging intentionally fails without a project key; it does not fall
back to debug signing. Create or import a stable key once:

```sh
cd frontend/android
mkdir -p keystore
keytool -genkeypair -keystore keystore/hyfae-release.keystore \
  -storetype PKCS12 -alias hyfae-release \
  -keyalg RSA -keysize 2048 -validity 10950 \
  -dname "CN=hyfae, OU=user-testing, O=hyfae, L=Brno"
```

Choose a private store password. Then create the untracked
`frontend/android/key.properties`:

```properties
storeFile=keystore/hyfae-release.keystore
keyAlias=hyfae-release
keyPassword=<the password you chose>
storePassword=<the password you chose>
```

Run `chmod 600` on both files. Never commit or paste them into tickets. Keep
the same key for tester upgrades: a different signing key is a different
Android installation identity.

### Install or serve artifacts

- **Android:** `adb install dist/testbuild-<stamp>/hyfae-<stamp>-android-<abi>.apk`,
  or sideload the matching ABI. Use `arm64-v8a` for ordinary arm64 phones and
  `x86_64` for matching emulators/devices.
- **Linux:** copy the whole `hyfae-<stamp>-linux/` bundle and run its binary;
  the engine library is bundled.
- **Web:** serve `hyfae-<stamp>-web/` over HTTP with the correct
  `application/wasm` MIME type. Do not use `file://`.

If an integration run leaves a generated
`android/app/src/main/java/io/flutter/plugins/GeneratedPluginRegistrant.java`
that references the dev-only integration plugin and breaks release packaging,
delete that generated file and rebuild so Flutter regenerates it for the
release variant.

## Shared post links

Release artifacts use `https://app.hyfae.network/p/<nevent>` for
external post shares. The route opens the signed-out browser reader when the
app is absent; Android App Links open the installed app instead. Android and
iOS also accept `hyfae://p/<nevent>`.

Self-hosted builds can override the public URL and Android association:

```sh
make testbuild PUBLIC_CLIENT_URL=https://client.example/app
# Android: HYFAE_LINK_HOST=client.example HYFAE_LINK_PATH=/app/p/
```

`tool/write_assetlinks.sh <signed.apk> <output-dir>` derives
`.well-known/assetlinks.json` from the APK signing certificate; `make
testbuild` and the Pages workflow run it automatically. Do not reuse a
fingerprint from another signing key. iOS custom-scheme links need no domain;
iOS Universal Links additionally need an Apple team ID, associated-domain
entitlement, and `apple-app-site-association`, which are not configured here.

## Personal availability node

Build the headless binary with `make hyfaed` from `backend/` (equivalent to
`go build -tags sqlite_fts5 -o hyfaed ./cmd/hyfae_ffi`, plus the repository's
build stamp). The node needs no public IP, domain, inbound
port, or TLS certificate: event service uses outbound relay connections and
media uses relay-signaled WebRTC with the existing STUN/TURN settings.

Enrollment uses independent keys, never a copied social private key. The app's
**Sharing & availability → Devices → Add availability device** flow is the
primary UI: it shows a `hyfaed -enrollment-proof` command, accepts the proof
JSON, signs and publishes the roster with the app's social signer, and returns
the roster JSON for the daemon config. The proof command needs no `hyfaed.json`:
the first run creates `./hyfaed-data` and securely prompts for a new device
password (or reads `HYFAED_PASSWORD` when non-interactive); repeated proof runs
unlock that same slot. Normal daemon startup still needs the completed roster
config. The social recovery phrase never enters this flow. The equivalent
file/mnemonic CLI remains useful for offline setup:

1. Set `HYFAE_DEVICE_MNEMONIC` to the device's own phrase and run
   `hyffamily proof -family <social-pubkey> -device-id pc -version 1 -out proof.json`.
2. Set `HYFAE_MASTER_MNEMONIC` to the social phrase and run
   `hyffamily enroll -proof proof.json -out roster.json`.
3. Put `roster.json` in the node config as `availability.roster`. Revoke with
   `hyffamily revoke -device <device-pubkey> -current-list roster.json -out roster-v2.json`.

For another device, keep the existing roster and use its next version:
`hyffamily verify -list roster.json` prints the current version. Generate a new
independent device proof with `-version <current+1>`, then run `hyffamily enroll
-proof <new-proof.json> -current-list roster.json -out roster-v<next>.json` with
the master mnemonic only on the machine performing enrollment. Never reuse the
first device's mnemonic or private key on the second device. Put the newest
signed roster in every family node's config; stale rosters reject newly enrolled
devices and revoked devices cannot serve.

```json
{
  "dataDir": "/var/lib/hyfaed",
  "password": "use HYFAED_PASSWORD instead of writing it here",
  "restore": "device recovery phrase, first enrollment boot only",
  "availability": {
    "family": "social-pubkey",
    "roster": { "kind": 11007, "content": "complete signed roster event" },
    "exportDir": "/var/www/hyfae",
    "webBundleDir": "frontend/build/web",
    "publicBaseUrl": "https://app.hyfae.network"
  }
}
```

Run `hyfaed --headless -config hyfaed.json` (or `-once` for one configuration
and export pass). `-print-device-pubkey` prints the independent key for the
first enrollment. After the first restore boot, remove `restore` and unlock the
same device slot with its passphrase. `person:<family>` retention has no
age/count/media ceiling; other content keeps normal limits. Social-authoring
operations are refused. Export copies signed events and verified blobs, mirrors
only family-authored blobs, and writes `manifest.json` plus `p/<nevent>/`
shared-post shells when `webBundleDir` is supplied.

Check the running configuration with `hyfaed --headless status -config
hyfaed.json`; add `-watch` for one-second terminal refreshes or `-json` for a
machine-readable snapshot. Status opens the same engine read-only and does not
run the mirror pass. `HYFAED_PASSWORD` unlocks the independently sealed device
slot without putting its passphrase in the config file.

## Build stamps

`make testbuild` injects `--dart-define=BUILD_STAMP=<change-id>+<commit-id>`.
Settings → About displays it below the version. The jj change ID identifies
the unit of work; the commit ID changes with each snapshot, so rebuilding
changed bytes changes the stamp.

Debug runs and other builds without the define display `dev`.
`tool/verify_stamp.sh` checks compiled artifact bytes rather than trusting a
shell variable. A stamp identifies source; it is not a test result.

## Tagged releases and GitHub Pages

Pushing a `v*` tag runs `.github/workflows/wasm-pages.yml`. The workflow has
jobs for web, Android, Linux, Windows, real-Chromium E2E, GitHub Release
artifacts, and Pages deployment. The browser E2E job reuses the tagged web
artifact and a local relay hub; release/deployment waits for it.

The workflow **does not replace `make ci`**: run the full local gate before
tagging. Its Android APKs use an ephemeral per-run keystore to avoid storing
the owner's secret in CI. Those APKs are test artifacts and do not form a
stable upgrade sequence across different CI runs; use the stable local key
flow for updateable tester installs.

## Tester cheat sheet

Ask for **Settings → About → Build** in every report. `dev` means an unstamped
developer build. For the demo, also report the tier (Linux, browser, Android)
and whether the data was freshly seeded or restored.
