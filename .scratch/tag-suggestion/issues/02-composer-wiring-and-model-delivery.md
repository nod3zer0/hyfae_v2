# 02: Composer wiring + model delivery (desktop & browser)

Type: task
Status: implemented

## Goal

Make tag suggestion visible in the app. The backend op (`post.suggestTags`)
is done but nothing calls it, the desktop data dir has no model artifact,
and the browser tier never gets bytes at all. This ticket wires all three:

1. **Composer**: suggested-tag chips appear below the post input as the
   user types; tapping a chip adds the tag (the user's stated ideal UX).
2. **Desktop**: the model artifact reaches the app's documents dir so
   `newSuggestHost` activates at boot.
3. **Browser**: the one-time opt-in download prompt (spec decision 4)
   with bytes-through-an-op delivery into the engine.

## Design

### A. Composer wiring (tier-agnostic)

- `BackendEndpoints`: add `postSuggestTags = 'suggestTags'` under the
  post module (manifest already lists it — the conformance test passes
  unchanged in mechanism) and wire it into `moduleOps`.
- New `lib/modules/twitter/suggest_tags_provider.dart`:
  `TagSuggestController extends Notifier<List<String>>` with a
  `suggest(String content, List<String> selectedTags)` method:
  - 400 ms debounce (the tag-feed provider's `_filterDebounce` pattern);
  - sends `post.suggestTags` with `{content, tags: selectedTags,
    limit: 6}` via `EngineHelper.sendQuery`;
  - the op already excludes the draft's own tags server-side, but the
    client also filters (a tag added while the request was in flight);
  - empty answer / OOV / error → empty list, rendered as nothing (the
    op contract: never a broken suggestion box); errors swallowed.
- `twitter_compose_screen.dart`: below the content TextField (above
  the selected-tags chips), a `Wrap` of suggestion chips —
  `#tag` with an add affordance, styled like the existing tag chips
  but visually distinct (accent border, `+` leading icon). Tap →
  `_addTag(tag)` + re-suggest (the re-suggest happens naturally: the
  onChanged-driven suggest passes the new `_selectedTags`). Driven by
  `onChanged` of the content TextField.
- l10n (ticket 02 discipline — the literal guard must stay green):
  `suggestedTagsLabel` ("Suggested tags" / "Navrhované štítky") as the
  row's semantics label, `suggestedTagAddSemantics` ("Add suggested tag
  {tag}" / "Přidat navrhovaný štítek {tag}") per chip. EN + CS ARBs.

### B. Desktop artifact delivery

- Ship the artifact as a Flutter asset:
  `assets/models/static-embedding.hyfm` (gitignored — derived data,
  same convention as the backend testdata copy; a make target
  regenerates/copies it).
- `lib/shared/utils/model_artifact.dart`:
  `ensureModelArtifact(String dataDirPath)` — no-op on web
  (`kIsWeb`), otherwise copies the asset to
  `<dataDir>/static-embedding.hyfm` if absent, so `newSuggestHost`'s
  stat succeeds at the next `hy_init`. Called from
  `FfiHyfaeEngine.initialize()` before `_bindings.init(config)` —
  the same place `dataDir` is already resolved
  (`getApplicationDocumentsDirectory()`).
- `backend/Makefile`: `model-frontend` target — copies
  `pkg/v3/embedding/testdata/static-embedding.hyfm` into
  `../frontend/assets/models/` and `../frontend/web/` (the browser
  download source). `.gitignore` entries for both destinations.
- pubspec: assets entry for `assets/models/`.

### C. Browser delivery (bytes through an op)

The Go side cannot stat OPFS, so the artifact must arrive through the
wire contract. `suggesthost` gains the op; persistence rides OPFS via
the existing worker glue.

- **`suggesthost.go` refactor**: the host is now registered
  unconditionally (both tiers). Native: keeps the lazy disk load when
  the file stats. New `Ingest(data []byte) error`: validates via
  `embedding.Load`, sets the model (mutex replaces `sync.Once`), and on
  the native tier persists to `DataDir` so restarts keep it. The host
  implements `module.Handler` with one op:
  `suggesthost.storeModel` — payload `{dataBase64}` (one-shot ~12 MB
  base64 in one JSON message; a user-initiated download, so unlike
  `suggestTags` this op fails loud on bad bytes).
- **engine.go**: `modules["suggesthost"]` registered always; native
  path set only when the file stats (missing file stays the off-switch
  for the disk path, but ingest can still turn it on).
- **Worker glue (`hyfae_worker.js` + `hyfae_bridge.js` + the Dart
  bridge extension type)**: 
  - new message `{t: "writeModel", bytes}` — worker writes the bytes
    to OPFS root as `static-embedding.hyfm` (persistence; OPFS stays
    worker-owned, one realm touching storage);
  - at boot, after `hy_init`, the worker checks for the OPFS model file
    and, if present, replays `storeModel` through `hy_send_json`
    (restart re-ingest — the download is genuinely one-time);
  - new bridge method `modelStatus()` → whether the OPFS file exists
    (the frontend's prompt-decision input);
  - the Dart `HyfaeWorkerBridge` extension type gains `writeModel` /
    `modelStatus` (js_interop, no-op-able behind `kIsWeb` guards on the
    Dart call sites).
- **Download prompt UI**: `lib/modules/twitter/model_download_provider.dart`
  — state machine absent → offering → downloading → present/failed.
  Shown the first time the compose screen opens on the browser tier
  when `modelStatus()` is false and the skip choice isn't persisted
  (`SharedPreferences 'suggest_model_prompt'`). Prompt per spec
  decision 4: download now / on Wi-Fi / skip; Wi-Fi detection via
  `navigator.connection` (JS interop, feature-detected — absent API
  means "download now" and "on Wi-Fi" collapse gracefully).
  Download via the `http` package from same-origin
  `static-embedding.hyfm`, then `storeModel` through the engine
  (bytes through an op, the spec's shape), then `writeModel` for
  persistence. On Wi-Fi choice: persists the intent, waits for
  `connectionchange`… simplified to re-offering on next visit while
  on Wi-Fi (no background download machinery in this app).
- Suggestions degrade to none until the model lands — the composer
  wiring already renders nothing on empty.

### D. Contract bookkeeping

- `BackendEndpoints`: `postSuggestTags` goes into `moduleOps` (the
  manifest lists `post.suggestTags`). The `suggesthost.storeModel`
  constants are documented as composition-root siblings (relayhost
  pattern) and deliberately **not** in `moduleOps` — the generated
  manifest covers only the standard manifest, and the conformance
  gate would false-fail on them.

## Seams (TDD order)

1. **Provider**: `suggest_tags_provider_test.dart` — MockHyfaeEngine
   with `post.suggestTags` responses; pins the payload shape
   (content + current tags ride the request), the debounce (two rapid
   updates → one send), the client-side exclusion, and empty-on-error.
2. **Composer widget** (localized harness): type text → pump the
   debounce → chips appear below the input → tap a chip → it lands in
   `_selectedTags` and the row re-suggests.
3. **suggesthost Ingest/storeModel** (Go): mini-model fixture (reuse
   the hand-built fixture helper from ticket 01's embedding tests) —
   Embed false before ingest, true after; garbage bytes → error;
   engine-level: init with a dataDir containing the artifact →
   `post.suggestTags` answers (empty corpus → empty, but proves the
   host registered); `storeModel` through the engine Handle seam
   round-trips. Native persist-to-DataDir covered at the unit seam.
4. **Desktop copy**: `model_artifact_test.dart` — temp dir, fake
   source bytes; absent → copied; present → untouched.
5. **Download state machine**: provider test with injected fetcher /
   op-sender functions (JS interop stays behind injected seams);
   skip-persists, failure state, success → present.
6. l10n guard + plural tests keep passing with the new keys.

## Out of scope

- The 9.12 MB artifact is NOT committed (gitignored, `make model` +
  `make model-frontend` regenerate). Fresh clones ship without
  suggestions until the make target runs — same convention as the
  backend golden test's skip-when-absent.
- Real Wi-Fi background download machinery (re-offer on next visit
  instead).
- The i18n tickets 03–06.

## Acceptance

- `go test ./...` (backend) + `flutter test` (frontend) green;
  `flutter analyze` at the 10-info baseline; l10n guard green.
- On desktop with the artifact built: typing in the composer shows
  tappable suggested tags.
- On the browser: first compose visit shows the one-time prompt;
  downloading then typing shows suggestions; reload → still there
  (OPFS replay), no re-prompt.

## Implementation notes (2026-10-10)

Built TDD-first at the seams, in order. Full backend suite green
(`go test ./pkg/v3/... ./cmd/hyfae_ffi/`), 225 frontend tests green
(208 + 17 new), analyze at the 10-info baseline, wasm cross-compile
(`GOOS=js GOARCH=wasm go build -tags nop2p`) green, web build green.

**What was built**

1. **Composer** (`suggest_tags_provider.dart` +
   `twitter_compose_screen.dart`): `TagSuggestController` debounces
   400ms and sends `post.suggestTags {content, tags, limit: 6}` via
   EngineHelper; every failure mode (missing model, OOV, transport)
   clears to empty, which the composer renders as nothing. Chips row
   below the content input: `#tag` with a `+`, tap → `_addTag` +
   `accepted(tag)` (client-side exclusion — the op's exclusion rides
   the request-time tag list, so a tag added mid-flight needed a
   persistent union set in the controller, which is exactly what the
   seam test caught). Debounce is `@visibleForTesting static` so
   tests shrink it; the provider is NOT autoDispose because a
   disposed-mid-flight notifier cancels the timer without completing
   suggest()'s awaiter (also caught by the seam test, as a hang).
2. **Desktop delivery** (`model_artifact.dart` + pubspec asset +
   `make model-frontend`): the artifact ships as
   `assets/models/static-embedding.hyfm` (gitignored, derived — the
   same convention as the testdata copy) and
   `ensureModelArtifact` copies it into DataDir before `hy_init`.
   Idempotent; a missing asset (fresh clone) is silence, not error —
   rootBundle.load throws an *Error* for missing assets, so the catch
   is bare, and the test pins that fresh-clone state explicitly.
3. **Browser delivery**: suggesthost now always registers and
   implements module.Handler with one op, `suggesthost.storeModel`
   (`{dataBase64}` — one-shot ~12MB JSON, accepted for a
   user-initiated download). `Ingest` validates via
   `embedding.Load`, installs under a RWMutex (sync.Once could not
   absorb a model arriving after a failed first load — the -race
   concurrency test pins the new shape), and persists
   write-then-rename on tiers with a real filesystem. Worker glue:
   `writeModel` (OPFS plain writable handle) + `modelStatus` + boot
   replay (the OPFS copy is re-ingested through the op every boot —
   the Go side cannot read OPFS). The Dart side reaches the bridge
   through a conditional-import seam pair
   (`model_delivery_seam.dart` → `_web`/`_none`) because the vm test
   platform cannot compile `dart:js_interop` — the engine_factory
   pattern, discovered the hard way (web build green, vm tests
   failing to load).
4. **Download prompt** (`model_download_provider.dart`): phase state
   machine idle/offering/skipped/downloading/present/failed with
   every platform touchpoint injectable; skip persists via
   SharedPreferences ('suggest_model_prompt'), failure is
   re-offerable. The prompt card renders atop the compose screen.
   Spec decision 4's on-Wi-Fi choice degraded to "not now" (the app
   has no background downloader; the spec's Wi-Fi awareness would be
   machinery without a consumer — recorded here as the deviation).
5. **Contract**: `postSuggestTags` added to BackendEndpoints +
   moduleOps (the manifest already listed it, so the conformance
   test passed unchanged — that was the check that ticket 01's op
   had never been wired). The suggesthost constants deliberately
   stay out of BackendEndpoints: the manifest covers only the
   standard manifest's modules.

**Test seams**: `suggest_tags_provider_test.dart` (payload shape,
debounce, exclusion union, empty-on-error, no-ask-on-empty-draft),
`twitter_compose_suggest_test.dart` (chips appear, tap adds,
empty renders nothing — on the localized harness),
`suggesthost_test.go` (Ingest activate/persist/reject-garbage/
overwrite/concurrent + the engine-level storeModel round-trip through
EnqueueRequest), `model_artifact_test.dart` (copy, untouched,
missing-asset silence), `model_download_provider_test.dart`
(idle-native, present, offering+skip-persist, download success,
fetch failure, delivery throw). l10n keys:
suggestedTagsLabel, suggestedTagAddSemantics, modelDownloadTitle/
Body/Now/Skip/Failed (EN+CS, cs flagged for native review like
ticket i18n-02's list).

**Deviation from the plan**: none of substance; the on-Wi-Fi prompt
choice collapsing into "not now" is the one recorded above.
