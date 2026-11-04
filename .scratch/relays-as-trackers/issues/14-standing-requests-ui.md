# 14: standing-requests UI (what am I waiting on right now)

Type: task
Status: done
Blocked by: 12 (want-list hardening, done) and 21 (on-demand content
requests) — 21 is what actually populates the on-demand pending lists this
screen displays from real usage; without it this screen has nothing real
to show. Also sequence after 19 (wiki saved-article gap-scanning), since
19/21/14 all touch `backfill.go`.

## Context

A design-review grilling session (2026-11-04) found the backend already
ships most of what this needs, unused:

- `Backfill.Pending()` (`backfill.go` ~928-968) returns `PendingReadout`:
  aggregate counts (`WantedIds`, `InFlightFetches`, `ReferralHints`) for
  sweep/gap-driven work, PLUS already-itemized `OnDemandIDs`/
  `OnDemandProfiles []RequestReadout{ID, RequestedAt}` for explicit
  on-demand requests (`RequestByID`/`RequestProfile`).
- `NetState.Snapshot().Reading.Pending` is this struct verbatim, already
  wired through to the `net.state` FFI op (`cmd/hyfae_ffi/netstate_host.go`)
  — the JSON already contains per-item detail today.
- `RequestReplies` (kind-21000 "replies to this post") has **no** pending-
  map entry at all — invisible to `Pending()` today, unlike `RequestByID`/
  `RequestProfile`.
- The only existing consumer, `diagnostics_screen.dart` (via
  `net_state_provider.dart`), parses only the three aggregate ints and
  silently discards `onDemandIds`/`onDemandProfiles`. No frontend code
  anywhere references `IsPending`/`IsProfilePending`/`RequestByID`/
  `RequestProfile`/`RequestReplies` (confirmed by repo-wide grep) — there is
  no per-want loading UI in the app today.

## Decisions

- **New, purpose-built screen**, not an extension of the diagnostics
  screen. "Track your standing requests" is a feature for any user to
  understand what the app is doing, not a developer diagnostic — give it
  its own provider reading the same `net.state` op, not a reuse of
  `diagnostics_screen.dart`.
- **User-created entries**: shown per-item (id/profile + requested-at,
  already on the wire), individually cancelable — a "stop waiting on this"
  action per row.
- **Automatic entries**: shown per-item too, not just an aggregate count —
  read-only, no cancel action (cancelling a gap-fill want is meaningless;
  the storage gap is still there and the next sweep just re-detects it).
  This requires **new backend work**: `WantedIDs` (sweep/gap side) and
  `RequestReplies` currently have no itemized list, only counts. Add
  per-item tracking for both, matching the shape `OnDemandIDs` already has
  (`{target, requestedAt}` at minimum; for `RequestReplies`, the parent
  post id being awaited).
- **History**: a second tab within this same screen (not scattered across
  content screens like the profile/thread view) — reuses the same data
  source and provider rather than needing per-content "fetch history"
  affordances elsewhere. **Phased as a follow-up ticket** (see below):
  persisting completed-request history is confirmed-new backend work (no
  requested-at/satisfied-at log exists anywhere today — entries are simply
  deleted from `pendingIDs`/`pendingProfiles` on satisfaction,
  `backfill.go:905,916,993,1010`; the sweep's `wanted` set is wholesale
  reset each cycle with no record, `backfill.go:371-375,434`). Don't block
  the live-view ship on designing this.

## Scope (this ticket)

