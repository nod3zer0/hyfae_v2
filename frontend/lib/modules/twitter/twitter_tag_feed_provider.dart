import 'dart:async';
import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../shared/engine_provider.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'feed_filter_provider.dart';
import 'feed_page_size.dart';
import 'hidden_feed_summary.dart';
import 'twitter_feed_provider.dart';

final twitterTagFeedProvider = NotifierProvider.autoDispose
    .family<TwitterTagFeedController, TwitterFeedState, String>(
  (String tag) => TwitterTagFeedController(tag),
);

class TwitterTagFeedController extends Notifier<TwitterFeedState> {
  TwitterTagFeedController(this.tag);

  final String tag;
  bool surfaceLegLive = false;
  StreamSubscription<EngineEvent>? _subscription;
  int _requestCounter = 0;

  /// The id of the newest feed request this controller issued. Results
  /// for older ids are stale — a fresh request superseded them — and
  /// must not overwrite the state the fresh one is about to fill.
  int? _latestRequestId;

  /// The last widen this tag's controller issued (the widen throttle's
  /// window anchor): one network re-consult per five minutes per tag,
  /// not one per slice re-entry.
  DateTime? _lastWidenAt;

  /// Debounce for dial-move re-requests: the sliders fire onChanged on
  /// every drag frame, and each post.feed on a cold tag opens WSS REQs
  /// to the relays — one gesture used to open dozens of concurrent
  /// REQs until relays answered 'too many concurrent REQs'. The
  /// dials' local preview stays live (the sheet renders its own
  /// draft); only the network ask waits for the gesture to settle.
  Timer? _filterDebounce;

  /// Viewport-computed page size (spec Q13), pushed in by the feed
  /// screen; defaultFeedPageSize until a widget has measured the
  /// viewport (build runs pre-layout).
  int _pageSize = defaultFeedPageSize;

