# 09: Relay-friendliness protocol review — fewer and smaller messages

Type: research
Status: open (findings concrete; each fix is its own wire decision)

## Question

Live ask (2026-11-22): "review our protocols and approaches to be more
relay friendly so we are not rate-limited that much (less and smaller
messages)". Context: public relays rate-limit publishes; when they do,
profiles, posts and media all load slowly.

## Findings (from the live PC↔Android log, 2026-11-22)

1. **ICE candidates: one event per candidate.** A stable gather
   footprint is ~3 STUN + host candidates ≈ 10 `ice` events per handle
   per side — ~20 relay publishes per transfer before a byte moves.
   `Signal.IceCandidate` is singular (`signal.go`). Fix: batch
   candidates per short window (100-250 ms after first gather or
   gathering-complete) into one event with a candidates array; the
   receiving side applies the array. Cuts signaling volume ~10×.
2. **Same want fanned to N relays = N relay publishes.** A who-has goes
   to all 4 shared relays; each subscriber receives it N-1 redundant
   times (now deduped at arrival — `discovery-duplicate` — but the
   bandwidth was still spent). Smaller fix: the leg publishes the want
   once and lets the relay's own fan-out reach subscribers... which only
   works if relays relay-to-relay (they don't). Realistic lever: keep
   the fan-out but shorten the want payload (the query already rides
   optionally; the authors list can be large).
3. **Retry rounds carry full re-handshakes.** A failed transfer's retry
   round uses a NEW handle → full who-has + SDP + ICE exchange again.
   Handle reuse across rounds would skip the SDP round (the capability
   set is unchanged), halving round cost.
4. **Signals are NIP-44 encrypted per recipient.** A who-has to N
   candidates is N events (the encryption is per recipient by design —
   the addresses must stay private). Volume scales with the candidate
   set; the ≤16-peer cap bounds it, but a smaller candidate cap (the
   8 best-ranked) would shrink the fan-out.
5. **Who-has re-issued at half-window** (`WhoHasWait/2` re-issue) — a
   deliberate availability lever that doubles discovery volume when no
   responder appeared; fine, but combined with 4 it multiplies.

## Ordering

Candidate batching (1) is the biggest cut and the smallest wire change
(additive array field; old peers ignore it). The candidate-cap trim (4)
and handle-reuse (3) follow. 2 and 5 are the designed availability
posture — leave unless rate-limit pressure grows.

## Non-goals

Encryption shape (per recipient is the privacy contract, ADR 0038's
custody posture); the relay-first fulfillment layer itself (ADR 0048).


## Second tier (2026-11-22 evening): candidates ride the SDP

Batching was the floor, not the ceiling: with gathering-complete
hooked (the batcher's nil-sentinel), the offer/answer SDP itself now
waits (bounded, 2 s) for the gather and carries the candidates inline
— standard SDP, wire-compatible both directions, so the COMMON
handshake emits no ice signal at all. A gather slower than the window
emits its batch as one ice signal after the SDP lands; post-SDP
candidates trickle individually.

Per-handshake event budget now: who-has (1 + 1 halfway re-ask), have,
choose, offer(+candidates), answer(+candidates), end — **6-8 events**
where yesterday's run spent ~15-20 plus a per-candidate event each.

Also verified while here: empty coordination answers (name searches
with hits=0) never publish — the fulfiller's nothing-new decline is
local-only, so the want-storm noise in the receiver's log is wire-free.
