import 'dart:async';

import 'package:flutter/cupertino.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:visibility_detector/visibility_detector.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/providers/authored_delivery_provider.dart';
import '../../shared/providers/verdicts_provider.dart';
import '../profile/mutes_provider.dart';
import '../../shared/models/profile.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../shared/providers/blocked_tags_provider.dart';
import '../../shared/providers/notice_subscriptions_provider.dart';
import '../../shared/providers/object_subscriptions_provider.dart';
import '../../shared/providers/pinned_tags_provider.dart';
import '../../shared/providers/first_run_tour_provider.dart';
import '../../shared/providers/tag_counts_provider.dart';
import '../../shared/providers/topic_candidates_provider.dart';
import '../../shared/providers/relay_list_provider.dart';
import '../../shared/providers/people_recommend_provider.dart';
import '../../src/core/identity/identity_provider.dart';
import '../../src/app/first_run_tour.dart';
import '../profile/network_provider.dart';
import '../circles/circle_providers.dart';
import '../circles/circles_home_view.dart';
import '../circles/circle_activity_provider.dart';
import '../circles/widgets/circle_activity_card.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/network_ask_consent.dart';
import '../../shared/providers/backfill_status_provider.dart';
import '../../shared/providers/aliases_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/backfill_status_bar.dart';
import '../../shared/widgets/data_refresh_button.dart';
import '../../shared/widgets/empty_state_placeholder.dart';
import '../../shared/widgets/menu_sheet.dart';
import '../notifications/notification_bell.dart';
import '../search/search_screen.dart';
import '../profile/profile_screen.dart';
import '../../shared/providers/tag_aggregates_provider.dart';
import '../../shared/providers/tag_visit_provider.dart';
import 'edition_display.dart';
import 'understood_languages_provider.dart';
import 'feed_page_size.dart';
import 'compose_screen.dart';
import 'discovery_feed_provider.dart';
import 'feed_provider.dart';
import 'home_feed_provider.dart';
import 'friends_feed_provider.dart';
import 'multi_tag_feed_provider.dart';
import 'post_screen.dart';
import 'posts_map_screen.dart';
import '../events/events_screen.dart';
import '../events/event_card.dart';
import '../events/event_details_screen.dart';
import 'tag_feed_provider.dart';
import 'feed_filter_provider.dart';
import 'feed_interleave.dart';
import 'feed_tuning_provider.dart';
import 'interest_profile_provider.dart';
import 'trending_tags_provider.dart';
import 'widgets/feed_filter_sheet.dart';
import 'widgets/locality_sparse_notice.dart';
import 'widgets/feed_tuning_card.dart';
import 'widgets/interest_picker_sheet.dart';
import 'hidden_feed_summary.dart';
import 'widgets/hidden_feed_affordance.dart';
import 'widgets/moderation_sheet.dart';
import 'objects_screen.dart' show objectDisplayName;
import 'trending_objects_provider.dart';
import 'object_feed_provider.dart';
import 'widgets/object_activity_card.dart';
import 'widgets/tag_activity_card.dart';
import 'widgets/tag_alias_sheet.dart';
import 'widgets/tag_subscriptions_sheet.dart';
import 'widgets/tag_browser_sheet.dart';
import 'widgets/subscribed_tags_strip.dart';
import 'widgets/post_card.dart';
import '../../shared/widgets/wot_score_badge.dart';
import 'widgets/block_mute_sheet.dart';
import '../../../src/core/contracts/backend_contracts.dart';
import '../../../src/core/contracts/backend_endpoints.dart';
import '../../../src/core/ffi/hyfae_engine.dart';
import '../../../shared/engine/engine_helper.dart';
import '../../../shared/providers/author_profiles_provider.dart';
import '../../../shared/providers/person_flag_inbox_provider.dart';
import 'widgets/tag_people_header.dart';

/// The fill of this screen's modal sheets: [HyfaeTokens.surface], not
/// [HyfaeTokens.surfaceHigh].
///
/// The layering this app draws is page (bg) -> sheet (surface) -> card and
/// input (surfaceHigh). Both sheets here shipped one level too high, which
/// flattened the top two layers: the tag browser's search field takes its
/// fill from the input theme, which IS surfaceHigh, so in the artifact it
/// was the same color as the sheet it sat in, and only its hairline said a
/// field was there at all.
///
/// The legibility half matters more. The secondary content tier is AA on bg
/// and on surface - theme_contrast_test.dart asserts both pairs - and 4.30
/// on surfaceHigh, so a sheet painted surfaceHigh puts every caption-tier
/// line it holds under AA by construction. That is why the rows below read
/// as faint rather than as dim-by-hierarchy: they were wearing the right
/// tier for a page and the wrong one for a sheet.
const Color _sheetFill = HyfaeTokens.surface;

/// The home feed (ui-rework ticket 03): content-generic cards — posts and
/// wiki-article teasers — under a search row and tag-chip rail, per the
/// Penpot sketch. The tab strip of the old design is gone: "All" is the
/// feed itself; pinned tags and Friends are chips in the rail. The
/// 5-destination shell underneath is unchanged.
class FeedScreen extends ConsumerStatefulWidget {
  const FeedScreen({
    super.key,
    this.initialTag,
    this.initialObject,
    this.initialAggregate,
  });

  /// A tag to open directly as the feed's slice — the search screen's
  /// tag-hit rows push the feed this way instead of going dead on
  /// tap (a tag feed is a slice of this screen, not its own route).
  final String? initialTag;

  /// An object to open directly as the feed's slice (the objects
  /// feature): the Objects screen's rows and the "more in network"
  /// affordance push the feed this way — an object feed is a slice of
  /// this screen, not its own route, the tag slice's own rule.
  final ObjectRef? initialObject;

  /// An aggregate to open directly as the feed's slice (pinned-tags
  /// overhaul ticket 11's change B): the tags screen's aggregate rows
  /// push the feed this way — an aggregate feed is a slice of this
  /// screen, not its own route, the tag slice's own rule.
  final TagAggregate? initialAggregate;

  @override
  ConsumerState<FeedScreen> createState() => _FeedScreenState();
}

/// Which slice the feed is showing. Friends and tag feeds reuse
/// FeedState (same post shape, different source provider).
sealed class _FeedSlice {
  const _FeedSlice();
}

class _FriendsSlice extends _FeedSlice {
  const _FriendsSlice();
}

class _CirclesSlice extends _FeedSlice {
  const _CirclesSlice();
}

class _TagSlice extends _FeedSlice {
  const _TagSlice(this.tag);
  final String tag;
}

/// The object slice (the objects feature): posts carrying one link or
/// media object, its own provider, honestly local.
class _ObjectSlice extends _FeedSlice {
  const _ObjectSlice(this.target);
  final ObjectRef target;
}

/// The Discovery rail slice (implicit-endorsement ticket 05): the
/// bounded cold-start sample — stranger posts, never silently mixed
/// into All (spec Q21).
class _DiscoverySlice extends _FeedSlice {
  const _DiscoverySlice();
}

/// One aggregate's slice (pinned-tags overhaul ticket 11, change B):
/// a named multi-tag subscription rendered as one feed tab. The
/// family key is the member list, so editing members rebuilds the
/// feed fresh.
class _AggregateSlice extends _FeedSlice {
  const _AggregateSlice(this.id, this.name, this.tags);

  final String id;
  final String name;
  final List<String> tags;

  @override
  bool operator ==(Object other) =>
      other is _AggregateSlice &&
      other.id == id &&
      other.name == name &&
      _listEq(other.tags, tags);

  @override
  int get hashCode => Object.hash(id, name, Object.hashAll(tags));

  static bool _listEq(List<String> a, List<String> b) {
    if (a.length != b.length) return false;
    for (int i = 0; i < a.length; i++) {
      if (a[i] != b[i]) return false;
    }
    return true;
  }
}

/// Home is the union slice: posts from followed people plus posts
/// carrying any subscribed tag. Friends remains the follow-only
/// surface, so Home is where the two interests merge. With no follows
/// and no subscribed tags, the Home provider falls back to the All
/// feed so a cold account still has something to read.
class _HomeSlice extends _FeedSlice {
  const _HomeSlice();
}

class _ReadingAnchor {
  const _ReadingAnchor(this.slice, this.key, this.dy);

  final _FeedSlice slice;
  final GlobalKey key;
  final double dy;
}

class _FeedScreenState extends ConsumerState<FeedScreen> {
  ProviderSubscription<Map<String, BackfillQueryStatus>>? _backfillStatusSub;
  final ScrollController _scrollController = ScrollController();
  Timer? _scrollDebounce;
  Timer? _impressionTimer;
  final Set<String> _impressionVisible = <String>{};
  final Set<String> _impressionPending = <String>{};
  final Set<String> _impressionSent = <String>{};
  final Map<String, GlobalKey> _impressionKeysByPost = <String, GlobalKey>{};
  List<Post> _renderedPosts = const <Post>[];
  bool _restoringReadingAnchor = false;
  String? _activeBackfillQueryId;

  // The tuning prompt currently adopted by this screen (feed
  // tailoring). The provider's cooldown gates ADOPTION of a new
  // prompt, not the survival of a rendered one: without this field
  // the markShown cooldown would eat its own prompt on the next
  // rebuild, and a question the feed asks then hides before it can be
  // answered. Dropped the moment its memoryKey lands in the answered
  // set.
  FeedTuningPrompt? _currentTuningPrompt;

  // The verdicts this session took from a card's options sheet
  // (block-and-report ticket 03): each entry replaces its post's card
  // with the placeholder — "Post blocked"/"Post muted" with Undo and
  // Report — in place, the same frame the verdict stuck, instead of
  // letting the row vanish silently on the next refresh. Keyed by post
  // id; a feed refresh that drops the row leaves the entry harmlessly
  // unreferenced (the wire's hidden count carries the standing truth).
  final Map<String, PostVerdictAction> _localVerdicts =
      <String, PostVerdictAction>{};

  // Home is the default slice: followed people plus subscribed tags,
  // the tailored answer to "where do I look". All remains one chip
  // away, unpersonalized chronological; the empty cold start is the
  // interest picker's job, not a reason to open on All.
  _FeedSlice _slice = const _HomeSlice();

