# 09: Reconcile the follow roster through Home cooperators

Type: task
Status: open
Blocked by: 08

## Change

Extend the existing kind-30009 follow-observed evidence rather than creating a parallel roster protocol. Each followed author entry carries latest observed timestamp and current/previous-ISO-week per-kind counts, with deterministic coverage of the declared 1,000-author workload. Unknown/zero entries remain distinct from an absent roster entry. Update report producer, parser, comparator, wire fixtures, and count-source/end-of-week tests together; no legacy dual encoding.

Add a bounded hub reconciliation batch above the current kind-21009 machinery. Capability discovery selects Home-connected trusted co-followers. One batch can cover the entire follow roster over one Home socket and one shared response lease while its cryptographic sessions stay author-scoped: `ReconciliationFrame.Author`, per-author claimant lock, set/range, completion, and freshness verdict remain intact. Bound simultaneous child frames and memory, and do not spawn one response socket/goroutine/lifetime per followed author.

Per-author results are explicit: equivalent/fresh, peer-ahead/deficit, unsupported, no evidence, timed out, failed. Summaries select cheap candidate work but are not a permanent proof that two differing event sets are equal. Re-evaluate during the one-hour follow window and set-reconcile detected discrepancies or authors whose pool representation needs more candidates. Count-only evidence cannot silently hide interior/same-count gaps behind a global feed-success claim.

The difference/fetch step respects the pool-representation stopping rule. Reconcile/fetch the bounded candidate slices required for representation rather than turning ordinary follows into full archives. Opening a profile still reaches every source with its own archival gather. Fulfilled event IDs go through ordinary signature, module and dedup ingest; only locally admitted content satisfies the pool deficit. Remote summaries/claimed Haves alone never do.

Use ticket 08 for all frames, fallback plain wants, Have/fetch and response-listener cleanup. The Home listener can remain because it is an anchor; temporary hub cooperators/response connections share one lease and close after reconciliation plus grace. Home silence, peer absence, unsupported capability, first-frame timeout, hub disconnect or a stale verdict invokes bounded direct relay/pool deficit repair, never a global “nothing exists” conclusion or hidden starvation of quiet authors.

## Acceptance

- A 1,000-author roster reconciles over the existing Home socket with bounded child concurrency and no per-author connections; quiet and high-volume authors each get an independent verdict.
- Peer-held differences produce only missing IDs/candidate work, respected per-author scope and pool limits; a later profile can still recover the intentionally unfetched archive.
- Latest/count/latest-week transitions, absent roster authors, empty peer sets, two peers with complementary coverage, and same-count differing sets have deterministic outcomes.
- CapNegentropy peers use frames; incapable peers use plain wants; capable-but-silent peers enter fallback after the same bounded response deadline and never pool a second claimant into an established author session.
- Home anchor connectivity remains unchanged. A temporary response listener closes after its final request plus grace, and disconnect/restart resumes durable work without minting duplicate handles.
- Hostile/malformed frames, forged/nonsensical counts and wrong-author content do not satisfy a deficit or reduce future recovery.
- The one-hour per-author budget includes hub time plus fallback; inability to complete either is reported as stale/degraded rather than healthy hub coverage.
