import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/profile.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../profile/profile_service.dart';
import 'feed_page_size.dart';
import 'hidden_feed_summary.dart';

enum ShelfAskPhase { idle, waiting, coalesced, arrived, noResult, failed }

class ShelfRetrievalState {
  const ShelfRetrievalState({
    this.phase = ShelfAskPhase.idle,
    this.hasMore = false,
    this.nextCursor,
  });

  final ShelfAskPhase phase;
  final bool hasMore;
  final Map<String, Object?>? nextCursor;
}

class TwitterFeedState {
  const TwitterFeedState({
    this.posts = const <Post>[],
    this.loading = false,
    this.networkPending = false,
    this.hidden = const HiddenFeedSummary(),
    this.shelf = const ShelfRetrievalState(),
  });

  final List<Post> posts;
  final bool loading;
  // Mirror of post.feed's locally accepted bounded wait. It says nothing
  // about peer receipt, network response, or arrival; readiness has its own
  // exact-query observer. False for ordinary feeds never asking explicitly.
  final bool networkPending;
  final HiddenFeedSummary hidden;
  final ShelfRetrievalState shelf;

  TwitterFeedState copyWith({
    List<Post>? posts,
    bool? loading,
    bool? networkPending,
    HiddenFeedSummary? hidden,
    ShelfRetrievalState? shelf,
  }) {
    return TwitterFeedState(
      posts: posts ?? this.posts,
      loading: loading ?? this.loading,
      networkPending: networkPending ?? this.networkPending,
      hidden: hidden ?? this.hidden,
      shelf: shelf ?? this.shelf,
    );
  }
}

final twitterFeedProvider =
    NotifierProvider<TwitterFeedController, TwitterFeedState>(
      TwitterFeedController.new,
    );

class TwitterFeedController extends Notifier<TwitterFeedState> {
  StreamSubscription<EngineEvent>? _subscription;
  int _requestCounter = 0;

  /// The id of the newest feed request this controller issued: results
  /// for older (or foreign — the tag feeds share module+operation)
  /// requests must not overwrite this feed's state.
  int? _latestRequestId;

  /// Viewport-computed page size (spec Q13), pushed in by the feed
  /// screen once it can measure the viewport. Falls back to
  /// defaultFeedPageSize until then — build() runs before any widget
  /// has laid out, so the first request necessarily uses the default
  /// and the screen's setter supersedes it for every refresh after.
  int _pageSize = defaultFeedPageSize;

