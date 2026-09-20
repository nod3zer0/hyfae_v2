# 35: Feed shows nothing + mobile "Null is not a subtype of type String" crash

**What to build:** A bug report, not a feature: the user added
`wss://nrl.ceskar.xyz` as a relay, but (a) no posts show in the feed even
after the add, and (b) the user's own posts don't appear either, and
(c) the mobile app shows an error "Null is not a subtype of type String"
(a Dart null-to-non-nullable-String cast failure — some provider is
reading a JSON field as `String` when the backend sends `null`).

**Blocked by:** 31 phase 2 (currently in progress — finish the DM module
first, then this).

**Status:** fixed (2026-09-20) — four distinct root causes, all addressed;
see "Fixes landed" below. Remaining known gap: none for the reported
symptoms; the mid-session replan swaps the pump with a brief un-subscribed
window (same as a relay outage), documented in replanNetPump.

## Investigation checklist

- [x] Reproduce locally: not needed — root-cause analysis found four
      structural bugs that fully explain every symptom without any relay
      being reachable (see below).
- [x] The "Null is not a subtype of type String" crash: root-caused. On
      Android the jniLibs `.so` was never installed (Makefile's android
      targets had never run successfully — build/android/* held only
      headers), so `DynamicLibrary.open` threw and bootstrap.dart
      *silently* fell back to MockHyfaeEngine. The mock answers every
      unknown request with an 'ack' echoing the request's own payload
      ({} for a query), EngineHelper treated 'ack' as success, and
      identityProvider's `payload['pubkey'] as String` on `{}` threw —
      the exact reported error, gating the whole app shell.
- [x] Feed empty even after adding a relay: root-caused twice over.
      (a) The All tab sends post.feed with only {'limit': 40} — no
      authors, no tag — which fell into the tag branch with tag "" and
      ran ListByTag("") = a join on note_tags where tag = '', matching
      nothing, ever, regardless of ingestion. (b) The pump's kinds-only
      filter produces an empty Rendezvous plan, and the empty-plan
      fallback dialed only DefaultBootstrapRelays — user pins were
      never consulted, at init or ever. relay.add persisted + dialed
      but nothing re-subscribed, this session or after restart.
- [x] Own posts not showing: (a) the All-tab bug above hid them from
      the feed even though they were stored; (b) GetPublishRelays for a
      day-zero post (no kind:10002 outbox, no followers, tag activity
      only) returned an empty plan, so post.create stored the note but
      published nowhere (Published: false) — the user was talking to
      themselves.
- [x] relay-add persistence + live re-plan: persistence was already
      covered (ticket 34); the live re-plan gap was real and is now
      closed (pump re-established on pins-changed).

## Fixes landed

1. **post.go handleFeed**: authors-empty AND tag-empty now returns
   ListByKind(Kind) — the "All" feed. Test:
   TestPost_UntaggedFeedListsAllPosts (local + ingested-over-wire).
2. **connection_manager.go Subscribe**: the empty-plan fallback now
   unions PinnedRelays() with DefaultBootstrapRelays before ranking.
   Tests: TestSubscribe_EmptyPlanIncludesPinnedRelays (new) +
   TestSubscribe_PlannedRelaysDoNotIncludeBootstrapFallback (fallback
   still strictly additive).
3. **relay.go GetPublishRelays**: pinned relays always join the publish
   plan, so a day-zero post leaves the node. Test:
   TestGetPublishRelays_PinnedRelaysFillEmptyDayZeroPlan.
4. **Live re-plan**: relay module gained OnPinsChanged (fired on every
   successful add/remove); the FFI composition root replaces the
   standard manifest's relay entry with a pre-made instance (the media
   module's pattern) and registers replanNetPump — tear the pump down
   and stand it up again so the new pin subscribes this session. In
   handleRemove, the callback fires BEFORE the SubCount disconnect
   check, so the pump's own subscription can't pin a removed relay's
   wire open. Test: TestPinnedRelayJoinsPumpWithoutRestart.
5. **Dart hardening**: EngineHelper.sendQuery now throws on an ack/empty
   payload for a query (the mock-fallback shape), identityProvider
   null-checks pubkey/npub with a legible error naming the shape
   problem, bootstrap.dart logs the load failure to stderr and exposes
   usingMockEngine, and app.dart renders a MOCK ENGINE banner in
   degraded mode. Tests updated: engine_helper_test (the old test
   pinned the buggy behavior), relay_list_provider_test (its mock
   needed a real relay.list response).
6. **Android .so**: `make android NDK_ROOT=~/Android/Sdk/ndk/27.0.12077973`
   built both ABIs and installed them into jniLibs — the Makefile default
   NDK (28.2.13676358) is not what this machine has; consider updating
   the default. Desktop .so rebuilt with the backend fixes too.

## Notes

Filed from a mid-session user message; the user will look at results
later. Anything ambiguous should be recorded here rather than asked.

Verification: full backend (28 v3 packages + cmd/hyfae_ffi) green,
frontend 92/92 green, analyzer at its 11-issue pre-existing baseline.
