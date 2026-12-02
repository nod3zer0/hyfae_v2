# 14 — frontend: delete verified dead code + fix MockHyfaeEngine doc

Type: task
Status: open
Priority: P1
Source: review P1 frontend, M17, LOW 29

- Delete `wiki_home_screen.dart` (393 lines, zero refs, tab removed `app.dart:560-563`); then re-check `wiki_providers.dart` members that lost their last consumer.
- Delete dead `RelayMapScreen` (`relay_map_screen.dart:163-190`); repoint the two test files.
- Delete compat-with-no-senders: `hidden_feed_summary.dart:9-21` lenient decode (Go v3 always emits the field — asserted `hidden_log_test.dart:65-83`); `aliasesForProvider`/`AliasEntry`/`ratingAliasesFor` (`aliases_provider.dart:457-490`, `backend_endpoints.dart:224`).
- Dead surface batch: `storageProtectedProvider`, `RelayMapModel.selfPubkey/publishTargets/pins`, `ParticipationPeer.relayHelpBonus` + `ParticipationSide.requests/answered/declined`, `TwitterFeedState.networkPending`, `_TagRail` unused params; empty `modules/friendship/` dir; stale `FriendshipController` comment (`dm_provider.dart:89`); dead `WidgetRef ref` fields (`profile_screen.dart:492,1309`); unreachable branches (`twitter_compose_screen.dart:336,581`, `account_gate.dart:244-252`).
- Fix `MockHyfaeEngine` doc (`hyfae_engine.dart:10-12` says "tests only" but `bootstrap.dart:72-96` ships it as degraded-mode fallback) before someone deletes the import and white-screens the failure path.
- Rename retired `core`/`swarm` transport namespaces (`hyfae_event_bridge.dart:88`, `wasm_hyfae_engine.dart:153`, `mock_hyfae_engine.dart:48`) to `transport`/`ffi`.

Acceptance: `flutter analyze` clean; test suite green after deletions.

## Comments

### 2026-12-02 — part 1 landed
wiki_home_screen, RelayMapScreen (+ test repoint), storageProtectedProvider deleted. Remaining: aliases API batch, participation/dead-surface batch, MockHyfaeEngine doc.
