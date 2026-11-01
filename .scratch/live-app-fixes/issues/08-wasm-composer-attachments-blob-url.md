# 08: wasm composer: attaching an image fails (blob: URL into media.put, Image.file assertion)

Status: landed 2026-11-02 (closeout below)
Blocked by: none
Reported: 2026-11-01 live wasm session (user report + diagnostics bundle,
22:16-22:17 UTC)

## Symptoms

Attaching a photo in the browser build produces two wounds per image:

1. `media: read file: open blob:http://localhost:8081/<uuid>: file does
   not exist` (module `media`, op `put`) — the post dies at publish with
   the honest "upload failed" path, so no silent attachment loss.
2. `Assertion failed: .../widgets/image.dart:525:8` renderError spam —
   the compose preview's `Image.file` on a platform where dart:io has
   no files.

## Root cause (read from code, 2026-11-01)

The composer image flow was written for tiers with a filesystem:

- `image_picker` on the web returns an `XFile` whose `path` is a
  `blob:http://...` URL; the bytes live only in the browser's blob
  store, reachable from JS (fetch/XHR), never from Go.
- `twitter_compose_screen.dart::_uploadMedia` forwards that path
  verbatim: `mediaPlane.put(file.path)` → `media.put {filePath: blob:...}`.
- Backend `handlePut` (`media.go:390`) does `blobfile.Open(req.FilePath)`
  → the js twin (`blobfile_js.go`) only knows paths the engine wrote
  itself (`/hyfae-mem/...`); a blob URL was never written → PathError
  "file does not exist". The byte-door seam in the bridge has only the
  Go→JS direction (`readBlob`); nothing moves picked bytes JS→Go.
- The preview at `twitter_compose_screen.dart:778` renders
  `Image.file(File(...))`; on web that constructor's `kIsWeb` assertion
  fires (the renderError at image.dart:525).

## Fix

- Wire: `media.put` gains `dataBase64` — exactly one of
  `filePath`/`dataBase64` per request (both-empty and both-set are
  caller errors, named). Not speculative: picked-file bytes on the
  browser tier travel this way because no filesystem path exists for
  them; the desktop path keeps its streaming two-pass (no base64 copy).
- Backend `handlePut`: with `dataBase64`, decode (base64-io → temp blob
  via the twin's WriteFile/Create) and run the SAME hash-then-store
  flow, so identity stays byte-derived on both tiers.
  OnPut/budget/pinned semantics unchanged — a wasm upload is as mine to
  keep as a desktop one, and as fetchable.
- Frontend: `kIsWeb` in the composer splits the call
  (`putBytes(Uint8List, mimeType)` vs the path-driven `put`), and the
  preview renders from the same already-read bytes via `Image.memory`.
  Desktop behavior is byte-identical (kIsWeb is false there).
- `XFile.readAsBytes()` on the web resolves the blob URL through JS —
  the one tier-correct way the bytes cross.

## Tests

- Backend: put-by-bytes stores the blob and the returned sha256 is the
  content's own hash; both/missing-field errors are named; a bad base64
  answers honestly (no partial store). Twin build-tag test in
  `blobfile_js` semantics or module-level (the `js` twin is not
  compilable off-wasm — module test uses its own temp-file path seam;
  the twin's `WriteFile`-then-`Open` round trip is native-testable
  through `blobfile`'s package API on the native twin).
- Frontend: MediaPlane.putBytes encodes the payload with `dataBase64`
  and no `filePath` (harness onSend capture); preview renders
  `Image.memory` on the web seam rather than `Image.file` (find by
  widget type, doctrine: absence-proves-nothing — assert the constructed
  provider/image type, not a pixel).
- doctrine 3 holds: no timing assertions anywhere in this fix — the
  flow is request/response with the existing 60s put timeout.

## Closeout (landed 2026-11-02)

Everything planned above landed, plus one shape addition the tests
forced:

- Backend `media.put` gained `dataBase64` exactly-one-of validation and
  stages the decoded bytes into a blobfile temp (the js twin's
  CreateTemp ignores `dir` and namespaces under memRoot; bytes are
  visible after Close, which the stage does before the hash pass), so
  identity stays byte-derived on both tiers. `media_put_bytes_test.go`:
  same-content bytes-vs-path produce the same CID and sha256; both-set
  and both-empty answer the named rule; bad base64 names its error and
  leaves zero store rows. `GOOS=js GOARCH=wasm go build` green.
- Frontend MediaPlane.putBytes shares the put tail (`_put` +
  `_attachmentFrom`); the composer caches picked bytes keyed by blob
  URL at pick time on the web arm (`_pickedBytes`), previews via
  Image.memory, uploads via putBytes from the SAME cache so the bytes
  cross the JS boundary exactly once per file.
- The tier split is `TwitterComposeScreen.composeOnWeb`, a
  @visibleForTesting static — kIsWeb compiles to false on the VM, so
  without a seam the web arm would have had no automated coverage (the
  ticket's own "the web arms would otherwise have no automated
  coverage" note from media_provider.dart, applied). The picker itself
  is injectable (`pickerOverride`) because image_picker's platform
  channel has no widget-test driver.
- Tests: `media_plane_put_bytes_test.dart` pins both wire shapes
  (dataBase64 without filePath / filePath without dataBase64) and the
  shared tail. `twitter_compose_web_media_test.dart` asserts the
  CONSTRUCTED Image provider type per arm (MemoryImage vs FileImage,
  doctrine: built-widget type, not pixels) and the submit-time
  media.put payload. Full suite 603/603.
- Test-authoring lesson paid for in probing: a dart:io File.readAsBytes
  never delivers inside a widget test's async zone (not even under
  runAsync), so a fake picker answering a File-backed XFile leaves the
  web pick pending forever and misleads exactly the way a wall-clock
  assert would. XFile.fromData is the faithful stand-in — the web
  plugin's own shape, memory-backed, microtask read.
- UNMEASURED as ever: no browser is installed in this environment, so
  the live Chrome check (a real blob: pick round trip) is still owed —
  the wasm build compiles and every reachable arm is grep/test-green,
  but the render gate here prints SKIPPED and that is not a pass.

## Out of scope (separate tickets)

- The NIP-07 sign error in the same session → issue 09.
- The cascade of `opTimeout`s against the congested pinned hub → relays-as-trackers
  follow-up (its own ticket; needs ticket 03's ranking eyes, not a bugfix).