  @override
  void initState() {
    super.initState();
    _scrollController.addListener(_onScroll);
    // The extent listener needs the position, which exists only after
    // the first layout attaches the controller's scroll view.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || !_scrollController.hasClients) return;
      _scrollController.position.addListener(_onExtentChanged);
    });
    // The ask's arrival is the feed's refresh signal: a completed
    // tag-range want re-reads the tag slice in place, instead of the
    // reader having to leave and come back (feed-integrity ticket 06).
    _backfillStatusSub = ref.listenManual<Map<String, BackfillQueryStatus>>(
      backfillStatusProvider,
      (
        Map<String, BackfillQueryStatus>? _,
        Map<String, BackfillQueryStatus> next,
      ) {
        final String? queryId = _activeBackfillQueryId;
        final BackfillQueryStatus? status = queryId == null
            ? null
            : next[queryId];
        if (status == null || status.state != BackfillState.completed) {
          return;
        }
        final String? tag = _slice is _TagSlice
            ? (_slice as _TagSlice).tag
            : null;
        if (tag != null) {
          ref.invalidate(tagFeedProvider(_tagQuery(tag)));
        }
      },
    );
    // The search screen's tag hits land here: the pushed feed opens
    // straight into that tag's slice.
    if (widget.initialTag != null) {
      _slice = _TagSlice(widget.initialTag!);
      // The subscription home's new-state comparison point (the
      // sweep's Q3/Q9): opening a tag slice stamps its last visit, so
      // the Tags screen's "new posts since <date>" line compares
      // against the moment the reader last looked.
      unawaited(markTagVisited(ref, widget.initialTag!));
    }
    // The Objects screen's rows and the "more in network" affordance
    // land here the same way: the pushed feed opens straight into
    // that object's slice.
    if (widget.initialObject != null) {
      _slice = _ObjectSlice(widget.initialObject!);
    }
    // The tags screen's aggregate rows land here the same way: the
    // pushed feed opens straight into that aggregate's slice.
    if (widget.initialAggregate != null) {
      _slice = _AggregateSlice(
        widget.initialAggregate!.id,
        widget.initialAggregate!.name,
        widget.initialAggregate!.tags,
      );
    }
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    // Spec Q13: the page size is computed from the viewport (what fits
    // + buffer), not a fixed constant. didChangeDependencies rather
    // than build: a recompute is only meaningful when the actual
    // viewport metrics change (rotation, window resize), and pushing
    // into the provider during build would fire a request per rebuild.
    // Every slice's provider gets the same push — whichever slice is
    // showing re-requests at the new size.
    final int pageSize = feedPageSizeOf(context);
    ref.read(friendsFeedProvider.notifier).setPageSize(pageSize);
    final List<String> homeTags = ref
        .read(tagAggregatesProvider.notifier)
        .subscribedUnion(ref.read(pinnedTagsProvider));
    final List<ObjectRef> homeObjects = ref.read(objectSubscriptionsProvider);
    ref
        .read(homeFeedProvider(HomeFeedKey(homeTags, homeObjects)).notifier)
        .setPageSize(pageSize);
    if (_slice is _DiscoverySlice) {
      ref.read(discoveryFeedProvider.notifier).setPageSize(pageSize);
    }
    if (_slice is _TagSlice) {
      ref
          .read(tagFeedProvider(_tagQuery((_slice as _TagSlice).tag)).notifier)
          .setPageSize(pageSize);
    }
    if (_slice is _ObjectSlice) {
      ref
          .read(objectFeedProvider((_slice as _ObjectSlice).target).notifier)
          .setPageSize(pageSize);
    }
  }

  @override
  void dispose() {
    _backfillStatusSub?.close();
    _scrollController.removeListener(_onScroll);
    if (_scrollController.hasClients) {
      _scrollController.position.removeListener(_onExtentChanged);
    }
    _scrollController.dispose();
    _scrollDebounce?.cancel();
    for (final Key key in _impressionKeysByPost.values) {
      VisibilityDetectorController.instance.forget(key);
    }
    _impressionKeysByPost.clear();
    _impressionTimer?.cancel();
    _identityWaitTimer?.cancel();
    super.dispose();
  }

  // The identity enrichment's fetch-attempt memory: pubkeys whose fetch
  // was already kicked this session. One attempt per author per mount —
  // a failed fetch leaves the npub fallback in place rather than a retry
  // loop per rebuild; a later profile event still patches the row.
  final Set<String> _identityFetched = <String>{};
  // The 600ms bounded wait's state (identity-presentation ticket 02):
  // active while the first identity window runs, done forever after -
  // later pages fetch without pausing the screen.
  bool _identityWaitActive = false;
  bool _identityWaitDone = false;
  Timer? _identityWaitTimer;

  /// The identity enrichment pass (identity-presentation tickets 01+02,
  /// softened after the seeded-relay sample): it seeds the shared cache
  /// from the wire's author blocks, kicks one bounded profile fetch per
  /// unknown author, and returns every row. The shared cache then patches
  /// names/avatars in place; a row whose author never has a kind-0 keeps
  /// the npub fallback instead of vanishing.
  ///
  /// Watching the version provider happens in build() above (the watch
  /// that re-runs this on every profile patch); this method is pure over
  /// the cache's current state plus the fetch side effect.
  ({List<Post> posts, bool loading}) _identityGate(List<Post> posts) {
    final cache = ref.read(authorProfilesProvider);
    // Seed from what the payloads already carry (ticket 02's warm
    // start): the backend stamps author names it knows onto the wire
    // notes, so a page's known authors never pay a fetch round-trip.
    // seed() itself no-ops on already-held entries, so the version
    // tick only fires when something actually new landed.
    cache.seed(<String, Profile>{
      // The serializer's nickname falls back to a shortened key —
      // that is the npub wall the gate exists to prevent, never a
      // name. Only a payload that carried a real Name seeds.
      for (final Post post in posts)
        if (post.author.pubkey.isNotEmpty &&
            post.author.nickname != null &&
            post.author.nickname != npub.shortPubkey(post.author.pubkey))
          post.author.pubkey: post.author,
    });
    final unknown = <String>{};
    for (final Post post in posts) {
      final String pk = post.author.pubkey;
      if (pk.isEmpty || cache.has(pk) || _identityFetched.contains(pk)) {
        continue;
      }
      unknown.add(pk);
    }
    if (unknown.isNotEmpty) {
      _identityFetched.addAll(unknown);
      unawaited(
        cache
            .ensureFetched(unknown)
            .timeout(const Duration(seconds: 2))
            .catchError((Object _) {}),
      );
    }
    // The bounded wait (identity-presentation ticket 02, grilling
    // 2026-11-20): the FIRST page carrying unknown authors holds the
    // loading state for 600ms - most identity fetches are local hits
    // or one relay round-trip, so most names land inside the window
    // and the npub wall never paints. After the window EVERYTHING
    // renders: unnamed rows keep the npub (the owner's amended rule -
    // a failed fetch shows the npub plus the network-issue label, the
    // feed never loses its rows), and late landings patch in place
    // through the shared cache. The wait runs once; later pages with
    // fresh unknowns fetch without pausing the screen.
    final bool waiting =
        unknown.isNotEmpty && !_identityWaitDone && !_identityWaitActive;
    if (waiting) {
      _identityWaitActive = true;
      _identityWaitTimer = Timer(const Duration(milliseconds: 600), () {
        if (!mounted) return;
        setState(() {
          _identityWaitActive = false;
          _identityWaitDone = true;
        });
      });
    }
    final bool anyNamed = posts.any(
      (final Post post) => cache.has(post.author.pubkey),
    );
    return (posts: posts, loading: waiting && !anyNamed);
  }

  // ADR 0031's client half: a card counts as seen only after it stays
  // nearly fully visible for 500ms. A fast scroll-by is not an impression.
  // Qualifying ids share one command per dwell batch, and this screen sends
  // each id at most once; the backend's markRead is idempotent across mounts.
  void _onPostVisibilityChanged(String postId, VisibilityInfo info) {
    if (!mounted || postId.isEmpty || _impressionSent.contains(postId)) return;
    if (info.visibleFraction < 0.9) {
      _impressionVisible.remove(postId);
      _impressionPending.remove(postId);
      if (_impressionPending.isEmpty) {
        _impressionTimer?.cancel();
        _impressionTimer = null;
      }
      return;
    }
    _impressionVisible.add(postId);
    if (_impressionPending.add(postId)) {
      _impressionTimer ??= Timer(
        const Duration(milliseconds: 500),
        _flushPostImpressions,
      );
    }
  }

  void _flushPostImpressions() {
    _impressionTimer = null;
    final List<String> ids =
        _impressionPending
            .intersection(_impressionVisible)
            .difference(_impressionSent)
            .toList(growable: false)
          ..sort();
    _impressionPending.clear();
    if (ids.isEmpty) return;
    _impressionSent.addAll(ids);
    final HyfaeEngine engine = ref.read(engineProvider);
    unawaited(
      engine
          .send(
            EngineRequest(
              requestId: EngineHelper.nextRequestId(),
              module: BackendEndpoints.postModule,
              operation: BackendEndpoints.postMarkRead,
              type: EngineOperationType.command,
              payload: <String, Object?>{'postIds': ids},
            ),
          )
          .then((_) => null)
          .catchError((Object error) {
            // Best effort: a later full-view visit may retry a failed
            // report, but an engine failure never interrupts the feed.
            if (mounted) _impressionSent.removeAll(ids);
            debugPrint('post impression report failed: $error');
          }),
    );
  }

  Widget _withPostImpression(Post post, Widget child) {
    final key = _impressionKeysByPost.putIfAbsent(
      post.id,
      () => GlobalKey(
        debugLabel: 'post-impression-${identityHashCode(this)}-${post.id}',
      ),
    );
    return VisibilityDetector(
      key: key,
      onVisibilityChanged: (info) => _onPostVisibilityChanged(post.id, info),
      child: child,
    );
  }

  RenderBox? _renderBoxForKey(GlobalKey key) {
    return key.currentContext?.findRenderObject() as RenderBox?;
  }

  bool _acceptsAuthoredPost(Post post) {
    return switch (_slice) {
      _HomeSlice() => true,
      _TagSlice(:final tag) => post.tags.contains(tag),
      _AggregateSlice(:final tags) => tags.any(post.tags.contains),
      _ObjectSlice(:final target) =>
        target.kind == 'url'
            ? post.urls.contains(target.value)
            : post.media.any((media) => media.sha256 == target.value),
      _ => false,
    };
  }

  bool _samePostIds(List<Post> previous, List<Post> current) {
    if (identical(previous, current)) return true;
    if (previous.length != current.length) return false;
    for (var i = 0; i < previous.length; i++) {
      if (previous[i].id != current[i].id) return false;
    }
    return true;
  }

  _ReadingAnchor? _captureReadingAnchor() {
    if (_restoringReadingAnchor ||
        !_scrollController.hasClients ||
        _scrollController.offset <= 0) {
      return null;
    }
    final viewportHeight = MediaQuery.sizeOf(context).height;
    _ReadingAnchor? first;
    for (final key in _impressionKeysByPost.values) {
      final box = _renderBoxForKey(key);
      if (box == null || !box.hasSize) continue;
      final top = box.localToGlobal(Offset.zero).dy;
      final bottom = top + box.size.height;
      if (bottom <= 0 || top >= viewportHeight) continue;
      if (first == null || top < first.dy) {
        first = _ReadingAnchor(_slice, key, top);
      }
    }
    return first;
  }

  void _restoreReadingAnchor(_ReadingAnchor? anchor) {
    if (anchor == null || _restoringReadingAnchor) return;
    _restoringReadingAnchor = true;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      try {
        if (!mounted || !_scrollController.hasClients) return;
        if (!identical(anchor.slice, _slice)) return;
        final box = _renderBoxForKey(anchor.key);
        if (box == null || !box.hasSize) return;
        final newTop = box.localToGlobal(Offset.zero).dy;
        final delta = newTop - anchor.dy;
        if (delta.abs() < 1) return;
        final position = _scrollController.position;
        final corrected = (position.pixels + delta)
            .clamp(0.0, position.maxScrollExtent)
            .toDouble();
        if (corrected != position.pixels) position.jumpTo(corrected);
      } finally {
        _restoringReadingAnchor = false;
      }
    });
  }

  // ~300ms viewport-idle debounce (per pkg/rendezvous/wantlist.go's own trigger
  // guidance) before issuing a backfill want, so fast scrolling doesn't hammer the
  // network with a want per scroll tick.
  TagFeedQuery _tagQuery(String tag) {
    final groupId = ref.read(feedGroupFilterProvider);
    if (groupId == null) return TagFeedQuery(tag);
    return TagFeedQuery(
      tag,
      authors:
          ref.read(effectiveGroupMembersProvider(groupId)).value ?? const [],
    );
  }

  void _onScroll() {
    _scrollDebounce?.cancel();
    _scrollDebounce = Timer(
      const Duration(milliseconds: 300),
      _maybeTriggerBackfill,
    );
  }

  /// The viewport's extent grew while the reader sat near the bottom:
  /// cards above the fold changed height (a context block resolving,
  /// an image landing) and moved the bottom past the reader, so their
  /// position no longer sits inside the trigger window even though
  /// they never scrolled. Extent changes generate no scroll events —
  /// without this listener the trigger waits for a scroll gesture
  /// that never comes (the "stuck on old posts, can't scroll lower"
  /// report), because the reader IS at the bottom of what they can
  /// see. Re-run the check when the extent moves; the debounce keeps
  /// it from hammering.
  void _onExtentChanged() {
    if (!_scrollController.hasClients) return;
    final pos = _scrollController.position;
    if (pos.pixels < pos.maxScrollExtent - 200) return;
    _scrollDebounce?.cancel();
    _scrollDebounce = Timer(
      const Duration(milliseconds: 300),
      _maybeTriggerBackfill,
    );
  }

  void _maybeTriggerBackfill() {
    if (!_scrollController.hasClients) return;
    final pos = _scrollController.position;
    if (pos.pixels < pos.maxScrollExtent - 200) return;
    if (_slice is _DiscoverySlice) {
      ref.read(discoveryFeedProvider.notifier).loadMore();
      return;
    }
    // The All/Home slice pages the same held store first: a load-more
    // read is local and instant, the network ask only when the held
    // pages are exhausted (the pagination dead-end's other half — the
    // feed used to end at its first wire page even with a hundred
    // held posts).
    // Each union slice reads its own provider's cursor contract: Home's
    // merged union is the home family's, the aggregate is the multi-tag
    // family over its tag set. (The All slice is removed — materialized-
    // pools spec, owner decision 2026-12-02.)

    if (_slice is _HomeSlice) {
      final List<String> homeTags = ref
          .read(tagAggregatesProvider.notifier)
          .subscribedUnion(ref.read(pinnedTagsProvider));
      final homeKey = HomeFeedKey(homeTags, _homeObjects(ref));
      final homeState = ref.read(homeFeedProvider(homeKey));
      if (homeState.pageHasMore) {
        unawaited(ref.read(homeFeedProvider(homeKey).notifier).loadMore());
      }
      return;
    }
    if (_slice is _AggregateSlice) {
      final _AggregateSlice agg = _slice as _AggregateSlice;
      final FeedState aggState = ref.read(
        multiTagFeedProvider(MultiTagFeedKey(agg.tags)),
      );
      if (aggState.pageHasMore) {
        unawaited(
          ref
              .read(multiTagFeedProvider(MultiTagFeedKey(agg.tags)).notifier)
              .loadMore(),
        );
      }
      return;
    }
    final tag = _slice is _TagSlice ? (_slice as _TagSlice).tag : null;
    if (tag == null) return;

    final feedState = ref.read(tagFeedProvider(_tagQuery(tag)));
    if (feedState.posts.isEmpty) return;
    // The held store pages first (the wire's hasMore/nextCursor
    // contract): what the node holds renders before anything is asked
    // across the network, and the want below only fires once the held
    // pages run out.
    if (feedState.pageHasMore) {
      unawaited(ref.read(tagFeedProvider(_tagQuery(tag)).notifier).loadMore());
      return;
    }

    final oldest = feedState.posts
        .map((p) => p.timestamp)
        .reduce((a, b) => a.isBefore(b) ? a : b);
    final untilSeconds = oldest.millisecondsSinceEpoch ~/ 1000;

    // Automatic pagination, not an explicit "ask the network" action: the
    // consent gate lives on direct user requests rather than interrupting
    // scrolling with a modal dialog.
    final broadcaster = WantlistBroadcaster(ref.read(engineProvider));
    broadcaster.tagRange(tag: tag, until: untilSeconds).then((queryId) {
      // Locally-launched: mark it in the backfill map so the
      // notification center's "fetching" section sees it (no v3 push
      // emitter exists yet — markStarted's doc records the gap).
      ref.read(backfillStatusProvider.notifier).markStarted(queryId);
      if (mounted) setState(() => _activeBackfillQueryId = queryId);
    });
  }

  /// Re-runs the showing slice's feed read. The card's rate/delete
  /// callbacks used to hardcode the All provider, so a keepAlive'd tag
  /// or object slice kept a deleted post on screen and let its compass
  /// badge go stale until some other path re-read it. One switch, the
  /// same cases build() uses to pick the state.
  Future<void> _refreshActiveSlice(
    List<String> subscribed,
    WidgetRef ref,
  ) async {
    switch (_slice) {
      case _HomeSlice():
        await ref
            .read(
              homeFeedProvider(
                HomeFeedKey(subscribed, _homeObjects(ref)),
              ).notifier,
            )
            .refresh();
      case _CirclesSlice():
        ref.invalidate(circleActivityBaseProvider);
      case _FriendsSlice():
        await ref.read(friendsFeedProvider.notifier).refresh();
      case _DiscoverySlice():
        await ref.read(discoveryFeedProvider.notifier).refresh();
      case _TagSlice(:final tag):
        await ref.read(tagFeedProvider(_tagQuery(tag)).notifier).refresh();
      case _ObjectSlice(:final target):
        await ref.read(objectFeedProvider(target).notifier).refresh();
      case _AggregateSlice(:final tags):
        await ref
            .read(multiTagFeedProvider(MultiTagFeedKey(tags)).notifier)
            .refresh();
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // The tag whose slice is open, if any: the pinned title and the
    // rail's selected chip must read from one source, or the two places
    // that name the current view can disagree.
    final String? activeTag = _slice is _TagSlice
        ? (_slice as _TagSlice).tag
        : null;
    // The object slice's identity (the tag slice's rule): the pinned
    // app bar names what is being read, from the same source the rail
    // would, so one piece of chrome can never disagree with another.
    final ObjectRef? activeObject = _slice is _ObjectSlice
        ? (_slice as _ObjectSlice).target
        : null;
    final AliasOverview? activeAliases = activeTag == null
        ? null
        : ref.watch(aliasOverviewProvider(activeTag)).value;
    final AliasGroup? activeAliasGroup = activeAliases?.groupFor(activeTag!);
    final String? activeTagLabel = activeTag == null
        ? null
        : compactAliasLabel(
            activeAliasGroup?.members ?? <String>[activeTag],
            displayTag: activeAliasGroup?.displayTag,
          );
    final pinnedTags = ref.watch(pinnedTagsProvider);
    // The census behind the rail's counts (ticket 10): a count is entry
    // into the idea space, never a moderation statement.
    final Map<String, int> tagCounts = <String, int>{
      for (final TagCountView c
          in ref.watch(tagCountsProvider('')).value ?? const <TagCountView>[])
        c.tag: c.count,
    };

    FeedState feedState;
    // Home's tag set: every subscribed tag (pins + aggregate
    // members), recomputed per build — pin and aggregate changes
    // re-request on the next build, the family key riding the set.
    final List<String> subscribed = ref
        .read(tagAggregatesProvider.notifier)
        .subscribedUnion(pinnedTags);
    final bool showingAll = _slice is _HomeSlice;
    // Null means preferences have not answered yet: show no card for that
    // frame, but never hold the feed hostage to the read. The card appears on
    // populated Homes too, including the seeded demo account.
    final bool showFirstRunGuide =
        showingAll && ref.watch(firstRunTourProvider) == false;
    final groupFilterId = ref.watch(feedGroupFilterProvider);
    if (_slice is _TagSlice && groupFilterId != null) {
      ref.watch(effectiveGroupMembersProvider(groupFilterId));
    }
    switch (_slice) {
      case _HomeSlice():
        feedState = ref.watch(
          homeFeedProvider(HomeFeedKey(subscribed, _homeObjects(ref))),
        );
      case _CirclesSlice():
        feedState = const FeedState();
      case _FriendsSlice():
        feedState = ref.watch(friendsFeedProvider);
      case _DiscoverySlice():
        // Stranger-only, locally sampled posts from post.discoveryFeed.
        feedState = ref.watch(discoveryFeedProvider);
      case _TagSlice(:final tag):
        feedState = ref.watch(tagFeedProvider(_tagQuery(tag)));
      case _ObjectSlice(:final target):
        feedState = ref.watch(objectFeedProvider(target));
      case _AggregateSlice(:final tags):
        feedState = ref.watch(multiTagFeedProvider(MultiTagFeedKey(tags)));
    }
    final authoredActions = ref.watch(authoredDeliveryProvider);
    final authoredPosts = authoredActions.values
        .where(
          (action) =>
              (action.kind == AuthoredActionKind.post ||
                  action.kind == AuthoredActionKind.quote) &&
              action.post != null &&
              _acceptsAuthoredPost(action.post!),
        )
        .map((action) => action.post!);
    feedState = feedState.copyWith(
      posts: mergeAuthoredPosts(feedState.posts, authoredPosts),
    );
    final readingAnchor = _samePostIds(_renderedPosts, feedState.posts)
        ? null
        : _captureReadingAnchor();
    _renderedPosts = feedState.posts;

    // The understood-languages filter (i18n ticket 07): applied before
    // the grouping and the empty check, so a page the filter empties
    // shows the empty placeholder rather than a blank list. Empty
    // preference passes everything (the filter never engages
    // unbidden); an unspecified lang passes (no language is claimed).
    final List<String> understood = ref.watch(understoodLanguagesProvider);
    // (perf-hardening ticket 05: the screen-level
    // authorProfilesVersionProvider watch is deleted - profile patches
    // no longer rebuild the whole feed screen. The cards watch
    // avatarAwareAuthorProvider, which already depends on the version
    // tick, so a patch rebuilds only the affected cards. The gate
    // renders every row unconditionally (loading:false), so the tick
    // has no gate purpose at screen scope.)
    final List<Post> readablePosts = filterByUnderstoodLanguages(
      feedState.posts,
      understood,
    );
    // The identity gate (identity-presentation ticket 01): a name is
    // the entry ticket to a feed slot. Authors whose kind-0 this node
    // has not fetched get one bounded fetch attempt; while any is in
    // flight the page shows the loading state (never an npub wall);
    // when they settle, named authors' rows show and nameless ones
    // defer. If NOTHING resolved to a name (the rare fallthrough:
    // offline cold start), the full page renders — content beats
    // emptiness.
    final gate = _identityGate(readablePosts);
    final List<Post> gatedPosts = gate.posts;
    final bool loading =
        (feedState.loading && feedState.posts.isEmpty) || gate.loading;
    // No readable posts IS the empty state, wiki teasers or not. The
    // teasers are content riding above the list, never a substitute for
    // the state that explains the screen and carries the cold-start
    // affordances (interest picker, discover people): the gate here
    // suppressed the WHOLE empty state whenever the node held a wiki
    // article, so a fresh device whose relay delivered articles before
    // posts showed one teaser card and a void - no message, no picker,
    // no door anywhere (the screenshot pass photographed it). The empty
    // copy names posts ("No posts yet"), so it stays true beside a
    // wiki card.
    final bool empty =
        _slice is! _CirclesSlice &&
        !loading &&
        gatedPosts.isEmpty &&
        feedState.events.isEmpty;

    // The tag feed is COMPOSED by the backend now (main-functions
    // ticket 04): the dials ride post.feed's rank params as
    // composition config (quality -> soft floor, agreement -> split,
    // trust -> BoD share, recency -> window) and a dial move
    // re-requests — the tag feed provider owns that plumbing. The
    // All/friends/discovery slices keep the provider's order as-is
    // (recency-first, the ticket's answer 5: friends are curated at
    // follow time, discovery is a bounded stranger sample). The
    // client-side re-sort that used to live here is gone: live
    // composition cannot be honored by resorting a fixed batch.
    // Edition grouping (i18n ticket 06): a page holding two editions of
    // one post renders ONE card — the group's members share the feed's
    // editionRoot key, and the kept card's lazy side-load re-lists the
    // whole group for the switcher. Done here in the screen, once per
    // build over the already-fetched page, not in the card builder (an
    // O(n^2) sibling scan) and not in each feed provider (the same
    // pass would be copy-pasted four times; this is the single place
    // every slice's posts already flow through).
    final List<Post> rankedPosts = groupEditions(gatedPosts);

    // Feed tailoring: the synthetic layer — activity cards for
    // not-yet-followed active tags, and at most one tuning prompt —
    // interleaved into Home and All only. Friends and Discovery are
    // deliberately bounded samples; a tag slice IS a tag already.
    // The interleave is recomputed per build over the fetched page,
    // deterministic like everything the builder feeds.
    final List<FeedEntry> feedItems =
        _slice is _HomeSlice &&
            (rankedPosts.isNotEmpty || feedState.events.isNotEmpty)
        ? _interleaveTailoring(rankedPosts, subscribed.toSet(), feedState)
        : interleaveFeedItems(
            posts: rankedPosts,
            events: feedState.events,
            trending: const <TrendingTagView>[],
            blocked: const <String>{},
          );

    Future<void> refreshSlice() async {
      switch (_slice) {
        case _TagSlice(:final tag):
          await ref
              .read(tagFeedProvider(_tagQuery(tag)).notifier)
              .refreshFromNetwork();
          return;
        case _ObjectSlice(:final target):
          ref.invalidate(objectFeedProvider(target));
        case _HomeSlice():
          ref.invalidate(
            homeFeedProvider(HomeFeedKey(subscribed, _homeObjects(ref))),
          );
        case _AggregateSlice(:final tags):
          ref.invalidate(multiTagFeedProvider(MultiTagFeedKey(tags)));
        case _CirclesSlice():
          ref.invalidate(circleActivityBaseProvider);
        case _FriendsSlice():
          await ref.read(friendsFeedProvider.notifier).refresh();
          return;
        case _DiscoverySlice():
          await ref.read(discoveryFeedProvider.notifier).refresh();
          return;
      }
      // Hold the refresh indicator briefly for invalidation-backed reads;
      // direct controller refreshes finish under their own authoritative read.
      await Future<void>.delayed(const Duration(milliseconds: 700));
    }

    final scaffold = Scaffold(
      body: CustomScrollView(
        controller: _scrollController,
        slivers: <Widget>[
          // Pull-to-refresh and the app-bar action share one operation.
          CupertinoSliverRefreshControl(onRefresh: refreshSlice),
          // Search row + tag-chip rail (the sketch's top chrome)
          SliverAppBar(
            pinned: true,
            floating: true,
            // The slice names itself in the one piece of chrome that
            // cannot scroll away. The rail chip below marks the open tag
            // as selected; the screenshot pass judged that too quiet —
            // opening a tag changed only the posts underneath, so the
            // pinned title states the context outright (Material's own
            // convention: the title IS the current view). Two lines the
            // app bar measures itself, so a large system text scale
            // grows the header instead of overflowing a fixed banner.
            title: _slice is _CirclesSlice
                ? Text(l10n.circlesTitle, style: HyfaeText.title)
                : activeTag == null && activeObject == null
                ? Text('hyfae', style: HyfaeText.title)
                : activeObject != null
                ? Column(
                    mainAxisAlignment: MainAxisAlignment.center,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(
                        l10n.feedObjectSliceReading,
                        style: HyfaeText.caption.copyWith(
                          color: HyfaeTokens.textSecondary,
                        ),
                      ),
                      Text(
                        objectDisplayName(activeObject),
                        style: HyfaeText.title.copyWith(
                          color: HyfaeTokens.accent,
                        ),
                        overflow: TextOverflow.ellipsis,
                      ),
                    ],
                  )
                : Column(
                    mainAxisAlignment: MainAxisAlignment.center,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(
                        l10n.feedTagSliceReading,
                        style: HyfaeText.caption.copyWith(
                          color: HyfaeTokens.textSecondary,
                        ),
                      ),
                      Text(
                        activeTagLabel ?? '#$activeTag',
                        style: HyfaeText.title.copyWith(
                          color: HyfaeTokens.accent,
                        ),
                        overflow: TextOverflow.ellipsis,
                      ),
                    ],
                  ),
            // The drawer affordance lives on the LEFT (owner feedback):
            // the icon sits on the edge the panel slides from - the
            // standard drawer posture, not a right-side menu button.
            // But a PUSHED feed (the search screen's tag hit lands
            // here) must show the back affordance instead: a custom
            // leading replaces AppBar's automatic back button, and the
            // reader who arrived from search had no visible way back
            // (search_screen_test's pageBack caught the regression).
            leading: Navigator.canPop(context)
                ? IconButton(
                    tooltip: MaterialLocalizations.of(
                      context,
                    ).backButtonTooltip,
                    icon: const Icon(Icons.arrow_back, size: 20),
                    color: HyfaeTokens.textSecondary,
                    onPressed: () => Navigator.of(context).maybePop(),
                  )
                : IconButton(
                    tooltip: l10n.feedMenuTooltip,
                    icon: const Icon(Icons.menu, size: 20),
                    color: HyfaeTokens.textSecondary,
                    onPressed: () => MenuSheet.show(context),
                  ),
            actions: <Widget>[
              DataRefreshButton(onRefresh: refreshSlice),
              IconButton(
                tooltip: l10n.postsMapTitle,
                icon: const Icon(Icons.map_outlined, size: 20),
                color: HyfaeTokens.textSecondary,
                onPressed: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => const PostsMapScreen(),
                  ),
                ),
              ),
              IconButton(
                tooltip: l10n.eventsTitle,
                icon: const Icon(Icons.festival_outlined, size: 20),
                color: HyfaeTokens.textSecondary,
                onPressed: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(builder: (_) => const EventsScreen()),
                ),
              ),
              IconButton(
                tooltip: l10n.feedSearchArticlesTooltip,
                icon: const Icon(Icons.search, size: 20),
                color: HyfaeTokens.textSecondary,
                onPressed: _openWikiSearch,
              ),
              const SizedBox(width: HyfaeTokens.space2),
              // The bell (user report: "cant find the bell in UI"): the
              // NotificationBell existed but was mounted nowhere — the
              // center was reachable only through the menu sheet. Live in
              // the top chrome next to search, badge and all.
              const NotificationBell(),

              const SizedBox(width: HyfaeTokens.space2),
            ],
          ),
          SliverToBoxAdapter(
            child: _TagRail(
              activeTag: activeTag,
              activeTagLabel: activeTagLabel,
              friendsActive: _slice is _FriendsSlice,
              circlesActive: _slice is _CirclesSlice,
              discoveryActive: _slice is _DiscoverySlice,
              homeActive: _slice is _HomeSlice,
              aggregateActive: _slice is _AggregateSlice,
              onHome: () => setState(() {
                _slice = const _HomeSlice();
                _activeBackfillQueryId = null;
              }),
              onFriends: () => setState(() {
                _slice = const _FriendsSlice();
                _activeBackfillQueryId = null;
              }),
              onCircles: () => setState(() {
                _slice = const _CirclesSlice();
                _activeBackfillQueryId = null;
              }),
              onDiscovery: () => setState(() {
                _slice = const _DiscoverySlice();
                _activeBackfillQueryId = null;
              }),
              onTag: (tag) => setState(() {
                _slice = _TagSlice(tag);
                _activeBackfillQueryId = null;
                _recordTagVisit(tag, tagCounts[tag] ?? 0);
              }),
              onSubscriptions: _openSubscriptions,
              onAddTag: _showTagBrowser,
            ),
          ),
          if (showFirstRunGuide)
            SliverToBoxAdapter(
              child: FirstRunGuideCard(
                onPickTopics: () => unawaited(_pickFirstRunTopics()),
                onOpenGuide: _openHyfaeGuide,
                onDismiss: _dismissFirstRunGuide,
              ),
            ),
          // The subscribed-tags strip (the owner's UI rework ask): the
          // tags the reader subscribes to, busiest first with each
          // chip's held count beside it, capped — the glance surface at
          // the top of Home so subscriptions are not that hidden.
          // Subscriptions (the sheet) keeps the config surface; the
          // strip only routes. Home slice only: Friends/Discover/tag
          // slices have their own heads.
          if (_slice is _HomeSlice)
            SliverToBoxAdapter(
              child: SubscribedTagsStrip(
                tags: subscribed,
                onTag: (String tag) => setState(() {
                  _slice = _TagSlice(tag);
                  _activeBackfillQueryId = null;
                  _recordTagVisit(tag, tagCounts[tag] ?? 0);
                }),
                onSubscriptions: _openSubscriptions,
              ),
            ),
          if (activeTag != null)
            SliverToBoxAdapter(child: TagAliasSuggestionCard(tag: activeTag)),
          if (_slice is _TagSlice)
            SliverToBoxAdapter(
              child: BackfillStatusBar(
                queryId: _activeBackfillQueryId,
                // The pill's tap is the reveal: re-read the current
                // slice's held page in place and bring the reader to
                // its head, the same frame the count is tapped. What
                // is held is already local — the backfill wrote it to
                // the store — so the read is a local one, not another
                // network ask.
                onReveal: () {
                  ref
                      .read(backfillStatusProvider.notifier)
                      .clear(_activeBackfillQueryId!);
                  if (_slice is _TagSlice) {
                    ref.invalidate(
                      tagFeedProvider(_tagQuery((_slice as _TagSlice).tag)),
                    );
                  } else if (_slice is _HomeSlice) {
                    ref.invalidate(
                      homeFeedProvider(
                        HomeFeedKey(
                          ref
                              .read(tagAggregatesProvider.notifier)
                              .subscribedUnion(ref.read(pinnedTagsProvider)),
                          _homeObjects(ref),
                        ),
                      ),
                    );
                  } else if (_slice is _FriendsSlice) {
                    ref.invalidate(friendsFeedProvider);
                  }
                  if (_scrollController.hasClients &&
                      _scrollController.offset > 0) {
                    _scrollController.animateTo(
                      0,
                      duration: const Duration(milliseconds: 250),
                      curve: Curves.easeOut,
                    );
                  }
                },
              ),
            ),
          // People-discovery ticket 01: the people section atop the tag
          // feed — the visible community that converts a cold tag into
          // "follow these people", or the honest empty line when nobody
          // is known here yet.
          if (_slice is _TagSlice)
            SliverToBoxAdapter(
              child: TagPeopleHeader(tag: (_slice as _TagSlice).tag),
            ),
          if (_slice is _DiscoverySlice)
            SliverToBoxAdapter(child: _PeopleRecommendations()),
          // The anonymous person-flag prompt (the engagement ask,
          // styled like the tag recommendations): one unanswered flag
          // from the inbox, who flagged deliberately absent — the
          // reader judges the claim, not the claimant. Top of the
          // feed, every state: an empty feed is exactly where a
          // question belongs. Agree and disagree both cast the signed
          // vote and the card leaves.
          if (showingAll)
            SliverToBoxAdapter(child: _PersonFlagPromptCard(ref: ref)),
          if (showingAll) SliverToBoxAdapter(child: _AliasPromptCard()),
          if (empty)
            SliverFillRemaining(
              hasScrollBody: false,
              // One centered group: message, picker, discover. The
              // message used to sit in an Expanded of its own, which
              // gorged on the remaining height and pinned the cards to
              // the bottom edge — so the loudest element was the weakest
              // message while the cold-start affordances hid below the
              // fold, behind the FABs (the screenshot pass caught the
              // discover card clipped). The actions are the point of an
              // empty state; the wayfinding line belongs with them, not
              // opposite them.
              child: Center(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: <Widget>[
                    // The tag slice's surface leg (the surface-following
                    // rendezvous) is stood the moment the slice opens: when
                    // it is live, the gathering card's "the node is working
                    // on it, come back in a moment" affordance shows BESIDE
                    // the ask card, because the two do different jobs - the
                    // leg pulls realtime as the node finds it, the ask
                    // card's want goes deeper into the archive.
                    //
                    // The ask card renders UNCONDITIONALLY on the tag
                    // slice: the leg-liveness gate here read a
                    // non-reactive controller field, so whichever card
                    // won the first frame raced the other, and the
                    // gathering card's live spinner (bounded pumps, per
                    // empty_feed_gathering_test) never let a settle
                    // finish when it won. The ask card is the empty
                    // slice's primary affordance; the leg works
                    // regardless of which card is on screen.
                    if (_slice is _TagSlice)
                      Padding(
                        padding: const EdgeInsets.fromLTRB(
                          HyfaeTokens.space4,
                          0,
                          HyfaeTokens.space4,
                          HyfaeTokens.space2,
                        ),
                        child: _TagAskCard(
                          tag: (_slice as _TagSlice).tag,
                          onAsked: (String queryId) {
                            if (mounted) {
                              setState(() => _activeBackfillQueryId = queryId);
                            }
                          },
                        ),
                      )
                    else
                      // The non-tag slices' gather affordance (main's
                      // empty-feed design, pinned by
                      // empty_feed_gathering_test on the ALL slice).
                      Padding(
                        padding: const EdgeInsets.fromLTRB(
                          HyfaeTokens.space4,
                          0,
                          HyfaeTokens.space4,
                          HyfaeTokens.space2,
                        ),
                        child: const _FeedGatheringCard(),
                      ),
                    EmptyStatePlaceholder(message: _emptyMessage(l10n)),
                    // Feed tailoring's cold-start door: the one-time
                    // questionnaire that fills the slice, above the
                    // discover card. Once answered (either button) it
                    // never nags again; the tag browser keeps the
                    // standing door.
                    if (_slice is _HomeSlice &&
                        subscribed.isEmpty &&
                        !showFirstRunGuide &&
                        !ref.watch(interestPickerDoneProvider))
                      Padding(
                        padding: const EdgeInsets.fromLTRB(
                          HyfaeTokens.space4,
                          HyfaeTokens.space4,
                          HyfaeTokens.space4,
                          0,
                        ),
                        child: _InterestPickerCard(onTap: _showInterestPicker),
                      ),
                    // Spec Q21's pointer: an empty feed is a cold-start
                    // state with a way out, never dead silence. Home
                    // with no subscriptions IS All, so it shows All's
                    // own door too; the Friends and tag slices already
                    // say what to do in their own empty copy.
                    if (_slice is _HomeSlice && subscribed.isEmpty)
                      Padding(
                        padding: const EdgeInsets.fromLTRB(
                          HyfaeTokens.space4,
                          HyfaeTokens.space2,
                          HyfaeTokens.space4,
                          0,
                        ),
                        child: _DiscoverPeopleCard(
                          onTap: () =>
                              setState(() => _slice = const _DiscoverySlice()),
                        ),
                      ),
                  ],
                ),
              ),
            ),
          if (feedState.sparseLocality.isNotEmpty &&
              (_slice is _HomeSlice ||
                  _slice is _TagSlice ||
                  _slice is _AggregateSlice))
            SliverToBoxAdapter(
              child: LocalitySparseNotice(sparse: feedState.sparseLocality),
            ),
          if (_slice is _CirclesSlice)
            const SliverToBoxAdapter(child: CirclesHomeView())
          else
            SliverList(
              delegate: SliverChildBuilderDelegate((
                BuildContext context,
                int index,
              ) {
                final FeedEntry entry = feedItems[index];
                return switch (entry) {
                  FeedPostEntry(:final post) =>
                    _localVerdicts[post.id] != null
                        ? _VerdictPlaceholderCard(
                            action: _localVerdicts[post.id]!,
                            authorLabel: npub.shortPubkey(post.author.pubkey),
                            onUndo: () async {
                              final AppLocalizations l10n = AppLocalizations.of(
                                context,
                              );
                              // Captured before the await: the failure
                              // snack-bar needs the messenger of the
                              // frame the undo started in.
                              final messenger = ScaffoldMessenger.of(context);
                              final bool undone = await undoPostVerdict(
                                ref,
                                _localVerdicts[post.id]!,
                              );
                              if (!mounted) return;
                              setState(() => _localVerdicts.remove(post.id));
                              if (undone) {
                                ref.invalidate(
                                  homeFeedProvider(
                                    HomeFeedKey(
                                      ref
                                          .read(tagAggregatesProvider.notifier)
                                          .subscribedUnion(
                                            ref.read(pinnedTagsProvider),
                                          ),
                                      _homeObjects(ref),
                                    ),
                                  ),
                                );
                              } else {
                                messenger.showSnackBar(
                                  SnackBar(
                                    content: Text(l10n.verdictFailed),
                                    backgroundColor: HyfaeColors.red,
                                  ),
                                );
                              }
                            },
                            onReport: () => ModerationSheet.show(
                              context,
                              postId: post.id,
                              authorNickname: post.author.nickname ?? 'anon',
                              postTags: post.tags,
                              postAuthorPubkey: post.author.pubkey,
                              media: post.media,
                            ),
                          )
                        : _withPostImpression(
                            post,
                            PostCard(
                              post: post,
                              showLocality:
                                  _slice is! _FriendsSlice &&
                                  _slice is! _DiscoverySlice,
                              // A rating changes the post's aggregate; re-run the
                              // ACTIVE slice's feed query so the compass badge
                              // re-renders (lvp-finishing ticket 03, symptom A) —
                              // the callbacks used to hit the All provider only,
                              // so a keepAlive'd tag or object slice kept showing
                              // the deleted post until its own read happened to
                              // run.
                              onRated: () =>
                                  _refreshActiveSlice(subscribed, ref),
                              // The active slice's refresh reconciles everything
                              // around the delete (comment trees, engagement) —
                              // the delete op itself is global, but only the
                              // showing slice's state needed the re-read.
                              onDeleted: () =>
                                  _refreshActiveSlice(subscribed, ref),
                              // A verdict that stuck swaps this card for its
                              // placeholder in the same frame (block-and-report
                              // ticket 03's sheet contract).
                              onVerdict: (PostVerdictAction action) => setState(
                                () => _localVerdicts[post.id] = action,
                              ),
                              onOpen: () => Navigator.of(context).push(
                                MaterialPageRoute<void>(
                                  settings: const RouteSettings(name: 'post'),
                                  builder: (_) => PostScreen(postId: post.id),
                                ),
                              ),
                              onTapAuthor: (author) {
                                Navigator.of(context).push(
                                  MaterialPageRoute<void>(
                                    settings: const RouteSettings(
                                      name: 'profile',
                                    ),
                                    builder: (_) => ProfileScreen(
                                      authorPubkey: author.pubkey,
                                    ),
                                  ),
                                );
                              },
                              onTapTag: (tag) {
                                setState(() => _slice = _TagSlice(tag));
                                _recordTagVisit(tag, tagCounts[tag] ?? 0);
                              },
                              // The objects feature's doorway: the card's "More in
                              // network" chips open that object's slice, the same
                              // in-place setState funnel the tag chips run.
                              onTapObject: (target) =>
                                  setState(() => _slice = _ObjectSlice(target)),
                            ),
                          ),
                  // The activity card opens the slice with the same visit
                  // funnel every other tag entry rides; its own button
                  // pins (one editable list — the card IS the doorway, the
                  // pin IS the follow).
                  FeedEventEntry(:final event) => EventCard(
                    event: event,
                    roleLabel: event.friendAttending
                        ? l10n.eventFriendsAttending
                        : event.fromNetwork
                        ? l10n.eventFromNetwork
                        : event.friendBoosted
                        ? l10n.eventFriendBoosted
                        : null,
                    onOpen: () => Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) => EventDetailsScreen(eventId: event.id),
                      ),
                    ),
                  ),
                  FeedCircleActivityEntry(:final summary) => CircleActivityCard(
                    summary: summary,
                    onOpen: () => _openCircleActivity(summary),
                  ),
                  FeedActivityEntry(:final active) => TagActivityCard(
                    tag: active.tag,
                    count: active.count,
                    followed: pinnedTags.contains(active.tag),
                    onOpenTag: (tag) {
                      setState(() => _slice = _TagSlice(tag));
                      _recordTagVisit(tag, tagCounts[tag] ?? 0);
                    },
                    onFollow: (tag) async {
                      // The pin's failure was silent (a debugPrint) — the
                      // card stayed "Join" after a rollback with no word
                      // why, and the user read it as "the tap did
                      // nothing". The snackbar is the rollback's surface:
                      // the card's optimistic state already reverted, so
                      // the honest message is what the existing key says.
                      final AppLocalizations l10n = AppLocalizations.of(
                        context,
                      );
                      final ScaffoldMessengerState messenger =
                          ScaffoldMessenger.of(context);
                      final bool ok = await ref
                          .read(pinnedTagsProvider.notifier)
                          .pinTag(tag);
                      if (!ok && context.mounted) {
                        messenger.showSnackBar(
                          SnackBar(content: Text(l10n.tagsSubscribeFailed)),
                        );
                      }
                    },
                    onUnfollow: (tag) async {
                      final AppLocalizations l10n = AppLocalizations.of(
                        context,
                      );
                      final ScaffoldMessengerState messenger =
                          ScaffoldMessenger.of(context);
                      final bool ok = await ref
                          .read(pinnedTagsProvider.notifier)
                          .unpinTag(tag);
                      if (!ok && context.mounted) {
                        messenger.showSnackBar(
                          SnackBar(content: Text(l10n.tagsUnsubscribeFailed)),
                        );
                      }
                    },
                  ),
                  // doorway shape, pointed at a link or media object's
                  // slice; its own button subscribes, the card tap opens.
                  FeedObjectEntry(:final active) => ObjectActivityCard(
                    target: active.ref,
                    count: active.count,
                    subscribed: ref
                        .read(objectSubscriptionsProvider)
                        .contains(active.ref),
                    onOpenObject: (target) =>
                        setState(() => _slice = _ObjectSlice(target)),
                    onSubscribe: (target) => unawaited(
                      ref
                          .read(objectSubscriptionsProvider.notifier)
                          .subscribe(target),
                    ),
                  ),
                  FeedTuningEntry(:final prompt) => FeedTuningCard(
                    prompt: prompt,
                    onAnswer: (FeedTuningPrompt answered, bool positive) =>
                        unawaited(
                          ref
                              .read(feedTuningProvider.notifier)
                              .answer(answered, positive),
                        ),
                  ),
                  // The hidden banner (the owner's ask): a quiet line
                  // between posts naming how many posts the viewer's
                  // verdicts removed — the hidden log is one tap away.
                  // The affordance widget already renders the summary;
                  // the banner variant keeps it collapsed.
                  FeedHiddenEntry() => HiddenFeedAffordance.bannerOnly(
                    hidden: feedState.hidden,
                  ),
                };
              }, childCount: feedItems.length),
            ),
          if (!loading && feedState.hidden.total > 0)
            SliverToBoxAdapter(
              child: HiddenFeedAffordance(hidden: feedState.hidden),
            ),
          // The hidden section (block-and-report ticket 03's placeholder
          // contract, second half): each standing mute's removed row
          // renders as its own compact card with the undo that reverses
          // exactly its verdict, instead of the count being the only
          // trace content left.
          if (!loading && feedState.hidden.entries.isNotEmpty)
            SliverList(
              delegate: SliverChildBuilderDelegate(
                (BuildContext context, int index) => _HiddenEntryRow(
                  entry: feedState.hidden.entries[index],
                  onUndo: () async {
                    final AppLocalizations l10n = AppLocalizations.of(context);
                    final messenger = ScaffoldMessenger.of(context);
                    final HiddenFeedEntrySummary entry =
                        feedState.hidden.entries[index];
                    bool undone = false;
                    switch (entry.reason) {
                      case 'person':
                        if (entry.author != null) {
                          await ref
                              .read(mutesProvider.notifier)
                              .unmute(entry.author!, target: entry.author);
                          undone = true;
                        }
                      case 'tag':
                        undone = await ref
                            .read(mutedTagsProvider.notifier)
                            .unmuteTag(entry.tag ?? '');
                      case 'cross':
                        undone = await ref
                            .read(authorTagVerdictsProvider.notifier)
                            .unmuteTagFrom(entry.author ?? '', entry.tag ?? '');
                    }
                    if (!mounted) return;
                    if (undone) {
                      if (_slice is _TagSlice) {
                        ref.invalidate(
                          tagFeedProvider(_tagQuery((_slice as _TagSlice).tag)),
                        );
                      } else if (_slice is _HomeSlice) {
                        ref.invalidate(
                          homeFeedProvider(
                            HomeFeedKey(
                              ref
                                  .read(tagAggregatesProvider.notifier)
                                  .subscribedUnion(
                                    ref.read(pinnedTagsProvider),
                                  ),
                              _homeObjects(ref),
                            ),
                          ),
                        );
                      } else if (_slice is _FriendsSlice) {
                        ref.invalidate(friendsFeedProvider);
                      }
                    } else {
                      messenger.showSnackBar(
                        SnackBar(
                          content: Text(l10n.verdictFailed),
                          backgroundColor: HyfaeColors.red,
                        ),
                      );
                    }
                  },
                  onReport: () => ModerationSheet.show(
                    context,
                    postId: feedState.hidden.entries[index].id,
                    authorNickname: _shortAuthor(
                      feedState.hidden.entries[index].author,
                    ),
                    postTags: const <String>[],
                    postAuthorPubkey:
                        feedState.hidden.entries[index].author ?? '',
                    media: const <MediaAttachment>[],
                  ),
                ),
                childCount: feedState.hidden.entries.length,
              ),
            ),
          // The FAB band. Without trailing air the LAST card cannot
          // scroll clear of the floating row, so its action bar (rate,
          // thread, improve, repost - every way to act on a post) sits
          // under two buttons with no scroll left to free it. The 280dp
          // capture showed the row over card body text; the tail is the
          // same overlap with nowhere to go.
          const SliverToBoxAdapter(
            child: SizedBox(
              height: HyfaeTokens.space6 * 2 + HyfaeTokens.space2,
            ),
          ),
        ],
      ),
      floatingActionButton: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          // Feed filter (ticket 05's dial sheet, re-meant by
          // main-functions ticket 04). Every slice: the sheet hosts the
          // every-slice understood-languages filter, so a non-composing
          // slice must not lose its only feed-screen door to it. The
          // DIALS are composing-only — they ride the tag-shaped feed
          // requests' rank params, and All/Friends/Discovery are
          // deliberately recency-first (ticket 04 answer 5: friends
          // curated at follow time, discovery a bounded sample), so
          // those slices open the sheet in language-only mode
          // (showDials: false) rather than promising a recomposition
          // they never do. Home with subscriptions composes via the
          // multi-tag provider; Home with none IS All (the slice's own
          // rule).
          Builder(
            builder: (BuildContext context) {
              final bool composing =
                  _slice is _TagSlice ||
                  _slice is _AggregateSlice ||
                  (_slice is _HomeSlice && subscribed.isNotEmpty);
              // Neutral = nothing active on THIS slice. The
              // understood-languages filter is every-slice, so it counts
              // everywhere (empty means all); the dials only ride the
              // composing slices' tag-shaped requests, so they count
              // only there.
              final bool neutral =
                  (!composing ||
                      ref.watch(feedFilterProvider).filter.isNeutral) &&
                  ref.watch(understoodLanguagesProvider).isEmpty;
              return FloatingActionButton.small(
                heroTag: 'feed_filter_fab',
                tooltip: neutral
                    ? l10n.feedFilterTooltip
                    : l10n.feedFilteredTooltip,
                backgroundColor: neutral
                    ? HyfaeTokens.surfaceHighest
                    : HyfaeTokens.accent,
                foregroundColor: neutral ? HyfaeTokens.accent : HyfaeTokens.bg,
                onPressed: () => _openFilterSheet(showDials: composing),
                child: Icon(neutral ? Icons.tune : Icons.filter_alt),
              );
            },
          ),
          const SizedBox(width: HyfaeTokens.space2),
          FloatingActionButton(
            heroTag: 'feed_fab',
            tooltip: l10n.feedComposeTooltip,
            backgroundColor: HyfaeTokens.accent,
            foregroundColor: HyfaeTokens.bg,
            onPressed: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                settings: const RouteSettings(name: 'compose'),
                builder: (_) {
                  final focus = ref.read(circleFocusProvider);
                  return ComposeScreen(
                    initialCircleId: focus?.kind == circleKindShared
                        ? focus!.id
                        : null,
                    initialCircleName: focus?.kind == circleKindShared
                        ? focus!.name
                        : null,
                  );
                },
              ),
            ),
            child: const Icon(Icons.add),
          ),
        ],
      ),
    );
    _restoreReadingAnchor(readingAnchor);
    return scaffold;
  }

  /// Wires the providers into the pure interleave (feed tailoring):
  /// trending read, blocked/subscribed sets, and the screen-owned
  /// tuning-prompt adoption. The eligibility and cadence rules
  /// themselves live in [interleaveFeedItems], pure and pinned by its
  /// own tests.
  List<FeedEntry> _interleaveTailoring(
    List<Post> posts,
    Set<String> subscribed,
    FeedState feedState,
  ) {
    final Set<String> blocked = ref.watch(blockedTagsProvider).toSet();
    final List<TrendingTagView> trending =
        ref.watch(trendingTagsProvider(20)).value ?? const <TrendingTagView>[];
    // The objects feature's half of the same tailoring: the link/media
    // census rides the same cadence cursor. The Home slice only — a
    // tag or object slice's list is its own subject.
    final List<TrendingObjectView> objectTrends =
        ref.watch(trendingObjectsProvider(20)).value ??
        const <TrendingObjectView>[];
    final Set<ObjectRef> subscribedObjects = ref
        .watch(objectSubscriptionsProvider)
        .toSet();

    // The tuning prompt: watching the data (not just the notifier) so
    // an answer re-builds and the card leaves the page with its
    // question answered. Adoption is once; survival is the screen's
    // own field (see [_currentTuningPrompt]) — the provider's cooldown
    // gates the NEXT prompt, never eats the rendered one.
    ref.watch(feedTuningProvider);
    if (_currentTuningPrompt != null &&
        ref
            .read(feedTuningProvider)
            .answered
            .contains(_currentTuningPrompt!.memoryKey)) {
      _currentTuningPrompt = null;
    }
    if (_currentTuningPrompt == null) {
      final FeedTuningPrompt? next = ref
          .read(feedTuningProvider.notifier)
          .maybePrompt(subscribed);
      if (next != null) {
        _currentTuningPrompt = next;
        // The cooldown starts when the prompt renders. Post-frame and
        // outside the build's own read: markShown never writes state,
        // but keeping side effects out of build is the rule that keeps
        // this interleave deterministic.
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (mounted) {
            ref.read(feedTuningProvider.notifier).markShown();
          }
        });
      }
    }

    return interleaveFeedItems(
      posts: posts,
      events: feedState.events,
      trending: trending,
      blocked: blocked,
      prompt: _currentTuningPrompt,
      objects: objectTrends,
      subscribedObjects: subscribedObjects,
      circleActivity:
          (ref.watch(circleActivityProvider).value ??
                  const <CircleActivitySummary>[])
              .where(
                (summary) =>
                    summary.unreadCount > 0 &&
                    circleDigestEnabled(
                      ref.watch(noticeSubscriptionsProvider).value ??
                          const <NoticeSubscriptionRow>[],
                      summary.id,
                    ),
              )
              .toList(growable: false),
      // The hidden banner's count (the owner's ask): the page's own
      // hidden summary — verdicts removed from this page, not the
      // standing global number.
      hiddenCount: feedState.hidden.verdicts,
    );
  }

  void _openCircleActivity(CircleActivitySummary summary) {
    setState(() => _slice = const _CirclesSlice());
    ref
        .read(circleFocusProvider.notifier)
        .open(
          CircleFocus(kind: summary.kind, id: summary.id, name: summary.name),
        );
    ref
        .read(circleVisitProvider.notifier)
        .markVisited(summary.id, summary.totalCount);
  }

  /// Opens the standing interest picker. The first-run guide and the cold-start
  /// empty state share this one path, so every selection reaches the same pins.
  Future<void> _showInterestPicker() {
    return showModalBottomSheet<void>(
      context: context,
      backgroundColor: _sheetFill,
      isScrollControlled: true,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(
          top: Radius.circular(HyfaeTokens.radiusLg),
        ),
      ),
      builder: (context) => const InterestPickerSheet(),
    );
  }

  Future<void> _pickFirstRunTopics() async {
    final FirstRunTourController seen = ref.read(firstRunTourProvider.notifier);
    await _showInterestPicker();
    // Save, Skip and scrim dismissal all answer the first-run prompt; the tag
    // browser remains the standing route back to topic selection.
    unawaited(seen.markSeen());
  }

  void _dismissFirstRunGuide() {
    unawaited(ref.read(firstRunTourProvider.notifier).markSeen());
  }

  void _openHyfaeGuide() {
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        settings: const RouteSettings(name: 'hyfae-guide'),
        builder: (_) => const FirstRunTour(),
      ),
    );
  }

  void _openWikiSearch() {
    // The unified search screen (user-search ticket 01): people, tags
    // and articles over the search module's one op — this was the
    // wiki-only search route before it.
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        settings: const RouteSettings(name: 'search'),
        builder: (_) => const SearchScreen(),
      ),
    );
  }

  /// The home union's object half (the objects feature): the
  /// subscribed links and hashes, read fresh at every construction
  /// site so a subscribe/unsubscribe re-keys the provider the same way
  /// a pin does.
  List<ObjectRef> _homeObjects(WidgetRef ref) =>
      ref.watch(objectSubscriptionsProvider);

  void _openFilterSheet({required bool showDials}) {
    // The filter sheet (ticket 05). Language-only on non-composing
    // slices — the dials are composition params those feeds never
    // honor, the language filter is every-slice by design.
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (sheetContext) => FeedFilterSheet(
        showDials: showDials,
        showGroups: _slice is _TagSlice,
      ),
    );
  }

  String _emptyMessage(AppLocalizations l10n) {
    switch (_slice) {
      // Home preserves the established cold-start wording when no
      // tags are subscribed; subscribed tags name Home.
      case _HomeSlice():
        final List<String> homeSubscribed = ref
            .read(tagAggregatesProvider.notifier)
            .subscribedUnion(ref.read(pinnedTagsProvider));
        return homeSubscribed.isEmpty ? l10n.feedEmptyAll : l10n.feedEmptyHome;
      case _CirclesSlice():
        return l10n.circlesNoActivity;
      case _FriendsSlice():
        return l10n.feedEmptyFriends;
      case _DiscoverySlice():
        return l10n.feedEmptyDiscovery;
      case _TagSlice(:final tag):
        return l10n.feedEmptyTag(tag);
      case _ObjectSlice(:final target):
        // The object slice's empty state names the object: an object
        // this node holds no posts about is a fact about the local
        // store, and the copy says so by scoping to the network view
        // the same way the trend cards do.
        return l10n.feedEmptyObject(objectDisplayName(target));
      case _AggregateSlice(:final name):
        return l10n.feedEmptyAggregate(name);
    }
  }

  /// Opens subscriptions management surface (pinned-tags overhaul
  /// ticket 11, change A): the one place every subscribed tag and
  /// aggregate is listed, with the new-content dots and the per-row
  /// settings menu. A pushed route, not a bottom sheet — it is a
  /// management surface now, and its rows navigate back into the
  /// feed's slices.
  void _openSubscriptions() {
    // The rail chip opens the BOTTOM SHEET (the owner's correction:
    // the two surfaces' open behaviors were swapped — Subscriptions is
    // the drawer from the feed, Tags pushes the whole page from the
    // menu). The census read for the visit marker (the build's own
    // copy is not in scope here).
    final Map<String, int> counts = <String, int>{
      for (final TagCountView c
          in ref.read(tagCountsProvider('')).value ?? const <TagCountView>[])
        c.tag: c.count,
    };
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      backgroundColor: HyfaeTokens.surface,
      builder: (sheetContext) => FractionallySizedBox(
        heightFactor: 0.94,
        child: TagSubscriptionsSheet(
          onOpenTag: (tag) {
            // Popping back into the feed with the chosen slice — the
            // visit marker rides the same tap (the row was the entry).
            Navigator.of(sheetContext).pop();
            setState(() {
              _slice = _TagSlice(tag);
              _activeBackfillQueryId = null;
            });
            _recordTagVisit(tag, counts[tag] ?? 0);
          },
          onManageAliases: (tag) => TagAliasSheet.show(context, seedTag: tag),
          onOpenCircle: (summary) {
            Navigator.of(sheetContext).pop();
            _openCircleActivity(summary);
          },
          onOpenAggregate: (TagAggregate aggregate) {
            Navigator.of(sheetContext).pop();
            setState(() {
              _slice = _AggregateSlice(
                aggregate.id,
                aggregate.name,
                aggregate.tags,
              );
              _activeBackfillQueryId = null;
            });
          },
        ),
      ),
    );
  }

  /// Records a tag-slice visit (ticket 11, change A): the held-post
  /// count seen on open becomes the dot's baseline — the next census
  /// differing from it is "something changed since you looked". The
  /// same tap feeds the interest profile and the tuning prompts' visit
  /// counters (feed tailoring): both device-local, both ordering-only
  /// — a visit means "I looked", never "show me only this".
  void _recordTagVisit(String tag, int heldCount) {
    unawaited(ref.read(tagVisitProvider.notifier).visit(tag, heldCount));
    ref.read(interestProfileProvider.notifier).notedVisit(tag);
    ref.read(feedTuningProvider.notifier).notedVisit(tag);
  }

  void _showTagBrowser() {
    showModalBottomSheet<void>(
      context: context,
      backgroundColor: _sheetFill,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(
          top: Radius.circular(HyfaeTokens.radiusLg),
        ),
      ),
      // The browser watches its own sources (feed tailoring rework):
      // pinning from the interest picker nested inside must re-render
      // the rows, and a snapshot taken at open time would go stale the
      // moment any pin path ran. Recents, pins and blocks are all
      // providers the sheet can watch itself.
      builder: (context) => TagBrowserSheet(
        onPin: (tag) {
          ref.read(pinnedTagsProvider.notifier).pinTag(tag);
          if (mounted) Navigator.of(context).pop();
        },
        onUnpin: (tag) {
          ref.read(pinnedTagsProvider.notifier).unpinTag(tag);
          if (mounted) Navigator.of(context).pop();
        },
        onBlock: (tag) {
          // Blocking unpins: the two verdicts are mutually exclusive
          // (wayfinder ticket 03), and the block is the stronger one.
          ref.read(pinnedTagsProvider.notifier).unpinTag(tag);
          ref.read(blockedTagsProvider.notifier).blockTag(tag);
          ref.invalidate(tagCountsProvider);
          // The purge only removes the held rows on the backend; the
          // already-loaded pages keep them until their next query (live
          // report: blocked-tag posts stayed visible for the session).
          // Home is the surviving union surface.
          unawaited(
            ref
                .read(
                  homeFeedProvider(
                    HomeFeedKey(
                      ref
                          .read(tagAggregatesProvider.notifier)
                          .subscribedUnion(ref.read(pinnedTagsProvider)),
                      _homeObjects(ref),
                    ),
                  ).notifier,
                )
                .refresh(),
          );
          if (mounted) Navigator.of(context).pop();
        },
        onUnblock: (tag) {
          ref.read(blockedTagsProvider.notifier).unblockTag(tag);
          ref.invalidate(tagCountsProvider);
        },
      ),
    );
  }
}

