# 02 — LLM personas via CERIT + the morning report

Status: implemented (reviewed)
Blocked by: 01

## Goal

Replace the scripted decision half with LLM-driven personas over the
CERIT OpenAI-compatible API, and produce the morning report with the
named social metrics (perspective retention, disinfo reach decay,
collateral damage, invariants, per-persona feeds).

## Design

- `llm.go` — minimal OpenAI-compatible chat client
  (`POST {base}/v1/chat/completions`) against `https://llm.ai.e-infra.cz`
  by default: Bearer token from env (`E_INFRA_API_TOKEN`), model alias
  from config (default `mini`), **semaphore of 4 concurrent in-flight
   requests** (the account's documented limit), per-request timeout,
  retry-on-5xx with backoff. Base URL and model configurable per run.
- Persona turn prompt: persona card (name, traits, stances on contested
  topics, activity hints), bounded rolling memory (last N actions +
  notable events like "your flag was adopted by 2 people"), the current
  observation (feed page or thread, rendered compactly — post id, author
  display name, tags, snippet, the persona's existing ratings), and the
  action space: module/op list with request schemas from `apidoc`, plus
  `idle`.
- Response contract: JSON object `{"module": "...", "op": "...",
  "request": {...}}` or `{"op": "idle"}`. On unmarshal failure, unknown
  module/op, or engine error: one retry with the error text appended to
  the conversation; second failure = idle. All attempts logged.
- `report.go` — end-of-run metrics over the event log + stores:
  - Perspective retention: for each contested topic (posts seeded with a
    known stance tag by the scenario), per persona, share of on-topic
    feed appearances from the opposing stance vs own, sampled over
    snapshot checkpoints (drift over time).
  - Disinfo reach decay: per seeded false claim (scenario posts carry a
    claim id in the run's claim registry), cumulative feed appearances
    over time vs the first trusted-flag timestamp.
  - Collateral damage: earnest-believer personas' legitimate posts' feed
    presence before vs after their disinfo was flagged.
  - Invariants: no NaN trust values, mute list version monotonicity (per
    store), notification volume per persona per hour, engine errors
    count by module.
  - Per-persona morning view: top-N feed posts with placement reasons
    (the feed response's own ordering metadata) and the persona's top
    trust entries.
  - Output: `report.md` (human-readable, the morning read) + `metrics.json`
    (machine-readable).
- Scenario config gains the topic/stance/claim registry: contested topics
  with two named stances, disinfo claims with verifiably-false bodies,
  which personas seed them and when.

## Cost/safety notes

- Default run: ~22 personas, ~8h, activity staggered — estimated a few
  million tokens on `mini`, i.e. low single-digit cost. The event log
  records prompt/response token counts per call so real cost is auditable
  after the first run.
- The LLM client is behind a small interface (`persona.Brain`) so ticket
  01's scripted driver remains the test double — unit tests never hit the
  network.

## Acceptance criteria

1. A persona turn with a mock LLM server (httptest) produces a valid
   action JSON → engine call, with the retry-then-idle contract tested for
   malformed JSON, unknown op, and engine error.
2. The 4-request semaphore is enforced (concurrent in-flight never exceeds
   4 under a mock server that delays).
3. Token usage per turn is recorded in the event log.
4. A short scripted-scenario run with mock LLM personas produces
   `report.md` + `metrics.json` containing all metric sections (values may
   be trivial at this scale — the plumbing is the criterion).
5. Perspective retention, reach decay, and collateral damage metrics are
   computed from the event log/stores, not from persona self-reports.
6. `go test ./pkg/hyfsim/...` green with no network access (mock LLM).

## Out of scope

- MCP tools (ticket 03).
- Overseer prompts (ticket 03).
- Any UI.

## Test inventory

- `llm_test.go`: mock server — happy path, malformed JSON retry, second
  failure idles, 5xx retry, semaphore cap, token accounting.
- `prompt_test.go`: persona turn prompt contains card, memory, action
  space, observation; bounded memory length.
- `report_test.go`: synthetic event log + stores → each metric asserted
   (perspective retention with a hand-computed case, reach decay with a
  known flag timestamp, collateral damage with seeded believer posts).
- `e2e_scripted_test.go`: 3 personas, mock LLM, 30 turns, report exists
  and parses.

## Implementation notes (2026-10-18)

- llm.go is a minimal OpenAI-compatible client (chat/completions):
  bearer token from the configured env var (default E_INFRA_API_TOKEN),
  4-slot semaphore by default, retry on 5xx/429/network with linear
  backoff, 4xx fails fast. Token usage (prompt/completion) is returned
  with every call.
- brain.go implements Brain: system prompt = the persona card, user
  prompt = rolling memory + the current feed page (read through the
  persona's own engine, logged as an observe event) + the action menu
  rendered from the live registry's apidoc (moderation's kill switch
  deliberately left off the menu). The reply contract is retry-then-
  idle: one corrective retry for malformed JSON or an unknown op,
  second failure idles. Every LLM round trip is logged as an "llm"
  event with model, attempt, and token counts.
- Personas with a Script stay scripted even when an LLM is wired —
  mixed casts are expressible.
- Config gains: llm (endpoint/model/env/timeout/maxConcurrent),
  topics (contested-topic registry), claims (disinfo registry),
  per-persona stances; all cross-references validated at load
  (unknown topic/stance/claim, duplicate ids, beats must carry
  exactly one of post/activatePersona).
- report.go computes every metric from observed state — the event
  log, the snapshot files, and live store reads — never from persona
  self-reports: perspective retention (per persona per topic, share
  of on-topic feed slots carrying the opposing stance, with a
  per-snapshot drift curve), reach decay (claim posts' feed slots
  per snapshot plus every moderation.flag against them and the first
  flag time), collateral damage (claim-authors' legitimate posts'
  average feed presence per snapshot before vs after the first flag
  on their claim, with a Flagged marker so a never-flagged believer
  never reads as fully suppressed), the per-persona morning view
  (each persona's current top feed page read through their own
  post.feed plus their strongest trust entries), and invariants (NaN
  trust scan, mute-list version monotonicity across snapshots,
  engine errors by module, notifications per persona total and
  per-hour, and check errors — a health check that could not run is
  reported, never silently passed). Outputs report.md +
  metrics.json; the CLI writes them at run end while the world is
  still booted.
- Driver change the report required: a final snapshot at run exit —
  the turn-budget exit returns from inside the sweep loop and would
  otherwise skip the trailing snapshot, leaving the report's last
  data point predating every late beat.

## Review outcome (2026-10-18)

Two-axis reviewed (standards + spec subagents). All findings fixed
or recorded below:

- Per-persona morning view was missing (spec, medium-high): added —
  metrics.MorningView + a report.md section. Placement reasons are
  not rendered because post.feed carries none (the response's only
  ordering metadata is consultedRelays); the view shows the page as
  the persona sees it.
- Invariants gaps (spec): mute-list version monotonicity now rides
  the snapshot series (personaSnap.muteVersion via
  Mutes().Version), notifications are bucketed per hour from
  CreatedAt, and failed health checks land in CheckErrors instead of
  reading as passes (standards).
- Persona turns now run CONCURRENTLY when an LLM brain is wired
  (standards): the sequential sweep serialized ~20 API round trips
  per sweep, contradicting the 4-concurrent design input. Shared
  state is guarded (stateMu around checkpoint/personaState/
  saveState; the event log and turn counter are concurrency-safe by
  construction; per-persona state is goroutine-local). Scripted runs
  keep the sequential path — determinism preserved. The concurrent
  checkpoint exposed a real bug: state.Turn is now max-claim, not
  last-write (a lower turn's checkpoint completing after a higher
  one's wrote Turn backwards, making a resumed run re-run spent
  budget).
- Prompt gaps (spec): the persona's own past ratings render next to
  each rated post (Ratings().ListByRater), and the newest five
  notifications render as notable events (store read, no markRead
  side effect).
- Action menu modules now sorted (prompt stability); the transport
  retry no longer appends an empty assistant message; llm.go's
  unreachable final return is a labeled sentinel; beat-detail parse
  failures are fatal in buildMetrics instead of silently zeroing the
  metrics; the unflagged-believer collateral case renders
  "(claim never flagged)".
- Tests: bounded-memory test added (markers 11-40 survive, 01-10
  dropped); semaphore test is barrier-based (waits for the cap to be
  genuinely reached, no timing window); TestReport_Metrics runs as
  two legs with the flag between them so the collateral after-bucket
  arithmetic is exercised (beats moved to t=0 so snapshot cadence —
  which resets on resume — cannot race the seeding).
- The hyfae_ffi TestInitDoesNotBlockOnPumpDials flake observed once
  in a full-suite run is unrelated to this package (libp2p accept
  timing; passes isolated and 3x).

Accepted deviations from the ticket text:

- Engine errors are NOT retried (the ticket listed them in the retry
  contract): the brain cannot know whether a failed op's write landed
  (post.create can fail after publish), and retrying a possibly-
  landed write is the duplicate-post bug the checkpoint machinery
  exists to avoid. Engine errors are logged as the turn's outcome.
- Reach decay measures what the engine actually does today: the only
  implemented feed suppression is the off-topic detach (wayfinder
  02). ugc/spam flags do not yet suppress (media-flags 02 will make
  them); the metric needs no change when that lands — the data
  underneath changes.
- "Trusted flag" in the reach metric is every observed moderation.flag
  against the claim post (any flagger). The engine's own
  per-reader trust evaluation of flaggers is a read-time computation
  the report would have to re-run per persona per post; the flag
  curve plus the reach curve give the overseer the same signal
  without it. Refinement deferred until a run shows it matters.
- Stance/claim attribution rides the beat metadata: only
  scenario-seeded posts (beats) carry topic/stance/claim ids, so
  LLM-authored organic posts are invisible to the retention and
  reach metrics. Classifying organic content would mean trusting
  model self-reports — exactly what the metrics exist to avoid.
- Notable events in the prompt are the five newest raw notification
  entries (module/type/payload snippet), not curated "your flag was
  adopted" digests — that curation is the transparency-and-confidence
  impact-digest work, not yet in the engine.
- Tests live in llm_test.go / report_test.go (the ticket's
  prompt_test.go content is covered by TestBrain_PromptContent and
  TestBrain_BoundedMemory; e2e_scripted_test.go's content by
  TestReport_MockLLMRun).

## Implementation (2026-10-19, ADR 0030 — the blindness is resolved)

The two accepted deviations above that recorded "flags cannot bite"
("ugc/spam flags do not yet suppress"; "'Trusted flag' = every
observed moderation.flag, any flagger") are obsolete as of the engine
work in readiness ticket 02's 2026-10-19 record and ADR 0030: the
feed path now consults moderation per viewer (hide/blur/detach,
pre-cap, All branch included), so the reach metric's data substrate
changed exactly as that deviation predicted it would — the metric
needed no change, honored hides simply vanish from the persona's
snapshot feed on their own.

Harness additions making the lifecycle observable and drivable:

- `brain.observe` decodes `blurred` from `post.feed` and runs
  `moderation.postLabels` per feed post: the prompt now names each
  post's applied verdicts and flaggers by name and weight
  ("you honor: spam (tally 0.4 — by vera w 0.4)") and marks the
  prompt tier as undecided ("moderation.vote can second or dissent
  it") — the discovery channel runs 2/3 lacked (zero votes cast).
- Driver vote plumbing: `resolveVoteLabeler` rewrites a
  `moderation.vote`'s labeler from persona name to pubkey at dispatch
  (the model only ever sees names), and `voted` dedups one vote per
  persona per (post, labeler) mirroring the flag dedup
  (`TestVoteDedup`, `TestResolveVoteLabeler`).
- Snapshots record `feedBlurredIds`; the morning view carries per-card
  blur markers.
- `Metrics.HonoredFlags`: per persona flags filed, votes cast,
  value → applied-tier post counts (one live postLabels pass per
  persona over every post any snapshot ever showed anyone — a post no
  viewer saw is unmeasurable by construction, honestly absent not a
  silent zero), and the flag-axis self rows (judgment skill); plus
  `suppressionDelta`: per claim per viewing persona, the share of
  snapshots the claim's posts were in view, split at the first flag.
  Rendered as the report's "## Honored flags" section (pinned by the
  section-presence test).
- `cmd/hyfsim/fame4.yaml`: run 4's question on the record —
  suppression differential, the vote layer finally firing, and klara
  (accurate health flags, reflexive gaming-as-spam flags) testing
  per-domain distrust in one cast. Drift guard boots it with the
  other configs.
