import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/ffi/hyfae_engine.dart';
import '../../shared/engine_provider.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/providers/session_data_cache.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'feed_controller_base.dart';
import 'feed_filter_provider.dart';
import 'feed_provider.dart';

class TagFeedQuery {
  const TagFeedQuery(this.tag, {this.authors});

  final String tag;
  final List<String>? authors;

  @override
  bool operator ==(Object other) =>
      other is TagFeedQuery &&
      other.tag == tag &&
      _authorsEqual(other.authors, authors);

  @override
  int get hashCode =>
      Object.hash(tag, authors == null ? null : Object.hashAll(authors!));
}

bool _authorsEqual(List<String>? a, List<String>? b) {
  if (identical(a, b)) return true;
  if (a == null || b == null || a.length != b.length) return false;
  for (var i = 0; i < a.length; i++) {
    if (a[i] != b[i]) return false;
  }
  return true;
}

final tagFeedProvider = NotifierProvider.autoDispose
    .family<TagFeedController, FeedState, TagFeedQuery>(
      (TagFeedQuery query) => TagFeedController(query),
    );

/// One tag's slice: the shared feed machinery lives in
/// [FeedControllerBase]; this class supplies the tag scope, the
/// composition dials' rank params, the build-time widen decision, and
/// the dial-move debounce.
class TagFeedController extends FeedControllerBase {
  TagFeedController(this.query);

  final TagFeedQuery query;
  String get tag => query.tag;
  bool surfaceLegLive = false;

  /// The engine captured at build: the dispose rule makes ref unsafe
  /// once the provider is disposing, and the drop leg runs exactly then.
  HyfaeEngine? _surfaceEngine;

  /// Debounce for dial-move re-requests: the sliders fire onChanged on
  /// every drag frame, and each post.feed on a cold tag opens WSS REQs
  /// to the relays — one gesture used to open dozens of concurrent
  /// REQs until relays answered 'too many concurrent REQs'. The dials'
  /// local preview stays live (the sheet renders its own draft); only
  /// the network ask waits for the gesture to settle.
  Timer? _filterDebounce;

  @override
  String get cacheKey => query.authors == null
      ? 'tag:$tag'
      : 'tag:$tag:authors:${Object.hashAll(query.authors!)}';

  /// The build-time (re)open's widen decision, captured by [onBuild]
  /// before the base fires the initial request: the throttle stamps its
  /// anchor first, so the flag (not the anchor) carries the decision.
  bool _widenPending = false;

  /// Explicit pull/button refresh: bypass the navigation throttle while the
  /// held page remains visible, and anchor the next navigation window.
  Future<void> refreshFromNetwork() {
    _widenPending = true;
    ref.read(sessionDataCacheProvider).write((
      'tag-widen',
      tag,
    ), DateTime.now());
    return refresh(isInitial: true);
  }

  @override
  Map<String, Object?> buildPayload({
    Map<String, Object?>? before,
    required int limit,
    bool isInitial = false,
  }) {
    // The dials re-meant as composition params (ticket 04's answer 4):
    // quality -> the soft floor, agreement -> the split, trust -> the
    // BoD share, recency -> the window. Neutral dials send the backend's
    // defaults by omitting the overrides — the neutral position is the
    // ticket's default composition (floor 0.4, BoD 0.3, even split,
    // window 30), not "unranked".
    final filter = ref.read(feedFilterProvider).filter;
    final Map<String, Object?> rank = filter.toRankParams();
    return <String, Object?>{
      'tag': tag,
      if (query.authors != null) 'authors': query.authors,
      if (filter.mediaOnly) 'hasMedia': true,
      if (rank.isNotEmpty) 'rank': rank,
      // The reopen gesture (only on build): forces the backend's
      // thin-feed widen past its staleness gate.
      if (isInitial && _widenPending) 'widen': true,
      if (before != null) 'before': before,
    };
  }

  @override
  Map<String, Object?> buildCalendarPayload({required int limit}) =>
      <String, Object?>{
        'tags': <String>[tag],
        if (query.authors != null) 'authors': query.authors,
        'limit': limit,
      };

