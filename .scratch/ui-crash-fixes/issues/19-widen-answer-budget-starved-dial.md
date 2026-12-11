# 19 — the widen's answer budget starved its own dial

Date: 2026-12-11 ~17:30. Report: "testing on news tag, still does not
load anything" + the decisive line `tag history backfill: tag news
fetched (consulted [])` — the widen ran and consulted ZERO relays
while one seed (primal) was demonstrably reachable (media signals
landed on it throughout the session).

## Root cause

The widen filter set `AnswerBudget: 1500ms` — the foreground-read
bound — on a query that runs on the queue WORKER, off the read path.
A cold tag's round trip is: websocket dial (its own 3s handshake
budget) + REQ + a stored-history page + EOSE. Against a degraded
relay set (damus 503, nos.lol dial timeout, nostr.net dial timeout,
verified-nostr 522 — all in the same log), every round was abandoned
BEFORE the first event landed: the consulted list stayed empty
because no relay ever finished answering within 1.5s. The network
layer's own default for bootstrap seeds is 5s
(`defaultSeedAnswerBudget`) — deliberately NOT applied to
QueryHistorical because "completeness outranks latency" — and the
filter's explicit budget overrode exactly that patience.

The AIMD gate compounds a degraded set (failures halve the
allowance), so repeated 1.5s abandonments made the widen see a
set in which no relay ever answered — a self-fulfilling empty report.

## Fix

Both widen filters (tag and author paths) carry the seeds' own 5s
budget instead of the foreground's 1.5s. The job bound rose 10s → 30s
so one budgeted round per member plus the save burst still fits under
the worker's ceiling. The read path is untouched — the foreground
handler's 1.5s bound stays where it is (reads never network anyway
since ticket 14; the budget there is a belt, not a meal ticket).

## Verification

post suite green (-count=2); wasm rebuilt. The live check: the next
thin-tag open should log `consulted [wss://relay.primal.net …]` with
a non-empty set, and `local=` should grow past the first batch after
one scroll.
