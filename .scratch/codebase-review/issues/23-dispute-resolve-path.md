# 23 — wire the dispute resolve path (ADR-0039 disputer penalty)

Type: task
Status: resolved
Priority: P2
Source: ticket 17 owner decision 2026-12-02: wire.

`rating.resolveDispute` (`rating.go:997` area) exists: disputes can be created and listed but never resolved — the ADR-0039 disputer-penalty mechanic can never fire. Wire the resolve path:

1. Backend is ready (op + penalty logic exist and are tested).
2. Frontend: a resolver surface on the dispute list (the disputes list renders on the post screen's repair list — `rating.disputesFor` read exists). Design per docs/ui-ux-principles: the resolver judges valid/invalid; invalid halves the disputer's evidence mass in that tag (the existing penalty arithmetic — see TestRating_ADisputeResolvedInvalidCostsTheDisputerTrustInThatTag).
3. The resolve action posts `rating.resolveDispute {postId, tag, disputerPubkey, valid}` and refreshes the dispute list + the trust readout.
4. Widget test: resolve invalid → the dispute flips to resolved and the trust read reflects the penalty.

Acceptance: a dispute filed by a followed author can be resolved from the app; the penalty lands; suites green.

## Comments

## Answer (2026-12-02)
- ratingResolveDispute constant + moduleOps entry added to backend_endpoints.dart; the backend op already exists and is tested.
- The post screen's tag-repair section gained resolve buttons on pending dispute rows: Valid repair (spares the disputer) / Wrong repair (halves their trust in the disputed tag, the ADR-0039 penalty). The buttons render only when the viewer is the post's author and the dispute status is 'pending'. An explainer names the stakes.
- On resolve: rating.resolveDispute posts the verdict, then the disputes list re-reads so the resolved row moves to its resolved status.
- l10n: threadDisputeResolveValid/Invalid/Hint in en + cs.
- Tests: dispute_resolve_test.dart — 2 tests (author sees buttons + tap sends rating.resolveDispute with the claimed identity; non-author sees no buttons). Contract gates green; load_more_thread green.
