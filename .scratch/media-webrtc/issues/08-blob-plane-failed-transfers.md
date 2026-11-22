# 08: Media WebRTC blob plane — failed transfers, misclassified phase, inflated serve accounting

Type: task
Status: open

## Report (2026-11-22, live two-node PC↔Android log)

Signaling completes in ~1 s (who-has → have → answer → ~10 ice each
way), then 23 s of silence, `webrtc tier failed phase=transfer
err="context deadline exceeded"`. Diag panel: 5 failed sessions booked
at full blob size (~309 KiB served) for a 63 KB image whose transfers
died after ~1 chunk.

## BUG 1 (high, diagnostics): ICE failures classified as `phase=transfer`

`swarm.go` `openPeer`'s answer wait and data-channel-open wait return
the bare `ctx.Err()`; `fetchSwarm`'s terminal `ctx.Err()` ditto —
`FailurePhase` buckets the bare string into "transfer". The hang was
`route.opened` never firing (data channel never established) — phase
should be `ice`. Fix: wrap both waits (`mapCtx(ctx, "waiting for data
channel")` style, cf. `fetch.go:347`) and the terminal `ctx.Err()`.
Extend `pkg/hyfsim/webrtc_test.go:452-459` phase assertions.

## BUG 2 (high, ledger): chunk-dialect serve books whole-blob bytes on first chunk

`manager.go` `recordServed` fires once per session with
`ss.claim.size` (whole blob) — but the participation ledger's invariant
is "amounts are what actually moved" (`participation.go:17-19`). 5
failed sessions × 63 KB booked, ≤16 KiB moved. Fix: participation rows
per delivered chunk (`matched.Size`); keep the once-per-session
contribution credit row (ticket 09, intentional). Extend
`serve_recorder_test.go` + `participation_test.go`.

## BUG 3 (high, availability): connect barrier — one dead route blocks healthy routes for FetchCap

`fetchSwarm`: `connected.Wait()` before dispatch; `openPeer` escapes
only on fetch-wide ctx. One claimant whose ICE never completes pins the
barrier. Fix: per-route connect budget with a short grace window
(preserve "a fast first route must not finish a short file while a
second route is still in SDP"). Acceptance: harness where the second
route answers `have` but never opens; first route completes.

## BUG 4 (medium): route dies permanently on first chunk error

`serveSwarmRequests`: any error → `tasks.retry(i)` then `return` — the
goroutine never takes another task. Server continues on data-level
misses (ERR + continue) while the fetcher kills its route. Fix: bounded
same-route retry for transient errors; abandon after N consecutive
failures or hard errors. Acceptance: server ERRs one chunk then serves
it on re-request → fetch completes.

## BUG 5 (medium): no response correlation in `requestChunk`

Returns the next frame from `route.frames` — a stale CHUNK (late reply
to a timed-out earlier request) mismatches `fr.Piece == piece` and
kills the route. Fix: correlate by piece index (CHUNK carries `Piece`),
drain-with-skip, dedupe late chunks before writing.

## BUG 6 (medium, decision-gated): repeated failing directions retried at full cost

Media ladder retries the webrtc tier every ~40 s against a peer whose
direction never opens (symmetric-NAT shape). Fix (optional): short-lived
negative cache per (self, peer) — skip webrtc for that peer for minutes,
straight to HTTP. Also noted: `hasURL=false hasFallback=false` — with no
TURN and no HTTP source the blob was simply unreachable (environment).

## Improvements (non-blocking)

- Log volume: demote one of each ICE log pair (2 in + 2 out per
  candidate, ~40 lines/round).
- Candidate batching: one `ice` event per candidate → batch per short
  window (~10× fewer relay events). Wire-shape change; coordinate with
  the NIP doc.
- No inbound event-ID dedupe (benign today: winner-check + buffered
  tryPush; each duplicate costs decrypt+parse).

## Ruled out

- Dispatch/Ingest races: single-guarded state machine, duplicate `have`s
  drained (`fetch.go:243-247`), winner before choose.
- Interleaved `end` for a stale handle: Ingest drops it, harmless.
- 11 consecutive `ice` lines: distinct candidates (stable gather
  footprint); do not "fix" dedupe blindly.

## Suggested fix order

1 → 2 → 4+5 → 3 → 6/improvements.
