import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_endpoints.dart';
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

class TwitterFriendsFeedController extends Notifier<TwitterFeedState> {
  @override
  TwitterFeedState build() {
    unawaited(_requestInitialFeed());
    return const TwitterFeedState(posts: <Post>[], loading: true);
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
        payload: <String, Object?>{'authors': authors},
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
