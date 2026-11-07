import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'feed_page_size.dart';
import 'hidden_feed_summary.dart';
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

/// What the profile's posts section is reading (sketch-gaps ticket 02):
/// the viewed pubkey (null = self, the profile screen's own
/// viewingOther distinction) plus an optional tag filter — the
/// expertise cloud's chip tap selects it, and the posts list narrows to
/// the author's posts under that tag via the same `post.feed
/// {authors, tag}` intersection the tag feed uses.
typedef AuthorPostsQuery = ({String? author, String? tag});

/// One author's posts (lvp-finishing ticket 04): the profile screen's
/// posts section, family-keyed by the viewed pubkey (null = self, the
/// profile screen's own viewingOther distinction). Backed by
/// `post.feed{authors: [pubkey]}` — the same seam the Friends tab
/// uses — so when the shelf-mentions track lands its `post.shelf` op
/// (author + optional tag filter over the same read), migrating is a
/// one-line op swap here.
final authorPostsProvider = NotifierProvider.autoDispose
    .family<AuthorPostsController, TwitterFeedState, AuthorPostsQuery>(
  (AuthorPostsQuery query) => AuthorPostsController(query),
);

/// The tag currently filtering the profile's posts section
/// (sketch-gaps ticket 02), keyed by the viewed pubkey (null = self) so
/// two open profiles keep separate selections. null means no filter.
/// Set by the expertise cloud's chip taps, cleared by the filter banner
/// on the posts section.
final selectedProfileTagProvider = NotifierProvider.autoDispose
    .family<SelectedProfileTagController, String?, String?>(
  (String? author) => SelectedProfileTagController(author),
);

class SelectedProfileTagController extends Notifier<String?> {
  SelectedProfileTagController(this.author);

  /// The viewed profile's pubkey, or null for self — the family key.
  final String? author;

  @override
  String? build() => null;

  /// Selects [tag] (null clears), tap-to-toggle semantics handled by
  /// the caller.
  void select(String? tag) => state = tag;
}

class AuthorPostsController extends Notifier<TwitterFeedState> {
  AuthorPostsController(this.query);

  /// The viewed profile's pubkey (null for the own profile — resolved
  /// to self's pubkey inside _fetch, since post.feed's authors filter
  /// always needs a concrete key) and the optional tag filter from the
  /// expertise cloud.
  final AuthorPostsQuery query;

  /// Same disposed-ref guard as the friends controller: the profile
  /// screen can close while the whoami+feed round-trip is in flight
  /// (autoDispose), and an unguarded state write then throws.
  int _fetchGeneration = 0;

  String? get author => query.author;

  @override
  TwitterFeedState build() {
    unawaited(_fetch());
    return const TwitterFeedState(posts: <Post>[], loading: true);
  }

  Future<void> _fetch({bool askNetwork = false}) async {
    final generation = ++_fetchGeneration;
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
        if (!ref.mounted || generation != _fetchGeneration) return;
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
          // The expertise cloud's tag filter (sketch-gaps ticket 02):
          // post.feed intersects authors and tag backend-side; omit the
          // key entirely when unset so the request stays the unfiltered
          // author feed, not an explicit empty-string tag.
          if (query.tag != null && query.tag!.isNotEmpty)
            'tag': query.tag!,
          // Viewport-computed page (spec Q13), not a fixed 50.
          'limit': defaultFeedPageSize,
          // The "ask network" button's own fire (relays-as-trackers
          // ticket 21): omitted (never true) on an ordinary fetch, so
          // opening a profile never auto-asks — only an explicit tap
          // does, via askNetwork() below.
          if (askNetwork) 'askNetwork': true,
        },
      );
      if (!ref.mounted || generation != _fetchGeneration) return;
      final List<dynamic> rawPosts = payload['posts'] as List? ?? [];
      final List<Post> posts = rawPosts
          .map((raw) => PostSerializer.fromJson(
              (raw as Map).cast<String, Object?>()))
          .toList();
      state = state.copyWith(
        posts: posts,
        loading: false,
        networkPending: payload['pending'] as bool? ?? false,
        hidden: HiddenFeedSummary.fromJson(payload['hidden']),
      );
    } catch (_) {
      // Degrade to an empty section, never a stuck spinner.
      if (ref.mounted && generation == _fetchGeneration) {
        state = state.copyWith(posts: <Post>[], loading: false);
      }
    }
  }

  /// The "ask network" button's action: re-issues the fetch with
  /// askNetwork set, reaching Backfill.RequestProfile on the backend
  /// (ticket 21) — the two-phase want-list path, not just the feed's
  /// own one-shot relay widen. Safe to call repeatedly; the backend
  /// request is itself idempotent while a prior ask is still pending.
  Future<void> askNetwork() => _fetch(askNetwork: true);
}

class TwitterFriendsFeedController extends Notifier<TwitterFeedState> {
  /// Viewport-computed page size (spec Q13), pushed in by the feed
  /// screen; defaultFeedPageSize until a widget has measured the
  /// viewport (build runs pre-layout).
  int _pageSize = defaultFeedPageSize;

  /// Bumps on every _requestInitialFeed start: a result whose
  /// generation has been superseded (the page size grew mid-flight) is
  /// dropped, and a disposed provider's writes are skipped via
  /// ref.mounted — the unawaited fetch outliving the autoDispose tab
  /// used to throw "Cannot use the Ref ... after it has been disposed"
  /// (dm_provider's own guard pattern, applied here).
  int _refreshGeneration = 0;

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
    final generation = ++_refreshGeneration;
    try {
      final engine = ref.read(engineProvider);

      // 1. Resolve the followed set.
      final followed = await EngineHelper.sendQuery(
        engine: engine,
        module: BackendEndpoints.followModule,
        operation: BackendEndpoints.followList,
      );
      if (!ref.mounted || generation != _refreshGeneration) return;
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
      if (!ref.mounted || generation != _refreshGeneration) return;

      final List<dynamic> rawPosts = payload['posts'] as List? ?? [];
      final List<Post> posts = rawPosts
          .map((raw) => PostSerializer.fromJson(
              (raw as Map).cast<String, Object?>()))
          .toList();
      state = state.copyWith(
        posts: posts,
        loading: false,
        hidden: HiddenFeedSummary.fromJson(payload['hidden']),
      );
    } catch (_) {
      // A failed resolution leaves the empty feed; the loading state is
      // cleared either way so the tab is never stuck on a spinner.
      if (ref.mounted && generation == _refreshGeneration) {
        state = state.copyWith(posts: <Post>[], loading: false);
      }
    }
  }
}
