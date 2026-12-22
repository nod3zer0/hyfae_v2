import 'dart:async';

import './feed_filter_provider.dart';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/local_event.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import 'feed_page_size.dart';
import 'hidden_feed_summary.dart';
import 'trending_objects_provider.dart';
import 'feed_provider.dart';

/// Home is the union surface: posts from people the viewer follows plus
/// posts carrying any subscribed tag. Friends stays the follow-only
/// slice, so Home is where the two interests merge.
///
/// The backend's post.feed op cannot express the union in one request
/// (Authors is an intersection with Tag, not an OR), so this provider
/// issues the two bounded reads and merges them client-side: dedup by
/// note id, newest-first, one page.

/// The home union's family key: the subscribed tag set AND the
/// subscribed object set (the objects feature). Structural equality on
/// both lists — a fresh key per build mints a new provider and a
/// request storm (the MultiTagFeedKey lesson), so the lists must
/// compare element-wise.
class HomeFeedKey {
  const HomeFeedKey(this.tags, this.objects);

  final List<String> tags;
  final List<ObjectRef> objects;

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) return true;
    if (other is! HomeFeedKey) return false;
    if (other.tags.length != tags.length ||
        other.objects.length != objects.length) {
      return false;
    }
    for (int i = 0; i < tags.length; i++) {
      if (other.tags[i] != tags[i]) return false;
    }
    for (int i = 0; i < objects.length; i++) {
      if (other.objects[i] != objects[i]) return false;
    }
    return true;
  }

  @override
  int get hashCode =>
      Object.hash(Object.hashAll(tags), Object.hashAll(objects));
}

final homeFeedProvider = NotifierProvider.autoDispose
    .family<HomeFeedController, FeedState, HomeFeedKey>(
      (HomeFeedKey key) => HomeFeedController(key.tags, key.objects),
    );

/// The union pages the home controllers have held, typed (the Join-
/// clears-the-page carry): when a subscribe widens the union, the new
/// key mints a new controller whose [feedPageCache] slot is empty, and
/// the page cleared to a spinner. Subscriptions only add, so every
/// post a narrower union held survives into the wider one — this map
/// lets the new controller find the superseded page and seed from it.
/// Keys are structurally compared [HomeFeedKey]s, never parsed strings.
final Map<HomeFeedKey, FeedState> homeUnionPageCache =
    <HomeFeedKey, FeedState>{};

/// Removes every held revision of a deleted calendar event before invalidated
/// controllers reseed from the session caches. Without this, a rebuilt feed
/// repaints the deleted card from [feedPageCache] or [homeUnionPageCache].
void removeDeletedEventFromFeedCaches(LocalEvent deleted) {
  FeedState purge(FeedState state) => state.copyWith(
    events: state.events
        .where(
          (event) =>
              event.id != deleted.id && event.coordinate != deleted.coordinate,
        )
        .toList(growable: false),
  );

  feedPageCache.updateAll((_, state) => purge(state));
  homeUnionPageCache.updateAll((_, state) => purge(state));
}

/// The live-ingest counter (the "optimistic feed" ask): bumps every
/// time the engine's posts handler reports new bytes landed
/// (post.ingested, throttled backend-side to one signal per window).
/// The home feed listens and re-reads the store — the read IS the
/// optimistic render; the signal only says when there is new material.
/// A counter, not a bool: two signals inside one listener's scheduler
/// microtask must both count, and listeners compare nothing.
final postIngestedSignalProvider = NotifierProvider<PostIngestedSignal, int>(
  PostIngestedSignal.new,
);

class PostIngestedSignal extends Notifier<int> {
  @override
  int build() {
    final StreamSubscription<EngineEvent> sub = ref
        .read(engineProvider)
        .events
        .listen(_onEvent);
    ref.onDispose(sub.cancel);
    return 0;
  }

  void _onEvent(EngineEvent event) {
    if (event.type != 'notification') return;
    final isPost =
        event.module == BackendEndpoints.postModule &&
        event.operation == 'post.ingested';
    final isCalendar =
        event.module == BackendEndpoints.calendarModule &&
        event.operation == 'event.ingested';
    if (!isPost && !isCalendar) return;
    state = state + 1;
  }
}