  /// The surface leg (the surface-following rendezvous): this slice's
  /// realtime tags REQ onto the relays where the tag lives, stood when
  /// the slice opens and dropped when it disposes. The posts arrive
  /// through the ordinary ingest, so the next refresh picks them up.
  Future<void> _standSurfaceLeg() async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.netModule,
      operation: BackendEndpoints.netSurfaceStand,
      payload: {
        'id': 'tag:$tag',
        'kinds': [1],
        'tags': [tag],
      },
    ).then((_) {
      surfaceLegLive = true;
    });
  }

  Future<void> _dropSurfaceLeg() async {
    if (!surfaceLegLive) return;
    surfaceLegLive = false;
    // The onDispose context: the engine is captured at build (the
    // Riverpod dispose rule: ref is unsafe once the provider is
    // disposing).
    final engine = ref.read(engineProvider);
    await EngineHelper.sendCommand(
      engine: engine,
      module: BackendEndpoints.netModule,
      operation: BackendEndpoints.netSurfaceDrop,
      payload: {'id': 'tag:$tag'},
    );
  }

  @override
  TwitterFeedState build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    // Network-pooling ticket 11 (bug 02): the slice keeps its loaded state
    // across navigation — re-entering a tab re-renders instantly from the
    // held page instead of a blank re-fetch.
    ref.keepAlive();
    ref.onDispose(() {
      _subscription?.cancel();
      _filterDebounce?.cancel();
      // The surface leg drops with the slice: the screen-scoped REQ's
      // lifetime is the screen's (the surface-following rendezvous).
      _dropSurfaceLeg();
    });
    _standSurfaceLeg();
    // Cache-first (the live report): a rebuild seeds from the last
    // read's page, so an invalidate or re-entry renders the held posts
    // and the refresh appends — never an empty page behind an
    // in-flight read.
    final TwitterFeedState held = feedPageCache['tag:$tag'] ??=
        const TwitterFeedState();
    // The feed builder (main-functions ticket 04): the tag feed's
    // default experience is COMPOSED, not recency-stacked — the
    // dials' current positions ride every request as composition
    // params, and a dial move re-requests (live composition cannot
    // be honored by resorting a fixed batch). Debounced: one ask per
    // settled gesture, not one per drag frame.
    ref.listen(feedFilterProvider, (FeedFilterState? _, FeedFilterState next) {
      _filterDebounce?.cancel();
      _filterDebounce = Timer(const Duration(milliseconds: 300), () {
        if (ref.mounted) unawaited(refresh());
      });
    });
    // The build-time request is a (re)open of the tag: this provider
    // is autoDispose, so re-entering the slice rebuilds it, and the
    // request asks the relays for whatever is newest — the user's
    // Facebook-refresh gesture. Throttled to one widen per tag per
    // five minutes (and skipped while the held feed already has
    // nothing to widen past a fresh read): every slice re-entry used
    // to fire a want, and a returning reader opening several slices
    // burned the responders' discovery-emission budget (10 wants per
    // hour from an unknown-trust sender) BEFORE the want that carries
    // the actual catch-up — the offline-window comments the reader
    // came back for — got declined. The pull-to-refresh keeps its
    // explicit, one-at-a-time widen.
    // build() has not set state yet — the held feed reads through the
    // previous instance's state, which an autoDispose rebuild does not
    // carry — so the gate is the throttle alone: first build widens
    // (fresh controller, stale anchor), a re-entry inside the window
    // does not.
    final DateTime now = DateTime.now();
    final bool lastWidenStale =
        _lastWidenAt == null ||
        now.difference(_lastWidenAt!) > const Duration(minutes: 5);
    _lastWidenAt = now;
    unawaited(_requestTagFeed(widen: lastWidenStale));
    // Cache-first: the held page renders while the read flies.
    return held.copyWith(loading: held.posts.isEmpty);
  }

  /// Records the viewport-computed page size and refreshes when it
  /// grew (a small default page under-fills the viewport).
  void setPageSize(int size) {
    if (size <= _pageSize) {
      _pageSize = size;
      return;
    }
    _pageSize = size;
    unawaited(refresh());
  }

  /// Set while a load-more read is in flight: its result APPENDS to
  /// the held page instead of replacing it, and the flag flips back the
  /// moment the result lands (the stale-guard's own reset).
  bool _appending = false;

  Future<void> _requestTagFeed({bool widen = false, Map<String, Object?>? before}) async {
    // The dials re-meant as composition params (ticket 04's answer 4):
    // quality -> the soft floor, agreement -> the split, trust -> the
    // BoD share, recency -> the window. Neutral dials send the
    // backend's defaults by omitting the overrides — the neutral
    // position is the ticket's default composition (floor 0.4,
    // BoD 0.3, even split, window 30), not "unranked".
    final Map<String, Object?> rank =
        ref.read(feedFilterProvider).filter.toRankParams();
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
                'tag': tag,
                // Viewport-computed page (spec Q13): the screen pushes
                // feedPageSizeOf(context) in once it can measure; the
                // backend ceiling clamps the top.
                'limit': _pageSize,
                if (rank.isNotEmpty) 'rank': rank,
                // The reopen gesture (only on build): forces the
                // backend's thin-feed widen past its staleness gate.
                if (widen) 'widen': true,
                // The older-page cursor (the wire's nextCursor): the
                // load-more read's lower bound, the same shape the
                // Shelf read paginates with.
                if (before != null) 'before': before,
              },
            ),
          );
    } catch (e) {
      debugPrint('tag feed fetch failed: $e');
    }
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'post') return;
    if (event.operation == BackendEndpoints.twitterFeedGet &&
        event.type == 'result') {
      // Stale guard: only the newest request's result lands. The All
      // feed issues post.feed queries too (same module+operation), so
      // without matching on our own requestId a tag feed would also
      // consume the All feed's responses and vice versa.
      if (event.requestId == null || event.requestId != _latestRequestId) {
        return;
      }
      // An in-flight event can be delivered in the same window the
      // autoDispose family disposes this instance (a tag chip un-tap,
      // screen pop) — guard the state write the same way the fetch
      // paths do.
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
              // Dedupe by id, keeping the held order: the page
              // boundary's tie-breaking is deterministic, but an
              // ingest that landed between the two reads can hand a
              // held post back inside the new page.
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
      feedPageCache['tag:$tag'] = state;
    }
  }

  Future<void> refresh() async {
    state = state.copyWith(loading: true);
    await _requestTagFeed();
  }

  /// The scroll-to-bottom read (the pagination dead-end's fix): asks
  /// for the next held page past the wire's cursor and appends it. A
  /// feed whose last read carried no cursor contract does nothing —
  /// the scroll gesture then falls through to the network ask it
  /// always was.
  Future<void> loadMore() async {
    if (state.loading || !state.pageHasMore) return;
    final Map<String, Object?>? cursor = state.pageCursor;
    if (cursor == null) return;
    state = state.copyWith(loading: true);
    _appending = true;
    await _requestTagFeed(before: cursor);
  }

  int _nextRequestId() => ++_requestCounter;
}