/// Discovery's follow suggestions (follow-suggestions ticket 01): the
/// backend ranks by local evidence only — mutual connections and shared
/// tags — and the row names the reason it surfaced. Empty renders as
/// nothing; discovery posts below remain the cold-start surface.
class _PeopleRecommendations extends ConsumerWidget {
  const _PeopleRecommendations();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<List<String>> followsAsync = ref.watch(followsProvider);
    final String? viewer =
        ref.watch(identityProvider).value?['pubkey'] as String?;
    final AsyncValue<List<RecommendedPerson>> peopleAsync = ref.watch(
      peopleRecommendProvider(viewer ?? ''),
    );
    final List<RecommendedPerson> people =
        (peopleAsync.value ?? const <RecommendedPerson>[])
            .where((RecommendedPerson person) {
              final List<String> follows =
                  followsAsync.value ?? const <String>[];
              return !follows.contains(person.pubkey);
            })
            .toList(growable: false);
    if (people.isEmpty) return const SizedBox.shrink();

    return Padding(
      padding: const EdgeInsets.fromLTRB(
        HyfaeTokens.space4,
        HyfaeTokens.space2,
        HyfaeTokens.space4,
        0,
      ),
      child: Container(
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        decoration: BoxDecoration(
          color: HyfaeColors.card,
          borderRadius: BorderRadius.circular(12),
          border: Border.all(color: HyfaeColors.border, width: 0.5),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(l10n.peopleRecommendTitle, style: HyfaeText.heading),
            const SizedBox(height: HyfaeTokens.space2),
            for (final RecommendedPerson person in people.take(5))
              Padding(
                padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
                child: GestureDetector(
                  // The row IS the person (the owner's "can't open
                  // profiles from here"): tapping anywhere on it opens
                  // their profile — the Follow button stays its own
                  // tap target inside.
                  behavior: HitTestBehavior.opaque,
                  onTap: () => Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      builder: (_) =>
                          ProfileScreen(authorPubkey: person.pubkey),
                      settings: const RouteSettings(name: 'profile'),
                    ),
                  ),
                  child: Row(
                    children: <Widget>[
                      AvatarWidget(
                        radius: 16,
                        name: person.label,
                        url: person.avatarUrl,
                      ),
                      const SizedBox(width: HyfaeTokens.space2),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: <Widget>[
                            Row(
                              children: <Widget>[
                                Flexible(
                                  child: Text(
                                    person.label,
                                    style: HyfaeText.label,
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                  ),
                                ),
                                // The reader's own vouch — the reason a
                                // row can appear at all (trust-context
                                // enrichment): named beside the label,
                                // never as a pictograph.
                                if (person.vouchedByViewer) ...<Widget>[
                                  const SizedBox(width: HyfaeTokens.space2),
                                  Icon(
                                    Icons.verified_outlined,
                                    size: 13,
                                    color: HyfaeColors.accent,
                                  ),
                                ],
                              ],
                            ),
                            Text(
                              _reason(context, person),
                              style: HyfaeText.caption.copyWith(
                                color: HyfaeColors.textDim,
                              ),
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                            ),
                            if (person.trust != null)
                              Padding(
                                padding: const EdgeInsets.only(
                                  top: HyfaeTokens.space1,
                                ),
                                child: WotScoreBadge(score: person.trust),
                              ),
                          ],
                        ),
                      ),
                      TextButton(
                        onPressed: () => ref
                            .read(followsProvider.notifier)
                            .follow(person.pubkey, target: person.label),
                        child: Text(l10n.commonFollow),
                      ),
                    ],
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }

  String _reason(BuildContext context, RecommendedPerson person) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<String> reasons = <String>[
      if (person.mutuals > 0) l10n.peopleRecommendMutuals(person.mutuals),
      if (person.vouches > 0) l10n.peopleRecommendVouches(person.vouches),
      if (person.tags.isNotEmpty)
        l10n.peopleRecommendTags(
          person.tags.take(3).map((String tag) => '#$tag').join(' '),
        ),
    ];
    return reasons.join(' · ');
  }
}

