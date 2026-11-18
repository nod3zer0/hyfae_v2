# 03: H2 stage 2 — batch tag attachment (json_each)

Type: task
Status: open

`attachTagsToAll` runs `ListTagsForNote` per note (the audit's per-note
tag N+1 on the author reads). Batch: one query returning (note_id, tag)
for the page's ids, grouped in Go. The firehose-purge precedent applies —
hand-written SQL if sqlc cannot bind the id list inside `json_each`.

## Verification

- The notes round-trip suites stay green; a feed read over 20 tagged
  notes issues one tag query instead of 20 (assert via a counting store
  or the query shape).
