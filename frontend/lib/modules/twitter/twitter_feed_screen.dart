import 'dart:async';

import 'package:flutter/cupertino.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/providers/verdicts_provider.dart';
import '../profile/mutes_provider.dart';
import '../../shared/models/profile.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../shared/providers/blocked_tags_provider.dart';
import '../../shared/providers/pinned_tags_provider.dart';
import '../../shared/providers/tag_counts_provider.dart';
import '../../shared/providers/topic_candidates_provider.dart';
import '../../shared/providers/topic_provider.dart';
import '../../shared/providers/relay_list_provider.dart';
import '../../shared/providers/people_recommend_provider.dart';
import '../../src/core/identity/identity_provider.dart';
import '../profile/network_provider.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/network_ask_consent.dart';
import '../../shared/providers/backfill_status_provider.dart';
import '../../shared/providers/aliases_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/backfill_status_bar.dart';
import '../../shared/widgets/empty_state_placeholder.dart';
import '../../shared/widgets/menu_sheet.dart';
import '../notifications/notification_bell.dart';
import '../search/search_screen.dart';
import '../settings/storage_scope_screen.dart';
import '../profile/profile_screen.dart';
import '../wiki/wiki_article_screen.dart';
import '../wiki/wiki_providers.dart';
import '../../shared/providers/tag_aggregates_provider.dart';
import '../../shared/providers/tag_visit_provider.dart';
import 'edition_display.dart';
import 'understood_languages_provider.dart';
import 'feed_page_size.dart';
import 'twitter_compose_screen.dart';
import 'twitter_discovery_feed_provider.dart';
import 'twitter_feed_provider.dart';
import 'twitter_home_feed_provider.dart';
import 'twitter_friends_feed_provider.dart';
import 'twitter_multi_tag_feed_provider.dart';
import 'twitter_post_screen.dart';
import 'twitter_tag_feed_provider.dart';
import 'feed_filter_provider.dart';
import 'feed_interleave.dart';
import 'feed_tuning_provider.dart';
import 'interest_profile_provider.dart';
import 'trending_tags_provider.dart';
import 'widgets/feed_filter_sheet.dart';
import 'widgets/feed_tuning_card.dart';
import 'widgets/interest_picker_sheet.dart';
import 'hidden_feed_summary.dart';
import 'widgets/hidden_feed_affordance.dart';
import 'widgets/moderation_sheet.dart';
import 'widgets/tag_activity_card.dart';
import 'widgets/tag_subscriptions_sheet.dart';
import 'widgets/tag_alias_sheet.dart';
import 'wiki_teaser_provider.dart';
import 'widgets/twitter_post_card.dart';
import 'widgets/block_mute_sheet.dart';
import '../../../src/core/contracts/backend_endpoints.dart';
import '../../../shared/engine/engine_helper.dart';
import '../../../shared/providers/author_profiles_provider.dart';
import '../../../shared/providers/person_flag_inbox_provider.dart';
import 'widgets/tag_people_header.dart';
import 'widgets/wiki_article_teaser_card.dart';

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
class TwitterFeedScreen extends ConsumerStatefulWidget {
  const TwitterFeedScreen({super.key, this.initialTag});

  /// A tag to open directly as the feed's slice — the search screen's
  /// tag-hit rows push the feed this way instead of going dead on
  /// tap (a tag feed is a slice of this screen, not its own route).
  final String? initialTag;

  @override
  ConsumerState<TwitterFeedScreen> createState() => _TwitterFeedScreenState();
}

/// Which slice the feed is showing. Friends and tag feeds reuse
/// TwitterFeedState (same post shape, different source provider).
sealed class _FeedSlice {
  const _FeedSlice();
}

class _AllSlice extends _FeedSlice {
  const _AllSlice();
}

class _FriendsSlice extends _FeedSlice {
  const _FriendsSlice();
}

