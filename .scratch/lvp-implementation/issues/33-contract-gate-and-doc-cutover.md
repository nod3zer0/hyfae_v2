# 33: Contract gate and doc cutover — make "registry is the truth" mechanically true

**What to build:** The never-again. The `relay` gap survived because *nothing
compares what the frontend calls against what the engine registers*: the backend
has `TestAPIDoc_IsUpToDate` proving `API.md` matches the registry, but no test,
type, or tool connects the Dart side's `module:`/`operation:` strings to it, so
61 frontend ops drifted from 43 backend ops (as of the audit that filed this ticket; re-measured 2026-09-19 at ~70 frontend pairs / 46 backend ops — the direction is the finding, not the digits) with a green suite on both sides —
and ticket 19's own green test made it vivid: its live round trip called
`wiki.search`/`wiki.trending` directly and passed while the app's providers called
`wiki.articles.search`/`articles.trending` and silently failed. Two halves, one
thesis, one generator:

1. **Machine-readable contract + Dart conformance test.** `apidocgen` already
   walks `module.Registered()`; have it also emit `ops.json` (module → operation
   names) beside `API.md`. A Dart test resolves every op the frontend can send —
   the `BackendEndpoints` constants plus a grep-enforced discipline that literal
   `module:`/`operation:` strings live only in `backend_endpoints.dart` — and
   fails listing every pair the manifest doesn't contain.
2. **`BACKEND_API.md` pointed at the generator.** Ticket 17 Phase A deliberately
   left `frontend/BACKEND_API.md` as the old hand-written doc ("derived directly
   from the Flutter front-end source" — its own first lines) because the app
   still ran the old engine. It doesn't anymore; the file now documents an
   engine nothing uses while claiming to be "the source of truth." Regenerate it
   from `apidoc`'s Markdown output (symlink or generation step), retiring the
   hand-maintained copy — this also closes ticket 17's criterion-1 remainder.

**Blocked by:** 22, 23, 24, 25, 26, 27, 28, 29 — land after the vocabulary
settles, or the gate tests a moving target and gets disabled out of frustration.
(30 and 31 phase 2 land later and each carries the gate's green as an acceptance
criterion — that's the point: from here it's a permanent invariant, not a
one-time audit. 22's media stub parks `media.upload` so 30 doesn't gate this one.)

**Status:** done (2026-09-20) — see implementation notes

- [x] `cmd/apidocgen` emits `ops.json`; freshness test covers it the same way it
      covers `API.md`.
- [x] Dart test: every frontend-referenced op exists in the generated manifest;
      failure message names the op and its call sites. Runs in the normal
      `flutter test` suite; reads the JSON shipped in a known path
      (`frontend/BACKEND_API.json` alongside the regenerated Markdown, committed,
      or copied by a script — pick one and document it next to the file).
- [x] A companion Go test flags the *unused half*: v3 ops with zero frontend
      callers are listed as warnings (never fail today — `wiki.feed`,
      `bazaar.items.create` etc. may legitimately be headless/API surfaces — but
      the list is how "backend built, UI never wired" becomes visible again, which
      is exactly how `post`/`rating` sat unreachable through tickets 18/08).
- [x] Literal `module:`/`operation:` strings outside `backend_endpoints.dart`
      eliminated or allow-listed with a reason (the audit found the same feature
      spelled three ways — `core.get_topic_tree` / `topic.get_topic_tree` /
      `wiki.page.search` — invisible to any tooling while strings are freehand).
- [x] `frontend/BACKEND_API.md` replaced by generator output; the "derived from
      the Flutter front-end source" claim is gone with it.
- [x] One deliberate red-check: add a fake op to a Dart test double, watch the
      conformance test fail, remove it — proof the gate can fire.

## Implementation notes (2026-09-20)

- `apidoc.OpsJSON` (pkg/v3/apidoc/opsjson.go): the manifest — module →
  sorted op names, compact JSON, newline-terminated. `cmd/apidocgen`
  gained `-ops-out`; artifacts committed at `frontend/BACKEND_API.md` +
  `frontend/BACKEND_API.json` (regeneration: `go run ./cmd/apidocgen
  -out ../frontend/BACKEND_API.md -ops-out ../frontend/BACKEND_API.json`
  from backend/). Placement decision — files generated straight into
  frontend/, committed; documented in the Dart conformance test's
  `_loadManifest` and in the Go freshness test's failure messages.
- `TestOpsManifest_IsUpToDate` (apidoc_freshness_test.go): freshness for
  both frontend artifacts, byte-compare, same shape as
  `TestAPIDoc_IsUpToDate`.
- Dart gate (`test/backend_contract_conformance_test.dart`): walks
  `BackendEndpoints.moduleOps` (the new canonical pairing table in
  backend_endpoints.dart — module-ID constants + op constants + the
  const map tying them together) against the manifest; also fails on
  duplicate op constants within a module (the "same feature spelled
  three ways" failure). Red-check performed and reverted: a fake
  `bazaar.no.such.op` failed the gate with the offending pair named.
- Companion Go test (`pkg/v3/unused_ops_test.go`): parses
  backend_endpoints.dart's constants + moduleOps (a deliberately tiny
  scanner over the file's simple const declarations — not a Dart
  parser), diffs against the registry, logs unwired ops as warnings.
  Current honest list: 18 ops (moderation's whole surface, topic's
  candidate/retract pair — signal itself is wired, swarm's p2p
  introspection, rating's trust-legacy half, bazaar.items.create,
  friendship.get).
- Literal sweep: every `module:`/`operation:` string in lib/ migrated
  to BackendEndpoints constants (~20 files). Allow-list (documented
  reasons): `hyfae_event_bridge.dart`/`mock_hyfae_engine.dart` use
  `core`/`event_callback`/`initialize`/`engine_ready` — FFI-internal
  pseudo-ops and test-double chatter, not backend contract ops. Test
  files keep error-path literals (`'nonexistent_module'`,
  `'unknown'`) and notification event-type names (which are push
  events, not request ops).
- `frontend/BACKEND_API.md` regenerated from the registry (607-line
  hand-written "source of truth" replaced by the 1125-line generated
  doc); the "derived from the Flutter front-end source" claim is gone
  with the hand-maintained copy.
- Suites: frontend 87/87 (incl. the 2 new gate tests), analyzer at the
  11 pre-existing issues; backend green (52 pkgs ok; the testbench/e2e
  suite flaked once on a full run and passed 3 consecutive reruns —
  timing-sensitive, pre-existing flake profile, worth a look
  separately from this ticket).

## Comments
