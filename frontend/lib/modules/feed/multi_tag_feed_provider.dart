import 'dart:async';
import '../../shared/engine/engine_helper.dart';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'feed_filter_provider.dart';
import 'feed_page_size.dart';
import 'hidden_feed_summary.dart';
import 'interest_profile_provider.dart';
import 'feed_provider.dart';

/// The multi-tag feed (pinned-tags overhaul ticket 11, changes B and
/// C): the aggregate tabs' `post.feed` over a SET of tags (any-of),
/// the backend's day-one Tags/MatchAll shape. Home has its own
/// provider because it unions followed authors with subscribed tags.
/// Kept beside the tag feed provider, its family sibling: the
/// single-tag controller is keyed by the tag string, this one is
/// keyed by the tag set itself (aggregates by their member list, so
/// editing members changes the family key and the feed rebuilds
/// fresh — and Home by its singleton below).
/// The family key, with structural equality.
///
/// The family used to be keyed by the raw `List<String>`, and the
/// callers build a fresh list every frame (`subscribedUnion` returns a
/// new List per build). Dart lists compare by identity, so every
/// rebuild minted a NEW provider: request, response, rebuild, new
/// list, new provider, forever — the Home slice with subscriptions and
/// the aggregate tabs request-stormed their own engine and never
/// settled into content (the integration-test screenshot pass caught
/// it as an eternally empty feed, where no widget test had ever looked:
/// the pinned-tags tests all ran the no-subscription path, where Home
/// collapses to All and the family is never watched).
///
/// Sorting a de-duplicated copy also makes the key order-insensitive,
/// which is the right semantics anyway: the tag SET is the feed.
class MultiTagFeedKey {
  MultiTagFeedKey(Iterable<String> tags)
    : tags = List<String>.unmodifiable((<String>{...tags}.toList()..sort()));

  final List<String> tags;

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) return true;
    if (other is! MultiTagFeedKey) return false;
    if (other.tags.length != tags.length) return false;
    for (int i = 0; i < tags.length; i++) {
      if (other.tags[i] != tags[i]) return false;
    }
    return true;
  }

  @override
  int get hashCode => Object.hashAll(tags);
}

final multiTagFeedProvider = NotifierProvider.autoDispose
    .family<MultiTagFeedController, FeedState, MultiTagFeedKey>(
      (MultiTagFeedKey key) => MultiTagFeedController(key.tags),
    );

class MultiTagFeedController extends Notifier<FeedState> {
  MultiTagFeedController(this.tags);

  final List<String> tags;
  StreamSubscription<EngineEvent>? _subscription;

  /// The id of the newest feed request this controller issued — the
  /// same stale guard every feed provider here carries.
  int? _latestRequestId;

  /// Debounce for dial-move re-requests (the tag feed's own rule: one
  /// ask per settled gesture, not one per drag frame).
  Timer? _filterDebounce;

  /// Viewport-computed page size (spec Q13), pushed in by the feed
  /// screen; defaultFeedPageSize until a widget has measured.
  int _pageSize = defaultFeedPageSize;