class _TagSlice extends _FeedSlice {
  const _TagSlice(this.tag);
  final String tag;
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

class _TwitterFeedScreenState extends ConsumerState<TwitterFeedScreen> {
  final ScrollController _scrollController = ScrollController();
  Timer? _scrollDebounce;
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
    // The ask's arrival is the feed's refresh signal: a completed
    // tag-range want re-reads the tag slice in place, instead of the
    // reader having to leave and come back (feed-integrity ticket 06).
    ref.listenManual<Map<String, BackfillQueryStatus>>(backfillStatusProvider, (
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
        ref.invalidate(twitterTagFeedProvider(tag));
      }
    });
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
    ref.read(twitterFeedProvider.notifier).setPageSize(pageSize);
    ref.read(twitterFriendsFeedProvider.notifier).setPageSize(pageSize);
    final List<String> homeTags = ref
        .read(tagAggregatesProvider.notifier)
        .subscribedUnion(ref.read(pinnedTagsProvider));
    ref
        .read(twitterHomeFeedProvider(MultiTagFeedKey(homeTags)).notifier)
        .setPageSize(pageSize);
    if (_slice is _DiscoverySlice) {
      ref.read(twitterDiscoveryFeedProvider.notifier).setPageSize(pageSize);
    }
    if (_slice is _TagSlice) {
      ref
          .read(twitterTagFeedProvider((_slice as _TagSlice).tag).notifier)
          .setPageSize(pageSize);
    }
  }

  @override
  void dispose() {
    _scrollController.removeListener(_onScroll);
    _scrollController.dispose();
    _scrollDebounce?.cancel();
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

  // ~300ms viewport-idle debounce (per pkg/rendezvous/wantlist.go's own trigger
  // guidance) before issuing a backfill want, so fast scrolling doesn't hammer the
  // network with a want per scroll tick.
  void _onScroll() {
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
      ref.read(twitterDiscoveryFeedProvider.notifier).loadMore();
      return;
    }
    // The All/Home slice pages the same held store first: a load-more
    // read is local and instant, the network ask only when the held
    // pages are exhausted (the pagination dead-end's other half — the
    // feed used to end at its first wire page even with a hundred
    // held posts).
    // Each union slice reads its own provider's cursor contract: the
    // All feed is one provider, Home's merged union is the home
    // family's (its per-branch cursor design is still open — until it
    // lands Home declines quietly instead of asking the network), the
    // aggregate is the multi-tag family over its tag set.
    if (_slice is _AllSlice) {
      unawaited(ref.read(twitterFeedProvider.notifier).loadMore());
      return;
    }
    if (_slice is _HomeSlice) {
      final List<String> homeTags = ref
          .read(tagAggregatesProvider.notifier)
          .subscribedUnion(ref.read(pinnedTagsProvider));
      final homeKey = MultiTagFeedKey(homeTags);
      final homeState = ref.read(twitterHomeFeedProvider(homeKey));
      if (homeState.pageHasMore) {
        unawaited(
          ref.read(twitterHomeFeedProvider(homeKey).notifier).loadMore(),
        );
      }
      return;
    }
    if (_slice is _AggregateSlice) {
      final _AggregateSlice agg = _slice as _AggregateSlice;
      final TwitterFeedState aggState = ref.read(
        twitterMultiTagFeedProvider(MultiTagFeedKey(agg.tags)),
      );
      if (aggState.pageHasMore) {
        unawaited(
          ref
              .read(
                twitterMultiTagFeedProvider(MultiTagFeedKey(agg.tags))
                    .notifier,
              )
              .loadMore(),
        );
      }
      return;
    }
    final tag = _slice is _TagSlice ? (_slice as _TagSlice).tag : null;
    if (tag == null) return;

    final feedState = ref.read(twitterTagFeedProvider(tag));
    if (feedState.posts.isEmpty) return;
    // The held store pages first (the wire's hasMore/nextCursor
    // contract): what the node holds renders before anything is asked
    // across the network, and the want below only fires once the held
    // pages run out.
    if (feedState.pageHasMore) {
      unawaited(ref.read(twitterTagFeedProvider(tag).notifier).loadMore());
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

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // The tag whose slice is open, if any: the pinned title and the
    // rail's selected chip must read from one source, or the two places
    // that name the current view can disagree.
    final String? activeTag = _slice is _TagSlice
        ? (_slice as _TagSlice).tag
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

    final TwitterFeedState feedState;
    // Home's tag set: every subscribed tag (pins + aggregate
    // members), recomputed per build — pin and aggregate changes
    // re-request on the next build, the family key riding the set.
    final List<String> subscribed = ref
        .read(tagAggregatesProvider.notifier)
        .subscribedUnion(pinnedTags);
    final bool showingAll = _slice is _AllSlice || _slice is _HomeSlice;
    switch (_slice) {
      case _AllSlice():
        feedState = ref.watch(twitterFeedProvider);
      case _HomeSlice():
        feedState = ref.watch(
          twitterHomeFeedProvider(MultiTagFeedKey(subscribed)),
        );
      case _FriendsSlice():
        feedState = ref.watch(twitterFriendsFeedProvider);
      case _DiscoverySlice():
        // Stranger-only, locally sampled posts from post.discoveryFeed.
        feedState = ref.watch(twitterDiscoveryFeedProvider);
      case _TagSlice(:final tag):
        feedState = ref.watch(twitterTagFeedProvider(tag));
      case _AggregateSlice(:final tags):
        feedState = ref.watch(
          twitterMultiTagFeedProvider(MultiTagFeedKey(tags)),
        );
    }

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
    final bool empty = !loading && gatedPosts.isEmpty;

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
        (_slice is _HomeSlice || _slice is _AllSlice) && rankedPosts.isNotEmpty
        ? _interleaveTailoring(rankedPosts, subscribed.toSet())
        : <FeedEntry>[for (final Post post in rankedPosts) FeedPostEntry(post)];

    return Scaffold(
      body: CustomScrollView(
        controller: _scrollController,
        slivers: <Widget>[
          // Pull-to-refresh (the user's Facebook-refresh gesture): the
          // tag slice's reopen path forces the backend's network widen
          // past its staleness gate, so pulling down asks the relays
          // for whatever is newest. The other slices refresh from
          // local state as their providers do.
          CupertinoSliverRefreshControl(
            onRefresh: () async {
              switch (_slice) {
                case _TagSlice(:final tag):
                  // Rebuild the tag controller: build() re-requests with
                  // the widen flag (autoDispose family — invalidating is
                  // the reopen).
                  ref.invalidate(twitterTagFeedProvider(tag));
                case _AllSlice():
                  ref.read(twitterFeedProvider.notifier).refreshFeed();
                case _HomeSlice():
                  ref.invalidate(
                    twitterHomeFeedProvider(MultiTagFeedKey(subscribed)),
                  );
                case _AggregateSlice(:final tags):
                  ref.invalidate(
                    twitterMultiTagFeedProvider(MultiTagFeedKey(tags)),
                  );
                case _FriendsSlice():
                  ref.invalidate(twitterFriendsFeedProvider);
                case _DiscoverySlice():
                  ref.read(twitterDiscoveryFeedProvider.notifier).refresh();
              }
              // Hold the spinner until the slice's first result lands,
              // bounded: a stuck spinner is worse than an early release.
              await Future<void>.delayed(const Duration(milliseconds: 700));
            },
          ),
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
            title: activeTag == null
                ? Text('hyfae', style: HyfaeText.title)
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
                    tooltip:
                        MaterialLocalizations.of(context).backButtonTooltip,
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
              pinnedTags: pinnedTags,
              tagCounts: tagCounts,
              activeTag: activeTag,
              activeTagLabel: activeTagLabel,
              friendsActive: _slice is _FriendsSlice,
              discoveryActive: _slice is _DiscoverySlice,
              homeActive: _slice is _HomeSlice,
              aggregateActive: _slice is _AggregateSlice,
              onHome: () => setState(() {
                _slice = const _HomeSlice();
                _activeBackfillQueryId = null;
              }),
              onAll: () => setState(() {
                _slice = const _AllSlice();
                _activeBackfillQueryId = null;
              }),
              onFriends: () => setState(() {
                _slice = const _FriendsSlice();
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
                  ref.read(backfillStatusProvider.notifier).clear(
                        _activeBackfillQueryId!,
                      );
                  _slice is _TagSlice
                      ? ref.invalidate(
                          twitterTagFeedProvider(
                            (_slice as _TagSlice).tag,
                          ),
                        )
                      : ref.invalidate(twitterFeedProvider);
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
          if (showingAll)
            SliverToBoxAdapter(child: _AliasPromptCard()),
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
                    if (_slice is _AllSlice ||
                        (_slice is _HomeSlice && subscribed.isEmpty))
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
          if (showingAll) _wikiTeasersSliver(),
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
                            final AppLocalizations l10n =
                                AppLocalizations.of(context);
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
                              ref
                                  .read(twitterFeedProvider.notifier)
                                  .refreshFeed();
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
                      : TwitterPostCard(
                  post: post,
                  // A rating changes the post's aggregate; re-run the
                  // feed query so the compass badge re-renders
                  // (lvp-finishing ticket 03, symptom A).
                  onRated: () =>
                      ref.read(twitterFeedProvider.notifier).refreshFeed(),
                  // All feed's own provider already optimistically
                  // dropped the deleted post; the refresh reconciles
                  // everything around it (comment trees, engagement).
                  onDeleted: () =>
                      ref.read(twitterFeedProvider.notifier).refreshFeed(),
                  // A verdict that stuck swaps this card for its
                  // placeholder in the same frame (block-and-report
                  // ticket 03's sheet contract).
                  onVerdict: (PostVerdictAction action) =>
                      setState(() => _localVerdicts[post.id] = action),
                  onOpen: () => Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      settings: const RouteSettings(name: 'post'),
                      builder: (_) => TwitterPostScreen(postId: post.id),
                    ),
                  ),
                  onTapAuthor: (author) {
                    Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        settings: const RouteSettings(name: 'profile'),
                        builder: (_) =>
                            ProfileScreen(authorPubkey: author.pubkey),
                      ),
                    );
                  },
                  onTapTag: (tag) {
                    setState(() => _slice = _TagSlice(tag));
                    _recordTagVisit(tag, tagCounts[tag] ?? 0);
                  },
                ),
                // The activity card opens the slice with the same visit
                // funnel every other tag entry rides; its own button
                // pins (one editable list — the card IS the doorway, the
                // pin IS the follow).
                FeedActivityEntry(:final active) => TagActivityCard(
                  tag: active.tag,
                  count: active.count,
                  followed: pinnedTags.contains(active.tag),
                  onOpenTag: (tag) {
                    setState(() => _slice = _TagSlice(tag));
                    _recordTagVisit(tag, tagCounts[tag] ?? 0);
                  },
                  onFollow: (tag) =>
                      ref.read(pinnedTagsProvider.notifier).pinTag(tag),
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
                    final AppLocalizations l10n =
                        AppLocalizations.of(context);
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
                          twitterTagFeedProvider(
                            (_slice as _TagSlice).tag,
                          ),
                        );
                      } else {
                        ref.invalidate(twitterFeedProvider);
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
                builder: (_) => const TwitterComposeScreen(),
              ),
            ),
            child: const Icon(Icons.add),
          ),
        ],
      ),
    );
  }

  /// Wires the providers into the pure interleave (feed tailoring):
  /// trending read, blocked/subscribed sets, and the screen-owned
  /// tuning-prompt adoption. The eligibility and cadence rules
  /// themselves live in [interleaveFeedItems], pure and pinned by its
  /// own tests.
  List<FeedEntry> _interleaveTailoring(
    List<Post> posts,
    Set<String> subscribed,
  ) {
    final Set<String> blocked = ref.watch(blockedTagsProvider).toSet();
    final List<TrendingTagView> trending =
        ref.watch(trendingTagsProvider(20)).value ?? const <TrendingTagView>[];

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
      trending: trending,
      subscribed: subscribed,
      blocked: blocked,
      prompt: _currentTuningPrompt,
    );
  }

  /// Opens the first-run interest picker (feed tailoring): the
  /// cold-start questionnaire over trending + census tags. Reachable
  /// from the Home empty state before first answer and from the tag
  /// browser's standing row after it.
  void _showInterestPicker() {
    showModalBottomSheet<void>(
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

  /// Wiki-article teasers, interleaved above the post list on the All
  /// slice only — the twitter+wiki integration point the map named.
  Widget _wikiTeasersSliver() {
    return Consumer(
      builder: (context, ref, _) {
        final WikiTeaserState teasers = ref.watch(wikiTeaserProvider);
        if (teasers.articles.isEmpty) return const SliverToBoxAdapter();
        return SliverList.separated(
          itemCount: teasers.articles.length,
          separatorBuilder: (_, __) => const SizedBox(height: 0),
          itemBuilder: (_, int i) {
            final WikiArticleSummary article = teasers.articles[i];
            return WikiArticleTeaserCard(
              article: article,
              onOpen: () => Navigator.of(context).push(
                MaterialPageRoute<void>(
                  settings: const RouteSettings(name: 'wiki-article'),
                  builder: (_) => WikiArticleScreen(
                    article: WikiArticleRef.fromSummary(article),
                  ),
                ),
              ),
            );
          },
        );
      },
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

  void _openFilterSheet({required bool showDials}) {
    // The filter sheet (ticket 05). Language-only on non-composing
    // slices — the dials are composition params those feeds never
    // honor, the language filter is every-slice by design.
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (sheetContext) => FeedFilterSheet(showDials: showDials),
    );
  }

  String _emptyMessage(AppLocalizations l10n) {
    switch (_slice) {
      case _AllSlice():
        return l10n.feedEmptyAll;
      // Home preserves the established All-feed cold-start wording
      // when no tags are subscribed; subscribed tags name Home.
      case _HomeSlice():
        final List<String> homeSubscribed = ref
            .read(tagAggregatesProvider.notifier)
            .subscribedUnion(ref.read(pinnedTagsProvider));
        return homeSubscribed.isEmpty ? l10n.feedEmptyAll : l10n.feedEmptyHome;
      case _FriendsSlice():
        return l10n.feedEmptyFriends;
      case _DiscoverySlice():
        return l10n.feedEmptyDiscovery;
      case _TagSlice(:final tag):
        return l10n.feedEmptyTag(tag);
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
    // The census read for the visit marker (the build's own copy is
    // not in scope here).
    final Map<String, int> counts = <String, int>{
      for (final TagCountView c
          in ref.read(tagCountsProvider('')).value ?? const <TagCountView>[])
        c.tag: c.count,
    };
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => TagSubscriptionsSheet(
          onOpenTag: (tag) {
            // Popping back into the feed with the chosen slice — the
            // visit marker rides the same tap (the row was the entry).
            Navigator.of(context).pop();
            setState(() {
              _slice = _TagSlice(tag);
              _activeBackfillQueryId = null;
            });
            _recordTagVisit(tag, counts[tag] ?? 0);
          },
          onManageAliases: (tag) => TagAliasSheet.show(context, seedTag: tag),
          onOpenAggregate: (TagAggregate aggregate) {
            Navigator.of(context).pop();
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
      builder: (context) => _TagBrowserSheet(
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
                          Text(person.label, style: HyfaeText.label),
                          Text(
                            _reason(context, person),
                            style: HyfaeText.caption.copyWith(
                              color: HyfaeColors.textDim,
                            ),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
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
          ],
        ),
      ),
    );
  }

  String _reason(BuildContext context, RecommendedPerson person) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<String> reasons = <String>[
      if (person.mutuals > 0) l10n.peopleRecommendMutuals(person.mutuals),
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
    required this.pinnedTags,
    required this.tagCounts,
    required this.activeTag,
    required this.activeTagLabel,
    required this.friendsActive,
    required this.discoveryActive,
    required this.homeActive,
    required this.aggregateActive,
    required this.onHome,
    required this.onAll,
    required this.onFriends,
    required this.onDiscovery,
    required this.onTag,
    required this.onSubscriptions,
    required this.onAddTag,
  });

  final List<String> pinnedTags;

  /// Tag → held-post count, from post.tagCounts. Used by the
  /// Subscriptions chip's new-activity tally, not by any rail label.
  final Map<String, int> tagCounts;
  final String? activeTag;
  final String? activeTagLabel;
  final bool friendsActive;
  final bool discoveryActive;
  final bool homeActive;
  final bool aggregateActive;
  final VoidCallback onHome;
  final VoidCallback onAll;
  final VoidCallback onFriends;
  final VoidCallback onDiscovery;
  final ValueChanged<String> onTag;
  final VoidCallback onSubscriptions;
  final VoidCallback onAddTag;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool allActive =
        !friendsActive &&
        !discoveryActive &&
        !homeActive &&
        !aggregateActive &&
        activeTag == null;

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
            _railChip(label: l10n.feedRailAll, active: allActive, onTap: onAll),
            const SizedBox(width: HyfaeTokens.space2),
            _railChip(
              label: l10n.feedRailFriends,
              active: friendsActive,
              onTap: onFriends,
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

class _TagBrowserSheet extends ConsumerStatefulWidget {
  const _TagBrowserSheet({
    required this.onPin,
    required this.onUnpin,
    required this.onBlock,
    required this.onUnblock,
  });

  final void Function(String) onPin;
  final void Function(String) onUnpin;
  final void Function(String) onBlock;
  final void Function(String) onUnblock;

  @override
  ConsumerState<_TagBrowserSheet> createState() => _TagBrowserSheetState();
}

class _TagBrowserSheetState extends ConsumerState<_TagBrowserSheet> {
  String _query = '';

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String normalizedQuery = _query.trim().toLowerCase();
    // Every source is a watched provider (feed tailoring rework): a pin
    // made anywhere — this sheet's own rows, the interest picker nested
    // inside it — re-renders them; a snapshot taken at open time went
    // stale the moment any pin path ran.
    final Set<String> pinned = ref.watch(pinnedTagsProvider).toSet();
    final Set<String> blocked = ref.watch(blockedTagsProvider).toSet();
    final List<String> recentTags = ref.watch(tagSuggestionsProvider);
    // "Active now" (feed tailoring): the recent-window read — what is
    // being talked about among the posts this device holds, leading
    // the browser because it is the question the census cannot answer.
    // Local truth by construction; never a global trending claim.
    final List<TrendingTagView> trending =
        (ref.watch(trendingTagsProvider(20)).value ?? const <TrendingTagView>[])
            .where((TrendingTagView t) => !blocked.contains(t.tag))
            .toList(growable: false);
    // Discovery is the census now (ticket 10): every tag on held posts,
    // most-used first, prefix-filtered by the search box server-side.
    // Recents ride alongside — a tag you used is a tag you may pin,
    // whether or not this node holds any posts carrying it.
    final AsyncValue<List<TagCountView>> census = ref.watch(
      tagCountsProvider(normalizedQuery),
    );
    final Map<String, int> counts = <String, int>{
      for (final TagCountView c in census.value ?? const <TagCountView>[])
        c.tag: c.count,
    };
    final List<TagCountView> discovered =
        (census.value ?? const <TagCountView>[])
            .where((TagCountView view) => !blocked.contains(view.tag))
            .toList(growable: false);
    final List<String> recents = recentTags
        .where((String t) => normalizedQuery.isEmpty && !counts.containsKey(t))
        .toList(growable: false);
    // Free-text tags have no registry — the typed query itself is always
    // pinnable, listed first when it isn't among the suggestions.
    final bool queryIsNew =
        normalizedQuery.isNotEmpty &&
        !counts.containsKey(normalizedQuery) &&
        !recents.contains(normalizedQuery) &&
        !pinned.contains(normalizedQuery);
    final List<TrendingTagView> trendingHits = trending
        .where(
          (TrendingTagView t) =>
              normalizedQuery.isEmpty || t.tag.startsWith(normalizedQuery),
        )
        .toList(growable: false);

    return Padding(
      padding: const EdgeInsets.all(HyfaeTokens.space4),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(l10n.tagBrowserTitle, style: HyfaeText.title),
          const SizedBox(height: HyfaeTokens.space3),
          TextField(
            onChanged: (v) => setState(() => _query = v),
            style: HyfaeText.body,
            decoration: InputDecoration(
              hintText: l10n.tagBrowserSearchHint,
              isDense: true,
            ),
          ),
          const SizedBox(height: HyfaeTokens.space3),
          Flexible(
            child: census.when(
              loading: () => const Center(
                child: Padding(
                  padding: EdgeInsets.all(HyfaeTokens.space4),
                  child: SizedBox(
                    width: 18,
                    height: 18,
                    child: CircularProgressIndicator(
                      strokeWidth: 2,
                      color: HyfaeTokens.accent,
                    ),
                  ),
                ),
              ),
              // A failure that whispers is a failure the user attributes to
              // their own network. The copy carries what happened (not a
              // color), and the tier is the one this fill supports at AA, so
              // the sentence is at least readable when it appears.
              error: (Object e, StackTrace _) => Text(
                l10n.tagBrowserDiscoveryFailed('$e'),
                style: HyfaeText.caption.copyWith(
                  color: HyfaeTokens.textPrimary,
                ),
              ),
              data: (List<TagCountView> rows) => Material(
                color: Colors.transparent,
                child: ListView(
                  shrinkWrap: true,
                  children: <Widget>[
                    // The standing door back into the interest picker
                    // (feed tailoring): first run happens from the Home
                    // empty state; this row is how it is REACHED after,
                    // instead of becoming dark-mode-only machinery.
                    if (normalizedQuery.isEmpty)
                      ListTile(
                        dense: true,
                        visualDensity: VisualDensity.compact,
                        leading: const Icon(
                          Icons.interests,
                          size: 16,
                          color: HyfaeTokens.accent,
                        ),
                        // The body tier, not `label`: the tag rows under
                        // this one title themselves at body (13), so at 11
                        // the door into the picker rendered smaller than
                        // what was behind it (the menu sheet's inversion,
                        // same cause - `label` is a chip style, and this is
                        // a row). Trailing chevron because this row OPENS
                        // something; the pin row below acts in place and so
                        // wears none.
                        title: Text(
                          l10n.tagBrowserPickInterests,
                          style: HyfaeText.body.copyWith(
                            color: HyfaeTokens.accent,
                          ),
                        ),
                        trailing: const Icon(
                          Icons.chevron_right,
                          size: 16,
                          color: HyfaeTokens.textSecondary,
                        ),
                        onTap: () => showModalBottomSheet<void>(
                          context: context,
                          backgroundColor: _sheetFill,
                          isScrollControlled: true,
                          shape: const RoundedRectangleBorder(
                            borderRadius: BorderRadius.vertical(
                              top: Radius.circular(HyfaeTokens.radiusLg),
                            ),
                          ),
                          builder: (_) => const InterestPickerSheet(),
                        ),
                      ),
                    ListTile(
                      dense: true,
                      visualDensity: VisualDensity.compact,
                      leading: const Icon(
                        Icons.link,
                        size: 16,
                        color: HyfaeTokens.accent,
                      ),
                      title: Text(
                        l10n.tagAliasManageEntry,
                        style: HyfaeText.body.copyWith(
                          color: HyfaeTokens.accent,
                        ),
                      ),
                      trailing: const Icon(
                        Icons.chevron_right,
                        size: 16,
                        color: HyfaeTokens.textSecondary,
                      ),
                      onTap: () =>
                          TagAliasSheet.show(context, seedTag: normalizedQuery),
                    ),
                    if (queryIsNew)
                      ListTile(
                        dense: true,
                        visualDensity: VisualDensity.compact,
                        leading: const Icon(
                          Icons.add,
                          size: 16,
                          color: HyfaeTokens.accent,
                        ),
                        title: Text(
                          l10n.tagBrowserPinTag(normalizedQuery),
                          // Body tier for the same reason as the row above:
                          // it sits among 13px tag rows.
                          style: HyfaeText.body.copyWith(
                            color: HyfaeTokens.accent,
                          ),
                        ),
                        onTap: () => widget.onPin(normalizedQuery),
                      ),
                    // Active now leads the browser (feed tailoring):
                    // recent-window activity answers "what is being
                    // talked about", the question the all-time census
                    // below cannot. Empty or cold trending simply
                    // skips the section — never a stuck placeholder.
                    if (trendingHits.isNotEmpty) ...<Widget>[
                      _sectionHeader(
                        l10n.tagBrowserActiveNowHeader,
                        l10n.tagBrowserActiveNowSubtitle,
                        Icons.trending_up,
                      ),
                      for (final TrendingTagView t in trendingHits)
                        _trendingTile(l10n, t, pinned.contains(t.tag)),
                    ],
                    if (discovered.isNotEmpty) ...<Widget>[
                      _sectionHeader(
                        l10n.tagBrowserMostPostsHeader,
                        null,
                        Icons.tag,
                      ),
                      ...discovered.map(
                        (TagCountView view) =>
                            _tagTile(l10n, view, view.count, pinned),
                      ),
                    ],
                    ...recents.map(
                      (tag) => _tagTile(
                        l10n,
                        TagCountView(tag: tag, count: 0),
                        null,
                        pinned,
                      ),
                    ),
                    // The blocked list's home (wayfinder ticket 03):
                    // struck-through rows with an unblock action, shown
                    // only when the verdict list is non-empty and the
                    // search box is not filtering (a blocked tag the user
                    // types is un-blockable through the same rows).
                    if (blocked.isNotEmpty &&
                        (normalizedQuery.isEmpty ||
                            blocked.any(
                              (String b) => b.startsWith(normalizedQuery),
                            ))) ...<Widget>[
                      const SizedBox(height: HyfaeTokens.space2),
                      Padding(
                        padding: const EdgeInsets.only(
                          bottom: HyfaeTokens.space1,
                        ),
                        child: Text(
                          l10n.tagBrowserBlockedHeader,
                          style: HyfaeText.label,
                        ),
                      ),
                      for (final String tag in blocked)
                        if (normalizedQuery.isEmpty ||
                            tag.startsWith(normalizedQuery))
                          _blockedTile(l10n, tag),
                    ],
                    // Relay routing for the exact tag being searched
                    // (ticket 10's topic.candidates read): which relays
                    // trusted peers signalled for this tag, WoT-weighted
                    // — how the feed reaches beyond local posts.
                    if (normalizedQuery.isNotEmpty)
                      _CandidatesLine(tag: normalizedQuery),
                  ],
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }

  /// One section header in the browser: icon + label (status is never
  /// carried by color alone) and an optional honest-scope subtitle.
  Widget _sectionHeader(String label, String? subtitle, IconData icon) {
    return Padding(
      padding: const EdgeInsets.only(
        top: HyfaeTokens.space2,
        bottom: HyfaeTokens.space1,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              Icon(icon, size: 12, color: HyfaeTokens.textTertiary),
              const SizedBox(width: HyfaeTokens.space1),
              Text(label, style: HyfaeText.label),
            ],
          ),
          // The scope sentence is this section's honesty: "Active now"
          // without "recent posts among what this device holds" is a
          // trending-worldwide claim the architecture cannot make. Copy
          // that exists to keep a promise honest is not decoration, so it
          // wears the tier that holds AA on this sheet rather than the one
          // that says "dimmer than the header".
          if (subtitle != null) Text(subtitle, style: HyfaeText.caption),
        ],
      ),
    );
  }

  /// One "Active now" row: the recent-window count, not the census —
  /// the same local-truth scoping the feed's activity cards carry.
  Widget _trendingTile(
    AppLocalizations l10n,
    TrendingTagView t,
    bool isPinned,
  ) {
    return ListTile(
      dense: true,
      visualDensity: VisualDensity.compact,
      leading: Icon(
        isPinned ? Icons.push_pin : Icons.trending_up,
        size: 16,
        color: isPinned ? HyfaeTokens.accent : HyfaeTokens.textSecondary,
      ),
      title: Text(
        '#${t.tag}',
        style: HyfaeText.body.copyWith(
          color: isPinned ? HyfaeTokens.accent : HyfaeTokens.textPrimary,
        ),
      ),
      // The windowed count, in the caption style's own tier: the number is
      // the row's whole claim ("7 recent posts in your network"), and a
      // count the user is meant to act on cannot live in the decoration
      // tier. The size step (13 over 11) carries the hierarchy instead.
      subtitle: Text(
        l10n.feedActivityCardCount(t.count),
        style: HyfaeText.caption,
      ),
      trailing: isPinned
          ? TextButton(
              onPressed: () => widget.onUnpin(t.tag),
              child: Text(l10n.tagBrowserLeave),
            )
          : TextButton(
              onPressed: () => widget.onPin(t.tag),
              child: Text(l10n.tagBrowserJoin),
            ),
    );
  }

  Widget _tagTile(
    AppLocalizations l10n,
    TagCountView view,
    int? count,
    Set<String> pinned,
  ) {
    if (view.merged) return _mergedTagTile(l10n, view, pinned);
    final String tag = view.tag;
    final bool isPinned = pinned.contains(tag);
    return ListTile(
      dense: true,
      visualDensity: VisualDensity.compact,
      leading: Icon(
        isPinned ? Icons.push_pin : Icons.tag,
        size: 16,
        color: isPinned ? HyfaeTokens.accent : HyfaeTokens.textSecondary,
      ),
      title: Text(
        '#$tag',
        style: HyfaeText.body.copyWith(
          color: isPinned ? HyfaeTokens.accent : HyfaeTokens.textPrimary,
        ),
      ),
      subtitle: count == null
          ? null
          : Text(l10n.tagBrowserPostCount(count), style: HyfaeText.caption),
      trailing: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          IconButton(
            tooltip: l10n.storageExactTagControl,
            icon: const Icon(Icons.storage_outlined, size: 20),
            onPressed: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                settings: RouteSettings(name: 'storage-tag-$tag'),
                builder: (_) => StorageScopeScreen.tag(tag),
              ),
            ),
          ),
          if (isPinned)
            TextButton(
              onPressed: () => widget.onUnpin(tag),
              child: Text(l10n.tagBrowserLeave),
            )
          else
            TextButton(
              onPressed: () => widget.onPin(tag),
              child: Text(l10n.tagBrowserJoin),
            ),
        ],
      ),
    );
  }

  Widget _mergedTagTile(
    AppLocalizations l10n,
    TagCountView view,
    Set<String> pinned,
  ) {
    final List<String> members = view.exactMembers;
    final bool allPinned = members.every(pinned.contains);
    return ExpansionTile(
      leading: const Icon(Icons.link, size: 16, color: HyfaeTokens.accent),
      title: Text(
        compactAliasLabel(members, displayTag: view.displayTag),
        style: HyfaeText.body,
      ),
      subtitle: Text(
        '${l10n.tagBrowserPostCount(view.count)} · '
        '${l10n.tagAliasAllMembers(members.length)}',
        style: HyfaeText.caption,
      ),
      childrenPadding: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space3,
      ),
      children: <Widget>[
        for (final String member in members)
          ListTile(
            dense: true,
            contentPadding: EdgeInsets.zero,
            leading: Icon(
              pinned.contains(member) ? Icons.push_pin : Icons.tag,
              size: 16,
            ),
            title: Text('#$member', style: HyfaeText.bodySmall),
            trailing: TextButton(
              onPressed: () => pinned.contains(member)
                  ? ref.read(pinnedTagsProvider.notifier).unpinTag(member)
                  : ref.read(pinnedTagsProvider.notifier).pinTag(member),
              child: Text(
                pinned.contains(member)
                    ? l10n.tagBrowserLeave
                    : l10n.tagBrowserJoin,
              ),
            ),
          ),
        Align(
          alignment: Alignment.centerLeft,
          child: TextButton.icon(
            onPressed: () => _confirmMergedPin(l10n, members, !allPinned),
            icon: const Icon(Icons.push_pin_outlined, size: 16),
            label: Text(
              allPinned ? l10n.tagAliasUnpinAll : l10n.tagAliasPinAll,
            ),
          ),
        ),
      ],
    );
  }

  Future<void> _confirmMergedPin(
    AppLocalizations l10n,
    List<String> members,
    bool pin,
  ) async {
    final String tags = members.map((String tag) => '#$tag').join(', ');
    final bool? confirmed = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialogContext) => AlertDialog(
        title: Text(
          pin
              ? l10n.tagAliasPinConfirmTitle(tags)
              : l10n.tagAliasUnpinConfirmTitle(tags),
        ),
        content: Text(
          pin ? l10n.tagAliasPinConfirmBody : l10n.tagAliasUnpinConfirmBody,
        ),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(l10n.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(pin ? l10n.tagAliasPinAll : l10n.tagAliasUnpinAll),
          ),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    for (final String member in members) {
      final bool saved = pin
          ? await ref.read(pinnedTagsProvider.notifier).pinTag(member)
          : await ref.read(pinnedTagsProvider.notifier).unpinTag(member);
      if (!saved) {
        if (mounted) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(content: Text(l10n.tagAliasActionFailed(member))),
          );
        }
        return;
      }
    }
  }

  /// One blocked-tag row: struck through, with the unblock action
  /// beside it (the browser is the single home for undo — wayfinder
  /// ticket 03's decision). No count is shown: blocked content is never
  /// stored, so any count would be zero and meaningless.
  Widget _blockedTile(AppLocalizations l10n, String tag) {
    return ListTile(
      dense: true,
      visualDensity: VisualDensity.compact,
      leading: const Icon(
        Icons.block,
        size: 16,
        color: HyfaeTokens.textSecondary,
      ),
      // Struck through, yes - that is the state marker, and the icon and
      // the subtitle repeat it, so nothing rides on color alone. What must
      // NOT ride on it is legibility: the whole row existed in the
      // decoration tier, which reads as a disabled control, and this row
      // is the OPPOSITE of disabled - it is the undo path, the one row the
      // user needs to read carefully enough to un-block the right tag. The
      // disabled look belongs to disabled controls; a blocked tag is a
      // live fact with a live action beside it.
      title: Text(
        '#$tag',
        style: HyfaeText.body.copyWith(
          color: HyfaeTokens.textSecondary,
          decoration: TextDecoration.lineThrough,
          decorationColor: HyfaeTokens.textSecondary,
        ),
      ),
      subtitle: Text(l10n.tagBrowserBlockedSubtitle, style: HyfaeText.caption),
      trailing: TextButton(
        onPressed: () => widget.onUnblock(tag),
        child: Text(l10n.tagBrowserUnblock),
      ),
    );
  }
}

