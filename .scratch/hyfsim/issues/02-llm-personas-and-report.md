# 02 — LLM personas via CERIT + the morning report

Status: open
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
