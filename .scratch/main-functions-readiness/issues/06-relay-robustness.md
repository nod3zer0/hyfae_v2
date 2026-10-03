# 06: Relay robustness — self-healing on relay loss and thread-scoped convergence

Type: grilling
Status: open

## Question

Absorbed from next-horizon issue 03 (relay-robustness track) —
re-charted here because relay churn is the standing pain behind every
live-test report on this relay-restricted host.

The vision names two asks (thread-scoped convergence, self-healing on
relay loss) and one explicit unresolved design question (loss
detection). Fact review from the absorbed ticket: the nearest existing
triggers are Healer's per-minute latency probes, Convergence's
5-minute re-timer, and silent subscription-goroutine exits — none is a
*data-loss* detector; and the wantlist protocol is push-of-wants, with
no periodic re-broadcast beyond the DeliveryQueue's retry ladder.

Decide the way forward. The absorbed ticket's drafted (never
confirmed) recommendation is input:

- **Loss detection**: per-relay canary (periodically re-request one of
  my own recently-published-to-R events; M consecutive absences =
  treat R as wiped for me, re-run convergence for affected scopes,
  reseed via wantlist push) vs. heuristic EOSE-comparison (ambiguous
  with relay pruning policies) vs. social signal (friends gossip
  "relay R went empty for set S" — subsumes a trust question that
  belongs to the functional-expertise axis, ticket 05). Draft
  threshold: 3 consecutive misses at 5-minute probes; a single hit
  resets.
- **Self-healing semantics**: what reseeding means once loss is
  detected (wantlist re-push? convergence re-run for which scopes?),
  and how healing interacts with the now-async replanNetPump design
  (ticket 06 of cold-tag-and-discovery-scroll — the pump lifecycle is
  generation-guarded; healing must not fight it).
- **Thread-scoped convergence**: relay roles today are
  inbox/outbox/general/topic — no `thread` role. Does a thread
  subscription get its own relay-role scoping, or ride the topic role?

## Comments