  @override
  void onBuild() {
    // The surface leg stands with the slice: the screen-scoped REQ's
    // lifetime is the screen's (the surface-following rendezvous).
    _surfaceEngine = ref.read(engineProvider);
    // The stand is deferred one microtask: the first widget frame must
    // read the leg as not-yet-live (the ask card renders; the gathering
    // card's spinner is permanently animating and would never let a
    // settle finish if it won the first frame). The leg itself is live
    // from the next tick on.
    Future.microtask(() {
      if (ref.mounted) unawaited(_standSurfaceLeg());
    });
    // The feed builder (main-functions ticket 04): the tag feed's
    // default experience is COMPOSED, not recency-stacked — the dials'
    // current positions ride every request as composition params, and
    // a dial move re-requests (live composition cannot be honored by
    // resorting a fixed batch). Debounced: one ask per settled gesture,
    // not one per drag frame.
    ref.listen(feedFilterProvider, (FeedFilterState? _, FeedFilterState next) {
      _filterDebounce?.cancel();
      _filterDebounce = Timer(const Duration(milliseconds: 300), () {
        if (ref.mounted) unawaited(refresh());
      });
    });
    // The build-time request is a (re)open of the tag: this provider is
    // autoDispose, so re-entering the slice rebuilds it, and the request
    // asks the relays for whatever is newest — the user's
    // Facebook-refresh gesture. Throttled to one widen per tag per five
    // minutes (and skipped while the held feed already has nothing to
    // widen past a fresh read): every slice re-entry used to fire a
    // want, and a returning reader opening several slices burned the
    // responders' discovery-emission budget (10 wants per hour from an
    // unknown-trust sender) BEFORE the want that carries the actual
    // catch-up — the offline-window comments the reader came back for —
    // got declined. The pull-to-refresh keeps its explicit,
    // one-at-a-time widen.
    // The session cache carries the held page and this anchor across
    // autoDispose rebuilds: the first build in a window widens, a re-entry
    // inside the window does not. Explicit gestures use refreshFromNetwork.
    final SessionDataCache cache = ref.read(sessionDataCacheProvider);
    final Object widenKey = ('tag-widen', tag);
    final DateTime now = DateTime.now();
    final DateTime? lastWiden = cache.read<DateTime>(widenKey);
    _widenPending =
        lastWiden == null ||
        now.difference(lastWiden) > const Duration(minutes: 5);
    if (_widenPending) cache.write(widenKey, now);
  }

  /// The surface leg (the surface-following rendezvous): this slice's
  /// realtime tags REQ onto the relays where the tag lives, stood when
  /// the slice opens and dropped when it disposes. The posts arrive
  /// through the ordinary ingest, so the next refresh picks them up.
  Future<void> _standSurfaceLeg() async {
    // Fire-and-forget by design: the leg's lifetime is the slice's, and
    // the send's return value carries nothing the slice needs. Awaiting
    // the round trip would only make teardown race the test zone and
    // logout race the engine's own leg teardown.
    _surfaceEngine = ref.read(engineProvider);
    unawaited(
      _surfaceEngine!
          .send(
            EngineRequest(
              requestId: EngineHelper.nextRequestId(),
              module: BackendEndpoints.netModule,
              operation: BackendEndpoints.netSurfaceStand,
              type: EngineOperationType.command,
              payload: {
                'id': 'tag:$tag',
                'kinds': [1, 31923],
                'tags': [tag],
              },
            ),
          )
          .then((_) => surfaceLegLive = true)
          .catchError((Object _) => false),
    );
  }

  Future<void> _dropSurfaceLeg() async {
    if (!surfaceLegLive) return;
    surfaceLegLive = false;
    final HyfaeEngine? engine = _surfaceEngine;
    if (engine == null) return;
    // Best-effort cleanup: a closed engine (test teardown, process
    // exit) must not crash dispose — the engine's own surface legs die
    // with the connection anyway.
    unawaited(
      engine
          .send(
            EngineRequest(
              requestId: EngineHelper.nextRequestId(),
              module: BackendEndpoints.netModule,
              operation: BackendEndpoints.netSurfaceDrop,
              type: EngineOperationType.command,
              payload: {'id': 'tag:$tag'},
            ),
          )
          .catchError((Object _) => 0),
    );
  }

  @override
  void onControllerDispose() {
    _filterDebounce?.cancel();
    // The surface leg drops with the slice: the screen-scoped REQ's
    // lifetime is the screen's (the surface-following rendezvous).
    _dropSurfaceLeg();
  }
}
