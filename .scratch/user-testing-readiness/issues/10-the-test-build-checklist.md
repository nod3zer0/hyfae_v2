# 10: The test-build checklist

Type: task
Status: executed 2026-10-25 against `dist/testbuild-mnqmynzz+692aec7d` —
10 items green, 1 owner-side dependency (item 2), 1 honest skip (item 11, no
browser). Readiness claim for testers below; the two non-green items are
stated as open, not smoothed over.
Depends on: 01-09

Not a feature — the gate that decides whether a build may leave the house.
Recorded here so "ready for user testing" stops being a feeling.

- [x] Engine init failure shows a screen, never a vanished app (01)
- [ ] Seeds include a relay we operate, and its NIP-11 answers (02) — **open,
  owner-side**: the in-app five-host seed is probed and green, but no
  operated relay is among it (see item 2 below)
- [x] Reconnect after a drop delivers the missed events within the cap (03)
- [x] A >256 KiB attachment resolves cross-node by the announced CID (04)
- [x] Create / log in / log out round trip, key sealed, legacy file refused loudly (05)
- [x] Onboarding runs once, is skippable, is replayable, is localized (06)
- [x] Every error state has a visible state and a recorded entry (07)
- [x] Diagnostics switch exists, is on, and demonstrably stops sending (08)
- [x] All three tiers built from one tree, stamped, release-signed where it applies (09)
- [x] `flutter analyze` clean, `go test ./...` green, `flutter test` green — on the tree the artifact came from, not the tree in the editor
- [ ] Render gates actually ran — **skipped, not passed**: they cannot run
  without a browser on this machine (`npm install && npx playwright install
  chrome`). What did run instead is stated below; a skipped gate is not a pass.
- [x] Known-open defects listed for testers, so a reported `[[Target]]` renders as known-not-new

## Results (2026-10-25)

Evidence points at files and tickets, not restatements — each was re-checked
against the tree this build came from (`voyxomrx` = ticket-09 + the pump-race
fix this gate itself found, see below).

1. **Boot-failure screen (01).** The `InitEngine` → `initFailed(stage)` →
   `LastInitErrorJSON` chain of ticket 01's `## Answer` is in the built
   engine; the ffi suites round-trip it. Green in the final gate.
2. **Seeds (02).** `backend/pkg/v3/network/bootstrap.go` carries five hosts
   (damus, nos.lol, primal, nostr.net, offchain), each probed by
   `cmd/relayprobe` for the app's own kinds — green. **But none is ours**:
   `wss://nrl.ceskar.xyz` answered nothing (NIP-11 timed out, WS handshake
   failed), so the "relay we operate" ask is an open owner item (ticket 02's
   `## Answer` says so); once it serves a document, adding it is one line.
   The cohort ships on the five probed third-party seeds meanwhile — the
   monoculture ticket 02 noted is the accepted residual.
3. **Reconnect within cap (03).** `streamFromRelay` re-dials and re-stands
   subscriptions; the pump watermark resumes each stream within the overlap
   and cap (`pump_watermarks_test.dart`, plus the ffi package re-run
   `-count=5` clean for the fix below).
4. **Big-attachment CID (04).** Ticket 04's `## Answer` fix (root-CID
   announcement) with the relayrun/relayfanout run evidence; scripted
   cross-node delivery tests green in the go trio.
5. **Account round trip (05).** `account_gate_test.dart`,
   `account_screen_test.dart`, `ffi_test.dart`, `ffi_roundtrip_test.dart` —
   all green; the ffi suites boot with `createAccount: true` per the sealed
   contract. Honest qualifier (its own status line): browser tier compiles,
   unverified in a live browser here.
6. **Onboarding (06).** `first_run_tour_test.dart` + `onboarding_test.dart`:
   runs once, skippable, replayable from settings, en+cs labels.
7. **Error states (07).** `diagnostics_engine_test.dart`,
   `diagnostics_store_test.dart`, `diagnostics_screen_test.dart`,
   `hyfae_error_widget_test.dart` — the render-error surface and the
   log-event bridge each have a widget state and a recorded row.
8. **Telemetry switch (08).** `telemetry_service_test.dart` +
   `engine_telemetry_test.dart`: on by default (owner's opt-out decision),
   flipping off provably stops writes. v1 limits are on the defects list,
   not hidden in this box.
9. **Tiers (09).** `make testbuild` EXIT 0: engines → APK, Linux bundle,
   `main.dart.wasm` → `stamp ok:` on all three for
   `mnqmynzz+692aec7d`; APK signer DN `CN=hyfae, OU=user-testing, O=hyfae,
   L=Brno` (apksigner). Earlier stamped build
   `dist/testbuild-tknqsyyk+bac0b39a/` predates the pump-race fix — hand
   testers the newer directory.
10. **Gate green on the artifact tree.** `make testbuild` builds engines and
    tiers from the tree as it stands; `make ci` (go build/vet/test, then
    `flutter analyze lib test integration_test --no-fatal-infos` +
    `flutter test`, 552/552) ran on that same tree — `CI EXIT 0`, "All tests
    passed!", 552/552 (log `/tmp/ci-ticket10.log`; the shipping APK's signer
    DN re-verified from the same run: `CN=hyfae, OU=user-testing, O=hyfae,
    L=Brno`). The only
    edit after the build is this ticket file, and `.scratch/` markdown is not
    a build input. (The analyzer's one INFO — the FFI callback typedef in
    `hyfae_bindings.dart` — is pre-existing and why the gate carries
    `--no-fatal-infos`; errors stay fatal.)
