import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/local_event.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../shared/providers/session_data_cache.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import 'feed_page_size.dart';
import 'post_ingested_signal_provider.dart';
import 'feed_profile_backfill.dart';
import 'feed_provider.dart';
import 'hidden_feed_summary.dart';

/// The shared machinery behind the feed controllers: subscription
/// lifecycle, request-id staleness guard, page-size management, the
/// append-merge, and the error-result handling. Each controller supplies
/// its payload shape and cache key; the base owns everything the seven
/// siblings used to copy-paste (and drift on).
///
/// Subclasses override [buildPayload] to shape their request and
/// [cacheKey] to select their page-cache slot. The [onResult] hook
/// fires after the state update for controllers that need post-write
/// bookkeeping (the All feed's profile backfill).
abstract class FeedControllerBase extends Notifier<FeedState> {
  StreamSubscription<EngineEvent>? _subscription;
  int? _latestRequestId;
  int _pageSize = defaultFeedPageSize;
  bool _appending = false;
  int _calendarGeneration = 0;
  final FeedIngestRefresh _ingestRefresh = FeedIngestRefresh();

  /// The page-cache slot this controller reads and writes.
  String get cacheKey;

  /// Builds the request payload for one page read. The base adds
  /// `limit` and `before` — subclasses add their scope fields, and
  /// [isInitial] marks the build-time (re)open read (the tag feed's
  /// widen decision rides on it).
  Map<String, Object?> buildPayload({
    Map<String, Object?>? before,
    required int limit,
    bool isInitial = false,
  });

  /// The same scope expressed for calendar.feed. Null disables event reads;
  /// tag-shaped controllers override this instead of implementing another
  /// fetch/merge/cache lifecycle.
  Map<String, Object?>? buildCalendarPayload({required int limit}) => null;

  /// Post-write bookkeeping after the state update. The default runs
  /// the kind-0 profile backfill; controllers with extra needs call
  /// super.afterResult(parsed) plus their own work.
  void afterResult(List<Post> parsed) {
    backfillProfiles(parsed);
  }

  /// The kind-0 profile backfill every feed controller inherits
  /// (kind-0-profiles ticket 03): an npub-fallback author costs one
  /// network ask per session, and the re-read fires through this
  /// controller's own refresh so the ingested name renders now.
  final Set<String> _profileAsked = <String>{};

  void backfillProfiles(List<Post> parsed) {
    unawaited(
      backfillFeedProfiles(ref, parsed, _profileAsked, () async {
        await refresh();
      }),
    );
  }

  /// Extra dispose work (the tag controller's filter debounce).
  void onControllerDispose() {}

  /// Build-time extras (the tag controller's filter listener and widen
  /// throttle). Called before the initial request fires.
  void onBuild() {}

  @override
  FeedState build() {
    final HyfaeEngine engine = ref.read(engineProvider);
    _subscription = engine.events.listen(_onEvent);
    ref.onDispose(() {
      final int? requestId = _latestRequestId;
      if (requestId != null) {
        unawaited(
          cancelHyfaeRequest(engine, requestId).catchError((Object error) {
            debugPrint('$runtimeType cancel failed: $error');
          }),
        );
      }
      _subscription?.cancel();
      _calendarGeneration++;
      onControllerDispose();
    });
    onBuild();
    ref.listen(postIngestedSignalProvider, (_, _) {
      if (ref.mounted) {
        unawaited(_ingestRefresh.run(() => ref.mounted, () => _requestFeed()));
      }
    });
    final FeedState? held = ref
        .read(sessionDataCacheProvider)
        .read<FeedState>(cacheKey);
    unawaited(_requestFeed(isInitial: true));
    return held?.copyWith(loading: false) ?? const FeedState(loading: true);
  }

  /// Records the viewport-computed page size and refreshes when it grew.
  void setPageSize(int size) {
    if (size <= _pageSize) {
      _pageSize = size;
      return;
    }
    _pageSize = size;
    unawaited(refresh());
  }

  /// Re-runs the feed query.
  Future<void> refresh({bool isInitial = false}) {
    state = state.copyWith(loading: true);
    return _requestFeed(isInitial: isInitial);
  }

  /// The scroll-to-bottom read: asks for the next page past the wire's
  /// cursor and appends it.
  Future<void> loadMore() async {
    if (state.loading || !state.pageHasMore) return;
    final Map<String, Object?>? cursor = state.pageCursor;
    if (cursor == null) return;
    _appending = true;
    state = state.copyWith(loading: true);
    await _requestFeed(before: cursor);
  }

