# 07: Ingest bursts — batched embeds with an input cap

Type: task
Status: implemented (backend: `embedNote` (the subscription loop's entry)
gains the burst guard — a 1-minute window counting inline embeds; past
`embedBurstThreshold` (10) ingest embeds defer to the backfill worker,
which drains unembedded notes on its own cadence; the input is capped at
`embedInputCap` (8 KB) before tokenizing; the create path embeds through
`embedNoteLive` unconditionally (latency-bearing). Tests: the in-package
burst fixture proves the cap (a 64 KB note embeds exactly its first
8 KB), the deferral (the 11th ingest embed in a window is absent, the
10th stored) and the live bypass; suggest suites green.

`embedNote` runs per note in the subscription loop (post.go:3719) —
tokenizing an ingest burst serially. Catch-up embeds route through the
batched worker path when >=10 notes queue; the per-note input is capped
at 8 KB; live creates keep the inline embed (latency matters there).

## Verification

- An ingest burst of N notes produces ceil(N/batch) worker calls, not N
  inline embeds; live create latency unchanged; the embedding fixtures
  stay green.
