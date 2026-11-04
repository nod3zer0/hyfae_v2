# Building and shipping a test build

User-testing ticket 09 turned "hand somebody a build" from a tribal ritual
into one command with one guarantee: **the artifact says on screen which
tree it was built from**, so "which build were you on?" is answered by a
line the tester reads off the Settings → About screen, and a stale
binary cannot be shipped while wearing a fresh stamp.

## The stamp

Every artifact built by `make testbuild` bakes
`--dart-define=BUILD_STAMP=<change-id>+<commit-id>` into the Dart
binary (`frontend/lib/shared/app_stamp.dart` reads it; Settings → About
shows it under the version line). It is jj's pair: the **change id**
names the unit of work and matches what `jj log` prints; the **commit
id** changes with every snapshot, so two builds of one change with
different contents get different stamps. A build not made by the script
(debug runs, `flutter run`, CI) has no define and displays `dev` -
an unstamped build never impersonates a test build.

After producing artifacts, `tool/verify_stamp.sh` greps each one's
compiled Dart snapshot for the stamp string: the claim on screen is
checked against the bytes in the file, not against a variable in a
script.

## One-time release keystore (Android)

The release build signs with a project key, not with debug keys - the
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

Then write `frontend/android/key.properties` - untracked, next to the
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

## The command

From the repo root:

```sh
make testbuild
```

That runs, in order:

1. the engine for every tier (`make -C backend all android wasm`) - the
   complaint this target exists to kill was shipped binaries older than
   `backend/cmd/hyfae_ffi/engine.go`;
2. `flutter build apk --split-per-abi|linux|web --wasm`, all carrying the
   stamp define. `--split-per-abi` produces one APK per ABI instead of
   one APK bundling both native libraries; `build.gradle.kts`'s
   `abiFilters` caps the split at arm64-v8a and x86_64, the two ABIs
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
"package dev.flutter.plugins.integration_test does not exist". Fix:
delete the file and rebuild; Flutter regenerates it per build type.

Prerequisites: Android SDK + NDK (paths in `backend/Makefile` and
`frontend/android/local.properties`), Flutter on PATH, `jj` for the
stamp. The WASM tier needs the `hyfae.wasm` + `wasm_exec.js` that step 1
copies into `frontend/web/` - the web directory in `dist/` already
contains them because `flutter build web` packages what is in `web/`.

One more consequence of where the binaries live: every engine binary is
gitignored (`*.so` at the repo root, `/web/hyfae.wasm` in
`frontend/.gitignore`), so no tier's binary exists except as whatever
the last `make engines` left on this disk. That is exactly the shape of
the staleness bug this ticket closed - the suite was green for weeks
against a `frontend/linux/libhyfae.so` older than the boot contract it
supposedly tested, because a rebuild was never forced. The ffi suites
open `linux/libhyfae.so` directly, so even a plain `flutter test` needs
one `make engines` (or `make testbuild`) against a fresh tree first;
after engine changes, rerun it before trusting either.

## CI (open owner decision)

`make ci` runs the local gate: `go build ./... && go vet ./... &&
go test ./...` in `backend/`, then `flutter analyze lib test
integration_test && flutter test` in `frontend/`. The owner decides
whether this also becomes a hosted workflow file; the content above is
agreed, the hosting is not. A hosted job would additionally need the
keystore story resolved for release artifacts (hosted release signing
means a CI secret - deliberately not assumed here).

## Which build is this? (tester cheat sheet)

Settings → About → second line under "Hyfae version". Read it when
reporting anything; `dev` means "this is not one of the builds you gave
me", and that is worth knowing first.
