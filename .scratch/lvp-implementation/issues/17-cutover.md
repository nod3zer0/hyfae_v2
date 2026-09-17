# 17: Generate API doc and cut the app over

**What to build:** The Flutter app's move from the old engine to the new one, all at once. The API documentation the frontend relies on is generated from the module registry rather than hand-maintained, so it can't silently drift from what the backend actually does. The app is switched to the new engine only once friendship, tagged posting, comments, and wiki are all working on it — there is no intermediate state where the app talks to both engines at once. Navigation and screens for modules that were dropped (Reddit, market, stories) are removed; the module kept purely as a demonstration of the system's modularity (bazaar) keeps its screen.

**Blocked by:** 06, 09, 11, 13

**Status:** in-progress (Phase A done, Phase B not started)

This ticket turned out to be far larger and more architecturally ambiguous than any prior one — it spans two languages (Go backend + Dart/Flutter frontend), and scoping it (see Phase A's own research) surfaced that no FFI/HTTP bridge to `pkg/v3/engine` existed at all, `module.Operation` carried no reflectable type info, no v3 `bazaar` module existed, and every frontend provider hardcodes the old engine's entirely-different module/operation vocabulary. Per an explicit user decision, the ticket was split:

- **Phase A** (this pass, backend-only Go): reflectable operation metadata, the doc generator, a minimal `bazaar` module, and retrofitting `cmd/hyfae_ffi` to construct and drive a real `pkg/v3/engine.Engine`. Done — see below.
- **Phase B** (a separate, later session): the actual Flutter app rewrite/cutover — criteria 2-4 below, plus pointing `frontend/BACKEND_API.md` at the Phase A generator's output (see apidoc's own Done notes).

None of the checkboxes below are checked yet — they describe the *whole* ticket, and criteria 2-4 specifically require Phase B, which hasn't happened.

- [ ] The API documentation the frontend uses is produced from the module registry, not hand-written, and stays accurate as operations change.
- [ ] The Flutter app performs its full core workflow — add a friend, post with tags, comment, react, write a wiki article — entirely against the new engine.
- [ ] No code path in the app talks to the old engine after this ticket lands.
- [ ] Navigation entries and screens for dropped modules (Reddit, market, stories) are removed from the app.
- [ ] The showcase module's screen remains present and functional, demonstrating the new module contract.

## Phase A: Done

**Reflectable operation metadata** (`pkg/v3/module/module.go`): added `ReqType`/`RespType reflect.Type` fields to `Operation`, populated by `Op[Req,Resp]` via `reflect.TypeOf(*new(Req))`/`reflect.TypeOf(*new(Resp))` — the only way to recover a request/response shape after the fact, since `Invoke` only closes over `json.RawMessage`.

**`pkg/v3/apidoc`** (new package) + **`cmd/apidocgen`** (new command): `Generate` walks the module registry, instantiates each module, reflects over every operation's `ReqType`/`RespType` into field name/type lists; `Markdown` renders it. The generated `pkg/v3/API.md` is committed, and `pkg/v3/apidoc_freshness_test.go`'s `TestAPIDoc_IsUpToDate` fails if anyone changes an operation without regenerating — the actual mechanism that makes criterion 1's "stays accurate as operations change" true, not just a one-time generation. Deliberately written to `pkg/v3/API.md`, not the ADR-0020-designated `frontend/BACKEND_API.md`: the Flutter app still runs on the OLD engine until Phase B's cutover, so overwriting that file now would replace currently-accurate documentation with documentation for an engine the app doesn't use yet. Phase B should point `frontend/BACKEND_API.md` at this generator once the cutover actually happens.

**Minimal `bazaar` module** (`pkg/v3/modules/bazaar`): ported from the pre-v3 `pkg/bazaar`, which was itself always a hardcoded-demo-data stub. Implements only `Module`+`Handler` — no identity/publisher/store needed at all, demonstrating those two are the only capabilities the contract requires. The pre-v3 copy is intentionally not deleted (still live via `cmd/httpapi` -> the old engine, which the app still uses).

**`cmd/hyfae_ffi` retrofitted** from the old `pkg/engine` to a real `pkg/v3/engine.Engine`: persisted identity (`<dataDir>/identity.mnemonic`), a real `repository/sql.Store`, and a real relay-connected `network.EnginePublisher` built from `ConnectionManager`+`Rendezvous`+`WSSDialer`+`Convergence` (ticket 04's own established construction, reused rather than rebuilt). `main.go`'s cgo exports needed zero changes — they only ever called `InitEngine`/`EnqueueRequest`/`ShutdownEngine` — a complete transport swap at one seam, exactly ADR 0020's "transport-neutral" framing.

**Code review findings, all fixed with regression tests:**
1-3. `ShutdownEngine` wasn't idempotent (a second call panicked on a double-`close`), `InitEngine` had no guard against being called twice (silently leaking the previous engine's store/connections/goroutines), and the store was never closed on shutdown at all. Rewrote the whole lifecycle around one `lifecycleMu`-guarded `shutdownLocked()` that nils every field after tearing it down, so a repeat call of either function is now a safe no-op or a clean re-init.
4. `Convergence.Stop()` only ends its own reconciliation goroutine — nothing closed the actual relay connections it had already opened. Added `ConnectionManager.DisconnectAll()` and call it from `shutdownLocked`.
5. `EnginePublisher.Publish` never populated `Note.Tags`, so `GetPublishRelays`' topic-relay routing silently never fired for tagged content (posts/comments/wiki revisions) published through it. Fixed by extracting "t" tags, matching the established `noteFromEvent` convention. (`ReplyTo` is deliberately still left unset — which tags mean "reply" varies by kind across modules, e.g. comment's NIP-22 E/e vs. post's none at all — the same limitation the established `noteFromEvent` converter already accepts, not a new gap.)
6. `swarm`'s operations bypass `module.Op` (it forwards to a pre-existing service that already speaks untyped `json.RawMessage`), so their `ReqType`/`RespType` are nil — `apidoc` was rendering that identically to a genuinely-empty request/response, silently misleading. Added `RequestUnknown`/`ResponseUnknown` so the generated doc now says "_Unknown_" instead.
7. `newNetworkPublisher` logs and continues if `Convergence.Start()` fails — confirmed `Start()` can never actually fail today (always returns nil), so this is dead-code-safe; documented why rather than changing behavior for a failure mode that doesn't exist yet.
8. `engine_test.go`'s tests called `InitEngine` with no dialer substitution, so every test made real outbound WSS connection attempts to `network.DefaultBootstrapRelays` (real public relays). Added an injectable `peerDialer` seam (defaulting to the real `WSSDialer`) and a no-op test double, closing this off.
9. The old `pkg/bazaar` wasn't deleted when its demo catalogue was ported. Confirmed and documented as intentional: it's still live via `cmd/httpapi`/the old engine, which the app still uses until Phase B.

While fixing #1-3, my own first attempt (nil-ing `reqQueue`/`done` after use) introduced a genuine new data race between `eventLoop`'s `select` and `shutdownLocked`'s reassignment — caught via `-race` before this was reported anywhere, fixed by passing both channels as `eventLoop` parameters (each goroutine keeps its own snapshot, immune to later reassignment) and giving `EnqueueRequest` the same treatment.

All new/changed code covered by tests; full backend `go build`/`go vet`/`go test` pass green, `-race` clean across every changed package tree (the only `-race` failures are pre-existing, already-documented go-nostr-internal races in `pkg/v3/network`'s WSSDialer tests — confirmed unrelated by passing cleanly without `-race`, and by touching none of the files involved).
