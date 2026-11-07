# 01: Load more Shelf history and comments

Type: task
Status: claimed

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
