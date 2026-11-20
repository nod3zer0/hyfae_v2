# Sweep fixes — grilling + implementation

Status: settled - all grilled tickets landed (2026-11-19); ticket 12's M2/M3/M4 recorded with their outcomes.
Source: [.scratch/audits/2026-11-19-comprehensive-sweep.md](../audits/2026-11-19-comprehensive-sweep.md)
(the quick fixes — wake deadlock, trust oracle, e-tag cap, congestion
expiry — are already landed in `nnxqlqwu`).

## Context

The v2-next workspace merges SECOND (after relay-resilience). The
deferred perf tickets 04/08 (H1 snapshots, boot gate) were blocked
behind relay-resilience's backfill.go/boot-plane changes — since this
workspace rebases on top of those, the tickets unblock but the
implementation must account for relay-resilience's changes to
backfill.go (intake limiter, serve queue, budget changes).

## Open findings needing decisions

### Security

- **H3**: no event size cap — emission budgets count events, never bytes
- **M1**: DM ingest has no trust/emission gate
- **M2**: comment ingest has no trust/emission gate
- **M3**: HTTP media fetch SSRF + unbounded download
- **M4**: sybil aggregate ceiling (per-key budgets don't bound total)
- **M5**: relay-list entry cap
- **M6**: signature verification at the engine seam

### Performance

- **H2**: All/discovery feeds still per-note FeedEffects (M8 missed moderateUntagged)
- **H3**: tallyLabelsWith no early exit for label-less posts
- **H4**: follow graph rebuilt per post
- **H5**: CoFlagStats O(C²) per row per post
- **H6**: frontend per-card postLabels tallies (page-batch)
- **M1-M6**: engagement N+1, tag census scans, alias multiplier, rehydrate count, subscriber leak, tag activity growth

### Code quality

- **M1**: dead shelf read path (shelf_list + shelf_provider + l10n keys)
- **M2**: _ResumeObserver duplicated 3x with drift
- **M3**: README.md notification doc drift
- **M4**: stacked doc comments on moderation's apply rule

## Settled

### Round 1 — 2026-11-19 (post-rebase)

- **Security scope**: all 6 open fixes (H3, M1, M2, M3, M4, M6). M5 is
  already fixed by relay-resilience (`maxLearnedRoutesPerPeer`).
- **H3 cap**: 256 KiB flat at DeliverEvent — no large-kind exemption
  (wiki/community are deleted at boot per the owner's 2026-11-19
  decision). Label value/reason capped at 1 KB at parse.
- **M1/M2**: both DM gift-wraps and comments get the existing
  `EmissionBudgetSocialSignal` (20/hour) for unknown-trust senders —
  overriding the deferral comments, which predate the moderation
  module's emission gates.
- **Perf scope**: all fixes — H2, H3, H4, H5, H6, M1-M4.
- **Quality scope**: all 4 — M1 (dead shelf code), M2 (resume observer),
  M3 (README drift), M4 (stacked doc comments).
- **Tickets 04/08**: unblocked — scope against the relay branch's
  actual backfill.go/boot-plane changes.
- **Sequencing**: security first, then perf, then quality; each batch
  its own jj change.

### Post-rebase verification note

Full Go suite on the merged tree: 2 failures
(TestOwnRelayList_MergesAutomaticRoutesAndDropsDemoted 0.39s-in-suite,
TestSeededStoreReopensWithTrustFanIn 88s-in-suite) — both pass in
isolation; load-flaky under the concurrent flutter runs, not merge
regressions. Frontend: ffi_roundtrip_test (13 tests, wiki tests removed
per the owner's wiki-removal decision) + understood_languages_sheet_test
all pass.
