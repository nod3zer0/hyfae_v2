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

**Status:** open

- [ ] `cmd/apidocgen` emits `ops.json`; freshness test covers it the same way it
      covers `API.md`.
- [ ] Dart test: every frontend-referenced op exists in the generated manifest;
      failure message names the op and its call sites. Runs in the normal
      `flutter test` suite; reads the JSON shipped in a known path
      (`frontend/BACKEND_API.json` alongside the regenerated Markdown, committed,
      or copied by a script — pick one and document it next to the file).
- [ ] A companion Go test flags the *unused half*: v3 ops with zero frontend
      callers are listed as warnings (never fail today — `wiki.feed`,
      `bazaar.items.create` etc. may legitimately be headless/API surfaces — but
      the list is how "backend built, UI never wired" becomes visible again, which
      is exactly how `post`/`rating` sat unreachable through tickets 18/08).
- [ ] Literal `module:`/`operation:` strings outside `backend_endpoints.dart`
      eliminated or allow-listed with a reason (the audit found the same feature
      spelled three ways — `core.get_topic_tree` / `topic.get_topic_tree` /
      `wiki.page.search` — invisible to any tooling while strings are freehand).
- [ ] `frontend/BACKEND_API.md` replaced by generator output; the "derived from
      the Flutter front-end source" claim is gone with it.
- [ ] One deliberate red-check: add a fake op to a Dart test double, watch the
      conformance test fail, remove it — proof the gate can fire.

## Comments
