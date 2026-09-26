# 01: Follow-scope the kind:1 live tail and purge ingested firehose spam

Status: resolved
Type: task

## Body

User report: "lot of posts contain like raw json" — the All feed is
full of bot spam with raw JSON payloads.

Measured in the live DB (`~/Documents/hyfae_v3.db`):

- 24,011 kind:1 notes, 2,933 distinct authors, ~1,300/day arrivals
- 1,931 (~8%) from followed authors; the rest is firehose noise
- Sampled contents: bot JSON (`{"id":"p65c...","ty":"p"}`,
  `nlogpost:...`)

Root cause chain (ADR 0024's inbound pump):

1. `startEventPump` subscribes with a kinds-only filter (no authors, no
   tags), so `Rendezvous.GetOptimalRelays` plans nothing (outboxes come
   from filter.Authors, tag relays from filter.Tags).
2. `ConnectionManager.Subscribe`'s empty-plan fallback dials
   pinned + `DefaultBootstrapRelays` — public relays.
3. The post module's subscription filter is kinds-only, so it ingests
   every kind:1 event that arrives.
4. The All feed's no-filter path is `ListByKind` over everything
   ingested.

## Plan

Split the pump's single kinds-only REQ into two wire subscriptions:

- **posts sub**: kind 1, authors = self + everyone self follows (from
  `netFollows`, seeded by the follow module's Provision which runs
  inside `engine.New`, before the pump stands). `GetOptimalRelays`
  unions outboxes for the author set; the day-zero case (no follows)
  falls to the existing pinned+bootstrap fallback, where the authors
  filter still scopes the REQ.
- **other-kinds sub**: every other module kind, kinds-only as today —
  gift wraps (1059) addressed to us, follow lists (3), ratings,
  labels, wiki revisions/merge/endorse, comments, reposts, topic
  signals must keep arriving from strangers (replies, ratings on our
  posts, follow graphs of peers, wiki merges).

Plus a follow-op replan hook so a follow.add/remove re-scopes the
posts sub this session (mirror of relay's `OnPinsChanged` ->
`replanNetPump`).

Plus a one-time purge of already-ingested firehose spam: delete kind:1
notes whose author is neither self nor followed (FK cascade clears
note_tags/post_mentions).

## Second symptom: "when I run it on pc in few seconds it freezes"

Same root cause, two legs. Beyond the ingestion flood itself (every
firehose note crossed FFI -> DeliverEvent -> module handlers -> the
single SQLite connection, in-process with the UI), the All feed then
answered `post.feed` with **all 24,011 posts** as one JSON payload:
the frontend already sent `{'limit': 40}`, but `FeedRequest` had no
`limit` field, so the backend silently ignored it and the UI thread
decoded megabytes of JSON while the pump kept writing.

Fix: `FeedRequest.Limit` (cap after sort, all three feed paths) +
every frontend feed caller now sends a limit (All: 40, tag/author
feeds: 50).

## Answer

Implemented:

- `startEventPump` in `backend/cmd/hyfae_ffi/engine.go` now takes the
  self pubkey and the seeded follow graph, splits its kinds into the
  post kind (1) and everything else, and opens two subscriptions: the
  posts sub carries `Authors: [self + followed]`, the other-kinds sub
  stays kinds-only. Both share one dedup map and one pumpDone; the
  stop handle cancels both.
- The follow module grew `OnFollowsChanged` (relay's OnPinsChanged
  pattern); the FFI root registers it to `replanNetPump` so a follow
  add/remove re-scopes the posts sub this session.
- The `settings` table (schema.sql, kv) plus a `SettingsRepository` on the Store; the FFI root runs the one-time
  the `settings` key/value table; the FFI root runs the one-time
  purge (`DELETE FROM notes WHERE kind = 1 AND author_pubkey NOT IN
  (self + followed)`), guarded by the `firehose_purge_done` key, after
  `engine.New` (graph seeded, `store` live) and before the pump
  stands.
- `FeedRequest.Limit` caps every feed path after sorting (`capFeed`);
  twitter feed sends 40, tag/author feeds send 50. The friends-feed
  and tag-feed providers previously sent no bound at all — a profile
  of a firehose-era author would have shipped thousands of cards.
- live_e2e's pair now arms follows before posting (bob follows alice)
  so cross-node kind:1 delivery survives the authors-scoped REQ.
- ADR 0024's inbound paragraph records the follow-scoping and the
  two-REQ split.

- `FeedRequest.Limit` + frontend callers send it — the freeze's
  payload leg (All feed answered with 24k posts as one FFI JSON).

`go test ./cmd/hyfae_ffi/ ./pkg/v3/...` green (plus a new
TestStartEventPump_FollowScopesPostKinds proving the wire split);
frontend `dart analyze` clean (pre-existing infos only) and 126/126
tests pass. API.md / BACKEND_API.md regenerated (FeedRequest gained
`limit`).

## Comments

- Purge correctness depends on the follow graph being seeded first —
  verified ordering: `newNetworkPublisher` -> `v3engine.New` (follow
  Provision seeds `netFollows` from `follow_edges`) -> pump start.
- The pump's over-match principle is preserved: `DeliverEvent` keeps
  per-module filters authoritative; the wire REQ is just narrower.
- One risk noted: `GetOptimalRelays` only plans relays for authors
  whose outboxes the NetworkView knows. Authors with no known outbox
  contribute nothing to the plan, so the authors-scoped sub can still
  fall to the pinned+bootstrap fallback — where the authors filter on
  the REQ still scopes what the relay streams. The fallback remains
  correct, just less targeted.
