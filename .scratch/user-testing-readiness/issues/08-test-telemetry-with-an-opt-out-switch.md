# 08: Test telemetry: local buffer, opt-out switch, our own collector

Type: task
Status: implemented (2026-10-25; the WASM tier compiles - conditional import keeps
`dart:io` out of the browser build - but no browser run was possible here)
Owner decision (2026-10-24): collector we host, and **opt-out** — this is a
closed user test, not a public release.

## What is worth knowing during the test

- Where people get stuck: screen entered/left, op issued, op latency, op result
  (ok / engine error / transport error / timeout).
- What the fabric is doing for them: relays connected, hubs-per-node (the ADR
  0036 number), feed page sizes, cold-start time to first post, subscription
  re-stands after churn (the ticket 03 number).
- What hurts: engine error families by module (the hyfsim report's taxonomy,
  reused rather than reinvented), render errors, failed media fetches by source
  kind.

Deliberately absent: post content, article text, contact graph edges, search
terms. Not because a test cohort needs privacy theatre, but because the
instrument stays honest — a log that cannot carry content cannot start
carrying it by accident, and the same file is what we would hand to a tester
who asks what we collected.

## Shape

- **Client**: one append path for engine events (the FFI already has
  `hy_poll_event_json` and the event callback) plus navigation and op-result
  events from Dart, written to a bounded local file, batched to the collector
  with jitter. On the browser tier that is a `fetch` POST, which means the
  collector needs CORS and the wasm build needs the request to be same-origin-
  or explicitly-allowed — settle that before writing client code.
- **Identity in the log**: a per-install random install id, rotated on account
  delete. Never the npub — an npub in the collector would let the log be
  joined against the public relay record of the same person, which is exactly
  the thing this app argues against.
- **Collector**: a small Go `cmd/` binary, JSONL on disk, one file per day,
  plus a count-by-event summary so the daily read is one command. No database,
  no dashboard, until there is enough traffic to need one.
- **The switch**: Settings → Diagnostics → "share diagnostics with the
  developers", **on** by default, with the "what we collect" list on the same
  screen in the user's language, and an immediate effect (flipping it off stops
  the next batch, and says so).

## Tests

- Opt-out actually stops sends (and the pending batch is dropped, not held).
- The event schema test: an event with a payload field is serialized without
  it, so the no-content rule is enforced by a test rather than by intent.
- The collector's ingest endpoint test: accepts a batch, rejects an oversized
  one, writes parseable JSONL.

## Shipped (2026-10-25)

- **Client** — `frontend/lib/shared/telemetry/`:
  `TelemetryEvent` is a closed class (five ctors — nav/op/query/diag/boot —
  and a fixed `toJson` key set), so "an event with a payload field serializes
  without it" holds because there is nowhere to put a payload. The service
  mints a per-install id (`Random.secure`, 16 bytes hex, prefs
  `telemetry_install_id`), reads the switch (prefs `telemetry_share_enabled`,
  absent = on), buffers encoded lines in a bounded list (2000, drop-oldest),
  and POSTs `application/x-ndjson` batches on a jittered timer (first flush
  15–25 s, then 40–80 s cycles). The pending file (`telemetry_pending.ndjson`,
  app support dir) is written *before* each send and cleared after — a
  double-send beats a silent loss, and day files are append-only with the
  client's ts inside. Pre-start events (cap 64) splice in once the id loads,
  so a boot failure is never lost to the prefs race. Endpoint comes from
  `--dart-define=TELEMETRY_URL`; empty (the default) means this build sends
  nothing, ever.
- **Recording points**: `EngineHelper.sendRequest` is the single choke point —
  one op line per round trip with `result` = `ok` or the DiagnosticsKind name
  (opError/opTimeout/opRefused/opNoData), the same words ticket 07 put on
  screen; `sendQuery` adds the page-size line (a count of the payload's first
  list value, never the rows) and the one-shot `boot firstData` cold-start
  line; `DiagnosticsStore._add` mirrors every entry as a diag line (one
  mirror, all kinds, already capped by ticket 07); nav arrives through
  `TelemetryNavObserver` on named routes plus the shell's tab `_select`.
  Route names were added to the menu sheet, settings, feed and post-card
  pushes.
