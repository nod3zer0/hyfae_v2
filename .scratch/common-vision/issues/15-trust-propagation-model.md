# How trust propagates

Type: grilling
Status: open
Blocked by: 14

## Question

Split out of [The WoT model](02-wot-model.md), which settled everything except this.

The intended model: exchange trust tables with **direct friends only**; because each friend's table already reflects their own friends' views, trust spreads transitively over repeated rounds and "naturally converges". This is *epidemic* propagation, not the fixed 2-hop formula v3 implements.

Decide:

- **What is on the wire** — your own opinions, or your computed aggregate? This is the loop-versus-anonymity trade-off; anonymity was named as a deliberate goal, and own-opinions-only is the only structurally loop-free option.
- **Whether convergence is guaranteed**, and by what mechanism: normalization, damping, leave-one-out aggregation, or provenance tracking.
- **How far trust reaches** — the user was explicitly unsure about limiting to one hop. Epidemic exchange reaches arbitrarily far over time; is that wanted, or should reach be bounded?
- **How often exchange happens**, and what triggers it.
- **Storage shape**: v3 has `wot_self(tag, target_id, score)` and `wot_peers(tag, sender_id, target_id, score)`. With two engine instances (agreement and quality), does that become two table pairs, or one pair with an axis discriminator? Whatever the algorithm needs to persist decides this.
- **Sybil resistance**: what stops a ring of fake accounts mutually inflating trust — a risk that grows sharply once trust is load-bearing (see `docs/swot-analysis.md` risk #4).

Outcome completes the WoT design and, with it, ADR 0016.
