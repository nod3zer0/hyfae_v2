# Ticket 11: codebase-review round 3 — backend pkg/v3 core

## Context

Round 3's backend core reviewer covered the areas no prior round
reviewed: repository/ (the sqlc store layer + sql/queries/), social/,
wot/, labels/, embedding/, messaging/, module/ framework, identity/,
and the engine/ core. All scoped packages pass go test + vet clean;
7 findings (1 BUG, 5 HAZARD, 1 STYLE), 6 suspicions refuted with
evidence. Every finding re-verified by hand before fixing.

## Findings and verdicts

### 1. metaspace() panicked on truncated trailing UTF-8 (BUG, FIXED)

`metaspace()`'s split loop read `out[i+1]`/`out[i+2]` after only
checking `out[i] == 0xE2` — but metaspace copies non-space bytes
through verbatim, so input ending in a lone 0xE2 (truncated
multi-byte UTF-8; note content is network-attacker-controlled) left
`out` ending mid-rune and the lookahead indexed past the slice.
**Reproduced before fixing**: `metaspace("hello\xE2")` panicked with
`index out of range [9] with length 9`. Reachability confirmed:
suggest.go's Embed call sites (suggest-tags op line 119, backfill
loop line 302) have no recover — only engine runWorker recovers
panics, so a panic in op.Invoke escapes Handle into the FFI's
handleRequest goroutine and crashes the process.

Fix: the lookahead is length-guarded (`i+2 < len(out)`); the honest
degrade — a truncated tail passes through as an ordinary piece tail
(the embedding of garbage input is only an approximation of
garbage). Pinned by TestMetaspace_TruncatedTrailingByteDoesNotPanic.

### 2. SearchNodeEventIDs emitted duplicate ids on tied kind-0 timestamps (HAZARD, FIXED)

The query joined on `MAX(timestamp)` equality, so an author with two
kind-0 events tied at the max (a relay-retry republish inside one
second) matched BOTH rows — the same event id twice in one wantlist
answer. Verified against the sibling convention: ListWikiRevisionsByDTag's
own comment documents the by-construction rule (correlated subquery
naming the winning row's id, ties break on id DESC).

Fix: the join now names the winning row's id outright via correlated
subquery (timestamp DESC, id DESC, LIMIT 1). Pinned by
TestNodeRepo_SearchEventIDsTieBreaksOnID.

### 3. SearchWikiRevisions still used the GROUP BY + bare-columns shape (HAZARD, FIXED)

The same sibling-documented pattern: search kept the old form, so on
a created_at tie inside one article the served revision was
whichever row SQLite encountered first, not a chosen one. Fixed with
the same by-construction correlated subquery. Pinned by
TestWiki_SearchTieBreaksDeterministicallyOnID (two same-second
revisions of one article → exactly one row, the id-DESC pick; a
second article still appears).

### 4. ensureLabelMultiplicityKey's error path leaked the pool (HAZARD, FIXED)

The only ensure* failure path that did not close the pool — a failed
post_labels rebuild left an open *sql.DB to GC finalization. The
one-line consistency fix with the file's own pattern: pool.Close()
before the return.

### 5. EmbeddingsForSuggest's limit*32 under-fills on tag floods (HAZARD, DOCUMENTED NOT FIXED)

The row window assumes ≤32 tags/note; the wire imposes no tag-count
cap (normalizeTags bounds spelling, not count), so a tag-flood peer
can shrink the window to fewer than `limit` notes while more tagged
notes exist. The consumer is the tag suggester, where fewer candidate
notes is a degraded suggestion set, not a wrong answer — the honest
degrade. The full fix is a keyset cursor (re-query on note-id when
the window exhausts early); recorded as a decision rather than paid
for, with the assumption and its failure mode now documented at the
constant.

### 6. The endorsement replay guard's same-second hole (HAZARD, FIXED — with the reviewer's premise corrected)

The guard dropped only strictly-older events, so two same-second
endorsements (Nostr timestamps are second-granular) both passed and
last-arrival won. The reviewer suggested matching the store's
"strict >" semantics — but that premise was wrong: ratings' upsert
is UNCONDITIONAL (no WHERE clause on the conflict; the query's own
comment delegates precedence to the module layer), so the module
guard is the only replay protection and dropping it would remove the
protection entirely.

Fix: a same-second tie-break on the events' own ids —
lexicographic, arrival-order-independent: the event loses when
`evt.ID <= existing.SourceEventID` at equal created_at. Pinned by
TestEndorsement_SameSecondTieIsArrivalOrderIndependent (observed
through friendAgreements' full-precision row read; verified failing
against the old guard first: order1 = 0.5, order2 = -0.5).

### 7. SaveOrigins looped INSERTs without a transaction (STYLE, FIXED)

A failure mid-loop persisted the earlier origins and dropped the
rest — a partial relay-provenance set the edition fetch would
silently seed its RelayHints from. The rows are idempotent and the
pump re-delivers, but the withTx wrap is the file's own idiom and
makes the set all-or-nothing.

## Refuted (recorded so they do not propagate)

- R1 SetSelf prune vs SaveSelfRating persist — Rehydrate re-prunes
  identically; in-memory state self-consistent across restarts.
- R2 Engine Shutdown vs in-flight Handle race — probed with -race;
  beginCall/inFlight.Wait/Cleanup ordering covers it.
- R3 UpsertRating overwriting compass with derived — precedence is
  module-layer policy and ingestEndorsement enforces it (existing
  compass row → return).
- R4 DeleteByKindOutsideAuthors raw json_each SQL — documented
  pool-only, parameter-bound, no caller enters WithTx scope.
- R5 SearchNodeEventIDs' lower() case mismatch — pubkeys are
  lowercase hex throughout; no-op.
- R6 wiki SaveRevision insert-or-ignore + tag re-set —
  content-addressed immutable row; documented and pinned by tests.

The reviewer's verified-correct list (withTx nesting rule, the
stale-replay upsert idiom, discovery ring, blocked-tag gate,
edition-group BFS, ratings reads, dispute freshness, embedding load
bounds, engine boot/shutdown phases, identity derivation, NIP-44
sealer, ASCII-only query comments) needs no action.

## Suites

Backend full tree serial (build + vet + go test -p 1) green; gofmt
clean on touched files; frontend untouched by this batch.
