import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'feed_controller_base.dart';
import 'feed_filter_provider.dart';
import 'feed_provider.dart';

final tagFeedProvider = NotifierProvider.autoDispose
    .family<TagFeedController, FeedState, String>(
  (String tag) => TagFeedController(tag),
);

/// One tag's slice: the shared feed machinery lives in
/// [FeedControllerBase]; this class supplies the tag scope, the
/// composition dials' rank params, the build-time widen decision, and
/// the dial-move debounce.
class TagFeedController extends FeedControllerBase {
  TagFeedController(this.tag);

  final String tag;

  /// The last widen this tag's controller issued (the widen throttle's
  /// window anchor): one network re-consult per five minutes per tag,
  /// not one per slice re-entry.
  DateTime? _lastWidenAt;

  /// Debounce for dial-move re-requests: the sliders fire onChanged on
  /// every drag frame, and each post.feed on a cold tag opens WSS REQs
  /// to the relays — one gesture used to open dozens of concurrent
  /// REQs until relays answered 'too many concurrent REQs'. The dials'
  /// local preview stays live (the sheet renders its own draft); only
  /// the network ask waits for the gesture to settle.
  Timer? _filterDebounce;

  @override
  String get cacheKey => 'tag:$tag';

  // Network-pooling ticket 11 (bug 02): the slice keeps its loaded
  // state across navigation — re-entering a tab re-renders instantly
  // from the held page instead of a blank re-fetch.
  @override
  bool get keepAlive => true;

  /// The build-time (re)open's widen decision, captured by [onBuild]
  /// before the base fires the initial request: the throttle stamps its
  /// anchor first, so the flag (not the anchor) carries the decision.
  bool _widenPending = false;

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
    final Map<String, Object?> rank =
        ref.read(feedFilterProvider).filter.toRankParams();
    return <String, Object?>{
      'tag': tag,
      if (rank.isNotEmpty) 'rank': rank,
      // The reopen gesture (only on build): forces the backend's
      // thin-feed widen past its staleness gate.
      if (isInitial && _widenPending) 'widen': true,
      if (before != null) 'before': before,
    };
  }

  @override
  void onBuild() {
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
    // build() has not set state yet — the held feed reads through the
    // previous instance's state, which an autoDispose rebuild does not
    // carry — so the gate is the throttle alone: first build widens
    // (fresh controller, stale anchor), a re-entry inside the window
    // does not.
    final DateTime now = DateTime.now();
    _widenPending = _lastWidenAt == null ||
        now.difference(_lastWidenAt!) > const Duration(minutes: 5);
    _lastWidenAt = now;
  }

  @override
  void onControllerDispose() {
    _filterDebounce?.cancel();
  }
}
