# 12: Doc drift — TURN and ladder texts move with 07

Type: task

Status: done 2026-11-13

Blocked by: 07

Origin: grilling session 2026-11-12 (issue 08, doc-drift findings);
ticket 07 is `07-webrtc-first-and-parallel-blossom-upload.md`
(design decided, implementation open).

## Problem

Issue 07 decided TURN as the WebRTC fallback, reversing ADR 0038's
no-TURN posture — but the docs still describe the old posture, and
issue 08's recommendation 6 was evaluated against that stale text
before the drift was noticed. The ladder also changed (local → WebRTC
→ Yggdrasil → HTTP) while the NIP still calls WebRTC "the ladder's
third rung".

## What to update (all in the same change as 07's implementation)

1. `docs/nips/webrtc-signaling.md`:
   - "no TURN — pairs that need a relay fall back to HTTP" and the
     fetcher's step 4 ("**no TURN**") → 07's TURN fallback.
   - "no TURN field, code path, or plan exists — the HTTP/Blossom
     tier is the fallback" and "rejects TURN URLs by construction"
     (implementation-mapping section) → whatever 07 introduces.
   - "`media.WebRTCSource` is the ladder's third rung (local →
     bitswap → webrtc → http)" → the reordered ladder.
2. `docs/adr/0038-relay-signaled-webrtc-media.md`: amendment line —
   07's TURN decision supersedes the no-TURN posture, dated.
3. `pkg/rtc` config (`withDefaults` TURN-URL filtering): reconcile
   with 07's TURN config surface; the js build's rejection of TURN
   URLs needs its own explicit statement of what it does under 07.
4. ADR 0051's "relays carry events, WebRTC carries media bytes" is
   untouched by 07 — TURN carries media bytes, not events; do not
   reopen it.

## Acceptance

1. `grep -i turn docs/nips/webrtc-signaling.md docs/adr/0038*` shows
   no sentence contradicting 07's decision.
2. The NIP's ladder text names the same order the code walks.
3. This ticket lands in the same jj change as 07's implementation,
   not before it.

## Done (2026-11-13)

Landed with ticket 07's implementation, per this ticket's own
acceptance 3: `webrtc-signaling.md`'s fetcher step 4 and the
implementation-mapping section now state the TURN fallback and the
reordered ladder (local → webrtc → bitswap/ygg → http), and ADR 0038
carries a dated Amendment naming both superseded positions and why.
`grep -i turn` over the NIP shows no sentence contradicting 07's
decision.
