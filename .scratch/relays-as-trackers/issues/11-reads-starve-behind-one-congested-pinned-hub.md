# 11: Cold-start reads starve behind ONE congested pinned hub

Status: open — filed from a live wasm session's `net.state` copy
(2026-11-01 23:20 +01:00, pasted by the user); diagnosis below is
reading-from-state, fix direction is design, not yet code.
Blocked by: none; stands as ticket 03's (relay usefulness) and ticket
08's (the snapshot this data came from) runtime echo.

## Evidence

One snapshot, verbatim readings that matter:

- Six relays connected+alive (`offchain`, `nos.lol`, `damus`,
  `relay.nostr.net`, `relay.primal.net` at usefulness 0.0, latency
  31-188 ms, 1 subscription each) — and `wss://nrl.ceskar.xyz`
  (pinned, usefulness 7.98, **latencyMs 10001, congested: true**,
  4 subscriptions).
- pending: `wantedIds 0`, `inFlightFetches 3`, `referralHints 0`.
- The session's diagnostics bundle the same window shows the cost:
  `post.feed` timed out at exactly 4000 ms twice; `profile.get`,
  `follow.list`, `notification.list`, `dm.conversations`,
  `friendship.list` all "no response within 4s" (4-7.3 s elapsed) —
  the user-visible "app feels dead on cold start" while five
  perfectly healthy relays sit under-used.

## Reading

The fabric behaved TO SPEC and the user still starved:

- Ticket 03's zero-usefulness reading is "no evidence", never "bad
  relay" — correct, and the panel's own copy says so.
- But the reader-side thirst walk placed 4 subscriptions on the one
  hub it had any evidence for (the pinned own-list hub) and exactly 1
  boot sub on each bootstrap relay. A cold node therefore reads its
  whole feed through the one slow hub, and 10001 ms at the latency cap
  + congested means the engine was already being told "this hop is
  your bottleneck".
- inFlightFetches: 3 stuck behind that hub matches the three-ish
  timeouts per window: ops queue behind a relay that takes 10 s to
  breathe.
- Indexing looks healthy (975 rows / 257 holders) so the discovery
  half of the loop runs; only the READ placement starves.

## Questions the fix has to answer (design, not yet decided)

1. Should the plan cap concurrent subscriptions per relay by
   congestion state (spread 4 subs across the other five when the
   leader is congested), i.e. is "congested" an INPUT to plan
   fan-out, not just a display word on the panel?
2. Or is the honest answer that this is the have-answer budget's
   empty-delta cost: the congestion is the engine's own want storm
   pointing at itself, and the fix is pacing, not placement?
3. And the measurement the answer MUST cite: per-relay answer latency
   distribution over a window (the snapshot's per-relay latencyMs is
   a snapshot, not a spread — is a time-decayed spread worth its
   wire weight?).

Record the snap-and-bundle pairing as the template for future reports:
the diagnostics copy + net.state copy TOGETHER answered "why is the
app dead" without a debugger, which is exactly what ticket 08's
acceptance promised.

## Update (ticket 20, 2026-11-04)

Ticket 20 built the consumer-side half: a listener that cancels and
re-subscribes a read subscription once re-planning its own filter stops
including a congested relay, reusing the existing congestion signal and
watermark machinery, with tests proving the mechanism against a real
exclusion scenario.

**This question's Q1 is still open, and that's the reason the fix isn't
fully effective yet**: ticket 20's own investigation confirmed "congested"
is NOT currently an input to plan fan-out/membership anywhere —
`rankEndpoints`, `selectByCoverageLocked`, and `RelaysByTagActivity` all
leave congestion out of candidate SELECTION, only applying it to final sort
order, and `Subscribe` fans out to every endpoint a plan returns regardless
of order. So today, re-planning after congestion will usually return the
same relay set the subscription already has — ticket 20's redirect
correctly declines to act in that case (per its own "don't tear down if
nothing better exists" rule), which is safe but means the starvation this
ticket reports won't resolve until Q1 is answered "yes": a relay the
congestion detector has confirmed slow needs to be excluded from selection
(a hard rule, mirroring the already-existing `IsUserDisabled` exclusion),
not merely down-ranked. That's the recommended follow-up ticket ticket 20's
own Comments section names — filed as ticket 22
(`22-congested-relays-excluded-not-downranked.md`). This ticket stays open
until 22 lands and the fan-out concentration this ticket evidenced is
confirmed gone in a fresh `net.state` snapshot.
