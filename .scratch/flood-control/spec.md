# Generic emitter-side flood control

## Problem

A protocol-design review (2026-11-04) found the same gap independently in
every broadcast kind checked: ingestion is unbounded and nothing on the
emitter side limits how often one pubkey may publish. Each module's
ingestion handler already admits this in its own doc comment — moderation
(`moderation.go:1413-1421`), community (`community.go:646`), post
(`post.go:3301-3304`), comment (`comment.go:355`), wiki (`wiki.go:1779-1784`),
rating (`rating.go:1245-1251`) — but the admission is the same sentence
copy-pasted module to module, not a shared mechanism. Concretely:

- Open-vocabulary moderation labels let one pubkey concentrate unbounded
  permanent rows on one post (`post_labels`' key is `(post_id, labeler_pubkey,
  namespace, value)`, and `value` is free text).
- `post.go`'s context-attach (kind 30007) has no author/volume gate —
  ADR 0035 names this as an open abuse surface.
- Wiki's unbounded, unpaginated list queries (`listWikiEndorsementsByArticle`
  et al., `wiki.sql.go`) turn cheap spam into a live compute/storage cost on
  every DAG read.
- Want-lists (`network/backfill.go`) have no requester-side cap on how many
  distinct wants one pubkey may broadcast — every peer watching the
  coordination kinds pays the processing cost of every want that crosses
  its relays, not just a chosen target.
- Congestion (21002) and relay-migration (11002) claims cost a trusted-but-
  compromised peer nothing to spam repeatedly.

None of this is news to the codebase — `network/budgets.go` already proves
the pattern works (named, exported, auditable constants) for the
*responder* side (answer caps, fulfiller caps, welcome allowances). Nothing
equivalent exists for the *emitter* side.

## Decision

Build one generic, reusable emission budget rather than six bespoke
limiters:

- Lives in `backend/pkg/v3/network/` (alongside `budgets.go`, which already
  owns "the coordination plane's emission and consumption limits") as a new
  file, e.g. `emission_limiter.go`, exported so every module's Provision
  step can wire it in — the same "resolved as a sibling, no cross-module
  import" pattern moderation/community already use for `trustSharer`.
- Keyed per `(pubkey, kind)`, sliding window, purely local accounting — no
  wire-protocol change, no coordination with other nodes. Consistent with
  how every existing anti-amplification mechanism in this codebase works
  (jitter, delta-suppression, `BudgetHaveAnswersPerWantPerRelay`, etc. are
  all local bookkeeping).
- Budget scales by the sender's `ServePolicy` trust bucket
  (`network/serve_policy.go`'s `VerdictTrusted`/`VerdictUnknown`/
  `VerdictDistrusted`), not a flat number: trusted senders get a high/no
  cap, unknown senders get a small bounded allowance (mirroring the
  existing `BudgetWelcomeItems`/`BudgetWelcomeBytes`/`BudgetWelcomeWindow`
  shape), distrusted senders get zero. Reuses the trust gate that already
  exists rather than inventing a second one.
- First rollout scoped to this project's own custom kinds only: ratings
  (8801), disputes (8802), tag-alias declarations/withdrawals (8804/8805),
  moderation labels (1985) and votes (8825), wiki events (8818-8824),
  context-attach (30007), congestion (21002), relay
  migration (11002), and want-lists (21000). Standard reused kinds
  (`kind:1` posts, `kind:1111` comments, `kind:6` reposts) are explicitly
  out of scope for this pass — they already sit under different anti-spam
  assumptions (relay-level rate limiting, NIP-13 PoW support) that a
  generic in-app budget would duplicate rather than complement.

## Consequences

- One ledger, one set of named constants, one place to audit "how much
  abuse does each kind permit" — instead of trusting the same deferred-gap
  comment to eventually get six separate bespoke fixes.
- Every ingestion handler's "no trust/volume gate exists yet" comment gets
  replaced with a call into this mechanism; the comment itself should be
  deleted at each site once wired, not left stale.
- Want-list's own requester-side limit (relays-as-trackers ticket 12) is an
  *instance* of this mechanism applied to kind 21000, not a separate
  bespoke limiter — build this ticket first, or at minimum land its
  interface first, since ticket 12 depends on it.