/// Relay candidates for one tag (topic.candidates, ticket 10's
/// discovery read): the WoT-weighted relays trusted peers signalled as
/// serving this tag. Rendered as routing information in the tag
/// browser — a signaler count is entry into the idea space, never a
/// moderation statement.
class _CandidatesLine extends ConsumerWidget {
  const _CandidatesLine({required this.tag});

  final String tag;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<List<TopicCandidateView>> candidates = ref.watch(
      topicCandidatesProvider(tag),
    );
    return candidates.maybeWhen(
      data: (List<TopicCandidateView> rows) {
        if (rows.isEmpty) return const SizedBox.shrink();
        return Padding(
          padding: const EdgeInsets.only(
            left: HyfaeTokens.space2,
            top: HyfaeTokens.space3,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(
                children: <Widget>[
                  const Icon(
                    Icons.alt_route,
                    size: 12,
                    color: HyfaeTokens.textSecondary,
                  ),
                  SizedBox(width: HyfaeTokens.space1),
                  // Provenance copy: which of the user's own trusted
                  // signals carried this tag here. It is the answer to
                  // "why is this being suggested to me", the question a
                  // centralized discover feed never has to answer - in the
                  // decoration tier it was unreadable, which is the same
                  // outcome as not shipping it.
                  Text(
                    l10n.tagBrowserRoutedViaTrustedSignals(rows.length),
                    style: HyfaeText.caption,
                  ),
                ],
              ),
              for (final TopicCandidateView c in rows)
                Padding(
                  padding: const EdgeInsets.only(
                    left: HyfaeTokens.space4,
                    top: HyfaeTokens.space1,
                  ),
                  // Which relay, how many of the user's signalers agreed:
                  // the per-item half of the provenance above.
                  child: Text(
                    '${c.relay} · '
                    '${l10n.tagBrowserSignalers(c.signalerCount)}',
                    style: HyfaeText.caption,
                  ),
                ),
            ],
          ),
        );
      },
      orElse: () => const SizedBox.shrink(),
    );
  }
}

