# 07: Ingest bursts — batched embeds with an input cap

Type: task
Status: open

`embedNote` runs per note in the subscription loop (post.go:3719) —
tokenizing an ingest burst serially. Catch-up embeds route through the
batched worker path when >=10 notes queue; the per-note input is capped
at 8 KB; live creates keep the inline embed (latency matters there).

## Verification

- An ingest burst of N notes produces ceil(N/batch) worker calls, not N
  inline embeds; live create latency unchanged; the embedding fixtures
  stay green.