- **Collector** — `backend/cmd/hyfcollect/`: flags `-addr`, `-dir`,
  `-max-batch` (default 1 MiB; over it → 413, measured by capped read rather
  than by trusting Content-Length), `-summarize`. Every incoming line is
  re-keyed through the `knownFields` allowlist *before* it is written — an
  unknown field is dropped even if a client bug sent it, and the only
  server-added key is `receivedAt`. Malformed line = counted rejected, not
  batch-fatal. Day files `events-<UTC-day>.jsonl`; the summary counts events
  by kind, ops by module+result, diags by kind.
- **The switch** — a card on Settings → Diagnostics right under the intro:
  title, Switch (on by default), a caption that states the promise in both
  positions ("Off - nothing more is sent, and anything held back to send is
  discarded."), and the what-we-collect list naming the random install id
  as "not your account key". Five new ARB keys × en/cs; the intro rewritten
  to say the buffer carries no content and that sharing is the user's call.
- **Tests** — collector: 6 Go tests (accept + parseable JSONL, allowlist
  drop proven with a planted `payload`/`author` that must not reach the file,
  413 on oversize, malformed line skipped, preflight + method guards,
  summarize counts). Dart: 7 in `telemetry_service_test.dart` (install-id
  rules incl. rotation dropping the batch, ndjson flush, retry keeps the
  batch, the ticket's opt-out test — stops sends, drops pending, persists,
  flips back — bounded ring, diag mirror, and one that parses the Go
  `knownFields` block and asserts every wire key is allowlisted: the two
  lists cannot drift silently), 3 in `engine_telemetry_test.dart` (ok line +
  rows count + firstData once, failure vocabulary shared with ticket 07),
  2 new widget tests + the cs test extended. Full `flutter test` suite:
  549 green, doctrine/contrast/l10n guards included, ratchets unmoved.
  Render tier regenerated for `diagnostics_en` (390) and `diagnostics_cs_320`
  and read: switch card under the intro in both locales, no overflow at
  320dp with the longer Czech copy.

## Ledgered decisions

- **CORS** (the shape section's "settle before client code"): `/ingest`
  answers OPTIONS with 204 + `Allow-Origin: *` and puts ACAO on every POST
  reply. This is safe because the endpoint accepts only the fixed event shape
  and returns counts — no credentials, no reads, nothing a cross-site request
  could abuse. Answer recorded in the collector's package comment.
- **No access log in the collector** — tester IPs next to install ids is the
  join this ticket exists to prevent. Documented there; the `-addr` bind
  default is loopback, so whatever fronts it owns logging deliberately.
- **Route naming is partial by design**: of the app's 73
  `MaterialPageRoute` pushes, 23 carry a route name (the menu sheet's ten
  destinations, seven settings pushes, five feed pushes, the post card) and
  the rest stay invisible to nav telemetry. Dialogs and sheets are not
  screens anyone "gets stuck on" in the sense the ticket means.
- **`rotateInstallId()` has no call site yet** — neither the app nor the
  backend has an account-delete flow (ticket 05's note). The method exists
  and its semantics (drop the pending batch, it carries the old id) are
  tested; wiring it is that flow's job.
- **`firstData` is the honest cold-start proxy**: the real first post load
  rides raw engine events in the feed provider and bypasses `EngineHelper`,
  so the closest figure that is actually measured is "boot until the node
  answered a query with data". Not "time to first post rendered"; the
  summary line says `firstData`.
- **Browser tier holds the pending batch in memory only** — a tab has no
  file the app owns, so an unsent batch dies with a reload there. The stub's
  comment and a ~minute flush cadence keep that promise small and honest.
- **Fabric stats are NOT collected in v1**: relays connected, hubs-per-node,
  subscription re-stands after churn, and failed media fetches by source kind
  have no engine op or log line to mirror today — reading them means adding
  an engine-side stat op (or warn-level log lines the diag mirror would pick
  up). Feed page sizes, cold start, error families and render errors are the
  covered part of the wanted list; the rest is a follow-up, and the hyfsim
  runs remain the source for fabric numbers until then.
- The summary's failure words are the DiagnosticsKind names on purpose — one
  vocabulary across the on-screen buffer (ticket 07), the wire, and the
  collector's counts.
