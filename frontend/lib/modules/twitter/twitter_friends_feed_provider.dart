import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/backfill_status_provider.dart';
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
    NotifierProvider.autoDispose<
      TwitterFriendsFeedController,
      TwitterFeedState
    >(TwitterFriendsFeedController.new);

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

  bool get _waiting => state.shelf.phase == ShelfAskPhase.waiting;
  bool _askStarting = false;
  String? _pendingQueryId;
  String? _resolvedAuthor;

  void _proofOfIdentity(String signedInPubkey) {
    if (signedInPubkey.isEmpty) {
      throw ArgumentError.value(
        signedInPubkey,
        'signedInPubkey',
        'the real signed-in identity is required for this action',
      );
    }
  }

  @override
  TwitterFeedState build() {

    // Network-pooling ticket 11 (bug 02): the slice keeps its loaded state
    // across navigation — re-entering a tab re-renders instantly from the
    // held page instead of a blank re-fetch.
    ref.keepAlive();    ref.listen<Map<String, BackfillQueryStatus>>(backfillStatusProvider, (
      _,
      statuses,
    ) {
      _observeStatuses(statuses);
    });
    unawaited(_readPage());
    return const TwitterFeedState(posts: <Post>[], loading: true);
  }

  void _observeStatuses(Map<String, BackfillQueryStatus> statuses) {
    if (!ref.mounted) return;
    final queryId = _pendingQueryId;
    final status = queryId == null ? null : statuses[queryId];
    if (status?.state == BackfillState.completed) {
      _pendingQueryId = null;
      state = state.copyWith(
        networkPending: false,
        shelf: ShelfRetrievalState(
          phase: ShelfAskPhase.arrived,
          hasMore: state.shelf.hasMore,
          nextCursor: state.shelf.nextCursor,
        ),
      );
      // Local page expansion never arrives here. Only a stored-content
      // readiness notification is allowed to label the network as useful.
      unawaited(_readPage(cursor: state.shelf.nextCursor));
    } else if (status?.state == BackfillState.settled && _waiting) {
      _pendingQueryId = null;
      state = state.copyWith(
        networkPending: false,
        shelf: ShelfRetrievalState(
          phase: ShelfAskPhase.noResult,
          hasMore: state.shelf.hasMore,
          nextCursor: state.shelf.nextCursor,
        ),
      );
    }
  }

  Future<String> _targetAuthor() async {
    if (author != null && author!.isNotEmpty) return author!;
    final resolved = _resolvedAuthor;
    if (resolved != null && resolved.isNotEmpty) return resolved;
    final identity = await EngineHelper.sendQuery(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.identityModule,
      operation: BackendEndpoints.identityWhoami,
    );
    _resolvedAuthor = identity['pubkey']?.toString() ?? '';
    return _resolvedAuthor!;
  }

  Future<void> _readPage({
    Map<String, Object?>? cursor,
    bool askNetwork = false,
    bool appendPage = true,
  }) async {
    final generation = ++_fetchGeneration;
    try {
      final target = await _targetAuthor();
      if (!ref.mounted || generation != _fetchGeneration) return;
      if (target.isEmpty) {
        state = state.copyWith(
          loading: false,
          networkPending: false,
          shelf: askNetwork || state.shelf.phase == ShelfAskPhase.failed
              ? const ShelfRetrievalState(phase: ShelfAskPhase.failed)
              : state.shelf,
        );
        return;
      }
      final payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.twitterFeedGet,
        payload: <String, Object?>{
          'authors': <String>[target],
          if (query.tag != null && query.tag!.isNotEmpty) 'tag': query.tag!,
          'includeRead': true,
          'limit': defaultFeedPageSize,
          if (cursor != null) 'before': cursor,
          if (askNetwork) 'askNetwork': true,
        },
      );
      if (!ref.mounted || generation != _fetchGeneration) return;
      final rawPosts = payload['posts'] as List? ?? const [];
      final page = rawPosts
          .map(
            (raw) =>
                PostSerializer.fromJson((raw as Map).cast<String, Object?>()),
          )
          .toList();
      final held = <String, Post>{
        if (cursor != null)
          for (final post in state.posts) post.id: post,
        for (final post in page) post.id: post,
      };
      final rawCursor = payload['nextCursor'];
      final nextCursor = rawCursor is Map
          ? rawCursor.cast<String, Object?>()
          : page.isNotEmpty
          ? <String, Object?>{
              'createdAt': page.last.timestamp.millisecondsSinceEpoch ~/ 1000,
              'eventId': page.last.id,
            }
          : null;
      var phase = state.shelf.phase;
      var queryId = payload['queryId']?.toString();
      if (askNetwork) {
        phase = queryId == null || queryId.isEmpty
            ? ShelfAskPhase.failed
            : ShelfAskPhase.waiting;
        if (phase == ShelfAskPhase.waiting) {
          _pendingQueryId = queryId;
          final observed = ref.read(backfillStatusProvider)[queryId];
          if (observed == null) {
            ref.read(backfillStatusProvider.notifier).markStarted(queryId!);
          } else if (observed.state == BackfillState.completed) {
            phase = ShelfAskPhase.arrived;
            _pendingQueryId = null;
          }
        }
      } else if (payload['pending'] == true && _waiting) {
        // Preserve the query whose baseline the app already owns. An ordinary
        // local read is not promotion to a new discovery attempt.
        queryId = _pendingQueryId;
      }
      // The explicit ask shares the boundary of the page just revealed. Its
      // response updates retrieval state only; appending that same page again
      // would advance the cursor past rows the reader has not seen.
      final retainsVisibleBoundary =
          !appendPage && cursor != null && page.isNotEmpty;
      state = state.copyWith(
        posts: appendPage ? held.values.toList(growable: false) : state.posts,
        loading: false,
        networkPending: phase == ShelfAskPhase.waiting,
        hidden: HiddenFeedSummary.fromJson(payload['hidden']),
        shelf: ShelfRetrievalState(
          phase: phase,
          hasMore: retainsVisibleBoundary || payload['hasMore'] == true,
          nextCursor: retainsVisibleBoundary ? cursor : nextCursor,
        ),
      );
    } catch (_) {
      // Keep the held page: a failed local read is never permission to erase it.
      if (ref.mounted && generation == _fetchGeneration) {
        state = state.copyWith(
          loading: false,
          networkPending: false,
          shelf: ShelfRetrievalState(
            phase: askNetwork ? ShelfAskPhase.failed : state.shelf.phase,
            hasMore: state.shelf.hasMore,
            nextCursor: state.shelf.nextCursor,
          ),
        );
      }
    }
  }

  /// Reveals one held 15-post page before consent or a network request. A new
  /// discovery attempt then uses that page's visible older cursor; its response
  /// updates retrieval state without appending the same held page twice. Consent
  /// belongs to the caller's action-type policy, and refusal cannot undo the
  /// local expansion. While waiting, local taps never replace the open baseline.
  Future<void> loadMore({
    required String signedInPubkey,
    required Future<bool> Function() confirm,
  }) async {
    _proofOfIdentity(signedInPubkey);
    if (_askStarting) return;
    _askStarting = true;
    try {
      final cursor = state.shelf.nextCursor;
      if (cursor != null) await _readPage(cursor: cursor);
      if (!ref.mounted || _waiting) return;
      if (!await confirm() || !ref.mounted) return;
      await _readPage(
        cursor: state.shelf.nextCursor,
        askNetwork: true,
        appendPage: false,
      );
    } finally {
      _askStarting = false;
    }
  }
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
      final List<String> authors = (followed['pubkeys'] as List? ?? <String>[])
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
          .map(
            (raw) =>
                PostSerializer.fromJson((raw as Map).cast<String, Object?>()),
          )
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
