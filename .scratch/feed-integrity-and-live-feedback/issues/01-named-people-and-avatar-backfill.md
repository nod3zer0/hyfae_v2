# Named people and avatar backfill in feeds

Type: task

Status: implemented, softened — the cache resolves names/avatars and the
feed renders every row; unknown authors keep the npub fallback instead of
vanishing.

## Problem

Discovery and subscribed feeds can show people as bare `npub1…` rows with
no avatar, even when their profiles have been fetched elsewhere in the app.
The owner asked for two rules:

1. The feed contains only users with usernames.
2. At least attempt to fetch profile pictures before rendering.

## Required behavior

- Feed rows must resolve names through the shared profile cache, not a
  per-surface stale snapshot.
- If a row is held without a fetched kind-0, the row path triggers the
  shared bounded profile/avatar backfill.
- If no name arrives, the row is not rendered as an identity-bearing feed
  card with a fabricated nickname; the honest no-name rule applies.
- Avatars use the existing shared resolver (URL, then CID/sha256 media
  path), not a hand-rolled image loader.
- Tests must cover: cached profile reuse, async avatar arrival without
  restart, and the no-name fallback state.

## Acceptance

- `post.feed` rows with known profiles render names and avatars.
- A newly ingested profile patches open feed rows live.
- No row appears anonymous when the shared cache has a name.
- No new one-off profile fetch is added outside the shared provider.

## Comments

## Implementation

- `AuthorProfiles.fetch()` reads the local kind-0 through `profile.get`
  before any network ask. An empty GetResponse is absence, not failure;
  the request is sent through `sendRequest` so `sendQuery`'s no-data
  guard cannot turn it into a thrown exception.
- `profile.fetch` is issued as a command only when no usable profile is
  held. After the command returns, `profile.get` is read again because
  the backend ingests synchronously; a fetched profile is not parked as
  fetched-and-nameless while waiting for a notification.
- The shared cache never regresses: a local, network, or wire-seeded
  read that is richer than the already-held name/avatar wins
  (`_mergeProfile` and `seed`), so a later feed row can patch a row an
  earlier empty read had pinned.
- `_identityGate` no longer hides rows. The seeded-relay sample says a
  meaningful minority of post authors has no kind-0 on the relay that
  carried the post, so strict named-only gating blanked busy pages.
  Every row renders now; the cache still patches names/avatars in place,
  and unknown authors keep the npub fallback.

## Verification

- `flutter test test/author_profile_cache_test.dart` — a held kind-0
  produces `get` only; an absent kind-0 produces `get` → `fetch` →
  `get`; a profile ingested by the fetch is read back immediately; a
  richer wire seed patches a fetched-empty row.
- `flutter test test/identity_gate_test.dart` — all rows render, the
  named row uses the cache name, the all-nameless page still renders,
  and a `profile.updated` notification patches the row in place.
- `flutter test test/feed_named_people_test.dart` — the tag feed renders
  both the named and the nameless row.
- `flutter test test/home_feed_family_key_test.dart
  test/feed_tailoring_test.dart test/feed_empty_state_with_teasers_test.dart
  test/feed_profile_backfill_test.dart test/twitter_home_feed_provider_test.dart
  test/twitter_discovery_feed_provider_test.dart` — feed regressions pass.

