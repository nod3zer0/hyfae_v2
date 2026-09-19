# 22: Frontend honesty and error-surfacing hygiene

**What to build:** The frontend discipline that makes every other cutover
ticket's failures visible instead of silent. The v3 engine *does* answer every
bad request with an `error` event (`engine: unknown module "relay"
(forgotten import?)` was in fact sent for every `relay.*` call before anyone
noticed) — seven providers still discard it, and several write paths report
success unconditionally, which is worse than silence: the user is told a lie.
This ticket makes "a call that failed is visibly failed" true across the app,
*before* the vocabulary cutover tickets rewrite these same files. `relay_list_provider.dart`
was already converted (EngineHelper + awaited mutations + SnackBar surfacing +
`test/relay_list_provider_test.dart`) — it is the reference pattern, not scope.

**Blocked by:** None (can start immediately; must land before 26/28/29/31 touch the same files)

**Status:** done

- [x] The seven remaining hand-rolled `engine.send` + `firstWhere` + swallow
      providers are migrated to `EngineHelper.sendQuery/sendCommand` (subscribes
      before send, correlates by `requestId`, treats `error` as an answer):
      `dm/dm_chat_screen.dart`, `profile/network_provider.dart`,
      `profile/profile_screen.dart`, `twitter/twitter_compose_screen.dart`,
      `twitter/twitter_post_screen.dart`, `wot_history/wot_history_screen.dart`,
      `shared/providers/coverage_provider.dart`.
- [x] False-success paths fixed — no discarded `send()` result in any path with
      a success affordance: `tag_repair_sheet.dart:74` ("Tag repair submitted"),
      `add_context_sheet.dart:127` ("Linked … as context"),
      `profile_screen.dart:562` (unfollow reports nothing),
      `dm_chat_screen.dart:63` (message appears locally, never leaves).
- [x] Dead push-event handlers deleted (v3 has no push delivery — see 32):
      `comment.new` in `comment_thread_provider.dart:98`, `chat_update` +
      `type == 'event'` matches in `dm_chat_screen.dart:38`,
      `negotiation.update` in `relay_provider.dart:25` (its provider has zero
      consumers — remove the provider or the handler with it). Wiki/twitter-file
      push handlers are deleted by their cutover tickets (26/28), not here.
- [x] Media upload shows an honest unavailable state in compose instead of
      waiting the full 30 s timeout and silently dropping the attachment
      (`twitter_compose_screen.dart:161`) — lifted by 30 when the media plane lands.
- [x] Riverpod retry policy decided and applied where a permanently-failing
      provider would otherwise hammer the engine: default `retry` is bounded
      (10 attempts, ~30 s), which is correct-but-noisy for a module that doesn't
      exist yet — set `retry: (_, _) => null` (poll/invalidate on demand) on
      providers that have an explicit refresh path.
- [x] Global error hook in `main.dart` (`FlutterError.onError` +
      `PlatformDispatcher.onError`) logging to the Dart console — nothing
      vanishes silently even when a provider-level surface is missing.
- [x] `swarm.volunteer.start` cut — its only consumer is `swarm_settings_screen`'s
      volunteer toggle, and even the *old* `Service.Handle` switch never had the
      case (`unknown swarm operation: volunteer.start`); nothing volunteers in v3.
      Remove the call site and toggle. Recorded, not silently deleted: volunteering
      to seed/serve for others is a live future idea tied to the shelved
      pinning-service concept (`.scratch/common-vision/issues/09-p2p-scope.md`),
      to be re-raised as a real ticket if that surfaces.
- [x] Dead vocabulary pruned from `backend_endpoints.dart` (18 unreferenced
      constants incl. `twitterRefresh`, `relayNegotiationUpdate`,
      `swarmUploadRequest/UploadsList/PeersList`, the `wikiSearch/wikiEdit/
      wikiCreate/wikiHistory/wikiEndorse` "legacy" block) and dead request-builder
      classes deleted (`engine_request.dart` `GetTopicTreeRequest`/
      `AddContextRequest`, `wiki_context_requests.dart`
      `AttachWikiContextRequest` — all never instantiated).
- [x] Regression tests where behavior is observable without live modules:
      `MockHyfaeEngine` error-event → provider state surfaces error; no
      success-affordance path completes while an `error` event is in flight.

## Why first

Every cutover ticket rewrites providers that today would swallow its intermediate
failures; fixing honesty after remapping means editing the same files twice, and
fixing it after cutover means the cutover itself was unverifiable. The bug that
started this audit — relay-add "just vanishes, no log" — was four stacked
swallows, all in the frontend; this ticket removes the pattern class, not the
instance.

## Comments
