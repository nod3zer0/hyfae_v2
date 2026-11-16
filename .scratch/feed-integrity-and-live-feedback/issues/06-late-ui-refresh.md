# Late UI updates after background writes

Type: task

Status: implemented for the reported surfaces — profile/avatar rows and
tag-feed arrivals patch in place; the ask's arrival is an explicit
refresh signal.

## Problem

Many UI updates arrive late. The reader must leave the page, refresh by
navigating away and back, or restart the app to see data that an already
open surface should have shown.

## Required behavior

- Every backend write/event that changes a watched surface invalidates or
  patches the relevant provider immediately, without manual navigation.
- Engine events and FFI callbacks must be visible to the active surface
  before its next provider rebuild.
- No screen may rely on a build-time refresh alone.
- Background/profile/avatar/tag/feed changes must propagate to all open
  surfaces that display them.
- Tests must catch the "works after remount" regression class explicitly.

## Acceptance

- Adding a profile/avatar updates an already-open feed row without
  navigation.
- New/updated tag activity updates an already-open map or feed.
- Widget test proves an emitted event patches the already-built widget.
- No restart is needed for any provider-backed surface.

## Comments

## Implementation

- The profile cache's version tick already rebuilds `authorProfile` /
  `avatarAwareAuthor` rows; ticket 01's local-first read makes a held
  kind-0 land in that same path, and `profile.updated` patches an
  already-built row (identity gate test).
- A completed tag ask invalidates the open tag feed provider from the
  feed screen's `backfillStatusProvider` listener, so the arrival re-reads
  the slice without navigation.
- `postWikiContextProvider` remains an explicit-invalidation provider;
  its rebuild-on-profile-tick behavior was investigated but left
  unchanged after the probe did not isolate a safe cache contract.

## Verification

- `flutter test test/identity_gate_test.dart` — the "profile event
  patches the row in place" test proves an emitted notification updates
  an already-built feed row.
- `flutter test test/empty_tag_ask_test.dart` — the arrival event
  triggers a new `post.feed` read while the same screen stays mounted.

