# 12 — the wasm session budget + the malformed-snapshot lesson

Date: 2026-12-11 ~12:30. Owner's direction: "thinking if we are not
just ingesting too much data. Like wasm tier could decrease how many
posts it holds per session."

## The ingest budget (shipped)

`ingestSessionBudget` (pkg/v3/modules/post/ingestbudget_{js,other}.go):
- **js: 30** — the browser tab is not the node's archive. Every
  session-initiated ingest path multiplies into it: the widen queue's
  per-tag fetch takes one batch of this size, the tag-history backfill
  one batch per pinned tag, the pump's live tail rides on top.
- **native: 100** — the node IS the archive; the full batch stays.

Newest-first: the user reads the top, not the archive; older history
fills in through the scroll's wantlist backfill (the existing
per-page re-query), exactly the "fill it as they scroll" doctrine.

## The people reads' per-call rehydrate (shipped)

`rendezvous.handlePeopleRecommend` and `people.go`'s people-in-tag ran
`wot.Rehydrate` (two full graph scans + two score recomputes) on EVERY
call — and the feed screen mounts the recommend provider on every
build. Cached now: `Rendezvous.peopleWotEngine` (one load per module
instance, failed load = neutral-trust nil without a per-read retry).

## The malformed-snapshot lesson (shipped, reverting ticket 10's
"restore anyway")

The 12:0x live run haunted: feed reads burned forever, held counts
intact, avatars rendered, zero posts. Root: a snapshot killed
mid-page-write (test-harness reloads) restores into a database whose
notes tree HANGS every query while smaller tables (interests,
tag-activity) survive. quick_check reports it; the restore must
DISCARD and boot empty — the checkpoint cadence bounded the loss, and
the standing queries + widen queue re-ingest. The hot-journal case is
different and stays handled by the recovery open (a rolled-back
journal leaves a CLEAN snapshot; quick_check passes; restore
proceeds).

## Live-run caveat

My headless test browser has NO DNS (every relay dial fails:
`lookup blossom.primal.net on [::1]:53` — writes that fail outright).
Burn counts measured in it from 12:0x on measure the environment, not
the app: nothing re-ingests without working relays. The user's
environment has working relays (their logs show connected anchors) —
behavior there will differ and needs their confirmation.

## Verification

post/rendezvous/sql suites green; wasm build green; analyze 0.