  @override
  TwitterFeedState build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(_requestInitialFeed());
    return const TwitterFeedState(posts: <Post>[], loading: true);
  }

  /// Records the viewport-computed page size and refreshes when it
  /// grew (a small default asked for less than the viewport can show;
  /// a bigger page fills the screen in one request instead of leaving
  /// it half-empty until the next refresh).
  void setPageSize(int size) {
    if (size <= _pageSize) {
      _pageSize = size;
      return;
    }
    _pageSize = size;
    unawaited(refreshFeed());
  }

  /// Re-runs the feed query — called after an action changes a post's
  /// on-screen aggregate (e.g. rating it through the compass), so the
  /// badges re-render from fresh data instead of the stale copy.
  Future<void> refreshFeed() => _requestInitialFeed();

  Future<void> _requestInitialFeed() async {
    final int requestId = _nextRequestId();
    _latestRequestId = requestId;
    try {
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: requestId,
              module: BackendEndpoints.postModule,
              operation: BackendEndpoints.twitterFeedGet,
              type: EngineOperationType.query,
              payload: <String, Object?>{
                // Viewport-computed page (spec Q13): the screen pushes
                // feedPageSizeOf(context) in as soon as it can measure;
                // the backend ceiling clamps the top.
                'limit': _pageSize,
              },
            ),
          );
    } catch (e) {
      // Keep local fallback data, named rather than silent.
      debugPrint('twitter feed refresh failed: $e');
    }
  }

  /// Deletes one of the user's own posts (post-lifecycle ticket 02):
  /// post.delete signs and publishes a NIP-09 kind:5 naming the post
  /// and removes it (plus its held comment tree) locally. Returns
  /// whether the engine applied the delete — false propagates a
  /// non-own-post or unheld-id error to the caller, which shows the
  /// failure snackbar. A publish-only failure still reports true:
  /// local state is authoritative, exactly like create.
  Future<bool> deletePost(String postId) async {
    try {
      final int requestId = _nextRequestId();
      // 'result' or 'error' only — no 'ack': unlike create's wait,
      // post.delete always answers with a payload (the delete
      // receipt), so an ack could only ever settle this early with
      // no data, which would read as a false success here.
      final Future<EngineEvent> result = ref
          .read(engineProvider)
          .events
          .firstWhere(
            (EngineEvent e) =>
                e.module == BackendEndpoints.postModule &&
                e.operation == BackendEndpoints.postDelete &&
                e.requestId == requestId &&
                (e.type == 'result' || e.type == 'error'),
          )
          .timeout(const Duration(seconds: 10));
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: requestId,
              module: BackendEndpoints.postModule,
              operation: BackendEndpoints.postDelete,
              type: EngineOperationType.command,
              payload: <String, Object?>{'id': postId},
            ),
          );
      final EngineEvent event = await result;
      if (event.type == 'error') {
        return false;
      }
      // The deleted post disappears from this feed's state right away
      // (the wire's re-fetch below reconciles the rest — engagement
      // counts on nearby posts, the removed comment tree — but the
      // optimistic removal is what makes the card vanish without
      // waiting on a round trip).
      state = state.copyWith(
        posts: state.posts
            .where((Post p) => p.id != postId)
            .toList(growable: false),
      );
      _requestInitialFeed();
      return true;
    } on TimeoutException {
      return false;
    }
  }

  /// Creates a post and returns its created id — the id the composer
  /// needs to chain compose-time translations (i18n ticket 10): each
  /// subsequent version's translateOf points at the previous one's
  /// id. Null when the create result did not carry a note (the
  /// local-first path answers a local placeholder id, so callers
  /// without a wire answer can still chain locally).
  Future<String?> createPost({
    required String content,
    List<String>? tags,
    List<MediaAttachment>? media,
    String? mentionsPostId,
    List<String>? mentionPubkeys,
    String? lang,
    String? translateOf,

    /// Not a thread parent: an editing/translation preserves the
    /// source's NIP-18 q target independently of its own edition link.
    String? quoteId,
  }) async {
    final String localId = 'local-${DateTime.now().microsecondsSinceEpoch}';
    final Post localPost = Post(
      id: localId,
      author: const Profile(pubkey: 'hyfae:me', nickname: 'you', wotScore: 4.0),
      content: content,
      timestamp: DateTime.now(),
      wotScore: 4.0,
      tags: tags ?? const [],
      media: media ?? const [],
      lang: lang,
      quoteId: quoteId,
    );
    state = state.copyWith(posts: <Post>[localPost, ...state.posts]);

    try {
      final int requestId = _nextRequestId();
      // Subscribed before send: a same-call engine (a test double, or
      // a fast FFI callback) would otherwise emit the result with
      // nobody listening — EngineHelper.sendRequest's own rule.
      final Future<EngineEvent> result = ref
          .read(engineProvider)
          .events
          .firstWhere(
            (EngineEvent e) =>
                e.module == BackendEndpoints.postModule &&
                e.operation == BackendEndpoints.twitterPostCreate &&
                e.requestId == requestId &&
                (e.type == 'result' || e.type == 'error' || e.type == 'ack'),
          )
          .timeout(const Duration(seconds: 10));
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: requestId,
              module: BackendEndpoints.postModule,
              operation: BackendEndpoints.twitterPostCreate,
              type: EngineOperationType.command,
              payload: <String, Object?>{
                'content': content,
                if (tags != null && tags.isNotEmpty) 'tags': tags,
                if (media != null && media.isNotEmpty)
                  'media': media.map((m) => m.toJson()).toList(),
                if (mentionsPostId != null && mentionsPostId.isNotEmpty)
                  'mentionsPostId': mentionsPostId,
                if (mentionPubkeys != null && mentionPubkeys.isNotEmpty)
                  'mentionPubkeys': mentionPubkeys,
                if (translateOf != null && translateOf.isNotEmpty)
                  'translateOf': translateOf,
                if (lang != null && lang.isNotEmpty) 'lang': lang,
                if (quoteId != null && quoteId.isNotEmpty) 'quoteId': quoteId,
              },
            ),
          );
      final EngineEvent event = await result;
      if (event.type == 'error') {
        // The local-first flow keeps the optimistic post in the feed
        // (it is real state, not a lie about the engine), but the
        // create itself failed — rethrow so the composer surfaces it
        // (its catch shows the snackbar). Returning localId here made
        // every failure invisible: the caller treated any non-null
        // id as success and popped the composer.
        throw Exception(event.payload['message'] ?? 'create failed');
      }
      // CreateResponse on the wire: {"note": {"ID": ...}, ...}. The
      // note's id chains the next translation.
      final Object? note = event.payload['note'];
      if (note is Map && note['ID'] is String) {
        return note['ID'] as String;
      }
      return localId;
    } on TimeoutException {
      // The optimistic post stays (the engine may still be processing;
      // a late wire note reconciles it on the next feed read), but the
      // composer must hear the failure — its catch shows the snackbar.
      rethrow;
    }
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'post') {
      return;
    }

    if (event.operation == BackendEndpoints.twitterPostCreate &&
        event.type == 'result') {
      // The optimistic local post above was built from the create response,
      // which reflects only what we uploaded. Re-fetching the feed (like the
      // repost handler below) replaces it with the stored, engagement-complete
      // post instead of trying to patch fields we don't have here.
      _requestInitialFeed();
    }

    if (event.operation == BackendEndpoints.twitterPostRepost &&
        event.type == 'result') {
      _requestInitialFeed();
    }

    if (event.operation == BackendEndpoints.twitterFeedGet &&
        event.type == 'result') {
      // Stale guard: the tag feeds issue post.feed queries under the
      // same module+operation (with a tag payload), and those results
      // are not this feed's — without matching our own requestId the
      // All feed would consume tag-feed responses and vice versa, and
      // a superseded in-flight result could overwrite a fresh one.
      if (event.requestId == null || event.requestId != _latestRequestId) {
        return;
      }
      final Object? posts = event.payload['posts'];
      final List<Post> parsed =
          (posts as List?)
              ?.whereType<Map>()
              .map(
                (Map item) =>
                    PostSerializer.fromJson(item.cast<String, Object?>()),
              )
              .toList(growable: false) ??
          <Post>[];
      state = state.copyWith(
        loading: false,
        posts: parsed,
        hidden: HiddenFeedSummary.fromJson(event.payload['hidden']),
      );
      unawaited(_backfillProfiles(parsed));
    }
  }

  /// kind-0-profiles ticket 03: an author whose nickname came back as
  /// the npub fallback (no ingested kind-0) is worth one network ask.
  /// Best-effort and off the critical path (the backend's boot-time
  /// fetch covers followed authors; this one catches the discovery
  /// ring's strangers).
  ///
  /// live-app-fixes ticket 05: the ask used to be fire-and-forget, so
  /// whatever it ingested rendered only after a restart or a lucky
  /// manual refresh. Now the feed re-reads once the fetch command
  /// acks, and [_profileAsked] breaks the loop that would otherwise
  /// create (re-read -> still-npub stranger -> ask again): one network
  /// ask plus one extra feed read per missing author per session.
  final Set<String> _profileAsked = <String>{};

  Future<void> _backfillProfiles(List<Post> posts) async {
    final Set<String> missing = <String>{};
    for (final Post post in posts) {
      // The serializer's fallback marks an unnamed author: its pubkey
      // renders as the short npub form. Asking for every author's
      // kind-0 would re-query the whole feed every refresh.
      if (post.author.nickname == null ||
          post.author.nickname!.startsWith('npub1')) {
        if (post.author.pubkey.isNotEmpty &&
            !post.author.pubkey.startsWith('hyfae:') &&
            !_profileAsked.contains(post.author.pubkey)) {
          missing.add(post.author.pubkey);
        }
      }
    }
    if (missing.isEmpty) {
      return;
    }
    _profileAsked.addAll(missing);
    await ProfileService.fetchMissing(
      engine: ref.read(engineProvider),
      pubkeys: missing.toList(growable: false),
    );
    if (!ref.mounted) {
      return;
    }
    // Re-read so whatever kind-0s the fetch ingested render now, not on
    // the next restart. The re-read's own backfill finds the same
    // pubkeys in _profileAsked and stops.
    await _requestInitialFeed();
  }

  int _nextRequestId() => ++_requestCounter;
}
