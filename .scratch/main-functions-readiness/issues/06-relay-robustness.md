# 06: Relay robustness — self-healing on relay loss and thread-scoped convergence

Type: grilling
Status: resolved

## Question

Absorbed from next-horizon issue 03 (relay-robustness track) —
re-charted here because relay churn is the standing pain behind every
live-test report on this relay-restricted host.

The vision names two asks (thread-scoped convergence, self-healing on
relay loss) and one explicit unresolved design question (loss
detection). Fact review from the absorbed ticket: the nearest existing
triggers are Healer's per-minute latency probes, Convergence's
5-minute re-timer, and silent subscription-goroutine exits — none is a
*data-loss* detector; and the wantlist protocol is push-of-wants, with
no periodic re-broadcast beyond the DeliveryQueue's retry ladder.

Decide the way forward. The absorbed ticket's drafted (never
confirmed) recommendation is input:

- **Loss detection**: per-relay canary (periodically re-request one of
  my own recently-published-to-R events; M consecutive absences =
  treat R as wiped for me, re-run convergence for affected scopes,
  reseed via wantlist push) vs. heuristic EOSE-comparison (ambiguous
  with relay pruning policies) vs. social signal (friends gossip
  "relay R went empty for set S" — subsumes a trust question that
  belongs to the functional-expertise axis, ticket 05). Draft
  threshold: 3 consecutive misses at 5-minute probes; a single hit
  resets.
- **Self-healing semantics**: what reseeding means once loss is
  detected (wantlist re-push? convergence re-run for which scopes?),
  and how healing interacts with the now-async replanNetPump design
  (ticket 06 of cold-tag-and-discovery-scroll — the pump lifecycle is
  generation-guarded; healing must not fight it).
- **Thread-scoped convergence**: relay roles today are
  inbox/outbox/general/topic — no `thread` role. Does a thread
  subscription get its own relay-role scoping, or ride the topic role?

## Comments

## Answer

Relay robustness = **self-healing on relay loss** + **follower-coverage
convergence** ("can we reach all our followers"). Three mechanisms,
grilled across twelve questions in three rounds.

### 1. Loss detection: per-relay canary on Healer ticks

- **Detector**: ride the existing Healer's 1-minute tick (no new
  goroutine, no new role). For each outbox relay R the client has
  published to, re-request one of its own recently-published-to-R
  events. **N consecutive misses = wiped verdict for R** (draft: 3
  misses at probe cadence); a single hit resets the counter.
- **Verdict mark**: a wiped verdict is recorded in NetworkView (a
  stale-for-me flag with timestamp on R), NOT acted on directly by the
  canary itself — separation of detection from healing.
- **Healing trigger**: the verdict-mark kicks one convergence run for
  affected scopes (the generation-guarded replanNetPump means a kick
  is safe — an in-flight replan just completes first and the newer
  kick takes the next generation; healing never fights the pump).
- **No new RelayThread role** — thread routing keeps riding
  RelayHints, as today.

### 2. Follower coverage: publication watermark (per-week replaceable)

The user reframed "convergence" as *reaching followers*, and steered
the design toward a replaceable event telling followers how many posts
the author made since X, so followers can request the gap by wantlist.

- **Shape**: author-published, parameterized-replaceable per ISO week
  (d-tag = `2026-W41`), always to outbox relays. Payload carries
  **per-kind counters** — a map of kind → count published this week
  by this author.
- **Kinds counted**: **all kinds our client generates** (posts,
  reposts, comments, and any future kind the client starts
  publishing). Rationale: the map is per-kind, so a flood of one kind
  (e.g. reactions) cannot move any other kind's count — per-kind is
  itself the anti-haywire measure; growth is handled later if the map
  gets too large.
- **Weekly reset**: the counter window resets **each Monday** (UTC).
  Followers compute "how many posts of kind K from author A have I
  seen since Monday" on demand from the notes table (author +
  created_at; no new follower-side bookkeeping) and compare to the
  watermark. A mismatch → gap-fill via wantlist (the `Since` field on
  wantlists already exists).
