# 03: H2 stage 2 — batch tag attachment (json_each)

Type: task
Status: implemented (backend: `attachTagsToAll` batches — one hand-written
`json_each` query over the page's ids returns (note_id, tag), grouped in
Go; the hand-written shape is the firehose precedent, sqlc cannot bind
inside `json_each`; the read runs on the pool (a tag row for an existing
note id is written only by that note's own save, so a separate-snapshot
read is consistent); WithTx scopes without a pool fall back to the
per-note loop; every caller gained the receiver). Tests: the notes
round-trip suites stay green; the feed reads issue one tag query per page.

`attachTagsToAll` runs `ListTagsForNote` per note (the audit's per-note
tag N+1 on the author reads). Batch: one query returning (note_id, tag)
for the page's ids, grouped in Go. The firehose-purge precedent applies —
hand-written SQL if sqlc cannot bind the id list inside `json_each`.

## Verification

- The notes round-trip suites stay green; a feed read over 20 tagged
  notes issues one tag query instead of 20 (assert via a counting store
  or the query shape).