/// The empty slice's live status card (feed-integrity ticket 02):
/// "empty" must never read as "nothing happened". The card names the
/// relay plan the open read can use and the first hosts it will ask,
/// from the same relay list the connection manager owns.
class _FeedGatheringCard extends ConsumerWidget {
  const _FeedGatheringCard();

  static String _host(String url) {
    final Uri? uri = Uri.tryParse(url);
    final String? host = uri?.host;
    if (host != null && host.isNotEmpty) return host;
    return url;
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<RelayModel> relays =
        ref.watch(relayListProvider).value ?? const <RelayModel>[];
    final List<RelayModel> usable = relays
        .where((RelayModel relay) => !relay.disabled)
        .toList(growable: false);
    final List<RelayModel> connected = usable
        .where((RelayModel relay) => relay.connected)
        .toList(growable: false);
    final List<String> hosts = <String>[
      for (final RelayModel relay in connected.take(4)) _host(relay.url),
    ];
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              const SizedBox(
                width: 14,
                height: 14,
                child: CircularProgressIndicator(strokeWidth: 2),
              ),
              const SizedBox(width: HyfaeTokens.space2),
              Expanded(
                child: Text(l10n.feedGatheringTitle, style: HyfaeText.body),
              ),
            ],
          ),
          const SizedBox(height: HyfaeTokens.space1),
          Text(
            connected.isEmpty
                ? l10n.feedGatheringConnecting
                : l10n.feedGatheringRelays(connected.length),
            style: HyfaeText.caption.copyWith(color: HyfaeColors.textDim),
          ),
          if (hosts.isNotEmpty) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space1),
            Wrap(
              spacing: HyfaeTokens.space1,
              runSpacing: HyfaeTokens.space1,
              children: <Widget>[
                for (final String host in hosts)
                  Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 6,
                      vertical: 2,
                    ),
                    decoration: BoxDecoration(
                      color: HyfaeColors.spore,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(color: HyfaeColors.border, width: 0.5),
                    ),
                    child: Text(
                      host,
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeColors.textDim,
                      ),
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
              ],
            ),
          ],
        ],
      ),
    );
  }
}

