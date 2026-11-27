import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import 'feed_page_size.dart';
import 'hidden_feed_summary.dart';
import 'trending_objects_provider.dart';
import 'twitter_feed_provider.dart';


/// The family key: one object per slice, structural equality so a
/// re-open reuses the held page (the MultiTagFeedKey lesson — a fresh
/// key per build mints a new provider and a request storm).
final twitterObjectFeedProvider = NotifierProvider.autoDispose
    .family<TwitterObjectFeedController, TwitterFeedState, ObjectRef>(
  (ObjectRef target) => TwitterObjectFeedController(target),
);

/// The object feed slice (the objects feature): posts carrying the
/// object — an r-tagged URL or an imeta sha256 — exactly the tag
/// controller's contract minus what an object slice does not have: no
/// composition dials (the backend's object branch is a recency read),
/// no network widen (relays are queried by tag and author, and no
/// object-scoped query exists — the slice is honestly local, like the
/// census behind it). A blocked object answers empty from the backend;
/// this controller renders the empty state, the block's own shape.
class TwitterObjectFeedController extends Notifier<TwitterFeedState> {
  TwitterObjectFeedController(this.target);

  final ObjectRef target;
  StreamSubscription<EngineEvent>? _subscription;
  int _requestCounter = 0;
  int? _latestRequestId;
  bool _appending = false;

  /// Viewport-computed page size (spec Q13), pushed in by the feed
  /// screen; defaultFeedPageSize until a widget has measured the
  /// viewport (build runs pre-layout).
  int _pageSize = defaultFeedPageSize;

  @override
  TwitterFeedState build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.keepAlive();
    ref.onDispose(() {
      _subscription?.cancel();
    });
    // Cache-first (the tag controller's rule): a rebuild seeds from the
    // last read's page, so a re-entry renders the held posts and the
    // refresh appends — never an empty page behind an in-flight read.
    final TwitterFeedState held =
        feedPageCache['object:$target'] ??= const TwitterFeedState();
    unawaited(_requestObjectFeed());
    return held.copyWith(loading: held.posts.isEmpty);
  }

  void setPageSize(int size) {
    if (size <= _pageSize) {
      _pageSize = size;
      return;
    }
    _pageSize = size;
    unawaited(refresh());
  }

  Future<void> _requestObjectFeed(
      {Map<String, Object?>? before}) async {
    final int requestId = _nextRequestId();
    _latestRequestId = requestId;
    try {
      await ref.read(engineProvider).send(
            EngineRequest(
              requestId: requestId,
              module: BackendEndpoints.postModule,
              operation: BackendEndpoints.twitterFeedGet,
              type: EngineOperationType.query,
              payload: <String, Object?>{
                'objects': <Object?>[
                  <String, Object?>{'kind': target.kind, 'value': target.value},
                ],
                'limit': _pageSize,
                if (before != null) 'before': before,
              },
            ),
          );
    } catch (e) {
      debugPrint('object feed fetch failed: $e');
    }
  }

  void _onEvent(EngineEvent event) {
    if (event.module != BackendEndpoints.postModule) return;
    if (event.operation == BackendEndpoints.twitterFeedGet &&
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
      feedPageCache['object:$target'] = state;
    }
  }

  Future<void> refresh() async {
    state = state.copyWith(loading: true);
    await _requestObjectFeed();
  }

  Future<void> loadMore() async {
    if (state.loading || !state.pageHasMore) return;
    final Map<String, Object?>? cursor = state.pageCursor;
    if (cursor == null) return;
    state = state.copyWith(loading: true);
    _appending = true;
    await _requestObjectFeed(before: cursor);
  }

  int _nextRequestId() => ++_requestCounter;
}
