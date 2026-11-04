# 12: harden the want-list protocol (persistence + retraction + rate limit)

Type: task
Status: done
Blocked by: flood-control ticket 01 (for the rate-limit leg; the
persistence/retraction legs are independent and can land first)

## Context

A design-review grilling session (2026-11-04) found three gaps in
`KindWantList` (21000) and resolved all three. See the session's resolved
decisions below; this ticket is the write-up, not new design work.

## Decisions

**1. Requester-side rate limit.** No limit exists today on how many
distinct `WantList`s one pubkey may broadcast — every subscriber pays
processing cost for every want that crosses its relays
(`network/subscriber.go`'s `ingest`), not just a chosen target. Fix: wire
kind 21000 emission through flood-control ticket 01's generic limiter. This
is a new instance of that mechanism, not a bespoke limiter — do not build a
second rate-limiting mechanism here.

**2. Move to parameterized-replaceable.** `KindWantList` is currently
ephemeral (20000-29999, `events.go:28`), so relays never persist it — a
potential fulfiller who's offline when a want goes out never sees it,
relying entirely on the Backfill service's 2-minute resweep to eventually
land when both peers happen to be online together. Fix: move `KindWantList`
to the parameterized-replaceable range (30000-39999), using the existing
`Handle` field (`events.go:180`, already exists for request correlation) as
the d-tag. This fixes offline catch-up (a late-joining fulfiller can query
the relay for the author's current wants directly) while still allowing
multiple concurrent outstanding wants per node — unlike plain replaceable
(10000-19999), which would collapse to one want per author.

- Update `docs/adr/0023-custom-kinds-registry.md`'s ephemeral-coordination
  table (removes `KindWantList`'s row there) and its parameterized-
  replaceable table (adds it there, next to 30005/30006/30007).
- `ToNote`/`ParseWantList` (`events.go:192-206`) and whatever publish path
  in `backfill.go` currently treats this as ephemeral will need the d-tag
  wired through.

**3. Retraction rule — closed vs. open wants.** Not every want has a
"satisfied" state:
- **Closed wants** (`IDs` populated — specific known-missing ids): once
  every named id is held, nothing more will ever usefully answer it.
  Publish a retraction (empty/superseding event at the same d-tag) once
  satisfied, so a late-arriving fulfiller doesn't waste effort answering a
  stale claim.
- **Open wants** (`RefEvents`, `RefPubkeys`, `Query`, or broad
  `Authors`/`Kinds`/`Tags` filters with no specific `IDs`): there is no
  "complete" state — different peers hold different answers indefinitely
  (the canonical case: "replies to post X," where new replies keep
  arriving). These are **never** explicitly retracted; they're left as a
  standing marker that gets superseded by the next sweep's updated want
  (new `Since`/`Until` cursor), never torn down.

Note for implementers: moving to parameterized-replaceable only affects the
**want** event itself (one per logical question, correlated by `Handle`).
It does not change how answers work — every distinct peer with a different
answer still publishes its own separate `Have` (kind 21003), unbounded, same
as today. Don't let the persistence change leak into capping how many
peers may answer.

## Out of scope

- `RequestReplies`'s current invisibility in `Backfill.Pending()` (it has no
  pending-map entry today) — that's the standing-requests UI ticket's
  concern (relays-as-trackers ticket 14), not this one, though both touch
  `backfill.go` and should be sequenced to avoid merge pain.

## Comments

Implemented all three legs.

**Kind number**: `KindWantList` moved to **30008** (not just "the
parameterized-replaceable range" abstractly — 30005 is retired, 30006/30007
taken, 30008 was the next free number in `docs/adr/0023-custom-kinds-registry.md`).
`WantList.ToNote` now mints a `Handle` via the existing `randomHandle()` if
the caller left it empty (a d-tag must be known before signing, unlike an
ephemeral event's `id`, so the old "falls back to the note id" convenience
could not survive the move) and writes it to `Note.DTag`. This broke several
existing tests that relied on `req.ID = "..."` substituting for an unset
`Handle` (`fulfiller_test.go`'s `discoveryRequest`, two helpers in
`referral_serve_test.go`) — fixed by setting `Handle` explicitly alongside
the `ID` override at each site; no behavioral change to what those tests
exercise, just making the now-mandatory field explicit.

**Rate limit**: wired into `Fulfiller.OnDiscovery`, not `Backfill` — re-read
of the ticket's own framing confirmed the gap is bystander cost on every
OTHER subscriber of the coordination plane, so the gate belongs on the
*receiving* side (checked against the sender's trust), not on this node's
own outgoing emission. Reuses the `Decision.Verdict` the existing location-
rung gate (`f.ask(w.From, AskLocation)`) already computes — no second trust
read. New constant `EmissionBudgetDiscovery = 10` in `budgets.go` (own
rationale, not a reference to `EmissionBudgetSocialSignal`, per ticket 01's
own note).

**Retraction**: `WantList` gained a `Retracted bool` field; `ParseWantList`
accepts `w.Retracted || !w.isEmpty()` (a retraction is deliberately
constraint-less). `Backfill` gained `closedWants map[string][]string`
(handle → ids), populated only for closed (IDs-populated) wants via a new
shared `emitWant` helper `RequestReplies` now routes through; open wants are
never inserted, so they're never retracted and never grow that map. A new
`retractSatisfiedWants`, called at the start of each sweep, supersedes any
fully-satisfied closed want with a `Retracted` marker at the same handle/
d-tag. `Fulfiller.OnDiscovery` declines a retraction immediately
(`discovery-retracted`), before any store lookup. The multi-answerer
invariant (persistence change must not cap how many distinct peers may
answer) is explicitly tested, not just asserted in a comment.

**No production closed-want emitter exists today** — `RequestReplies` (the
only production caller) is inherently open (RefEvents-shaped), so
`retractSatisfiedWants` is correct-and-tested machinery that doesn't yet
fire in production. This matches the ticket's own framing (the rule has to
exist regardless of today's one caller); flagged here so it isn't mistaken
for dead code later.

**Doc fixes beyond the ticket's own file**: updated every stale "kind
21000" reference the move touched, since leaving them would have been
actively misleading rather than merely incomplete — `docs/adr/0023`,
`docs/nips/content-requests.md` (the NIP-HR spec itself: kind table,
example payload, retraction rule, implementation-mapping section),
`cmd/relayprobe/main.go` (a literal kind value this operational tool
actually probes relays with — would have silently probed a retired,
meaningless number otherwise), `backend/pkg/hyfsim/signedcoord_test.go`
(a literal kind value in a live REQ subscription filter — functionally
broken until fixed, not just stale prose), plus prose-only mentions in
`bootstrap.go`, `engine.go`, `fulfiller.go`, `backfill.go`,
`events.go`, `v3-class-diagrams.md`, `engine_test.go`,
`relaybackfill_test.go`, and `rendezvous_test.go`'s assertion messages.
Not touched, deliberately: `.scratch/*` historical ticket files (point-in-
time records, not living docs) and `docs/adr/0036` (an ADR's background
prose, not a kind-registry row). One pre-existing doc/code mismatch noted
but NOT fixed, out of scope: `docs/nips/content-requests.md`'s wire format
describes individual NIP-style tags (`["k", ...]`, `["e", ...]`), but the
actual implementation (`eventNote`) encodes the whole struct as JSON in
`Content` — this drift predates this ticket and is unrelated to the kind
number.

**Verification**: `go build ./...`, `go vet ./...` clean. Full `go test
./...` clean except `pkg/erddoc`'s `TestERD_IsUpToDate`/`TestERD_MermaidShape`,
confirmed pre-existing and unrelated (caused by a sibling ticket's new
`flag_votes` table, not anything in this diff). New tests: `backfill_test.go`
(`TestBackfill_ClosedWantRetractsOnceSatisfied`,
`TestBackfill_OpenWantNeverRetracts`), `fulfiller_test.go`
(`TestFulfiller_DiscoveryEmissionBudgetCapsUnknownSender`,
`TestFulfiller_DiscoveryEmissionBudgetNeverCapsTrustedSender`,
`TestFulfiller_DiscoveryMultipleFulfillersAnswerOneWant`) — all passing.
