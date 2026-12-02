# 14 — frontend: delete verified dead code + fix MockHyfaeEngine doc

Type: task
Status: resolved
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

## Answer (2026-12-02)
Deleted (each grep-verified zero readers before removal):
- wiki_home_screen.dart (393 lines, orphan; tab removed at app.dart).
- RelayMapScreen dead scaffold; the two test files repointed to the live RelayMapView (wrapped in a Scaffold — the deleted screen was their Material ancestor).
- storageProtectedProvider (the service method protectedInventory and its test stay — only the never-watched Riverpod cache goes).
- The aliases read chain: AliasEntry + aliasesForProvider + the ratingAliasesFor constant + moduleOps entry + tag_alias_sheet's stale invalidate line (zero consumers; the backend aliasesFor op stays registered — its wire-or-delete call is ticket 17's).
- Participation dead surface: ParticipationPeer.relayHelpBonus and ParticipationSide's requests/answered/declined (no renderer; the test fixtures' payload keys cleaned).
- TwitterFeedState.networkPending (writers everywhere, zero production readers — one test assertion dropped with it).
- _TagRail's never-used pinnedTags/tagCounts params (the class doc's own "not by any rail label" admission).
- Empty modules/friendship/ dir + the stale FriendshipController comment.
- MockHyfaeEngine's doc trap fixed: the header now says it is BOTH the test double and the degraded-mode fallback bootstrap ships (the old "tests only" was the cleanup trap).
Verification: dart analyze lib/ + test/ clean; relay_map 8/8, participation 4/4, load_more_shelf 2/2, friend_split 4/4 green.