/// The empty tag slice's explicit network ask (feed-integrity ticket 02):
/// the local read found nothing, so the card names the relay plan the
/// ask will use and publishes the tag-range want only after consent.
/// The backfill bar above the list carries the bounded wait; this card
/// is the door and the concrete "what is being checked" line.
class _TagAskCard extends ConsumerStatefulWidget {
  const _TagAskCard({required this.tag, required this.onAsked});

  final String tag;
  final void Function(String queryId) onAsked;

  @override
  ConsumerState<_TagAskCard> createState() => _TagAskCardState();
}

class _TagAskCardState extends ConsumerState<_TagAskCard> {
  bool _asking = false;
  bool _failed = false;
  String? _queryId;

  List<TopicCandidateView> _candidates() =>
      ref.watch(topicCandidatesProvider(widget.tag)).value ??
      const <TopicCandidateView>[];

  List<RelayModel> _relays() =>
      ref.watch(relayListProvider).value ?? const <RelayModel>[];

  ({int count, String relay}) _plan() {
    final List<TopicCandidateView> candidates = _candidates();
    if (candidates.isNotEmpty) {
      return (count: candidates.length, relay: candidates.first.relay);
    }
    final List<RelayModel> usable = _relays()
        .where((RelayModel relay) => !relay.disabled)
        .toList(growable: false);
    return (
      count: usable.length,
      relay: usable.isEmpty ? '' : usable.first.url,
    );
  }

