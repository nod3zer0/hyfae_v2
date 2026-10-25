# 09 - Friends-split badge and the shared dis() statistic

Type: task
Status: open
Blocked by: 02, 03

## Two deliverables, one statistic

**The `dis()` table.** For every pair of direct friends (and self
vs each friend): mutual disagreement over co-rated posts —
`post_rating` agreement axis, the form ticket 01 picked. Refreshed
on rating ingest, materialized beside the trust graph. Below the
`n_min` co-rating floor → independence (α = 0, today's behavior;
the correction only bites where data exists). This table is the
effort's shared organ — ticket 10 consumes it unchanged.

**The per-post friend fusion.** The inputs: each friend's *stated*
agreement on the post (the only per-post testimony that exists;
`handleFriendAgreements`, `rating.go:598`, is today's complete
picture — a list to eyeball, ADR 0009). New computation: statement
→ opinion (a ∈ [−1,1] maps to b=(1+a)/2, d=(1−a)/2, one unit of
evidence), discount by the reader's trust opinion of that friend —
cross-tag composition = **mean of P over the post's tags** (the
decision-7 choice, min-of-P named as the pessimistic alternative in
the code comment) — then fuse with the **dependence discount**:
where `dis(A,B)` says A and B almost never disagree, B's mass counts
reduced (α = 1 − normalized dis, heuristic per decision 10, not the
formal consensus operator — say so in the comment).

State readout for the UI: **split** (both b and d high, u low —
real conflicting testimony), **consensus** (one side dominant),
**thin** (u high — nobody spoke). Thresholds in the one config
place, justified.

## The legs table and the prohibition (decision 11 — verbatim, this
is the ticket that defines them)

One statistic, consumers differ by legs:

- `(rater A, rater B)` → dependence discount in every fusion (this
  ticket; 05's tally via 03's fusion; 07's endorsers; 10's checks).
- `(author, rater)` → author feedback state (ticket 10).
- `(self, rater)` → display flavor only: the badge can read "your
  usual dissenter approves this".
- **`(self, ·)` never enters evidence weights.** Agreement with the
  viewer is an echo amplifier, disagreement a contrarian amplifier.
  Trust weights testimony; `dis` only counts independent voices.

## UI

Badge in the post view / compass, beside the friend-agreements list
— the list itself **stays exactly as it is** (individually
attributed real stances, trust-ordered; the badge explains itself
against it: "these friends, these stances"). ADR 0009 reasoning
goes in the handler's doc comment so a future reader doesn't
"improve" the badge into a blend. Frontend per the design doctrine
(`docs/agents/design-doctrine.md` — read before UI work); state
colors/tokens from the theme, no raw hex; the split/thin/consensus
states need copy that matches the confidence principle (thin is not
"nobody cares", it's "nobody has spoken yet" — coordinate copy with
`.scratch/transparency-and-confidence`).

Feed-row variant: NOT here — fog (map.md), rides the same read.

## Acceptance

- `dis()` unit: two friends who never disagree co-rating the same
  posts → their joint praise moves b like ~one voice (epsilon-pinned
  vs a single endorser), not like two; the same pair disagreeing on
  half the posts → counts near two.
- Fusion unit: split state reachable and distinguishable from thin
  (the two states the list currently cannot distinguish — this is
  the ticket's thesis sentence).
- ADR 0009 tests all still green (the list is untouched by
  construction — new computation beside it, not inside it).
- Badge renders in all three states + the `(self, ·)` flavor line;
  doctrine guard tests green.
