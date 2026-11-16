# 02 — Tab loads serve persisted posts instantly

Status: resolved

## Problem (user report, 2026-11-16)

Every time the user opens tag, discover, friends, all — any of the feed tabs — it takes a long time to show anything, even if the tab was already opened before (so the posts are held locally). Each open appears to re-query the backend from zero and renders nothing until the answer arrives.

## Design direction

Two suspects, both must be checked:

1. **Provider state lifecycle**: if each tab navigation rebuilds the provider family (a fresh key per build — the exact bug class `MultiTagFeedKey` fixed for Home) or the provider is disposed on tab switch (AutoDispose), the previous answer is gone by the time the user returns.
2. **Backend read cost**: if the op re-queries SQLite from scratch per open (no result cache, or the wire round-trip is serial with rendering), the fix is to serve the persisted answer immediately (the notes ARE in the store — that is why it "should have posts") and refresh in the background.

The contract the user named: opening a previously-seen tab shows its posts immediately (locally held), with any network refresh landing after, visibly or silently.

## Acceptance

- Opening a tab whose content was already fetched renders its posts without a fresh backend round-trip gating the first frame.
- Navigating away and back does not discard previously loaded content.
- A cold tab (never opened) still loads normally with its existing loading state.

## Comments (implemented 2026-11-16)

All five feed slice providers (home, all already survived, friends, discovery, tag, multi-tag aggregate) call `ref.keepAlive()` in build — switching slices keeps the loaded page alive; re-entering a tab re-renders instantly from the held page. The tag slice's widen-on-every-build is gone: widen fires only on the build-time request (cold-start fallback), the standing tags REQ is the continuous source, and pull-to-refresh remains the explicit gesture.

Backend read cost was not the gating factor (the reads are SQLite-bounded); the delivery lifecycle was. The family-key discipline (MultiTagFeedKey) is untouched.