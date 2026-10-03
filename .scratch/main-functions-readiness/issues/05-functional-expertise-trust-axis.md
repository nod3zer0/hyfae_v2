# 05: Functional-expertise trust axis — moderation skill and contribution behavior as a third trust direction

Type: grilling
Status: open

## Question

NOTE (ticket 02's resolution, 2026-09-29): the moderation-expertise
half of this ticket's substance — agree/disagree votes accruing a
flagger's trust-for-flagging and trust-in-flagged-tags — was resolved
BY ticket 02 and lands with its implementation. What remains for THIS
ticket is the general schema around that accrual: seed/leech
contribution behavior, combination rules with per-tag quality trust,
anti-gaming, and visibility.

The user's charting-time note, verbatim: "we should add for these
things separate expertise as moderation is transferable skill. Then when
deciding if and who to trust it gets added to per tag expertise. I
would see it as third direction for functional expertise (like things
people do) there could also be hidden seed leech ratio...."

Today trust is strictly two-axis per-tag (agreement signed ∈ [-1,1],
quality unsigned ∈ [0,1], trust derived from quality only) — nothing in
code or prior specs treats *what a node does* as trust evidence. This
ticket designs the functional-expertise axis as one frame:

- **Moderation expertise**: a transferable skill — someone whose flags
  consistently match outcomes (confirmed by later consensus or by
  trusted peers' agreement) accrues moderation expertise that feeds
  their per-tag flag weight, and possibly leaks across tags (unlike
  quality trust, which is strictly per-tag — is transferability the
  axis's defining difference, and how much leaks?).
- **Contribution behavior**: seed/leech ratio, serving stats,
  uptime — trust derived from what a node *does* for the network. The
  `p2p_ledger` table exists with zero writers; contribution visibility
  is a degraded verdict today. Does the axis consume ledger data, and
  does the axis design unlock the ledger's writers?
- **Schema**: the user notes "wot can already have easily multiple
  instances" — decide the storage shape (a third per-tag axis
  alongside agreement/quality? a separate expertise table keyed by
  (rater, subject, domain)?), how the axis combines with per-tag
  quality trust where they co-apply (flag tally weight, feed rank), and
  whether contribution behavior is gated (a node can game seeding
  cheaply — is there an anti-gaming rule worth deciding now?).
- **Hidden or visible**: "hidden seed leech ratio" — is contribution
  scoring surfaced to the user (contribution visibility screens) or
  only consumed by ranking? Rides with the degraded
  contribution-visibility verdict.

Blocked by ticket 02 (trust-weighted flagging and the vote tally): the
expertise axis's most immediate consumer is the flag tally's weights,
and designing the axis against an unsettled tally rule is designing
against fog. One ticket covers both moderation expertise and
contribution behavior — same schema question, and splitting after the
schema resolves is cheap.

Not ship-blocking for test users (no test user hits a wall because
moderation trust conflates quality-trust with moderation-trust) — but
in the destination by the user's explicit call, because it reshapes
the trust schema and gets harder to add later.

## Comments