  Future<void> _ask() async {
    if (_asking || _queryId != null) return;
    setState(() {
      _asking = true;
      _failed = false;
    });
    final bool allowed = await confirmNetworkAsk(
      context,
      ref,
      action: NetworkAskAction.tag,
    );
    if (!mounted) return;
    if (!allowed) {
      setState(() => _asking = false);
      return;
    }
    try {
      final String queryId = await WantlistBroadcaster(ref.read(engineProvider))
          .tagRange(
            tag: widget.tag,
            until: DateTime.now().millisecondsSinceEpoch ~/ 1000,
          );
      ref.read(backfillStatusProvider.notifier).markStarted(queryId);
      if (!mounted) return;
      setState(() {
        _queryId = queryId;
        _asking = false;
      });
      widget.onAsked(queryId);
    } on Exception {
      if (!mounted) return;
      setState(() {
        _asking = false;
        _failed = true;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final BackfillQueryStatus? status = _queryId == null
        ? null
        : ref.watch(backfillStatusProvider)[_queryId!];
    final ({int count, String relay}) plan = _plan();
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(l10n.tagAskTitle(widget.tag), style: HyfaeText.body),
          const SizedBox(height: HyfaeTokens.space1),
          if (plan.count > 0)
            Text(
              l10n.tagAskRelayPlan(plan.count, plan.relay),
              style: HyfaeText.caption.copyWith(color: HyfaeColors.textDim),
            ),
          if (_failed) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space1),
            Text(
              l10n.networkAskFailed,
              style: HyfaeText.caption.copyWith(color: HyfaeColors.red),
            ),
          ],
          if (status != null &&
              (status.state == BackfillState.completed ||
                  status.state == BackfillState.settled ||
                  status.state == BackfillState.timeout)) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space1),
            Text(
              l10n.tagAskNoResult,
              style: HyfaeText.caption.copyWith(color: HyfaeColors.textDim),
            ),
          ],
          const SizedBox(height: HyfaeTokens.space2),
          if (_queryId == null)
            FilledButton.icon(
              onPressed: _asking ? null : _ask,
              icon: const Icon(Icons.public, size: 18),
              label: Text(l10n.tagAskAction(widget.tag)),
            )
          else
            Text(
              l10n.tagAskSent,
              style: HyfaeText.caption.copyWith(color: HyfaeColors.accent),
            ),
        ],
      ),
    );
  }
}

