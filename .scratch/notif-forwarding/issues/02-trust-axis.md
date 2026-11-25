# 02 — Trust: fn:notifications axis + audit evidence path

Status: resolved
Type: task
Blocked by: 01

## Body

Implement the notice-truthfulness trust per spec §Trust:

- Axis `fn:notifications` in the WoT engine written via `Rating.ApplyTaggedEvidence` (modules/rating/rating.go:1160) — global trust untouched; no schema/enum changes (axes are free-form tag strings).
- Evidence: confirmed fake notice → W×5; verified true → R×1 (asymmetric raw Evidence{R,W}, precedent community.go/wiki.go).
- Audit path: when acting on a notice, subscriber resolves the referenced post (exists + signed by claimed author + resolvable at claimed relay); unresolvable after TTL → penalty. Stale-but-real ≠ lying; claim/presence mismatch → stale claim ignored, not penalized. Plus low-rate random re-checks of held notices (named constant, ~5%).
- Reads: adoption gate at `ServingTrustLine` (0.6) — used by ticket 04.
- Writes MUST go through ApplyTaggedTrust/ApplyTaggedEvidence so the axis rides kind:8803 shares.

Spec: .scratch/notif-forwarding/spec.md §Trust.

## Acceptance

- Fake notice penalizes, verified notice credits, global axis unaffected (tests).
- Axis appears in trust shares without extra wiring.
- Audit sampling rate is a named budget constant.

## Answer

New module `modules/noticetrust` (registered in standard.go). Axis `fn:notifications` (`NoticeTrustTag`, free-form tag — no schema/enum); masses `fakeNoticePenaltyMass=5` / `verifiedNoticeCreditMass=1`. Writers `ReportFakeNotice`/`ReportVerifiedNotice` → `accrue` (read decayed cell → add → write) through `trustSharer` = rating's `ApplyTaggedEvidence`, store-direct fallback without rating; global axis never touched (tag never empty). Audit: intake `Subscription` (kind 30011 → `Hold`, latest edition per (forwarder, author), verdict resets on post change); `sweep`/`checkHeld` Bernoulli sampling at `NoticeAuditSamplingRate`=0.05; resolver-seam errors = inconclusive, never evidence. Verdict funnel `applyAudit`/`verdictFor`: found+signed-by-claimed-author → verified; found+wrong-signer → fake immediately (false attribution, no grace); unresolvable ≥ `NoticeAuditTTL` (24h) → fake; younger → pending; stale-but-real verifies (age never flips a found post); claim/presence mismatch has no penalty path. Op `noticetrust.audit` (`AuditRequest`/`AuditResponse`) is the resolve-on-act seam. Read API `Score` + composition-root `wotNoticeTrustReader` wired via `view.SetNoticeTrustReader` — fail-closed (absent/error → 0 < ServingTrustLine). Resolver seam `resolverHost` (three-valued contract); production adapter `relayHost.ResolvePost` = local-store-first, kicks `RequestByID`, reports local miss as inconclusive. Budgets `NoticeAuditSamplingRate=0.05`, `NoticeAuditTTL=24h` + pin. Two real bugs caught by tests during implementation, both fixed: rehydrated engine defaulted to the wall clock while store stamps carry the module clock (now `SetNow` pinned); sampler anchored claim age to the payload's `PublishedAt` instead of the notice edition's event time (now `claimedAt` threads the edition's event time, with a regression test). 12 module tests incl. engine-level: fake penalizes only the notice axis (P=1/7; global and `fn:fact-checking` absent), verified clears the adoption line (P=2/3 ≥ 0.6), kind:8803 share carries the fn:notifications W=5 row. Full suites green (GOFLAGS=-tags=sqlite_fts5).

## Comments
