# 23 — wire the dispute resolve path (ADR-0039 disputer penalty)

Type: task
Status: open
Priority: P2
Source: ticket 17 owner decision 2026-12-02: wire.

`rating.resolveDispute` (`rating.go:997` area) exists: disputes can be created and listed but never resolved — the ADR-0039 disputer-penalty mechanic can never fire. Wire the resolve path:

1. Backend is ready (op + penalty logic exist and are tested).
2. Frontend: a resolver surface on the dispute list (the disputes list renders on the post screen's repair list — `rating.disputesFor` read exists). Design per docs/ui-ux-principles: the resolver judges valid/invalid; invalid halves the disputer's evidence mass in that tag (the existing penalty arithmetic — see TestRating_ADisputeResolvedInvalidCostsTheDisputerTrustInThatTag).
3. The resolve action posts `rating.resolveDispute {postId, tag, disputerPubkey, valid}` and refreshes the dispute list + the trust readout.
4. Widget test: resolve invalid → the dispute flips to resolved and the trust read reflects the penalty.

Acceptance: a dispute filed by a followed author can be resolved from the app; the penalty lands; suites green.

## Comments
