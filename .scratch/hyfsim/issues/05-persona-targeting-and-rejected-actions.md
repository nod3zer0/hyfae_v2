# 05 — Persona targeting and rejected-action cleanup

Status: in-progress
Type: task
Blocked by: 02

## Problem

The 2026-11-11 overnight runs produced **48 rejected model-authored actions**
(10 baseline, 38 relay). These were not crashes, API failures, or driver
timeouts. The backend rejected invalid actions:

- `community: no attached article (…) on post …`
- `community: look up post …: not found`
- `post: postId, authorPubkey, dTag, and revisionId are all required`
- `moderation: no current "arch" label by that labeler on this post`
- `moderation: "spam" is a community verdict, not an own-content warning`

The model selected a post, attachment, revision or label that was not actually
available in the evidence presented to it, or emitted an incomplete request
for an operation that requires all target fields. The harness correctly
retried or idled rather than crashing, but those turns do not advance the
social experiment.

Evidence and representative event sequences:
`../overnight-results-2026-11-11.md` and
`../../backend/runs/overnight-llm-baseline-20261111-continuous/events.jsonl`
(sequence 7994, 8955, 10582, 10595). The relay events are in
`../../backend/runs/overnight-llm-relay-20261111-continuous/events.jsonl`.

## Goal

Make the model act on targets that actually exist in its observation, while
keeping the backend's validation honest. This is not a request to accept
nonexistent posts, labels or revisions, and it must not add another silent
coercion that invents a plausible-looking target.

## Change

- The persona turn prompt and action-space rendering must provide the exact
  identifiers needed by each action: post id, author, `dTag`, revision id and
  label state where the operation requires them.
- `post.attachContext` must be given a current, concrete revision target
  rather than allowing an incomplete `postId + authorPubkey + dTag` action to
  reach the engine.
- Target references observed from a feed/thread/wiki view must be preserved
  exactly through memory and request construction; no fabricated or stale
  target id should survive into the dispatched request.
- The one retry-with-error path must surface the exact backend reason to the
  persona and log the failed attempt. A second failure still idles.
- Where a backend request contract differs from what the prompt schema
  advertises, fix the advertised schema; do not flatten the backend contract
  to match a bad prompt.
- Invalid actions remain visible in the event log and report; no
  `coerce-request` or dedup marker may hide a targeting failure.

## Acceptance criteria

1. Deterministic tests with a mock LLM reproduce each failed class from the
   overnight trace: voting for an attachment not on the post, attaching
   context without a required target field, voting on a label the viewer does
   not currently hold, and using a nonexistent post id.
2. Each test asserts the engine returns the real error, the harness records
   the failed attempt, and the retry prompt includes that exact error.
3. A happy-path test proves an action constructed from an observed
   feed/thread/wiki entry carries the exact post, author, revision and label
   target without coercion.
4. No new harness intervention silently invents an id or accepts an
   invalid target.
5. A subsequent bounded real-LLM run with the same scenario reports a
   reduction in these four rejection classes without reducing the total
   number of genuine model-driven actions by hiding errors.

## Out of scope

- Forcing all model turns to succeed.
- Changes to moderation or feed semantics based on this defect.
- The public-internet relay tier.

## Progress 2026-11-21

- The retry-with-error path landed: `LLMBrain.RetryDecide` renders the
  failed action and the backend's EXACT reason into a one-shot re-ask;
  the driver dispatches the correction once and idles on a second
  failure. The failed attempt is logged before the retry runs
  (`forcing_test.go` TestDriver_RetryWithError).
- The person-label inventory landed in the observation: the persona's
  held person labels render with their `labelEventId`/value/labeler —
  the votePerson targeting half.
- Open: the four deterministic failure-class tests (the mock-LLM
  reproductions of the overnight trace's classes), the
  attachContext-target tightening, and criterion 5's bounded real-LLM
  rerun — the overnight campaign run is that rerun.

## Progress 2026-11-21 (second pass)

- The beat-action path now runs the FULL model dispatch resolution
  chain (forcing.go): the first dissent leg failed because the vote's
  `labeler` placeholder never resolved outside the model path.
- The observation renders the PENDING FLAG STOCK on the feed's posts
  (postLabelsBatch -> "Pending flags you can second or dissent"),
  with the exact postId/labeler/value targets. Before this the
  observation showed only applied verdicts — the "vote when your feed
  shows an undecided flag" instruction was unactionable, and both
  overnight runs measured the result: zero model votes.
- Campaign lesson: `@by:name` resolves to the persona's LATEST post at
  fire time. A seeded cascade across time hits different posts; the
  dissent beats pin the flagged post literally.
- The seeded cascade's outcomes: 5 majority flags landed clean; 3
  bridge dissent votes published (flaggerTrust 0.33); the model's own
  vote response awaits the stock being visible in the observation.
