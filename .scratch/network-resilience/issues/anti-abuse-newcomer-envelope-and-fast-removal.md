# anti-abuse — the newcomer envelope and fast removal

Status: in-progress (the ingest gate landed; the rest specced here)
Type: design + task
Owner direction: "design this for when a user is new and has none-to-low
trust connections. Someone can join the network and start participating
easily, but bot, fake and spam accounts are quickly removed."

## The design

Two-sided, per-node, per-viewer — the architecture's existing posture
(nothing deletes network-wide; everything acts through the reader's own
trust), applied to the abuse case.

### Side 1 — the newcomer envelope (easy join)

An unknown sender admits unconditionally at every line of the content
path:

- **Ingest** (this ticket's landed piece): kind:1 from any sender stores,
  unless the node holds an acting person block on that author.
- **Fetch**: `VerdictUnknown` in serve_policy — locations yes, content
  bytes inside the welcome allowance; "nothing about that combination
  starves a fresh identity".
- **Emission**: the per-(pubkey, kind) budget and the node-wide
  aggregate bound every sender equally; the welcome meter prices an
  unevidenced requester's content requests.
- **Feed**: the composed feed ranks unknowns at the neutral 0.5, the
  stranger pool demotes without hiding, authorSpreadSlots caps any one
  author's page share. A new user's posts are visible — bounded reach,
  not zero reach.

The blast radius of a bad newcomer is bounded by these same caps, which
is what makes Side 2's speed safe.

### Side 2 — fast removal (quickly removed)

**Landed: the sender-standing gate at the kind:1 ingest line**
(`post.go`, `blocked_sender_test.go`). An author this node holds an
acting person block on — bot, spam, impersonation, harassment, tallied
to the applied tier under THIS viewer's trust — stops landing on this
node at all. Not feed-hidden: not stored, not carried. One trusted
flagger's bot label collapses the account on the flagging node
immediately; the disagree-vote dissolve or a retraction reopens
admission. Per-node by design: each node holding the verdict stops
carrying; the rest of the network is untouched, and the account can
still speak where nobody blocks it — the network experience of everyone
who trusts the flaggers loses the abuser quickly, which is the removal
that matters.

The speed/safety trade is structural: a NEW account has no diverse
believers to defend it, so one trusted flagger's verdict collapses it —
fast, and the blast radius of a wrong verdict is small (the account's
content never reached far; a retraction reopens instantly). An
ESTABLISHED account keeps the full cross-camp gate protections: one
camp's word does not act alone, so pile-ons cannot disappear an
established diverse voice through this path.

**Remaining pieces, in priority order:**

1. **Newcomer metering differentiation**: the emission limiter's
   unknown-sender budget (the welcome tier) should be tighter than an
   established sender's per-kind budget while the sender is unknown —
   the "bounded blast radius" made explicit in the limiter, not just the
   feed pools. Design constraint: a fresh identity that posts a handful
   of times in its first hour must never trip it; a flood must.
2. **The scam-pattern signal** (prompt tier, never enforcement): a
   rapid reciprocal trust-growth pattern between two young accounts
   (follow-then-flag, love-bombing) surfaces as a question on the
   reader's feed, not an action. The per-viewer philosophy: the reader
   sees the pattern and decides.
3. **Cross-node aggregate ceilings**: the 100/hour node-wide aggregate
   is per receiving node; a botnet fanned across nodes multiplies
   through. The relay plane's who-filter routing is the natural
   enforcement point (the same relay sees many nodes' ingest).
4. **Sybil-fan-out honesty**: the serve policy itself admits "a Sybil
   fan-out of follows buys the full service". The newcomer envelope's
   answer is that bought trust still has to EARN feed placement (the
   composed feed's pools and the cross-camp gate), but the relay-plane
   influence of a bought trust web stays the open ticket (issue 04).

## Landed so far

- [x] The sender-standing ingest gate + `TestPost_SenderStandingGate`
      (easy join / fast removal / per-sender / reversible).
- [x] The cross-camp gate's own hardening (the tests-broken ticket):
      agreeing voters in the believer set, direct stock reads, the vote
      pass and the community-tag and media tallies gated — a co-voting
      ring, a tag-forging ring and a media-spam ring no longer act
      alone.
- [ ] Newcomer metering differentiation.
- [ ] The scam-pattern prompt signal.
- [ ] Cross-node aggregate ceilings.