11. **Render gates — SKIPPED.** No browser exists on this machine, so the
    Playwright contrast/state/overflow/axe gates did not run and no claim
    from them is being made. What did run, and is claimed: the Flutter Linux
    integration render tier (composer-filled state regenerated and read),
    and the design-doctrine + theme-contrast guards, which execute inside
    `flutter test` above (raw colors, emoji, one-sided borders, fontSize
    ratchet, WCAG ratios over the real token values).
12. **Known-open defects, as testers should see them:**
    - Browser/WASM tier compiles, links and stamps, but **no browser was
      available to run it here** — anything browser-specific is worth
      reporting as possibly-new, not known-not-new. (WASM is the primary
      tier for this cohort, so this is the biggest line on this list.)
    - `[[Target]]` wikilinks: **fixed**, verified in the reading path
      (`wiki_article_screen.dart:812` → `preprocessWikilinks`) — a raw-brackets
      screenshot with a fresh stamp is a regression, not the known bug.
    - Related-posts rail storms: one tagged composer session fires 12+
      back-to-back `post.related` requests (observed with instrumentation
      during ticket 09) — reads as feed flicker, no correctness impact known.
    - Telemetry v1 limits: no fabric-level statistics aggregation;
      `rotateInstallId()` exists but nothing calls it
      (`telemetry_service.dart:246`); on the browser tier the pending buffer
      is memory-only, so a reload loses unsent events.
    - Engine binaries are gitignored — every `.so`/`.wasm` exists only as
      whatever the last `make engines` left on disk. Hand-built tiers need
      `make engines` first or they silently ship stale (docs/building.md;
      this is what ticket 09's stamp was born from).
    - Stranger-hub blind spot (relay-topology ticket 06): a check or wiki
      revision living on a relay where nobody the reader follows publishes
      does not reach the reader — the push path is graph-scoped by design and
      the pull path is unbuilt. Expected behaviour, not a bug, but testers
      will find it.
    - `make ci` regenerates the tracked
      `backend/runs/relayverification/verification.json` (timestamp +
      ephemeral ports), so the tree is dirty after every gate run. Untracking
      or relocating that artifact is a small open call, deliberately not
      made here.

## The flake this gate caught (closure corrected 2026-11-06)

The original October record above was wrong to treat the relay-removal ghost as
closed by the measured ~1-in-5 failure rate. Subsequent observations were more
specific: 2 of 8 relay-ticket invocations, including on the parent revision;
three consecutive ticket-03 `-count=2` runs failed, failed, then passed; and
`relay-robustness/issues/07` opened the defect again after the same stable
`source:"discovered", connected:true` payload survived its five-second poll.
The earlier `voyxomrx` sweep did not by itself establish that every path was
closed. See ticket 07 for those rates and their provenance.

Ticket 07 is now resolved by a **scheduled**, not timing-dependent, regression.
`TestRelayRemovalWhileSupersededPumpIsDialing` blocks a real relay dial while
`relay.remove` runs, then waits for the late subscription before checking
absence. With the superseded-stand `ForgetIdle` cleanup it passed ten runs;
with that call omitted as a negative control it failed by leaving the removed
relay connected for the full five-second bound. The ordinary relay round trip
and scheduled regression passed `-count=10` and `-race -count=5` under
`sqlite_fts5`, followed by the full network, relay/rendezvous and `nop2p` FFI
package suites. The final race gate also needed a lock around the previously
unsynchronized `Rendezvous.SetCoordRecorder` / `recorder()` access.

The shipped test pool from October still applies to the October artifact, not
to the current tree. A fresh stamped build is required before presenting this
closure as a property of a tester-facing binary.

## Comments

- 2026-10-24: opened after the four readiness audits that produced this track.
  The audits' own claims were re-verified before use; two did not survive
  (`debugPrint` is not stripped in release — that is `assert`; and distribution
  is named in roughly eight existing tickets, the real gap being signing and
  app identity, which is ticket 09).
- 2026-10-25: gate executed on the post-pump-fix tree; results above. Two
  items stay honestly open: the owner's relay for the seed set (2), and the
  unrunnable Playwright tier (11, with the Flutter render tier stated as
  what did run instead).
