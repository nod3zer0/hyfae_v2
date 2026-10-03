# 02: Trust-weighted flagging and the vote tally — moderation's missing middle tier

Type: grilling
Status: open

## Question

Absorbs next-horizon issue 04 (trust-weighted flagging) — re-charted
here because the readiness check made it ship-blocking.

Today a single trusted flagger (trust ≥ 0.1, the flagThreshold in
moderation.go) applies a label that renders as a badge on the post
card. There is no vote accumulation and no "needs more votes" tier:
moderation either fires on one trusted flag or stays invisible, so for a
test group it over-fires (one flag = labeled) and under-fires (strangers
never accumulate into anything).

Decide the way forward. The absorbed ticket carried drafted
recommendations that were never confirmed — they are input, not
decisions:

- **Tally rule**: trusted flaggers apply by default; stranger flags
  surface as votes that change ordering, never visibility. What is the
  stranger-vote threshold for the middle tier, and what does the middle
  tier *do* (badge variant? count shown? demotion in feed rank)?
- **Per-namespace effects** (from the absorbed draft): spam →
  hidden-behind-reveal; NSFW → blurred; off-topic → demote-in-rank
  only. Confirm or redesign — note the read-modification UI for
  hidden/blur does not exist yet (badges only).
- **Undo semantics**: does ignoring a friend's flag write a negative
  signal event, or stay client-local? (Draft: recorded both ways —
  client-local immediately, plus a first-class negative-flag signal
  event as evidence about the flagger's judgment.)
- **Shared label code**: three hand-rolled kind:1985 constructions exist
  (wiki endorse/debunk, twitter tag-repair, moderation). Extract a
  `pkg/v3/labels` package? Widen the label table's target with a
  target-kind column in the same migration?
- **The `appreciation` namespace**: exists in the CHECK constraint with
  zero writers and zero readers. Keep and wire, or remove (ratings are
  the positive signal, labels the negative)?

Boundary (common-vision, settled): no admin moderation, no
network-wide removal, filter-only WoT flags — the design lives inside
these walls.

Ship-blocking by the settled triage.

## Comments