Set<String> _mergeSparseLocality(
  Set<String>? current,
  Map<String, Object?> payload,
) {
  final branch = (payload['sparseLocality'] as List? ?? const <Object?>[])
      .whereType<String>()
      .toSet();
  return current == null ? branch : current.intersection(branch);
}

class HomeFeedController extends Notifier<FeedState> {
  HomeFeedController(this.tags, this.objects);

  final List<String> tags;

  /// The subscribed object set (the objects feature): the home union's
  /// third branch — one object-filtered read, merged like the others.
  final List<ObjectRef> objects;

  int _pageSize = defaultFeedPageSize;
  int _refreshGeneration = 0;
  Future<void>? _quietRead;
  bool _quietReadPending = false;

  // The ingest-driven re-read's backoff (the 00:52 live run's storm
  // driver): a backfill burst delivers a post.ingested per window and
  // each one fired a full multi-branch read — during a write storm
  // every one of those reads burned its ladder, and the NEXT signal
  // re-fired immediately, an unthrottled read stream competing with
  // the writes it was trying to show. After a failed quiet re-read
  // the next signals are held off for the backoff window; a manual
  // refresh (the user pulled, the tab re-entered) always runs.
  DateTime _quietReadBlockedUntil = DateTime.fromMillisecondsSinceEpoch(0);

  /// The held-page cache key: tags AND objects — two different
  /// subscription sets must never share a page.
  late final String _cacheKey =
      'home:${tags.join(',')}:'
      '${objects.map((ObjectRef target) => target.toString()).join(',')}';

  @override
  FeedState build() {
    // The build-time request widens (the tag slice's own pattern): a
    // fresh node's subscribed tags read empty until the tags REQ
    // delivers, and the widen pulls the relays' answer on the first
    // open. refresh() never widens — the standing tags REQ is the
    // continuous source, widen is the cold-start fallback
    // (network-pooling ticket 11, bug 01).
    unawaited(_requestFeed(widen: true));
    // Network-pooling ticket 11 (bug 02): the slice keeps its loaded
    // state across navigation — re-entering a tab re-renders instantly
    // from the held page instead of a blank re-fetch.
    ref.keepAlive();
    // The optimistic-backfill signal (the live-ingest ask): reads
    // answer from the local store, so when the engine reports new
    // bytes LANDED (a throttled post.ingested notification from the
    // posts subscription handler — one per window, never one per
    // event), a quiet re-read picks up whatever arrived while this
    // slice was open, without a pull-to-refresh and without waiting
    // for a navigation. The provider reads; the signal only says when.
    ref.listen(postIngestedSignalProvider, (_, _) {
      if (ref.mounted) unawaited(_refreshHeadQuietlySingleFlight());
    });
    // Cache-first (the live report): the held union page renders while
    // the two reads fly.
    // The subscription-widen carry (the Join-clears-the-page report):
    // joining a tag widens the union and mints a NEW key whose cache
    // slot is empty; the superseded controller's held posts are all
    // members of the wider union (subscriptions only add), so the
    // nearest narrower page seeds this one and the incoming refresh
    // re-reads the top against the real wider scope.
    final FeedState carried = _carryFromWiderUnion();
    final FeedState seeded = feedPageCache[_cacheKey] ?? carried;
    return (homeUnionPageCache[HomeFeedKey(tags, objects)] = seeded).copyWith(
      loading: seeded.posts.isEmpty,
    );
  }

  /// The nearest earlier page whose union this key's union CONTAINS:
  /// same objects, tags a superset of the earlier tags. Subscriptions
  /// only add — a join adds one tag — so the superseded controller's
  /// held posts all survive into the wider scope. An empty state when
  /// nothing qualifies (the cold start, where there is legitimately
  /// nothing to carry).
  FeedState _carryFromWiderUnion() {
    final HomeFeedKey self = HomeFeedKey(tags, objects);
    FeedState? best;
    for (final MapEntry<HomeFeedKey, FeedState> entry
        in homeUnionPageCache.entries) {
      final HomeFeedKey earlier = entry.key;
      if (earlier == self) continue;
      if (!earlier.objects.every(self.objects.contains)) continue;
      if (!earlier.tags.every(self.tags.contains)) continue;
      final FeedState candidate = entry.value;
      if (candidate.posts.isEmpty) continue;
      if (best == null || candidate.posts.length > best.posts.length) {
        best = candidate;
      }
    }
    return best ?? const FeedState();
  }

