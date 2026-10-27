# 03 - Dedup answered FetchRequests in the Fulfiller

Type: task
Status: resolved

## Purpose

During the heal gate, carol's Fulfiller re-served alice's root **once per
duplicate FetchRequest** across sweeps (repeated relay stores visible in
the trace log; finding RL-S 7). The requester's sweeps can re-ask while a
fill is in flight (or after a lost answer), and every ask is answered
afresh with a full verbatim publish. Bounded and harmless at gate scale —
but at relay scale a hot piece of content fetched by many nodes multiplies
its re-serving, and the fix is a few lines.

## Approach

`pkg/v3/network` Fulfiller: keep a bounded set (FIFO/LRU, a few thousand
ids — the sim's `simIngestSeenBound` shape) of answered FetchRequest
content ids and skip re-answering an id already served. Re-asking after a
lost answer is covered by the requester eventually asking with a fresh
event id (the dedup keys the request's content id, not the target note
id) — verify that assumption on the requester's re-ask path before
keying, and key on (request id, target id) if the requester reuses ids.

## Definition of done

- A unit or gate assertion: two identical FetchRequests → one serving
  publish; a request after the answer is lost (new request id) → served
  again.
- No regression in the heal gate (it asserts the answer crosses once
  already; it must still cross).

## Comments

Implemented, with the flagged assumption verified and inverted. The
re-ask path (`Backfill.issueFetch`) mints a **fresh handle and a fresh
signed event id on every sweep** — so keying the dedup on the request's
event id would never have fired, and the loop would have stood exactly as
found. What a re-ask does not change is its content, so `claimFetch`
keys on (requester, named ids, transports), order-normalized: `From`
keeps two requesters wanting the same note served, `Transports` keeps the
FetchReject re-issue-over-new-transport path negotiating. The set is FIFO-
bounded at 4096 identities and ages on a new `AnswerTTL` (default 5 min)
rather than `ServeTTL` (30 s) — the app sweeps every 2 minutes, so a
30-second memory would expire between re-asks and suppress nothing.
A served-ask hit does not refresh the memory: after AnswerTTL a
still-named gap means the answer was really lost, and serving resumes.
Pinned by `TestFulfiller_FetchDedupesReAskedContent` (re-ask served once,
fresh requester served, aged-out re-ask served again),
`TestFulfiller_FetchDedupesTransportReAsk` and
`TestFulfiller_AnsweredMemoryPrunes`; `TestFulfiller_BoundedConcurrency`
updated to vary content, not just handles. Heal gate unchanged and green;
finding RL-S 7 marked fixed.
