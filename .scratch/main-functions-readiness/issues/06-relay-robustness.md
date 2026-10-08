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