  void setPageSize(int size) {
    if (size <= _pageSize) {
      _pageSize = size;
      return;
    }
    _pageSize = size;
    unawaited(refresh());
  }

  /// The per-branch load-more cursors (the home union's pagination):
  /// the authors read and the tags read each own a wire cursor, and a
  /// load-more asks BOTH branches past their own bounds, merging the
  /// pages the same way the first page merged. Either branch saying
  /// "another held page exists" keeps the feed's hasMore alive.
  Map<String, Object?>? _authorsCursor;
  Map<String, Object?>? _tagsCursor;
  Map<String, Object?>? _objectsCursor;
  Map<String, Object?>? _allCursor;
  bool _authorsHasMore = false;
  bool _tagsHasMore = false;
  bool _objectsHasMore = false;
  bool _allHasMore = false;

  /// Set while a load-more read is in flight: its batch APPENDS to the
  /// held posts instead of replacing them. The union path built its
  /// merged list from this call's fetches alone, so a scroll replaced
  /// the held page with just the new batch — page 1 vanished under the
  /// reader.
  bool _appending = false;

  Future<void> refresh() async {
    // A refresh re-fetches NEW posts: without nulling the cursors, the
    // branches' `before` bounds still pointed at the last load-more's
    // position and the "refresh" paged OLDER instead of re-reading the
    // top.
    _authorsCursor = null;
    _tagsCursor = null;
    _objectsCursor = null;
    _allCursor = null;
    _authorsHasMore = _tagsHasMore = _objectsHasMore = _allHasMore = false;
    _appending = false;
    state = state.copyWith(loading: true);
    await _requestFeed();
  }

  /// Runs at most one quiet read, retaining one trailing rerun for ingest
  /// that arrived while it was active. Generation guards still decide which
  /// result may paint; this gate decides which backend work may exist.
  Future<void> _refreshHeadQuietlySingleFlight() {
    final Future<void>? current = _quietRead;
    if (current != null) {
      _quietReadPending = true;
      return current;
    }
    final Future<void> run = _drainQuietReads();
    _quietRead = run;
    return run;
  }

  Future<void> _drainQuietReads() async {
    try {
      do {
        _quietReadPending = false;
        await _refreshHeadQuietly();
        if (ref.mounted && _quietReadPending) {
          // Ingest keeps arriving during slow WASM reads. An immediate
          // catch-up loop keeps the store permanently busy; leave one idle
          // gap so queued foreground work can run before the latest refresh.
          await Future<void>.delayed(homeQuietReadInterReadGap);
        }
      } while (ref.mounted && _quietReadPending);
    } finally {
      _quietRead = null;
    }
  }

  /// The ingest signal's re-read: quieter than a refresh — no spinner
  /// (the reader never asked for anything), the held posts stay until
  /// the merged page replaces them. The branch cursors reset the same
  /// way refresh's do: the read is the page top, not the next page.
  Future<void> _refreshHeadQuietly() async {
    if (state.loading) return; // a refresh/load-more is already flying
    if (DateTime.now().isBefore(_quietReadBlockedUntil)) {
      return; // the last quiet read failed; hold off (the storm's backoff)
    }
    _authorsCursor = null;
    _tagsCursor = null;
    _objectsCursor = null;
    _allCursor = null;
    _authorsHasMore = _tagsHasMore = _objectsHasMore = _allHasMore = false;
    _appending = false;
    final int failedBefore = _quietReadFailures;
    await _requestFeed();
    if (_quietReadFailures > failedBefore) {
      // The read burned: back off before the next ingest signal re-fires.
      _quietReadBlockedUntil = DateTime.now().add(homeQuietReadBackoff);
    }
  }