- **Pruning tolerance**: only the most recent weekly watermark is
  kept up-to-date by the author; older weeks' watermark events may be
  pruned by relays and we don't care — a follower offline >1 week
  falls back to the existing historical ask (user posts from now
  back to time T), so the watermark covers the *detection* window and
  history is history's mechanism.
- **Custom kind number**: needs a slot in the custom-kinds registry
  (ADR 0023) — registration is an implementation-time detail, not a
  design decision.

### 3. Self-redelivery on a wiped verdict

- **Scope**: last **N posts + a cutoff of ~1 month** (scales between
  active and inactive posters better than a pure time window), plus
  current state revisions (profile, follow list, relay list, and the
  watermark itself — parameterized-replaceable, always "current").
  No historical posts.
- **Trigger**: canary-wiped-verdict only (edge-triggered), with a
  per-relay cooldown (draft: one re-push per relay per day) to bound
  flapping. No periodic re-push — the weekly watermark cadence means
  a missed redelivery is caught by the next week's window, so healing
  is eventually-consistent rather than aggressive.

### Named decisions

- Canary detector: Healer's 1-min tick, 3 consecutive misses → wiped
  verdict in NetworkView; one convergence kick on verdict, not a new
  role.
- Watermark: per-week (ISO-week d-tag) replaceable, per-kind counters,
  all client-generated kinds, Monday UTC reset, author-published to
  outbox relays only, only the latest week kept up to date.
- Redelivery: last-N-posts (~1 month cutoff) + current state events,
  verdict-triggered with per-relay daily cooldown, no periodic re-push.

## Implementation notes (post-implementation)

Status: built. The three mechanisms, as landed:

1. **Canary** — `pkg/v3/network/canary.go` riding `heal()`'s
   existing 1-minute tick (`healer.go`). Three consecutive content
   misses on a relay this node published to → `NetworkView.MarkWiped`
   (new `WipedForMe`/`WipedAt` on `RelayHealth`), a single hit clears.
   Verdict is edge-triggered: the `SetWipedCallback` hook fires once
   per verdict, and the composition root's hook both calls the new
   `Convergence.Kick()` (an out-of-band pass, buffered-one and
   coalescing — not the next 5-minute tick) and triggers redelivery.
   Publish targets come from the new
   `NetworkView.RecordPublishTarget`/`PublishTargetRelays`, recorded
   by the ConnectionManager on every successful publish — **not**
   from `relayLists`, which turns out to have no production callers
   (nothing ever called `SetRelayList`); the canary keys off what
   this node actually published to instead.