/// The interest-picker pointer card (feed tailoring): what a cold Home
/// shows instead of a formless empty state — one tap into the
/// first-run questionnaire that fills the slice. Same shape as the
/// discover-people card beside it (one cold-start idiom, not two).
class _InterestPickerCard extends StatelessWidget {
  const _InterestPickerCard({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return GestureDetector(
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        decoration: BoxDecoration(
          color: HyfaeTokens.spore,
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusLg),
          border: Border.all(color: HyfaeTokens.outline, width: 0.5),
        ),
        child: Row(
          children: <Widget>[
            const Icon(Icons.interests, size: 20, color: HyfaeTokens.accent),
            const SizedBox(width: HyfaeTokens.space3),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  // One idiom, used twice (this card and the discover-people
                  // card beside it), wrong the same way in both halves. The
                  // TITLE wore `label`, a chip style: 11px, the same size as
                  // the body under it, so the pair leaned on weight alone.
                  // And the body - the sentence that says what the card does,
                  // on a cold-start screen where it is nearly the only text
                  // there is - wore the secondary tier on this card's spore
                  // fill, which theme_contrast_test.dart measures at 3.39:1.
                  // Spore carries exactly one tier that holds (primary, at
                  // 9.48), so the body takes it and the hierarchy comes from
                  // the type step instead: 14/w500 over 11.
                  Text(
                    l10n.feedInterestPickerCardTitle,
                    style: HyfaeText.heading,
                  ),
                  const SizedBox(height: 2),
                  Text(
                    l10n.feedInterestPickerCardBody,
                    style: HyfaeText.caption.copyWith(
                      color: HyfaeTokens.textPrimary,
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(width: HyfaeTokens.space2),
            TextButton(
              onPressed: onTap,
              child: Text(l10n.feedInterestPickerCardAction),
            ),
          ],
        ),
      ),
    );
  }
}

/// The "discover people" pointer card (implicit-endorsement spec Q21):
/// what an empty All feed shows instead of silence — a one-tap way into
/// the Discovery slice, where the bounded cold-start sample renders.
class _DiscoverPeopleCard extends StatelessWidget {
  const _DiscoverPeopleCard({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return GestureDetector(
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        decoration: BoxDecoration(
          color: HyfaeTokens.spore,
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusLg),
          border: Border.all(color: HyfaeTokens.outline, width: 0.5),
        ),
        child: Row(
          children: <Widget>[
            const Icon(
              Icons.travel_explore,
              size: 20,
              color: HyfaeTokens.accent,
            ),
            const SizedBox(width: HyfaeTokens.space3),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  // The companion card: same fix, same reasons, stated once
                  // at _InterestPickerCard.
                  Text(l10n.feedDiscoverPeopleTitle, style: HyfaeText.heading),
                  const SizedBox(height: 2),
                  Text(
                    l10n.feedDiscoverPeopleBody,
                    style: HyfaeText.caption.copyWith(
                      color: HyfaeTokens.textPrimary,
                    ),
                  ),
                ],
              ),
            ),
            const Icon(
              Icons.chevron_right,
              size: 18,
              color: HyfaeTokens.textSecondary,
            ),
          ],
        ),
      ),
    );
  }
}

/// Horizontal rail: Home / All / Friends / Discover / Subscriptions +
/// an add-tag action (pinned-tags overhaul ticket 11, change A: the
/// declutter). Pinned tags and aggregates moved OFF the rail — their
/// home is the Subscriptions surface, where they have room to breathe
/// (counts, new-content dots, per-row settings). The rail is
/// navigation only: six fixed destinations, no long-press actions
/// (the block fast path moved to the subscriptions row menu).
class _TagRail extends StatelessWidget {
  const _TagRail({
    required this.activeTag,
    required this.activeTagLabel,
    required this.friendsActive,
    required this.circlesActive,
    required this.discoveryActive,
    required this.homeActive,
    required this.aggregateActive,
    required this.onHome,
    required this.onFriends,
    required this.onCircles,
    required this.onDiscovery,
    required this.onTag,
    required this.onSubscriptions,
    required this.onAddTag,
  });

  final String? activeTag;
  final String? activeTagLabel;
  final bool friendsActive;
  final bool circlesActive;
  final bool discoveryActive;
  final bool homeActive;
  final bool aggregateActive;
  final VoidCallback onHome;
  final VoidCallback onFriends;
  final VoidCallback onCircles;
  final VoidCallback onDiscovery;
  final ValueChanged<String> onTag;
  final VoidCallback onSubscriptions;
  final VoidCallback onAddTag;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space2,
        vertical: HyfaeTokens.space1,
      ),
      child: SingleChildScrollView(
        // Keyed by the open slice: a ScrollPosition survives a rebuild,
        // so a rail the reader scrolled earlier keeps that offset when a
        // slice inserts its identity chip at the rail's HEAD - and the
        // chip arrives partly off screen. tag_slice_cs.png showed exactly
        // that: "cultivation" with its `#` past the left edge, i.e. the
        // one affordance that answers "which tag am I reading?" arriving
        // half-erased. A new key starts a new position at zero; scrolling
        // within one unchanged slice is untouched.
        key: ValueKey<String>('tag-rail:${activeTag ?? 'slice'}'),
        scrollDirection: Axis.horizontal,
        child: Row(
          children: <Widget>[
            // "You are here". Tapping a tag chip on a post (or an
            // activity card) switches the slice without adding anything
            // to this rail, so the open slice had NO identity: the
            // tag_slice.png capture showed a page of posts with no chip
            // selected and no tag named — a reader could not tell which
            // tag they were reading, nor even that they were in a slice
            // rather than the feed they came from. Leading position so it
            // survives the rail's horizontal scroll at 280dp, and the X
            // is the way out (status by icon + text, not fill colour
            // alone).
            if (activeTag != null) ...<Widget>[
              _railChip(
                label: activeTagLabel ?? '#$activeTag',
                active: true,
                onTap: () => onTag(activeTag!),
                onLongPress: () =>
                    TagAliasSheet.show(context, seedTag: activeTag!),
                longPressTooltip: l10n.tagAliasManageEntry,
                onDelete: onHome,
                deleteTooltip: l10n.feedRailLeaveTag,
              ),
              const SizedBox(width: HyfaeTokens.space2),
            ],
            // Home (ticket 11, change C): all subscribed tags' posts
            // merged into one feed — the first position, the default
            // answer to "where do I look".
            _railChip(
              label: l10n.feedRailHome,
              active: homeActive,
              onTap: onHome,
            ),
            const SizedBox(width: HyfaeTokens.space2),
            _railChip(
              label: l10n.feedRailFriends,
              active: friendsActive,
              onTap: onFriends,
            ),
            const SizedBox(width: HyfaeTokens.space2),
            _railChip(
              label: l10n.circlesTitle,
              active: circlesActive,
              onTap: onCircles,
            ),
            const SizedBox(width: HyfaeTokens.space2),
            // The Discovery chip (implicit-endorsement ticket 05):
            // the bounded cold-start sample's one surface — stranger
            // posts sampled by the backend's discovery sub, always
            // available (spec Q21: an empty follow graph shows this
            // pointer, never silence).
            _railChip(
              label: l10n.feedRailDiscover,
              active: discoveryActive,
              onTap: onDiscovery,
            ),
            const SizedBox(width: HyfaeTokens.space2),
            // Subscriptions (ticket 11, change A): the management
            // surface's door. The chip carries a new-activity tally —
            // how many subscribed tags' census counts differ from
            // their last-visit markers — so "where is something new"
            // is answerable from the rail without visiting every tag.
            _railChip(
              label: l10n.feedRailSubscriptions,
              active: aggregateActive,
              onTap: onSubscriptions,
            ),
            const SizedBox(width: HyfaeTokens.space2),
            IconButton(
              onPressed: onAddTag,
              icon: const Icon(Icons.add_circle_outline),
              color: HyfaeTokens.textSecondary,
              iconSize: 20,
              tooltip: l10n.feedAddTagTooltip,
            ),
          ],
        ),
      ),
    );
  }

  Widget _railChip({
    required String label,
    required bool active,
    required VoidCallback onTap,
    VoidCallback? onLongPress,

    /// Renders the chip's exit: a labelled close target that LEAVES the
    /// state the chip names, rather than a selection marker that only
    /// says "you are here" and offers no way back.
    VoidCallback? onDelete,
    String? deleteTooltip,
    String? longPressTooltip,
  }) {
    // The chip's exit, built once so the labelled and unlabelled shapes
    // cannot drift: an icon-only control without a name is unlabeled to
    // a screen reader, so it is never rendered bare.
    final Widget? deleteTarget = onDelete == null
        ? null
        : GestureDetector(
            onTap: onDelete,
            child: Padding(
              padding: const EdgeInsets.all(HyfaeTokens.space1),
              child: Icon(
                Icons.close,
                // 16 + 4 padding on each side: a 24dp target, the floor
                // a tap target gets to be hit by a thumb.
                size: 16,
                color: active ? HyfaeTokens.accent : HyfaeTokens.textSecondary,
              ),
            ),
          );
    final Widget? deleteControl = deleteTarget == null
        ? null
        : deleteTooltip == null
        ? deleteTarget
        : Tooltip(message: deleteTooltip, child: deleteTarget);
    return Semantics(
      button: onLongPress != null,
      label: onLongPress == null
          ? null
          : '$label: ${longPressTooltip ?? label}',
      onLongPress: onLongPress,
      child: GestureDetector(
        onTap: onTap,
        onLongPress: onLongPress,
        child: Container(
          padding: const EdgeInsets.symmetric(
            horizontal: HyfaeTokens.space3,
            vertical: HyfaeTokens.space1,
          ),
          decoration: BoxDecoration(
            color: active ? HyfaeTokens.accentGlow : HyfaeTokens.spore,
            borderRadius: BorderRadius.circular(HyfaeTokens.radiusFull),
            border: Border.all(
              color: active ? HyfaeTokens.outlineActive : HyfaeTokens.outline,
              width: 0.5,
            ),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              Text(
                label,
                style: HyfaeText.label.copyWith(
                  color: active
                      ? HyfaeTokens.accent
                      : HyfaeTokens.textSecondary,
                ),
              ),
              if (deleteControl != null) deleteControl,
            ],
          ),
        ),
      ),
    );
  }
}

