# 02: Verdict-core page load — prefs/cw/suppressions per page

Type: task
Status: implemented (backend: `feedVerdicts` takes prefs + cw selection as
parameters; `FeedEffectsBatch` loads them once per page; the per-note
`FeedEffects` keeps its per-post loads; a lost `FeedEffectsBatch` from a
ticket-02 refactor cut was restored with the page-level load folded in).
Tests: the verdict fixtures (effect preferences, show-anyway, suppression
+ shelf suites) stay green.

`feedVerdicts` reads effect prefs, the cw selection, and the post's
suppressions per post per feed read (three small queries per post in the
batched path). `FeedEffectsBatch` should load prefs + cw selection once
per page and pass them into `feedVerdicts` (suppressions stay per-post,
keyed by post); the per-note `FeedEffects` keeps its own loads. The two
paths must stay verdict-identical — `feedVerdicts` is their shared core.

## Verification

- The existing verdict fixtures (`EffectPreferencesRetuneVerdicts`,
  `AppliedHideLogAndShowAnyway`, suppression + shelf suites) stay green.
- A batch-vs-per-note equality check on a fixture.
