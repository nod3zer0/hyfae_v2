# 04: Relay robustness — self-healing on relay loss and thread-scoped convergence

Type: grilling
Status: absorbed

Independent of the trust/refinement stack (which is why it is not blocked
on 01): whatever the next feature track is, relay churn is the failure
mode that kills it in a demo. The vision names two asks (thread-scoped
convergence, self-healing) and one explicit unresolved design question
(loss detection). Fact review: the nearest existing triggers are Healer's
per-minute latency probes, Convergence's 5-minute re-timer, and silent
subscription-goroutine exits — none is a *data-loss* detector; and the
wantlist protocol is push-of-wants, with no periodic re-broadcast beyond
the DeliveryQueue's retry ladder.

## Round 1 (claimable now — no upstream dependency)

❓ **Q1** - **relay-loss detection: what fires self-healing**: candidates:
(a) per-relay canary — periodically re-request one of my own recently-
published-to-R events; M consecutive absences = treat R as wiped for me,
re-run convergence for affected scopes, reseed via wantlist push; (b)
heuristic EOSE-comparison — re-request known IDs and infer loss from
narrowed results (ambiguous with pruning policies); (c) social signal —
WoT-friends gossip "relay R went empty for coordinate set S" (subsumes a
trust question: whose loss reports to believe). (a) detects only my own
data's absence — but "my own events gone" is exactly the trigger for
reseeding *my* copy, and the union of everyone's canaries approximates the
relay's health.

➡️ Recommendation: **(a) canary-first**, with an explicit threshold
decision recorded in the ticket when built (propose: 3 consecutive misses
at 5-minute probes = wiped-for-me; a single hit resets). (b) is fragile
across relay implementations; (c) is genuinely interesting but waits for a
trust-from-evidence choice that belongs to the flagging track.

❓ **Q2** - **thread-scoped convergence: what anchors the set**: the
existing selector converges a user's *follow list* onto ≤4 relays; the
vision's thread mode would run set-cover over "who's currently replying
to event X" — observable only from the client's local view (a WoT-shaped
neighborhood, not the global thread). Options: (a) anchor on the thread
author's NIP-65 outbox + the relay the root post arrived from, each
participant's cover running against "which anchors do my relevant WoT
neighbors sit on"; (b) pure local-view cover with no anchor (risks
participants diverging onto disjoint sets); (c) no per-thread mode at all
— the per-user convergence plus backfill is honest enough.

➡️ Recommendation: **(a) author-anchor + local-view selection**, degrading
to the shared-past set when the author vanishes (which is the self-healing
case Q1 fires). (c) is the honest minimum if Q2/Q3's effort feels like
scope; name it as such rather than silently not building.

❓ **Q3** - **ordering vs the refinement track: does convergence wait for
the settled "thread" vocabulary**: if issue 02 lands stance-comments, "the
thread" a debate converges onto is the root post + its stance subtree —
the same root-set vocabulary, just growing faster. Convergence code
doesn't care about stance; the *trigger* (when to enter thread mode:
reply-rate above N? participant count?) is where the vocab matters.

➡️ Recommendation: **canary (Q1) can land any time — it is shape-
independent and the single highest value-per-line piece in this whole
horizon for demo resilience; thread-convergence (Q2) waits for the
refinement track's root-set shape** so the thread mode lands once rather
than being re-pointed.

## Open questions (recorded)

- Flaky-vs-wiped: a relay that answers 50% of canaries is not wiped but
  is also not healthy — does the convergence selector *demote* it rather
  than eject? Implementation detail, but the demotion vocabulary may need
  one design sentence in the ticket.
- Whether reseeding a recovered relay re-announces into topic-relay
  routing (lvp tickets 10/20) or is purely event-push.

## Answer

**Absorbed by main-functions-readiness** (2026-09-29): re-charted
(near-verbatim, drafts carried as input) as `.scratch/main-functions-readiness/issues/06-relay-robustness.md` — relay churn is the standing pain behind every live-test report, which makes it ship-blocking under the readiness frame. Resolve it there.