  @override
  FeedState build() {

    // Network-pooling ticket 11 (bug 02): the slice keeps its loaded state
    // across navigation — re-entering a tab re-renders instantly from the
    // held page instead of a blank re-fetch.
    ref.keepAlive();    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() {
      _subscription?.cancel();
      _filterDebounce?.cancel();
    });
    ref.listen(feedFilterProvider, (FeedFilterState? _, FeedFilterState next) {
      _filterDebounce?.cancel();
      _filterDebounce = Timer(const Duration(milliseconds: 300), () {
        if (ref.mounted) unawaited(refresh());
      });
    });
    unawaited(_requestFeed());
    return const FeedState(posts: <Post>[], loading: true);
  }

  void setPageSize(int size) {
    if (size <= _pageSize) {
      _pageSize = size;
      return;
    }
    _pageSize = size;
    unawaited(refresh());
  }

  /// Set while a load-more read is in flight: its result appends to
  /// the held page (the tag feed's own contract — the aggregate is one
  /// tags-union read, so one cursor pages it).
  bool _appending = false;

  Future<void> _requestFeed({Map<String, Object?>? before}) async {
    // The dials ride as composition params exactly as the tag feed's
    // do — an aggregate is composed by the same builder. The interest
    // profile's tagWeights ride the same rank block (feed tailoring):
    // the backend reorders WITHIN its pools by them — pool quotas
    // untouched, the echo-chamber guardrail. Fresh weights land with
    // the next refresh, not a re-request per bump: a rating or visit
    // shifting ordering is a slow signal, not a live one.
    final Map<String, Object?> rank = <String, Object?>{
      ...ref.read(feedFilterProvider).filter.toRankParams(),
    };
    final Map<String, double> tagWeights = ref
        .read(interestProfileProvider.notifier)
        .weightsMap();
    if (tagWeights.isNotEmpty) {
      rank['tagWeights'] = tagWeights;
    }
    final int requestId = _nextRequestId();
    _latestRequestId = requestId;
    try {
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: requestId,
              module: BackendEndpoints.postModule,
              operation: BackendEndpoints.postFeedGet,
              type: EngineOperationType.query,
              payload: <String, Object?>{
                'tags': tags,
                // Any-of (a post carrying any member matches) — the
                // union semantic both aggregates and Home want; the
                // all-of mode exists on the wire but no surface here
                // asks for it yet.
                'matchAll': false,
                'limit': _pageSize,
                if (rank.isNotEmpty) 'rank': rank,
                // The older-page cursor (the wire's nextCursor): the
                // load-more read's lower bound, the tag feed's own
                // contract.
                if (before != null) 'before': before,
              },
            ),
          );
    } catch (e) {
      // Named rather than silent, and the in-flight flags reset: a
      // load-more whose send threw left _appending set (the next head
      // refresh would merge instead of replace) and the spinner ran
      // forever, because the send's failure reaches no event handler.
      debugPrint('aggregate tag feed fetch failed: $e');
      _appending = false;
      state = state.copyWith(loading: false);
    }
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'post') return;
    if (event.operation == BackendEndpoints.postFeedGet &&
        event.type == 'error') {
      // An error result with our requestId must clear the spinner the
      // same way a result does — the send succeeded, so no catch runs.
      // Held posts stay (a failed read never blanks the feed).
      if (event.requestId == null || event.requestId != _latestRequestId) {
        return;
      }
      _appending = false;
      state = state.copyWith(loading: false);
      return;
    }
    if (event.operation == BackendEndpoints.postFeedGet &&
        event.type == 'result') {
      if (event.requestId == null || event.requestId != _latestRequestId) {
        return;
      }
      if (!ref.mounted) return;
      final List<dynamic> rawPosts = event.payload['posts'] as List? ?? [];
      final List<Post> posts = rawPosts
          .map((raw) => PostSerializer.fromJson(raw as Map<String, Object?>))
          .toList();
      final bool appending = _appending;
      _appending = false;
      final List<Post> merged = appending
          ? <Post>[
              ...state.posts,
              ...posts.where(
                (Post p) => !state.posts.any((Post held) => held.id == p.id),
              ),
            ]
          : posts;
      state = state.copyWith(
        posts: merged,
        loading: false,
        hidden: HiddenFeedSummary.fromJson(event.payload['hidden']),
        pageHasMore: event.payload['hasMore'] as bool? ?? false,
        pageCursor: event.payload['nextCursor'] as Map<String, Object?>?,
      );
    }
  }

  /// The scroll-to-bottom read (the tag feed's own contract): asks for
  /// the next held union page past the wire's cursor and appends it.
  Future<void> loadMore() async {
    if (state.loading || !state.pageHasMore) return;
    final Map<String, Object?>? cursor = state.pageCursor;
    if (cursor == null) return;
    state = state.copyWith(loading: true);
    _appending = true;
    await _requestFeed(before: cursor);
  }

  Future<void> refresh() async {
    state = state.copyWith(loading: true);
    await _requestFeed();
  }

  int _nextRequestId() => EngineHelper.nextRequestId();
}