/// The placeholder card that replaces a post the reader just blocked or
/// muted from its own options sheet (block-and-report ticket 03): the
/// row states what happened and who or what it names, and carries the
/// two actions the verdict's contract promises — Undo, which reverses
/// exactly the verdict taken, and Report, the ordinary flag flow for
/// the hidden post. The card renders in the post's slot the same frame
/// the verdict stuck, so nothing silently disappears under the reader.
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
                  style: const TextStyle(
                    color: HyfaeTokens.textSecondary,
                    fontSize: 12,
                  ),
                ),
              ],
            ),
          ),
          TextButton(
            onPressed: onUndo,
            child: Text(
              l10n.placeholderUndo,
              style: const TextStyle(
                color: HyfaeColors.accent,
                fontSize: 12,
              ),
            ),
          ),
          TextButton(
            onPressed: onReport,
            child: Text(
              l10n.placeholderReport,
              style: const TextStyle(
                color: HyfaeTokens.textSecondary,
                fontSize: 12,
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
                  style: const TextStyle(
                    color: HyfaeTokens.textSecondary,
                    fontSize: 12,
                  ),
                ),
              ],
            ),
          ),
          TextButton(
            onPressed: onUndo,
            child: Text(
              l10n.placeholderUndo,
              style: const TextStyle(
                color: HyfaeColors.accent,
                fontSize: 12,
              ),
            ),
          ),
          TextButton(
            onPressed: onReport,
            child: Text(
              l10n.placeholderReport,
              style: const TextStyle(
                color: HyfaeTokens.textSecondary,
                fontSize: 12,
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
                      style: const TextStyle(
                        color: HyfaeTokens.textSecondary,
                        fontSize: 12,
                      ),
                    ),
                  ),
                  const SizedBox(width: HyfaeTokens.space2),
                  FilledButton.tonal(
                    onPressed: () => _vote(context, item, true),
                    child: Text(
                      l10n.compassAxisAgree,
                      style: const TextStyle(
                        color: HyfaeColors.accent,
                        fontSize: 12,
                      ),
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
    final profile = await ref
        .read(authorProfilesProvider)
        .fetch(pubkey);
    final nickname = profile?.name;
    return (nickname == null || nickname.isEmpty || nickname == 'anon')
        ? npub.shortPubkey(pubkey)
        : nickname;
  }

  Future<void> _vote(BuildContext context, PersonFlagInboxItem item, bool agree) async {
    // Both captured before the await: the failure copy is the frame the
    // tap happened in, not whatever locale is current when the engine
    // answers.
    final messenger = ScaffoldMessenger.of(context);
    final Locale locale = Localizations.localeOf(context);
    try {
      await ref.read(personFlagInboxProvider.notifier).vote(item, agree);
    } catch (e) {
      final AppLocalizations l10n = await AppLocalizations.delegate.load(locale);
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
                onPressed: () => _decide(context, ref, suggestion, false),
                child: Text(
                  l10n.compassAxisDisagree,
                  style: const TextStyle(
                    color: HyfaeTokens.textSecondary,
                    fontSize: 12,
                  ),
                ),
              ),
              const SizedBox(width: HyfaeTokens.space2),
              FilledButton.tonal(
                onPressed: () => _decide(context, ref, suggestion, true),
                child: Text(
                  l10n.compassAxisAgree,
                  style: const TextStyle(
                    color: HyfaeColors.accent,
                    fontSize: 12,
                  ),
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
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.ratingModule,
        operation: agree
            ? BackendEndpoints.ratingAcceptAliases
            : BackendEndpoints.ratingDismissAliases,
        payload: <String, Object?>{'eventIds': suggestion.declarationIds},
      );
      ref.invalidate(aliasPromptProvider);
    } catch (e) {
      final AppLocalizations l10n =
          await AppLocalizations.delegate.load(locale);
      messenger.showSnackBar(
        SnackBar(
          content: Text(l10n.personFlagInboxActionFailed('$e')),
          backgroundColor: HyfaeColors.red,
        ),
      );
    }
  }
}
