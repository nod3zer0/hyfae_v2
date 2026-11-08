# 01: Load more Shelf history and comments

Type: task
Status: resolved

## Prerequisite

The complete owner-approved design is
[main-functions-readiness ticket 09](../../main-functions-readiness/issues/09-load-more-wantlist-buttons.md).
Its numbered decisions, corrections, `## Answer`, and confirmed public
seams are the contract; this ticket does not reopen those choices.
The main-functions-readiness map deliberately produces decisions rather
than implementation deliverables, so delivery belongs here.

## Deliverable

Implement the approved behavior in vertical test-first slices:

- Extend the public `post.feed` read with stable timestamp/event-ID older
  pages, preserving the existing initial 15-post scope and the interface
  for clients that omit a cursor.
- Add explicit older Shelf retrieval with the approved author/tag/kind-1
  same-second-inclusive want, scoped query IDs, protected baselines, and
  immediate and backend-side duplicate suppression.
- Replace the profile's duplicate compact rendering with one rich Shelf
  whose trailing action reveals held older pages immediately and observes
  pending network retrieval without conflating the two.
- Keep complete comment threads visible and add the trailing explicit ask
  by root reference.
- Expose inline accepted/failed/waiting and retryable no-new-network-content
  states, share the query ID with the notification center, and retain
  background ingestion across navigation and the UI settlement window.
- Replace the globally persisted want consent with per-action-type,
  per-signed-in-identity, per-app-session consent, used by Shelf, comments,
  search, and wiki initial and trailing explicit actions. Never import the
  legacy stored affirmative as fresh session consent.
- Preserve the existing public `post.shelf` operation and existing callers
  that do not opt into the new pagination fields.

Use tokenized Flutter typography and colors, localization, real disabled
states, accessible semantics, and ordinary icons rather than emoji. Preserve
licensed-UI conventions in modified files; do not format unrelated files.

## Confirmed verification seams

- The public `post.feed` older-page contract and explicit network retrieval.
- The public `comment.list` root-reference retrieval contract.
- The actual wire want-list, including scope and duplicate behavior.
- Frontend widgets/controllers and the consent interaction through a fake
  engine, including observer-visible query/status behavior and identity
  separation. Synthetic timers are UI windows only, never proof of network
  completion.

Reveal exactly what each test exercises. Do not claim live-network or
browser acceptance for unit/widget coverage. A separately evidenced live
peer/relay run remains coordinated with main-functions-readiness ticket 06.

## Answer

Implemented on 2026-11-08.

- `post.feed` now exposes stable `(timestamp, event ID)` older-page cursors,
  `hasMore`, and scoped retrieval status without changing the initial 15-post
  page or the public `post.shelf` operation. Single-author full-history Shelf
  reads opt into `includeRead` and retain strict chronological order, so hot
  posts and already-read rows cannot move across a cursor. Other personalized
  feeds retain their existing ordering and read filtering.
- Explicit Shelf wants preserve author, optional tag, kind 1, and an inclusive
  cursor second. Their query identity and original baseline survive coalescing.
  Readiness is emitted only for newly ingested matching content and remains
  observable after navigation or the 30-second display settlement.
- The profile has one rich Shelf. Each tap reveals one held page before consent
  or network I/O; refusal still reveals it, a later failed ask preserves it,
  and the network-only response cannot append or skip another held page.
- Threads preserve all held replies and ask by root reference with unified
  kind-1111 comments. A reused backend-pending query reports that the earlier
  request is still running and no new request was sent; exact-query readiness
  still resolves it, while a later cleared request permits a fresh attempt.
- Inline status, retry, localized copy, notification-center query navigation,
  immediate duplicate suppression, and identity/action/session-scoped memory-
  only consent are wired through the existing public seams. Rejection or
  dismissal publishes nothing and stores no consent verdict.

Verification:

- `go test -tags=sqlite_fts5` passed for `pkg/v3/network`,
  `pkg/v3/modules/post`, `pkg/v3/modules/comment`, and `cmd/hyfae_ffi`.
  Focused race-enabled Shelf/reply tests passed in the first three packages;
  `go vet` passed and the changed Go files are `gofmt`-clean.
- Focused Dart analysis found no issues in the changed implementation and test
  files. The full Flutter suite passed all 770 tests, including public cursor
  and serialized-want coverage, fake-engine controller/widget observations,
  consent isolation, design-doctrine guards, and token contrast tests.

These checks do not establish browser rendering, real accessibility-tree
behavior, responsive/overflow behavior, or live peer receipt and response. A
broader race run also failed in go-nostr real-hub connection/close tests,
including healer and WebSocket dialer cases. No baseline comparison established
those failures as pre-existing; they remain a separate unresolved verification
limitation, while the focused retrieval race tests passed.
