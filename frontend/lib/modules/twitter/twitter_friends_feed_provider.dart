import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'feed_page_size.dart';
import 'twitter_feed_provider.dart';

/// The Friends tab's feed: posts by the people the local user follows
/// (ticket 25). Two ops, in the order the resolution rule settled:
/// `follow.list` resolves the followed set, then `post.feed{authors: …}`
/// filters posts by it — the post module stays ignorant of the social
/// graph, and Dart conforms to v3 rather than the backend growing a
/// followsFeed op. Follows, never friends: the glossary is emphatic the
/// two are different things.
final twitterFriendsFeedProvider =
    NotifierProvider.autoDispose<TwitterFriendsFeedController, TwitterFeedState>(
      TwitterFriendsFeedController.new,
    );

/// One author's posts (lvp-finishing ticket 04): the profile screen's
/// posts section, family-keyed by the viewed pubkey (null = self, the
/// profile screen's own viewingOther distinction). Backed by
/// `post.feed{authors: [pubkey]}` — the same seam the Friends tab
/// uses — so when the shelf-mentions track lands its `post.shelf` op
/// (author + optional tag filter over the same read), migrating is a
/// one-line op swap here.
final authorPostsProvider = NotifierProvider.autoDispose
    .family<AuthorPostsController, TwitterFeedState, String?>(
  (String? author) => AuthorPostsController(author),
);

class AuthorPostsController extends Notifier<TwitterFeedState> {
  AuthorPostsController(this.author);

  /// The viewed profile's pubkey, or null for the own profile — resolved
  /// to self's pubkey inside _fetch, since post.feed's authors filter
  /// always needs a concrete key.
  final String? author;

  @override
  TwitterFeedState build() {
    unawaited(_fetch());
    return const TwitterFeedState(posts: <Post>[], loading: true);
  }

  Future<void> _fetch() async {
    try {
      final engine = ref.read(engineProvider);
      String target = author ?? '';
      if (target.isEmpty) {
        // Own profile: resolve self's pubkey first.
        final identity = await EngineHelper.sendQuery(
          engine: engine,
          module: BackendEndpoints.identityModule,
          operation: BackendEndpoints.identityWhoami,
        );
        target = identity['pubkey']?.toString() ?? '';
      }
      if (target.isEmpty) {
        state = state.copyWith(posts: <Post>[], loading: false);
        return;
      }
      final payload = await EngineHelper.sendQuery(
        engine: engine,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.twitterFeedGet,
        payload: <String, Object?>{
            'authors': <String>[target],
            // Viewport-computed page (spec Q13), not a fixed 50.
            'limit': defaultFeedPageSize,
          },
      );
      final List<dynamic> rawPosts = payload['posts'] as List? ?? [];
      final List<Post> posts = rawPosts
          .map((raw) => PostSerializer.fromJson(
              (raw as Map).cast<String, Object?>()))
          .toList();
      state = state.copyWith(posts: posts, loading: false);
    } catch (_) {
      // Degrade to an empty section, never a stuck spinner.
      state = state.copyWith(posts: <Post>[], loading: false);
    }
  }
}

class TwitterFriendsFeedController extends Notifier<TwitterFeedState> {
  /// Viewport-computed page size (spec Q13), pushed in by the feed
  /// screen; defaultFeedPageSize until a widget has measured the
  /// viewport (build runs pre-layout).
  int _pageSize = defaultFeedPageSize;

  @override
  TwitterFeedState build() {
    unawaited(_requestInitialFeed());
    return const TwitterFeedState(posts: <Post>[], loading: true);
  }

  /// Records the viewport-computed page size and refreshes when it
  /// grew (a small default page under-fills the viewport).
  void setPageSize(int size) {
    if (size <= _pageSize) {
      _pageSize = size;
      return;
    }
    _pageSize = size;
    unawaited(_requestInitialFeed());
  }

  Future<void> _requestInitialFeed() async {
    try {
      final engine = ref.read(engineProvider);

      // 1. Resolve the followed set.
      final followed = await EngineHelper.sendQuery(
        engine: engine,
        module: BackendEndpoints.followModule,
        operation: BackendEndpoints.followList,
      );
      final List<String> authors =
          (followed['pubkeys'] as List? ?? <String>[])
              .map((dynamic pk) => pk as String)
              .toList();

      // 2. Ask for their posts. No follows yet (day-zero) is a plain
      // empty feed, not an error — an author-less request would be the
      // unfiltered firehose instead, which is the one thing this tab
      // must never show.
      if (authors.isEmpty) {
        state = state.copyWith(posts: <Post>[], loading: false);
        return;
      }
      final payload = await EngineHelper.sendQuery(
        engine: engine,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.twitterFeedGet,
        payload: <String, Object?>{
          'authors': authors,
          // Viewport-computed page (spec Q13): the screen pushes
          // feedPageSizeOf(context) in once it can measure; what fits
          // plus buffer, never a fixed over-ask.
          'limit': _pageSize,
        },
      );

      final List<dynamic> rawPosts = payload['posts'] as List? ?? [];
      final List<Post> posts = rawPosts
          .map((raw) => PostSerializer.fromJson(
              (raw as Map).cast<String, Object?>()))
          .toList();
      state = state.copyWith(posts: posts, loading: false);
    } catch (_) {
      // A failed resolution leaves the empty feed; the loading state is
      // cleared either way so the tab is never stuck on a spinner.
      state = state.copyWith(posts: <Post>[], loading: false);
    }
  }
}