  int _quietReadFailures = 0;

  /// The quiet re-read's backoff window. One failed read during a
  /// write storm holds the signal-driven re-reads off this long —
  /// long enough for a burst to drain, short enough that the feed
  /// still updates within seconds of the storm ending. The ladder
  /// itself (3 attempts × 4s) already spans ~12s per failed read.
  static const Duration homeQuietReadBackoff = Duration(seconds: 8);

  /// Minimum idle gap before a queued ingest catch-up becomes another read.
  /// This is between drain iterations, not a dropped update: the next read
  /// observes every post that landed during the gap.
  static const Duration homeQuietReadInterReadGap = Duration(seconds: 2);

  Future<void> loadMore() async {
    if (state.loading) return;
    if (!_authorsHasMore && !_tagsHasMore && !_objectsHasMore && !_allHasMore) {
      return;
    }
    _appending = true;
    state = state.copyWith(loading: true);
    await _requestFeed();
  }

  Future<void> _requestFeed({bool widen = false}) async {
    final int generation = ++_refreshGeneration;
    try {
      final HyfaeEngine engine = ref.read(engineProvider);

      final Map<String, Object?> followed = await engine.query(
        module: BackendEndpoints.followModule,
        operation: BackendEndpoints.followList,
        // Boot-burst contention: an idempotent read re-issued beats the
        // blank reload (the friends provider's same rule).
        retries: 2,
      );
      if (!_stillCurrent(generation)) return;
      final List<String> authors = (followed['pubkeys'] as List? ?? <String>[])
          .map((dynamic pk) => pk as String)
          .toList();
      Map<String, Object?> recommended = const {};
      try {
        recommended = await engine.query(
          module: BackendEndpoints.rendezvousModule,
          operation: BackendEndpoints.rendezvousPeopleRecommend,
          retries: 2,
        );
      } on Exception {
        // WoT-organized events are an expansion of Home, not a prerequisite
        // for followed/tag content or friend-attending events. No response
        // means no additional trusted organizers, never fabricated trust.
        recommended = const {};
      }
      if (!_stillCurrent(generation)) return;
      final trustedEventAuthors = <String>{...authors};
      for (final row
          in (recommended['people'] as List? ?? const []).whereType<Map>()) {
        final trust = row['trust'] ?? row['Trust'];
        if ((trust is num && trust.toDouble() > 0) ||
            row['vouchedByViewer'] == true) {
          final pubkey = row['pubkey']?.toString() ?? '';
          if (pubkey.isNotEmpty) trustedEventAuthors.add(pubkey);
        }
      }
      final eventOrganizers = trustedEventAuthors.toList(growable: false);

      final List<Post> posts = <Post>[];
      final List<LocalEvent> events = <LocalEvent>[];
      // On an append, the held scoped summary survives unless a sole branch ran and refreshed it — a skipped branch's default must not wipe it.
      HiddenFeedSummary hidden = _appending
          ? state.hidden
          : const HiddenFeedSummary();
      Set<String>? sparseLocality;

      if (authors.isEmpty &&
          tags.isEmpty &&
          eventOrganizers.isEmpty &&
          (_allCursor == null || _allHasMore)) {
        // The unscoped All read is gone (materialized-pools spec, owner
        // decision 2026-12-02): the backend rejects a request naming no
        // authors and no tags, and the rejection is a caller error, not
        // a network fact. A cold graph (nobody followed, no tags picked)
        // therefore never fires it — the screen's designed empty state
        // (the gathering card, the questionnaire) is what a cold start
        // shows, and the first follow or tag pick arms the branches
        // below. Firing it anyway produced a guaranteed error per
        // refresh on every fresh node (live: 'a feed request needs a
        // tag' on the wasm tier's first boot).
        state = state.copyWith(loading: false);
        _appending = false;
        return;
      }
      if (authors.isNotEmpty && (_authorsCursor == null || _authorsHasMore)) {
        final Map<String, Object?> payload = await engine.query(
          module: BackendEndpoints.postModule,
          operation: BackendEndpoints.postFeedGet,
          payload: <String, Object?>{
            'authors': authors,
            'boostedBy': authors,
            'limit': _pageSize,
            // Boot-burst contention: idempotent read re-issued.
            // Same composed request for the follows slice.
            'rank': ref.read(feedFilterProvider).filter.toRankParams(),
            if (_authorsCursor != null) 'before': _authorsCursor!,
          },
          // Boot-burst contention (the blank-reload report): the three
          // branch reads re-issue idempotently, the same rule the
          // friends provider's reads keep.
          retries: 2,
        );
        if (!_stillCurrent(generation)) return;
        sparseLocality = _mergeSparseLocality(sparseLocality, payload);
        posts.addAll(_parsePosts(payload));
        _authorsCursor =
            payload['nextCursor'] as Map<String, Object?>? ?? _authorsCursor;
        _authorsHasMore = payload['hasMore'] as bool? ?? false;
        if (tags.isEmpty) {
          hidden = HiddenFeedSummary.fromJson(payload['hidden']);
        }
        // With both scopes, their hidden sets can overlap, so neither
        // response's count is a truthfully scoped Home total.
      }
      if (eventOrganizers.isNotEmpty || tags.isNotEmpty) {
        try {
          final eventPayload = await engine.query(
            module: BackendEndpoints.calendarModule,
            operation: BackendEndpoints.calendarFeed,
            payload: <String, Object?>{
              'authors': eventOrganizers,
              'attendingBy': authors,
              'boostedBy': authors,
              if (tags.isNotEmpty) 'tags': tags,
              'limit': _pageSize,
            },
            retries: 2,
          );
          if (!_stillCurrent(generation)) return;
          events.addAll(_parseEvents(eventPayload));
        } on Exception {
          // Calendar expansion is optional: an unavailable calendar module
          // must not erase an otherwise readable post page.
        }
      }
      if (tags.isNotEmpty && (_tagsCursor == null || _tagsHasMore)) {
        final Map<String, Object?> payload = await engine.query(
          module: BackendEndpoints.postModule,
          operation: BackendEndpoints.postFeedGet,
          payload: <String, Object?>{
            'tags': tags,
            if (authors.isNotEmpty) 'boostedBy': authors,
            'matchAll': false,
            'limit': _pageSize,
            // WoT composition on Home's tag branch too (the owner's
            // standing direction: home is WoT-ordered). The rank was
            // the authors branch's alone and the omission regressed
            // twice already — neutral dials send the backend's default
            // composition, they never mean "unranked".
            'rank': ref.read(feedFilterProvider).filter.toRankParams(),
            // The cold-start fallback (network-pooling ticket 11,
            // bug 01): pulls the relays' tagged answer on the first
            // open, while the standing tags REQ is the continuous
            // source afterwards.
            if (widen) 'widen': true,
            if (_tagsCursor != null) 'before': _tagsCursor!,
          },
          // Boot-burst contention: retries like the authors branch.
          retries: 2,
        );
        if (!_stillCurrent(generation)) return;
        sparseLocality = _mergeSparseLocality(sparseLocality, payload);
        posts.addAll(_parsePosts(payload));
        _tagsCursor =
            payload['nextCursor'] as Map<String, Object?>? ?? _tagsCursor;
        _tagsHasMore = payload['hasMore'] as bool? ?? false;
        if (authors.isEmpty) {
          hidden = HiddenFeedSummary.fromJson(payload['hidden']);
        }
        // The objects branch (the objects feature): the subscribed
        // links and hashes ride one union read. Honestly local — no
        // widen, no relay query for an object exists. The hidden set
        // attributes to this branch only when it is the ONLY branch
        // that ran, the same scoping rule the tags branch keeps.
        if (objects.isNotEmpty && (_objectsCursor == null || _objectsHasMore)) {
          final Map<String, Object?> payload = await engine.query(
            module: BackendEndpoints.postModule,
            operation: BackendEndpoints.postFeedGet,
            payload: <String, Object?>{
              'objects': <Object?>[
                for (final ObjectRef target in objects)
                  <String, Object?>{'kind': target.kind, 'value': target.value},
              ],
              'limit': _pageSize,
              if (_objectsCursor != null) 'before': _objectsCursor!,
            },
            // Boot-burst contention: retries like the authors branch.
            retries: 2,
          );
          if (!_stillCurrent(generation)) return;
          posts.addAll(_parsePosts(payload));
          _objectsCursor =
              payload['nextCursor'] as Map<String, Object?>? ?? _objectsCursor;
          _objectsHasMore = payload['hasMore'] as bool? ?? false;
          if (authors.isEmpty && tags.isEmpty) {
            hidden = HiddenFeedSummary.fromJson(payload['hidden']);
          }
        }
      }

      // A load-more's batch joins the held posts (deduped by the merge);
      // a refresh's batch replaces them. Building the list from this
      // call's fetches alone was what made a scroll drop page 1.
      final List<Post> merged = _appending
          ? _mergePosts(<Post>[...state.posts, ...posts])
          : _mergePosts(posts);
      final List<LocalEvent> mergedEvents = _appending
          ? _mergeEvents(<LocalEvent>[...state.events, ...events])
          : _mergeEvents(events);
      _appending = false;
      if (!_stillCurrent(generation)) return;
      final List<String> sparseList = (sparseLocality ?? <String>{}).toList()
        ..sort();
      state = state.copyWith(
        posts: merged,
        events: mergedEvents,
        loading: false,
        hidden: hidden,
        sparseLocality: sparseList,
        pageHasMore:
            _authorsHasMore || _tagsHasMore || _objectsHasMore || _allHasMore,
      );
      feedPageCache[_cacheKey] = state;
      homeUnionPageCache[HomeFeedKey(tags, objects)] = state;
    } catch (error) {
      // The held page stays: a failed read never blanks the feed (the
      // live report's directive). _appending clears with the spinner —
      // a failed load-more must not poison the next head refresh.
      debugPrint('home feed refresh failed: $error');
      _appending = false;
      // The ingest signal's backoff counts this burn, whatever kind of
      // read it was: a storm that burns every read must not have the
      // signals re-fire into the same wall without a pause.
      _quietReadFailures++;
      if (_stillCurrent(generation)) {
        state = state.copyWith(loading: false);
      }
    }
  }

