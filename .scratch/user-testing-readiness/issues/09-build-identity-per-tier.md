# 09: A release artifact per tier that is not a debug stub

Type: task
Status: open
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
