# 03 - Dedup answered FetchRequests in the Fulfiller

Type: task
Status: open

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
