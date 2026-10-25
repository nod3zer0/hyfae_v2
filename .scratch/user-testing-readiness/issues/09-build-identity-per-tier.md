# 09: A release artifact per tier that is not a debug stub

Type: task
Status: implemented (2026-10-25); `make testbuild` proven end-to-end
iOS excluded by the owner: the browser tier is what iOS will run, so
`frontend/ios/` is out of scope.

What a tester would be handed today:

- `frontend/android/app/build.gradle.kts` — `namespace` and `applicationId` are
  `com.example.frontend` (`:9`, `:24`), and the release build signs with
  `signingConfigs.getByName("debug")` (`:37`). Two testers installing
  `com.example.frontend` cannot tell whose build is whose, and a debug-signed
  "release" is not an artifact anyone should be asked to trust.
- `android/app/src/main/AndroidManifest.xml:8` — `android:label="frontend"`; no
  `allowBackup` or `dataExtractionRules`, which matters more than usual once
  ticket 05 puts a sealed key on the device.
- Every shipped binary is 1-18 days older than `backend/cmd/hyfae_ffi/engine.go`,
  so no tier currently carries ADR 0036's graph-scoped control-plane read. A
  cohort testing the stale build tests the exact behaviour the relay-topology
  track just fixed and reports it as a bug.
- No CI of any kind, so all of the above is only as current as whoever last
  ran `make` by hand.

## Do

- One application id, a real label, `allowBackup=false` with explicit
  extraction rules (the key file must not ride along in a device backup —
  decide that before ticket 05 lands, not after).
- A release keystore created locally and referenced from an untracked
  properties file, with the debug-signing line deleted rather than left as a
  fallback. Document the one-time keystore generation in the build docs; do not
  commit the keystore.
- One command that produces all three tiers from one tree — Android APK, Linux
  dylib + desktop bundle, WASM bundle — each stamped with the jj change id it
  was built from, and the app showing that stamp in Settings → About. That
  stamp is how "which build were you on?" stops being an unanswerable question.
- Rebuild artifacts as the last step, so everything merged since the last build
  (ticket 05 of relay-topology included) is actually in testers' hands.
- CI: a single job running `go build`, `go test ./...`, `flutter analyze`,
  `flutter test` and the three tier builds. Whether it lands as a hosted
  workflow or a local gate script is the owner's call — flag it, do not guess.

## Tests

- The stamp test: the built artifact reports the change id it came from
  (this is the check that a stale binary can never be shipped silently again).

## Shipped (2026-10-25)

- Identity: `namespace`/`applicationId` `app.hyfae`, label `hyfae`,
  `MainActivity` moved `com.example.frontend` -> `app.hyfae` (jj records
  the rename), `allowBackup=false` + `fullBackupContent=false` +
  `data_extraction_rules.xml` excluding everything from cloud backup and
  device transfer - the sealed key file gets no second home.
- Signing: `signingConfigs.getByName("debug")` deleted. A release task
  without `frontend/android/key.properties` now throws a GradleException
  naming the one-time setup; debug builds are unaffected (`isReleaseBuild`
  keys off the requested task names). Keystore + properties live under
  `frontend/android/`, both gitignored; the rebuilt release APK verifies
  as signed by `CN=hyfae, OU=user-testing, O=hyfae, L=Brno` (apksigner).
- Stamp: `frontend/lib/shared/app_stamp.dart` reads
  `--dart-define=BUILD_STAMP=<change8>+<commit8>`; Settings -> About
  shows it under the version line (`settingsBuildStamp`, en+cs);
  unstamped builds display `dev`. `tool/verify_stamp.sh` greps the stamp
  inside each artifact's compiled Dart payload (APK's libapp.so via
  unzip, Linux bundle via find, web's main.dart.wasm direct) - proven on
  all three tiers.
- `make testbuild` (root Makefile): engines -> three stamped tier builds
  -> `dist/testbuild-<stamp>/` + STAMP.txt -> stamp verification.
  `make ci` runs the backend go trio and the frontend analyze+test; the
  analyzer carries one pre-existing INFO (FFI callback typedef), so the
  gate uses `--no-fatal-infos` - errors stay fatal.
- Tests: `build_stamp_test.dart` (2: dev fallback, About line),
  composer gate test (+1), 552/552 suite green against the rebuilt
  engines, render tier re-run for the composer state and the shot read.

## The stale-binary proof (this ticket's premise, demonstrated)

`make engines` replaced `frontend/linux/libhyfae.so` (which, like every
engine binary, is gitignored - `*.so`, `/web/hyfae.wasm`; it exists only
as whatever the last build left on disk), and the fresh engine broke
`ffi_roundtrip_test.dart` (20 failures) and `ffi_test.dart` (3): the
ticket-05 boot contract refuses a keyless boot, and both suites'
configs predated it. Both now boot with `createAccount: true` + a test
passphrase; two `post.create` calls also lacked the ADR 0029 tag and got
one. The suite had been green against a binary that no longer existed -
exactly the failure mode the stamp exists to end.

## Ledgered decisions

- `app.hyfae` chosen over keeping `com.example.frontend`: applicationIds
  are install identity, and "frontend" is a repo directory, not a name.
- Soft gate over a darkened button for untagged submits (ADR 0029): the
  engine error was reachable from the app because the composer's submit
  gate never looked at tags - invisible against the stale .so.
  `_submitPost` now answers a tagless draft with `composeTagWarning`
  (en+cs) and sends nothing; a filled draft whose button went dark with
  no explanation explains nothing. Test-harness note: `pumpAndSettle`
  with 1 s steps outran the snack-bar's 4 s display once the related
  rail kept frames scheduled - the failure test pumps bounded 300 ms
  frames instead.
- `make testbuild` first e2e run died on the stale GeneratedPluginRegistrant
  (dev-only integration_test plugin on the release classpath); documented
  in docs/building.md, regenerates on delete.
- CI hosting (workflow vs local gate) remains the owner's open call, as
  the Do section demanded; `make ci` is the agreed content either way.
