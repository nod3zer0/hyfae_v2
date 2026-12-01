# 03 — repository/store: tagActivity in WithTx, ratings atomicity/batching, MarkRead

Type: task
Status: open
Priority: P0
Source: review P0 #5, #19

- `newTxStore` never wires `tagActivity` (`repository/sql/store.go:520-558`; compare `newStore`:512) — nil repo in every `WithTx` scope. Add the assignment + a test touching `WithTx(...).TagActivity()`.
- `SummaryForPosts` per-post N+1 while documented "batched" (`sql/ratings.go:173-193`) — batch like sibling `RatingsForPosts`.
- `Save`→`RefreshCoRater` three independent statements needing atomicity (`ratings.go:20-55`) — wrap in `withTx` like `saveUngated`.
- `MarkRead` per-id non-atomic writes (`read_posts.go:32-55`) — single `json_each`-shaped upsert + update.

Acceptance: `go test ./pkg/v3/repository/...` green; new tests for the tx behaviors.

## Comments