class _VerdictPlaceholderCard extends StatelessWidget {
  const _VerdictPlaceholderCard({
    required this.action,
    required this.authorLabel,
    required this.onUndo,
    required this.onReport,
  });

  final PostVerdictAction action;
  final String authorLabel;
  final VoidCallback onUndo;
  final VoidCallback onReport;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool blocked = action.tier == VerdictTier.blocked;
    final String reason = action.personScoped && action.tag == null
        ? l10n.placeholderReasonPerson(authorLabel)
        : action.personScoped
        ? l10n.placeholderReasonCross(authorLabel, action.tag!)
        : l10n.placeholderReasonTag(action.tag!);
    return Container(
      margin: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space3,
        vertical: HyfaeTokens.space1,
      ),
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Row(
        children: <Widget>[
          Icon(
            blocked ? Icons.block_outlined : Icons.visibility_off_outlined,
            color: HyfaeColors.textMuted,
            size: 20,
          ),
          const SizedBox(width: HyfaeTokens.space2),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(
                  blocked
                      ? l10n.placeholderBlockedTitle
                      : l10n.placeholderMutedTitle,
                  style: const TextStyle(
                    color: HyfaeColors.text,
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  reason,
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
              ],
            ),
          ),
          TextButton(
            onPressed: onUndo,
            child: Text(
              l10n.placeholderUndo,
              style: const TextStyle(color: HyfaeColors.accent, fontSize: 12),
            ),
          ),
          TextButton(
            onPressed: onReport,
            child: Text(
              l10n.placeholderReport,
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

String _shortAuthor(String? pubkey) =>
    pubkey == null ? 'anon' : npub.shortPubkey(pubkey);

/// One standing mute's placeholder row in the feed's hidden section
/// (block-and-report ticket 03's wire contract): the compact "post
/// muted" card naming the verdict kind and its scope, with the undo
/// that reverses exactly that verdict and the report that flags the
/// post. The row leaves on the next read, when the un-mute lets the
/// post back into its page.
class _HiddenEntryRow extends StatelessWidget {
  const _HiddenEntryRow({
    required this.entry,
    required this.onUndo,
    required this.onReport,
  });

  final HiddenFeedEntrySummary entry;
  final VoidCallback onUndo;
  final VoidCallback onReport;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String authorLabel = entry.author == null
        ? 'anon'
        : npub.shortPubkey(entry.author!);
    final String reason = switch (entry.reason) {
      'tag' => l10n.placeholderReasonTag(entry.tag ?? ''),
      'cross' => l10n.placeholderReasonCross(authorLabel, entry.tag ?? ''),
      _ => l10n.placeholderReasonPerson(authorLabel),
    };
    return Container(
      margin: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space3,
        vertical: HyfaeTokens.space1,
      ),
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Row(
        children: <Widget>[
          const Icon(
            Icons.visibility_off_outlined,
            color: HyfaeColors.textMuted,
            size: 20,
          ),
          const SizedBox(width: HyfaeTokens.space2),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(
                  l10n.placeholderMutedTitle,
                  style: const TextStyle(
                    color: HyfaeColors.text,
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  reason,
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
              ],
            ),
          ),
          TextButton(
            onPressed: onUndo,
            child: Text(
              l10n.placeholderUndo,
              style: const TextStyle(color: HyfaeColors.accent, fontSize: 12),
            ),
          ),
          TextButton(
            onPressed: onReport,
            child: Text(
              l10n.placeholderReport,
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// The feed's anonymous person-flag prompt (the engagement ask): one
/// unanswered flag from the decision inbox, rendered WITHOUT its
/// flagger — "someone flagged" is the whole attribution the card
/// claims, so the reader weighs the claim against the subject they can
/// open, never the messenger. Agree and disagree both cast the signed
/// vote the inbox screen casts; either answer removes the card, the
/// next unanswered flag (if any) arrives with the inbox's next read.
class _PersonFlagPromptCard extends ConsumerWidget {
  const _PersonFlagPromptCard({required this.ref});

  final WidgetRef ref;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final PersonFlagInboxState inbox = ref.watch(personFlagInboxProvider);
    final PersonFlagInboxItem? item = inbox.items
        .where(
          (PersonFlagInboxItem i) =>
              i.viewerVote == null && !i.blocked && !i.excluded,
        )
        .firstOrNull;
    if (item == null) {
      return const SizedBox.shrink();
    }
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String subject = npub.shortPubkey(item.subjectPubkey);
    return FutureBuilder<String>(
      future: _subjectName(ref, item.subjectPubkey),
      builder: (BuildContext context, AsyncSnapshot<String> snap) {
        final String name = snap.data ?? subject;
        return Container(
          margin: const EdgeInsets.symmetric(
            horizontal: HyfaeTokens.space3,
            vertical: HyfaeTokens.space1,
          ),
          padding: const EdgeInsets.all(HyfaeTokens.space3),
          decoration: BoxDecoration(
            color: HyfaeColors.card,
            borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
            border: Border.all(color: HyfaeColors.border, width: 0.5),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(
                children: <Widget>[
                  const Icon(
                    Icons.flag_outlined,
                    size: 16,
                    color: HyfaeColors.amber,
                  ),
                  const SizedBox(width: HyfaeTokens.space2),
                  Expanded(
                    child: Text(
                      l10n.personFlagFeedPrompt(name, item.value),
                      style: const TextStyle(
                        color: HyfaeColors.text,
                        fontSize: 13,
                      ),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: HyfaeTokens.space2),
              Row(
                mainAxisAlignment: MainAxisAlignment.end,
                children: <Widget>[
                  TextButton(
                    onPressed: () => _vote(context, item, false),
                    child: Text(
                      l10n.compassAxisDisagree,
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textSecondary,
                      ),
                    ),
                  ),
                  const SizedBox(width: HyfaeTokens.space2),
                  FilledButton.tonal(
                    onPressed: () => _vote(context, item, true),
                    child: Text(
                      l10n.compassAxisAgree,
                      // Same pair as the suggest card's agree button: the
                      // tonal fill is the accent wash, so the label wears
                      // the on-color. Accent-on-accent was invisible
                      // (the live review's empty green pill).
                      style: HyfaeText.label.copyWith(color: HyfaeColors.bg),
                    ),
                  ),
                ],
              ),
            ],
          ),
        );
      },
    );
  }

  Future<String> _subjectName(WidgetRef ref, String pubkey) async {
    // One fetch, best-effort: the fallback is the short pubkey, which
    // the card already renders while the future is pending.
    final profile = await ref.read(authorProfilesProvider).fetch(pubkey);
    final nickname = profile?.name;
    return (nickname == null || nickname.isEmpty || nickname == 'anon')
        ? npub.shortPubkey(pubkey)
        : nickname;
  }

  Future<void> _vote(
    BuildContext context,
    PersonFlagInboxItem item,
    bool agree,
  ) async {
    // Both captured before the await: the failure copy is the frame the
    // tap happened in, not whatever locale is current when the engine
    // answers.
    final messenger = ScaffoldMessenger.of(context);
    final Locale locale = Localizations.localeOf(context);
    try {
      await ref.read(personFlagInboxProvider.notifier).vote(item, agree);
    } catch (e) {
      final AppLocalizations l10n = await AppLocalizations.delegate.load(
        locale,
      );
      messenger.showSnackBar(
        SnackBar(
          content: Text(l10n.personFlagInboxActionFailed('$e')),
          backgroundColor: HyfaeColors.red,
        ),
      );
    }
  }
}

/// The feed's anonymous alias prompt: one pending alias suggestion from
/// the overview's unfiltered read, rendered WITHOUT its declarer —
/// "someone suggested" is the whole attribution, the reader judging
/// the pair against the tags themselves. Agree accepts the
/// declarations (the same op the alias sheet casts), disagree
/// dismisses them; either answer removes the card, the next pending
/// suggestion arrives with the overview's next read.
class _AliasPromptCard extends ConsumerWidget {
  const _AliasPromptCard();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AliasSuggestion? suggestion = ref.watch(aliasPromptProvider).value;
    if (suggestion == null) {
      return const SizedBox.shrink();
    }
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Container(
      margin: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space3,
        vertical: HyfaeTokens.space1,
      ),
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              const Icon(
                Icons.merge_outlined,
                size: 16,
                color: HyfaeColors.accent,
              ),
              const SizedBox(width: HyfaeTokens.space2),
              Expanded(
                child: Text(
                  l10n.feedAliasPrompt(suggestion.tagA, suggestion.tagB),
                  style: const TextStyle(color: HyfaeColors.text, fontSize: 13),
                ),
              ),
            ],
          ),
          const SizedBox(height: HyfaeTokens.space2),
          Row(
            mainAxisAlignment: MainAxisAlignment.end,
            children: <Widget>[
              TextButton(
                onPressed: () => _decide(context, ref, suggestion, false),
                child: Text(
                  l10n.compassAxisDisagree,
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
              ),
              const SizedBox(width: HyfaeTokens.space2),
              FilledButton.tonal(
                onPressed: () => _decide(context, ref, suggestion, true),
                child: Text(
                  l10n.compassAxisAgree,
                  // The tonal fill IS the accent wash; a label painted in
                  // the same accent vanished into it (the live review:
                  // the feed's agree button read as an empty green pill).
                  // A filled control carries its on-color, not its own
                  // accent back on itself.
                  style: HyfaeText.label.copyWith(color: HyfaeColors.bg),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }

  Future<void> _decide(
    BuildContext context,
    WidgetRef ref,
    AliasSuggestion suggestion,
    bool agree,
  ) async {
    // Captured before the await: the failure copy is the frame the tap
    // happened in.
    final messenger = ScaffoldMessenger.of(context);
    final Locale locale = Localizations.localeOf(context);
    try {
      await ref
          .read(engineProvider)
          .command(
            module: BackendEndpoints.ratingModule,
            operation: agree
                ? BackendEndpoints.ratingAcceptAliases
                : BackendEndpoints.ratingDismissAliases,
            payload: <String, Object?>{'eventIds': suggestion.declarationIds},
          );
      ref.invalidate(aliasPromptProvider);
    } catch (e) {
      final AppLocalizations l10n = await AppLocalizations.delegate.load(
        locale,
      );
      messenger.showSnackBar(
        SnackBar(
          // This is the alias-verdict write, not a flag-inbox decision —
          // naming the wrong surface here once made a suggestion-card
          // failure read "Flag decision not saved".
          content: Text(l10n.aliasVerdictActionFailed('$e')),
          backgroundColor: HyfaeColors.red,
        ),
      );
    }
  }
}
