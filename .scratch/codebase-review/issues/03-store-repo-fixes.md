# 03 — repository/store: tagActivity in WithTx, ratings atomicity/batching, MarkRead

Type: task
Status: resolved
Priority: P0
Source: review P0 #5, #19

- `newTxStore` never wires `tagActivity` (`repository/sql/store.go:520-558`; compare `newStore`:512) — nil repo in every `WithTx` scope. Add the assignment + a test touching `WithTx(...).TagActivity()`.
- `SummaryForPosts` per-post N+1 while documented "batched" (`sql/ratings.go:173-193`) — batch like sibling `RatingsForPosts`.
- `Save`→`RefreshCoRater` three independent statements needing atomicity (`ratings.go:20-55`) — wrap in `withTx` like `saveUngated`.
- `MarkRead` per-id non-atomic writes (`read_posts.go:32-55`) — single `json_each`-shaped upsert + update.

Acceptance: `go test ./pkg/v3/repository/...` green; new tests for the tx behaviors.

## Comments

## Answer (2026-12-01)
- newTxStore wires tagActivity now (TestStore_WithTxTagActivityIsWired pins it).
- sqlRatingRepo.Save wraps upsert + RefreshCoRater in one withTx (pool added to the repo; nil inside WithTx scopes per the withTx contract; refresh logic shared via refreshCoRaterQ).
- SummaryForPosts runs its per-id loop inside one snapshot transaction, exactly as RatingSummaryForPost's query comment prescribes (sqlc's sqlite engine has no IN-list, so the documented batch shape is N queries in a single tx — the old code skipped the tx and could tear across posts).
- REJECTED sub-finding: MarkRead per-id loop left as-is. The file's own doc pins the loop ("sqlc cannot bind IN-lists, the MarkNotificationRead discipline"), rows are per-impression independent (no cross-row invariant), and re-reporting is an honest no-op — a torn batch is retry-safe by design. Rewriting to json_each would churn a documented discipline for no correctness gain.
