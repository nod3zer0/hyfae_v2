import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/notifications/action_failure_notifier.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'network_graph_provider.dart';
import '../../shared/providers/coverage_provider.dart';
import '../feed/friends_feed_provider.dart';
import '../feed/home_feed_provider.dart';

/// The follow list (ticket 25): who the local user follows, read
/// through the follow module's list op. This replaces the old
/// network.graph.get read against the never-existent "network" module —
/// the fake-fabricated graph data is gone with it.
///
/// A Follow is a one-way, public declaration of interest (kind-3).
/// Consumers that need "people I know" for chat pickup use this list.
///
/// The follow-timeout ticket made this a Notifier with optimistic
/// add/remove: the backend's local commit is authoritative and lands
/// in milliseconds, but the wire publish and the pump replan behind it
/// can be slow on a relay-restricted host — the UI applies the change
/// immediately and reconciles on the response. A failure rolls the
/// optimistic state back and files a notification-center row
/// (ActionFailureNotifier) so the error survives in history even if
/// the snackbar was missed.
final followsProvider =
    NotifierProvider<FollowsController, AsyncValue<List<String>>>(
      FollowsController.new,
    );

/// The public follow edges this device holds about one author. The
/// backend reads the same live NIP-02 graph as the network map; both
/// directions are sorted and may be empty when no list has arrived.
typedef PersonFollowGraph = ({List<String> following, List<String> followers});

final personFollowGraphProvider = FutureProvider.autoDispose
    .family<PersonFollowGraph, String>((ref, pubkey) async {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.followModule,
            operation: BackendEndpoints.followPerson,
            payload: <String, Object?>{'pubkey': pubkey},
            retries: 2,
          );
      List<String> keys(Object? raw) => <String>[
        for (final value in raw as List? ?? const <Object?>[])
          if (value is String && value.isNotEmpty) value,
      ];
      return (
        following: keys(payload['following']),
        followers: keys(payload['followers']),
      );
    });

/// The live refresh bridge (the staleness report: a new follow showed
/// on no surface until a logout/login rebuilt the providers). The
/// follow module pushes `follows.changed` — a presentation
/// notification, live-only — after every committed change (a local
/// add/remove or a remote kind-3 edition ingested); this listener
/// turns it into invalidations of every surface that READS the follow
/// set: the follow list itself, the network map's graph (its people
/// and edges derive from the follow table), and relay coverage (its
/// audience math is the follows' reach). One listener, not one per
/// surface — an invalidation is a mark-dirty, not a refetch, so an
/// unread surface pays nothing.
final followsChangedBridgeProvider = Provider<void>((ref) {
  final StreamSubscription<EngineEvent> sub = ref
      .read(engineProvider)
      .events
      .listen((EngineEvent event) {
        if (event.type != 'notification') return;
        if (event.module == BackendEndpoints.followModule &&
            event.operation == 'follows.changed') {
          ref.invalidate(followsProvider);
          ref.invalidate(personFollowGraphProvider);
          ref.invalidate(networkGraphProvider);
          ref.invalidate(coverageProvider);
          return;
        }
        // The own-write live refresh (the staleness report): self's own
        // create invalidates the author-feed family, so the own profile's
        // Posts tab re-reads the store the moment the write lands —
        // without waiting for a tag-slice pass to surface it. The family
        // (not one key) because the tag-filtered variants are separate
        // instances of the same staleness.
        if (event.module == BackendEndpoints.postModule &&
            event.operation == 'post.created') {
          ref.invalidate(authorPostsProvider);
          ref.invalidate(homeFeedProvider);
          ref.invalidate(friendsFeedProvider);
        }
      });
  ref.onDispose(sub.cancel);
});

class FollowsController extends Notifier<AsyncValue<List<String>>> {
  @override
  AsyncValue<List<String>> build() {
    unawaited(_refresh());
    return const AsyncValue<List<String>>.loading();
  }

