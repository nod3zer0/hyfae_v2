# 24: on-demand Shelf and Comment wants match their real content

Type: task
Status: resolved

## Context

Found while checking the current contracts for
`main-functions-readiness/issues/09-load-more-wantlist-buttons.md`.
Ticket 21 already decided that explicit Shelf/thread recovery uses the
ordinary two-phase want-list machinery. The production wiring diverges
from that decision in two independently verifiable ways:

- `Backfill.RequestReplies` sets the want's kind to the root's kind. A
  kind-1 post therefore requests kind-1 replies, while the unified
  Comment primitive is kind 1111. Generic `WantList.Match` ANDs kind and
  reference constraints, so the actual comment does not match. Existing
  tests and the e2e reply fixture use kind 1 and miss this drift.
- `Backfill.RequestProfile` paginates historical relay queries but emits
  no peer want. Thus the empty Shelf's existing `ask network` action does
  not exercise the already-decided peer recovery path when the relays
  hold nothing.

## Scope

Use the existing explicitly-decided interfaces from ticket 21 as the test
seams; this adds no new product surface and invents no new protocol:

1. The existing three-node two-phase e2e must carry a unified kind-1111
   Comment through discovery and verbatim fetch for a kind-1 post root.
   Keep kind-1 legacy reply matching covered at the public want parser
   seam. Fix the emitted predicate without broadening it to all kinds.
2. `RequestProfile(pubkey, until)` must enqueue an author/time-bounded
   discovery want in addition to preserving its existing historical relay
   pagination. Verify the public `WantList` decoded from the published
   note, not private bookkeeping. Preserve the explicit caller's cursor
   and do not introduce a kind/tag restriction that belongs to ticket 09's
   unresolved scope decision.

Pending/completion behavior, the existing relay page walk, empty-state UI,
consent gating, and notification delivery stay unchanged. Trailing
load-more controls, filtered Shelf pagination, button presentation, and
empty-result copy are ticket 09's owner questions, not this fix.

## Testing

For each half independently: change one existing public-seam behavior
fixture to the required wire case, run it red against the current code,
make the minimal implementation change, then run it green. After both
slices, run the focused request/network tests and broader affected backend
suite, with native SQLite tests using `-tags=sqlite_fts5`. Test output goes
directly to a file, without a grep/tail pipeline.

## Comments

- 2026-11-07: claimed from the ticket-09 source cross-check. Ticket 21's
  written `RequestProfile`/`RequestReplies` request and two-phase wire
  behavior supplies the pre-existing public test seams; no new API or
  owner decision is needed for these two corrections.

## Answer

Both existing requests now carry the already-decided peer leg:

- `RequestReplies` keeps the root's kind for legacy replies and adds
  `KindComment` (NIP-22 kind 1111), without widening to all kinds or
  duplicating kind 1111 for a comment parent. The existing three-node e2e
  now proves discovery and verbatim delivery of kind-1111 comments below
  a kind-1 post. The emitted-want regression also retains kind 1.
- `RequestProfile` emits an author plus exact-cursor discovery want inside
  its existing tracked background goroutine, then performs the unchanged
  relay page walk. It preserves the caller's cursor and makes no kind/tag
  choice for ticket 09. Publication is off the synchronous engine request
  path because the delivery queue can block on its immediate I/O attempt.

There are no new frontend operations or response fields, no API manifest
changes, and no new load-more controls. This does not resolve any of
main-functions-readiness ticket 09's owner questions.

Verification was red before green for each half independently:

- The kind-1111 e2e failed to receive both comments, and the public want
  carried `[1]` rather than `[1,1111]`, before the reply predicate was
  corrected. The focused regression then passed (`network 0.048s`).
- The author/cursor want test waited one second without a published want
  before emission was wired. The focused reply, author, relay-pagination,
  and shutdown-request tests then passed (`network 0.100s`).
- Full affected suites with native SQLite FTS5 passed: `network 4.259s`,
  `modules/comment 0.814s`, and `modules/post 6.952s`.
- `gofmt -d` produced no diff for the four edited Go files.

Test logs are in this job's temporary directory. No live-relay or browser
run is claimed for this fix; the e2e transport is the existing in-memory
three-node network. Ticket 06's independent disposable-demo reset/reload
acceptance remains outside this ticket.