2. **Watermark** — `pkg/v3/network/watermark.go` (kind 30006,
   registered in ADR 0023's parameterized-replaceable table).
   `Watermark.SignedNote` follows the sign-then-Raw pattern; the
   rendezvous module owns the ops (`watermark.publish`,
   `watermark.check`) and the `watermarks` subscription (its kind
   rides the pump's global sub automatically). The cadence is a
   module Worker (`Run`): publish attempt at boot then daily
   (`WatermarkCadence`), skipped on a zero-count week (a zero-count
   watermark would mask no gaps). The follower side counts
   seen-since-Monday from the notes table on demand and gap-fills
   via `WantList{Authors, Since}` — the existing two-phase
   protocol, no new wire vocabulary.
3. **Redelivery** — `pkg/v3/network/redelivery.go`: last-N own
   posts within `RedeliveryCutoff` (30d) capped at
   `RedeliveryMaxNotes` (200), plus caller-supplied state revisions,
   pushed targeted via `FulfillOn` by relay ID. Per-relay daily
   cooldown. The composition root's state hook rebuilds the current
   state events fresh from the live module instances
   (`Profile.CurrentMetadata`, `Follow.CurrentEdition`,
   `Rendezvous.CurrentWatermark`) — each signs the *current*
   edition, so a re-push is freshest-or-equal to whatever the wiped
   relay lost. Note: the relay list (kind 10002) is deliberately
   absent — nothing in production publishes one (the relay module
   publishes nothing, and `SetRelayList` has no callers), so there
   is no current relay-list edition to re-push; the ticket's "relay
   list" state revision is deferred until a kind-10002 publisher
   exists.

Production wiring (`cmd/hyfae_ffi/engine.go`):
`startRelayRobustness` stands the Healer (which existed fully tested
in pkg/v3/network but had **no production caller** — wiring it here
is this ticket's own startBackfill-style gap closure) plus the
Redeliverer, with the verdict hook and state hook as above; the
Healer tears down in `shutdownLocked` (`netHealer`).

Latent bug fixed along the way: `heal()` iterated
`conn.Endpoint()`'s relays but a `wssConn`'s Endpoint carries no
`Relay.ID`, so every per-relay observation landed under the `""`
key. It now iterates the new `pooledByRelay()` (pool-keyed). The
canary would have inherited the bug — per-relay verdicts need real
relay IDs.

### Open questions

- **Kind-10002 state revision** (above): deferred until a relay-list
  publisher exists. The store's relay config table is not a wire
  event, so there is nothing to sign today.
- **Watermark cadence choice**: boot + daily. Alternative
  (publish-after-each-own-publish) was rejected: an active author
  would re-sign and re-enqueue a watermark on every post, where the
  daily refresh is already within the detection window the design
  sketches, and the replaceable d-tag means the delta is one event.

### Pre-existing test flakes (not this ticket's)

Both reproduce on the parent revision (verified via a temporary jj
workspace), both order/count-dependent, neither touches this
ticket's code:
- `TestDial_ConcurrentDialsToTheSameRelayCollapseToOnePooledConnection`
  panics under `-count>1` (a nil `*fakeConn` closed in dial's loser
  path).
- `TestSubscribe_EmptyPlanIncludesPinnedRelays` fails under
  `-count=10` (multiConnDialer supplies one conn for four
  endpoints).

### Code-review findings (post-implementation review, all fixed)

Two-axis review (standards + spec) surfaced six findings, all fixed in
the working copy:
1. **Wiped verdict was never consumed** (spec, the real one): the
   verdict mark existed but convergence/ranking never read it, so the
   kicked pass re-selected the wiped relay — "routing around" was not
   true. Fix: `Rendezvous.score` subtracts `wipedPenalty` (50, above
   the alive bonus + congestion penalties) for `WipedForMe`; covered by
   TestCanary_WipedVerdictSinksRelayRank.
2. **Query error counted as a canary miss** (spec): conflated
   unreachability with content loss. Fix: `hits` is now three-way
   (hit / absent / indeterminate); an error moves the counter in
   neither direction. Covered by TestCanary_QueryErrorIsNotAMiss.
3. **FulfillOn recorded canary probe targets** (scope creep): served
   strangers' content would seed probe targets, letting a relay be
   falsely convicted for pruning someone else's event. Removed — only
   publishTo (the node's own publishes) records targets now.
4. **Vacuous no-op test hooks** (standards):
   loseRelayContent/regainRelayContent were empty bodies a test called,
   making TestCanary_SingleHitResets pass vacuously. Deleted; the test
   pokes the memRelay directly.
5. **Triplicated Event-to-Note mapping** (standards): the composition
   root's state hook and rendezvous's ingest both re-implemented the
   network layer's conversion. Collapsed onto the existing
   network.NoteFromEvent (which gained DTag parity with the old
   dialer_wss copy it replaces).
6. **Minor cleanups** (standards): count-per-kind-since extracted as
   Rendezvous.countKindsSince; Watermark.ToNote unexported to test-only
   toNote; RedeliveryCooldown is now a test-shrinkable package var;
   wipedAtView middle man inlined.

Spec notes recorded rather than changed: the watermark publishes
through the standard GetPublishRelays plan (outbox + pins + coverage),
broader than the ticket's literal "outbox relays only" — the same path
every other note rides, kept rather than special-cased; and the relay
list state revision stays deferred (nothing publishes kind 10002 in
production today).