  Future<void> _refresh() async {
    // Refresh-generation guard (comment_thread_provider's rule): the
    // provider can be disposed while the list query is in flight, and
    // a bare state= after dispose throws UnmountedRefException. The
    // generation also supersedes an in-flight refresh with the latest
    // one, so a slow older load never overwrites a newer result.
    final generation = ++_refreshGeneration;
    try {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.followModule,
            operation: BackendEndpoints.followList,
            payload: const <String, Object?>{'_priority': 'interactive'},
            // The boot window's ingest burst holds the store's single
            // connection; the default 4s budget dies mid-wait. A read
            // re-issues idempotently (demo-account ticket 07's rule), so
            // the burst costs one retry, not an error surface.
            retries: 2,
          );

      if (!ref.mounted || generation != _refreshGeneration) return;

      final Object? pubkeysRaw = payload['pubkeys'];
      final List<String> pubkeys = <String>[];
      if (pubkeysRaw is List) {
        for (final dynamic raw in pubkeysRaw) {
          final String pubkey = raw.toString();
          if (pubkey.isNotEmpty) {
            pubkeys.add(pubkey);
          }
        }
      }
      state = AsyncValue<List<String>>.data(pubkeys);
    } catch (e, st) {
      if (!ref.mounted || generation != _refreshGeneration) return;
      state = AsyncValue<List<String>>.error(e, st);
    }
  }

  int _refreshGeneration = 0;

  bool isFollowing(String pubkey) => state.value?.contains(pubkey) ?? false;

  /// Optimistically applies the follow, then reconciles with the
  /// engine. [target] is the display form named in any failure
  /// notification (a name, or the key spelling the user acted on).
  Future<void> follow(String pubkey, {String? target}) async {
    _applyOptimistic((follows) => follows..add(pubkey));
    try {
      await ref
          .read(engineProvider)
          .command(
            module: BackendEndpoints.followModule,
            operation: BackendEndpoints.followAdd,
            payload: {'pubkey': pubkey},
          );
      unawaited(_refresh()); // reconcile with the authoritative list
    } catch (e) {
      _applyOptimistic((follows) => follows..remove(pubkey));
      unawaited(
        ActionFailureNotifier.raise(
          ref.read(engineProvider),
          action: 'follow',
          target: target ?? pubkey,
          reason: e.toString(),
        ),
      );
      rethrow; // the caller still shows its inline snackbar
    }
  }

  /// Optimistically drops the follow, then reconciles. Same contract
  /// as [follow].
  Future<void> unfollow(String pubkey, {String? target}) async {
    _applyOptimistic((follows) => follows..remove(pubkey));
    try {
      await ref
          .read(engineProvider)
          .command(
            module: BackendEndpoints.followModule,
            operation: BackendEndpoints.followRemove,
            payload: {'pubkey': pubkey},
          );
      unawaited(_refresh());
    } catch (e) {
      _applyOptimistic((follows) => follows..add(pubkey));
      unawaited(
        ActionFailureNotifier.raise(
          ref.read(engineProvider),
          action: 'unfollow',
          target: target ?? pubkey,
          reason: e.toString(),
        ),
      );
      rethrow;
    }
  }

  void _applyOptimistic(List<String> Function(List<String>) mutate) {
    final List<String> current = state.value ?? const <String>[];
    if (current.isEmpty) {
      // No list yet (still loading or failed): the optimistic apply is
      // meaningless — skip it and let the refresh reconcile. (Empty is
      // the sentinel: a genuinely loaded empty list and the not-loaded
      // default are indistinguishable to the optimistic apply, and
      // adding to an unfetched list only to have the refresh overwrite
      // it is the same user-visible outcome as skipping.)
      return;
    }
    final List<String> next = List<String>.from(current);
    mutate(next);
    // The backend list is sorted; keep the optimistic view consistent
    // so list rendering does not jump between shapes.
    next.sort();
    state = AsyncValue<List<String>>.data(next);
  }
}