- Backend: add per-item tracking for `WantedIDs`/gap-fill wants and
  `RequestReplies` wants, surfaced through the existing `PendingReadout` /
  `net.state` op (extend the struct, don't invent a parallel one).
- Frontend: new screen + new provider parsing the full `Pending` struct
  (including the two fields `net_state_provider.dart` currently discards),
  with a cancel action wired to whatever RPC already exists for abandoning
  an on-demand request (check if one exists before adding a new op).

## Follow-up ticket (not this one)

- Completed-request history: new SQL table (`requested_at`/`satisfied_at`
  pairs) plus a hook at each of the four delete sites in `backfill.go`
  listed above, bounded retention (count- or time-based, pick a number
  consistent with this codebase's existing bounded-ledger convention —
  e.g. `budgets.go`'s `UsefulnessFloor`/`maxAnswered` pattern). Surfaced as
  a second tab in the screen this ticket builds.

## Comments

Implemented in full: both pieces of the "new backend work" the ticket
called for, plus a cancel RPC (confirmed none existed), plus the screen.

**Backend — itemizing the automatic side** (`backend/pkg/v3/network/`):
- `backfill.go`: `wanted map[string]struct{}` became `wanted
  map[string]time.Time` (recording when `RecordHave` first learned the id),
  and `closedWant` gained a `requestedAt time.Time` field, set at
  `emitWant`'s construction site. `Pending()` now appends `WantedIDList`
  (from `b.wanted`) and `ClosedDiscoveryWants` (from `b.closedWants`, which
  — since ticket 19 — holds wiki saved-article gap-fill wants, today the
  only closed-want emitter in production) to `PendingReadout`, sorted
  oldest-first the same way the on-demand lists already are. Both are
  read-only in the wire shape: no cancel exists for them, per the ticket's
  own reasoning (the next sweep re-detects the gap regardless).
- `netstate.go`: `PendingReadout` gained `WantedIDList`/`ClosedDiscoveryWants
  []RequestReadout`, documented alongside the existing on-demand fields.
- Three new `Backfill` methods — `CancelOnDemandID`/`CancelOnDemandProfile`/
  `CancelOnDemandReplies` — each a mutex-guarded `delete` from the matching
  pending map, a no-op (not an error) when nothing is pending for that id.
  No such cancel existed anywhere before this ticket (checked, per the
  ticket's own instruction, before adding it).
- `cmd/hyfae_ffi/netstate_host.go`: a new `net.cancelRequest` op
  (`{kind: "id"|"profile"|"replies", id}` → empty ack) dispatching to the
  three methods above. Confirmed this doesn't need any API-doc
  regeneration: `netStateHost` (like its existing `net.state`/`net.peers`
  siblings) is registered directly into `cmd/hyfae_ffi`'s module map, not
  through `module.Register`/`module.Registered()` — the source both
  `pkg/v3/API.md`'s and `frontend/BACKEND_API.md`'s freshness tests read —
  so the `net` module was already, deliberately, outside both generated
  manifests before this ticket, and stays that way.

**Frontend:**
- `lib/shared/providers/standing_requests_provider.dart` (new): a second,
  purpose-built parse of the same `net.state` payload `netStateProvider`
  already reads (one network read, two consumers) — `StandingRequestKind`
  (id/profile/replies/wantedId/savedArticle), `StandingRequestEntry`
  (`cancelable`/`cancelWireKind` derived from kind), `StandingRequestsSnapshot`
  (`userCreated`/`automatic`, both sorted oldest-first),
  `standingRequestsProvider` (polls every 15s while watched — shorter than
  `netStateProvider`'s 45s, since this screen exists specifically so a
  reader watching one "ask network" tap can see it resolve), and
  `cancelStandingRequest({engine, entry, onCancelled})`. That function
  takes the engine directly rather than a `WidgetRef` deliberately: a
  `WidgetRef` cannot be constructed in a test without a real widget tree,
  and the function's only two jobs (send the command, tell the caller it
  worked) don't need anything else a ref would offer.
- `lib/modules/settings/standing_requests_screen.dart` (new): intro text
  naming the resilience idea in plain language (not just "here is a status
  panel"), two sections (only rendered when non-empty), a row per entry
  (truncated id, `RelativeTimestamp` reused from the existing shared
  widget, a "Stop waiting" button only on cancelable rows), and an empty
  state. No history tab — explicitly left out per the ticket, not even as
  a disabled placeholder (a disabled tab with nothing behind it would be
  its own small lie).
- `lib/modules/settings/settings_screen.dart`: a `_StandingRequestsTile`
  added directly under the existing `_DiagnosticsTile` in the About
  section, same row shape, new icon (`cloud_sync_outlined`).
- `lib/src/core/contracts/backend_endpoints.dart`: `netCancelRequest`
  constant, excluded from `moduleOps` the same way `netPeers`/`netState`
  already are (the `net` host module isn't part of the generated
  conformance manifest at all — see above).
- 14 new l10n strings (English + Czech — see below), regenerated via
  `flutter gen-l10n`.

**A real, adjacent regression found and partly fixed, not introduced by
this ticket**: `flutter test test/` surfaced exactly one failure,
`secret_store_guard_test.dart`'s "every recovery string exists in Czech
too" — a ratchet asserting every English-only ARB key is on a fixed,
pre-approved debt list. Before this ticket, English-only keys already
numbered 78 against an allow-list of 61 — a pre-existing gap, confirmed
present before I touched anything, mostly from much older unrelated
tickets (wiki mute/DAG/resolve-basis, account-gate, check-vote/improve-
sheet strings) plus six keys ticket 21 added today
(`profileAskNetwork`/`threadAskNetwork`/`notificationsProfileReady`/etc.)
without Czech translations or an allow-list update. I translated my OWN
14 new keys into Czech (matching the file's existing register — present
tense/imperative instead of gendered past-tense verbs, the same pattern
`diagnosticsIntro`'s Czech text already uses for address at an
unknown-gender reader) rather than taking the allow-list shortcut the test
itself calls out as not acceptable ("not a place to put one"). Confirmed
by re-running the diff: zero `standingRequests*`/`settingsStandingRequests*`
keys remain in the gap. The other 64 pre-existing keys (ticket 21's six
included) are unrelated to this ticket's scope and were not translated —
flagged here for separate attention rather than silently left for someone
to discover as a mystery regression later.

**Other findings along the way, not acted on (correctly out of scope)**:
- `lib/shared/providers/backfill_status_provider.dart` and its
  `WantlistBroadcaster` look superficially related ("backfill status",
  "wantlist") but track an entirely different, mostly-dead v2 mechanism
  (`pkg/rendezvous/wantlist.go`'s `backfill_status` push, which the
  provider's own header says v3 never emits) — not the `network.Backfill`
  two-phase protocol this session's tickets are about. Confirmed unrelated,
  left untouched.
- A flaky pre-existing backend test, `TestRelayModuleFfiRoundTrip`
  (`cmd/hyfae_ffi`), failed 1 of 3 isolated runs on an assertion about
  "fallback"-sourced relays persisting after removal — plausibly
  ticket 18's bootstrap-fallback candidates interacting with removal
  timing. Confirmed unrelated to any file this ticket touches
  (`backfill.go`/`netstate.go`/`netstate_host.go`/frontend only); not
  investigated further, flagged for whoever owns ticket 18's follow-up.

**Verification**: `go build ./...`/`go vet ./...` clean across the whole
backend. `go test -p 1 ./pkg/v3/network/...` green, including 2 extended
and 1 new test in `netstate_test.go` covering `WantedIDList`/
`ClosedDiscoveryWants` itemization and all three `CancelOnDemand*` methods
(including the no-op-on-already-gone and nil-receiver cases). Full
`go test -p 1 ./...` run separately to completion — see the session's own
follow-up note for its final tally, since it runs past this report's own
window. Frontend: `flutter analyze` clean project-wide (same 4
pre-existing unrelated lints ticket 21 already recorded, zero new).
`flutter test test/` — 723 passed, 1 failed (the pre-existing Czech-gap
ratchet above, confirmed not about this ticket's own keys), ~5 skipped.
New test file `test/standing_requests_provider_test.dart` (3 tests, all
green) covers: on-demand and automatic rows parsing into separate
oldest-first lists with the right kinds; an empty `pending` object
producing a non-crashing empty snapshot; and `cancelStandingRequest`
sending the right `{kind, id}` for a cancelable entry while being a true
no-op (no wire call) for an automatic one. One incidental fixture bug
caught and fixed while writing it: the reference pattern in
`feed_profile_backfill_test.dart`'s fake engine returns `request.requestId`
from `send()`, which `EngineHelper` treats as a non-zero "refused" status
for any request after the first — a latent bug that only passes there by
coincidence (first call, requestId 0). My fixture returns `0` instead;
worth fixing the reference fixture too if anyone touches that file next,
not fixed here since it's a different ticket's file and currently green.
