# 06: check votes — notes and attachments voteable per-viewer

Type: task
Status: done

Both kinds of fact check become voteable on one question: should this
check be connected to this post (ADR 0034, owner's Q13/Q16). Never any
post-level effect — flags stay the only post-moderation concept.

Community module grows the machinery (it owns the notes; the tally is
reimplemented against its own vote store, the way moderation owns its
own — no package import, the relayhost pattern for the one method the
post module needs):

- **Vote event, kind 8823** (`KindCheckVote`): content
  `{"agree":bool}`, e-tag the post, p-tag the check's author, and for
  attachment checks the article coordinates (attacher p-tag plus
  author+dTag) so note votes and attachment votes are one event shape
  with distinguishable targets.
- **Ops**: `community.vote`, and the read side gains per-viewer
  verdicts — `community.list` orders notes by tally and marks each
  check's tier; `post.getContext` filters/orders attachments through a
  local interface resolved at Provision.
- **Carrier weight**: the viewer's `fn:fact-checking` expertise score
  (`wot.ExpertiseTags("fact-checking", <postTag>)`, blend 0.7, the
  rendezvous `fn:contribution` precedent) — no new formula.
- **Tiers**: hidden below the prompt threshold, plain, prominent at
  the applied threshold — the ADR 0030 ladder with community's own
  constants.
- **Accrual**: agreeing voters move the check author's
  `fn:fact-checking` axes ±step and accrue their own skill, through
  rating's `ApplyTaggedTrust` seam (the moderation applyVote shape);
  agree writes the voter's own vote which already counts as a carrier.
- Foreign votes gated on the voter's overall trust (the
  foreignVoteScale pattern).

Tests: agree votes from trusted viewers lift a note from hidden to
prominent; below-threshold voters don't move it; disagree votes sink
an attachment below the gate; the verdict differs per viewer (two
trust graphs, same votes, different tiers); votes accrue
fn:fact-checking on the voter and move the check author; the post
itself is untouched (no label, no effect anywhere).