  bool _stillCurrent(int generation) =>
      ref.mounted && generation == _refreshGeneration;

  static List<Post> _parsePosts(Map<String, Object?> payload) {
    final List<dynamic> rawPosts = payload['posts'] as List? ?? <dynamic>[];
    return rawPosts
        .map(
          (dynamic raw) =>
              PostSerializer.fromJson((raw as Map).cast<String, Object?>()),
        )
        .toList(growable: false);
  }

  static List<LocalEvent> _parseEvents(Map<String, Object?> payload) {
    return (payload['events'] as List? ?? const <Object?>[])
        .whereType<Map>()
        .map((row) => LocalEvent.fromJson(row.cast<String, Object?>()))
        .where((event) => event.id.isNotEmpty)
        .toList(growable: false);
  }

  List<LocalEvent> _mergeEvents(List<LocalEvent> events) {
    final byId = <String, LocalEvent>{};
    for (final event in events) {
      byId[event.id] = event;
    }
    return byId.values.toList(growable: false)..sort((a, b) {
      final byTime = b.createdAt.compareTo(a.createdAt);
      return byTime != 0 ? byTime : b.id.compareTo(a.id);
    });
  }

  /// Dedup by note id (the two reads overlap on followed authors who
  /// also carry the tag), then newest-first — the same ordering every
  /// slice's backend composition supplies, so the merge never re-orders
  /// a scope against itself.
  List<Post> _mergePosts(List<Post> posts) {
    final Map<String, Post> byId = <String, Post>{};
    for (final Post post in posts) {
      byId[post.id] = post;
    }
    final List<Post> merged = byId.values.toList(growable: false)
      ..sort((Post a, Post b) {
        final int byTime = b.timestamp.compareTo(a.timestamp);
        if (byTime != 0) return byTime;
        return b.id.compareTo(a.id);
      });
    return merged;
  }
}
