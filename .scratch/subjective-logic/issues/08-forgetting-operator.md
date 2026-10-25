# 08 - Forgetting: continuous decay of r and w

Type: task
Status: open
Blocked by: 02

## The change

With evidence counts as the stored quantity, the forgetting operator
is one multiplication (map.md decision 9): stored (r, w) age toward
u=1 — "trust decays when a relationship goes quiet" — with the
book's decay shape (ticket 01's λ, stated as a half-life,
provisionally ~180 days).

## The mechanism (exact, not hand-wavy)

Stored aggregates carry a `materializedAt` timestamp. At **read**
(or just-before-write) time:

    age = now − materializedAt
    r_eff = r · λ^(age/halfLife),  w_eff = w · λ^(age/halfLife)

This is *exactly* Σ rows·λ^(now − t_row) for any accrual history,
provided the accrual discipline holds: every write first decays the
stored aggregate to `now`, then adds the new mass, and stamps
`materializedAt = now`. Prove that equivalence in a unit test (two
row histories, lazy-read vs row-by-row recompute, equal to epsilon)
— it is the whole reason the mechanism is cheap. No re-scans, no
background sweeper, no window table.

Accrual sites to bring under the discipline: compass ratings
(`post_rating`-derived accumulation), implicit endorsement ingest
(ticket 06's path), flag-axis vote accrual and flag tallies (ticket
05's path), and the `fn:` expertise axes. All axes uniformly — the
same argument ticket 02 made for representation applies to decay.

## What it fixes

Evidence from arbitrarily old windows keeps moving present verdicts
with zero weight for recency — the class of finding the fame6
overnight runs exposed (`.scratch/report-honored-flags/spec.md`,
ADR 0033's context: old state holding the feed and honors still).
The audit named it "claims persist across windows"; the acceptance
test below pins the decay directly rather than resting on that
characterization.

## Acceptance

- Equivalence test (lazy decay ≡ per-row decay) green.
- Hand-computed: a relationship idle for one half-life has u
  back up exactly as far as λ says; after two half-lives a
  one-rating history is indistinguishable-from-thin again (u past
  ticket 02's Known()-threshold — the two tickets' parameters must
  compose without contradiction; pin the interaction as a test).
- Decay applied at every accrual site: an ancient flag tally
  contributes its decayed mass to a tier read (fixture from ticket
  05's corpus, re-run with a clock jump).
- hyfsim overnight: a time-skipped run shows trust relaxing toward
  neutral for idle pairs (check whether the fame harnesses already
  inject a clock for read-state expiry; if not, the decay reads
  should take an injectable now — same seam the expiry tests use,
  whatever it turns out to be).