  Future<void> _requestFeed({
    Map<String, Object?>? before,
    bool isInitial = false,
  }) async {
    final int requestId = EngineHelper.nextRequestId();
    final int? previousRequestId = _latestRequestId;
    _latestRequestId = requestId;
    final HyfaeEngine engine = ref.read(engineProvider);
    if (previousRequestId != null) {
      try {
        await cancelHyfaeRequest(engine, previousRequestId);
      } on Object catch (error) {
        debugPrint('$runtimeType superseded cancel failed: $error');
      }
    }
    if (!ref.mounted) return;
    try {
      await engine.send(
        EngineRequest(
          requestId: requestId,
          module: BackendEndpoints.postModule,
          operation: BackendEndpoints.postFeedGet,
          type: EngineOperationType.query,
          payload: <String, Object?>{
            ...buildPayload(
              before: before,
              limit: _pageSize,
              isInitial: isInitial,
            ),
            // Backend latest-wins scope: the newest read for this feed
            // supersedes older work, and its derived jobs share this owner.
            '_intent': 'feed:$cacheKey',
          },
        ),
      );
    } catch (e) {
      // Named rather than silent. The held page stays: a failed read
      // never blanks the feed. _appending clears too — a load-more whose
      // send threw would poison the next head refresh into a merge.
      debugPrint('$runtimeType fetch failed: $e');
      if (_latestRequestId == requestId) _latestRequestId = null;
      _appending = false;
      state = state.copyWith(loading: false);
    }
  }

  void _onEvent(EngineEvent event) {
    if (event.module == BackendEndpoints.calendarModule) {
      if (event.operation == 'event.ingested' &&
          buildCalendarPayload(limit: _pageSize) != null) {
        unawaited(_refreshEvents(append: false));
      }
      return;
    }
    if (event.module != BackendEndpoints.postModule) return;
    if (event.operation != BackendEndpoints.postFeedGet) {
      // Other post-module events (the All feed's own-post
      // create/repost refetch) ride the hook.
      onOtherEvent(event);
      return;
    }
    if (event.type == 'error') {
      // The engine can answer a feed read with an error result carrying
      // the same requestId: the send succeeded, so no catch runs. Held
      // posts stay (a failed read never blanks the feed).
      if (event.requestId == null || event.requestId != _latestRequestId) {
        return;
      }
      _appending = false;
      _latestRequestId = null;
      state = state.copyWith(loading: false);
      return;
    }
    if (event.type != 'result') return;
    if (event.requestId == null || event.requestId != _latestRequestId) {
      return;
    }
    _latestRequestId = null;
    // An in-flight event can be delivered in the same window the
    // autoDispose family disposes this instance — guard the state write
    // the same way the fetch paths do.
    if (!ref.mounted) return;
    final List<dynamic> rawPosts = event.payload['posts'] as List? ?? [];
    final List<Post> parsed = rawPosts
        .map(
          (raw) =>
              PostSerializer.fromJson((raw as Map).cast<String, Object?>()),
        )
        .toList(growable: false);
    final bool appending = _appending;
    _appending = false;
    final List<Post> merged = appending
        ? <Post>[
            ...state.posts,
            // Dedupe by id, keeping the held order: the page boundary's
            // tie-breaking is deterministic, but an ingest that landed
            // between the two reads can hand a held post back inside
            // the new page.
            ...parsed.where(
              (Post p) => !state.posts.any((Post held) => held.id == p.id),
            ),
          ]
        : parsed;
    state = state.copyWith(
      posts: merged,
      loading: false,
      hidden: HiddenFeedSummary.fromJson(event.payload['hidden']),
      pageHasMore: event.payload['hasMore'] as bool? ?? false,
      pageCursor: event.payload['nextCursor'] as Map<String, Object?>?,
      sparseLocality:
          (event.payload['sparseLocality'] as List? ?? const <Object?>[])
              .whereType<String>()
              .toList(growable: false),
    );
    ref.read(sessionDataCacheProvider).write(cacheKey, state);
    afterResult(parsed);
    unawaited(_refreshEvents(append: appending));
  }

  Future<void> _refreshEvents({required bool append}) async {
    final Map<String, Object?>? payload = buildCalendarPayload(
      limit: _pageSize,
    );
    final int generation = ++_calendarGeneration;
    if (payload == null) {
      if (state.events.isNotEmpty) {
        state = state.copyWith(events: const <LocalEvent>[]);
        ref.read(sessionDataCacheProvider).write(cacheKey, state);
      }
      return;
    }
    try {
      final Map<String, Object?> response = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.calendarModule,
            operation: BackendEndpoints.calendarFeed,
            payload: payload,
            retries: 2,
          );
      if (!ref.mounted || generation != _calendarGeneration) return;
      final List<LocalEvent> parsed =
          (response['events'] as List? ?? const <Object?>[])
              .whereType<Map>()
              .map((row) => LocalEvent.fromJson(row.cast<String, Object?>()))
              .toList(growable: false);
      final List<LocalEvent> merged = append
          ? <LocalEvent>[
              ...state.events,
              ...parsed.where(
                (event) => !state.events.any((held) => held.id == event.id),
              ),
            ]
          : parsed;
      state = state.copyWith(events: merged);
      ref.read(sessionDataCacheProvider).write(cacheKey, state);
    } on Object catch (error) {
      // Calendar expansion is optional: a module/read failure never erases
      // the post page or previously held events.
      debugPrint('$runtimeType calendar fetch failed: $error');
    }
  }

  /// Other post-module events (the All feed's own-post create/repost
  /// refetch). No-op by default.
  void onOtherEvent(EngineEvent event) {}
}
