import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/empty_state_placeholder.dart';
import '../../shared/widgets/backfill_status_bar.dart';
import '../../shared/providers/pinned_tags_provider.dart';
import '../../shared/providers/topic_provider.dart';
import '../../shared/providers/backfill_status_provider.dart';
import '../../shared/engine_provider.dart';
import 'twitter_compose_screen.dart';
import 'twitter_feed_provider.dart';
import 'twitter_friends_feed_provider.dart';
import 'twitter_tag_feed_provider.dart';
import '../profile/profile_screen.dart';
import '../notifications/notification_bell.dart';
import 'twitter_post_screen.dart';
import 'widgets/twitter_post_card.dart';

class TwitterFeedScreen extends ConsumerStatefulWidget {
  const TwitterFeedScreen({super.key});

  @override
  ConsumerState<TwitterFeedScreen> createState() => _TwitterFeedScreenState();
}

class _TwitterFeedScreenState extends ConsumerState<TwitterFeedScreen>
    with TickerProviderStateMixin {
  TabController? _tabController;
  int _prevTabCount = 0;
  final ScrollController _scrollController = ScrollController();
  Timer? _scrollDebounce;
  String? _activeBackfillQueryId;

  void _rebuildTabController(int tabCount) {
    if (_tabController != null && _prevTabCount == tabCount) return;
    final oldIndex = _tabController?.index ?? 0;
    _tabController?.dispose();
    _tabController = TabController(
      length: tabCount,
      vsync: this,
      initialIndex: oldIndex.clamp(0, tabCount - 1),
    );
    _prevTabCount = tabCount;
  }

  @override
  void initState() {
    super.initState();
    _scrollController.addListener(_onScroll);
  }

  @override
  void dispose() {
    _scrollController.removeListener(_onScroll);
    _scrollController.dispose();
    _scrollDebounce?.cancel();
    _tabController?.dispose();
    super.dispose();
  }

  // ~300ms viewport-idle debounce (per pkg/rendezvous/wantlist.go's own trigger
  // guidance) before issuing a backfill want, so fast scrolling doesn't hammer the
  // network with a want per scroll tick.
  void _onScroll() {
    _scrollDebounce?.cancel();
    _scrollDebounce = Timer(const Duration(milliseconds: 300), _maybeTriggerBackfill);
  }

  void _maybeTriggerBackfill() {
    if (!_scrollController.hasClients) return;
    final pos = _scrollController.position;
    if (pos.pixels < pos.maxScrollExtent - 200) return; // not near the bottom yet

    final pinnedTags = ref.read(pinnedTagsProvider);
    final tabIndex = _tabController?.index ?? 0;
    if (tabIndex < 2) return; // tag-range backfill only applies to #tag tabs
    final tag = pinnedTags[tabIndex - 2];

    final feedState = ref.read(twitterTagFeedProvider(tag));
    if (feedState.posts.isEmpty) return;

    final oldest = feedState.posts
        .map((p) => p.timestamp)
        .reduce((a, b) => a.isBefore(b) ? a : b);
    final untilSeconds = oldest.millisecondsSinceEpoch ~/ 1000;

    final broadcaster = WantlistBroadcaster(ref.read(engineProvider));
    broadcaster.tagRange(tag: tag, until: untilSeconds).then((queryId) {
      if (mounted) setState(() => _activeBackfillQueryId = queryId);
    });
  }

  @override
  Widget build(BuildContext context) {
    final pinnedTags = ref.watch(pinnedTagsProvider);
    final totalTabs = 2 + pinnedTags.length;
    _rebuildTabController(totalTabs);

    final tabIndex = _tabController!.index;

    // Select the right feed state based on active tab
    TwitterFeedState feedState;
    if (tabIndex == 0) {
      feedState = ref.watch(twitterFeedProvider);
    } else if (tabIndex == 1) {
      feedState = ref.watch(twitterFriendsFeedProvider);
    } else {
      final tag = pinnedTags[tabIndex - 2];
      feedState = ref.watch(twitterTagFeedProvider(tag));
    }

    final filteredPosts = feedState.posts;

    return Scaffold(
      appBar: AppBar(
        title: const Text('hyfae'),
        bottom: TabBar(
          controller: _tabController,
          isScrollable: true,
          indicatorColor: HyfaeColors.accent,
          labelColor: HyfaeColors.accent,
          unselectedLabelColor: HyfaeColors.textMuted,
          onTap: (_) => setState(() => _activeBackfillQueryId = null),
          tabAlignment: TabAlignment.start,
          tabs: [
            const Tab(text: 'All'),
            const Tab(text: 'Friends'),
            ...pinnedTags.map((tag) => Tab(text: '#$tag')),
          ],
        ),
        actions: <Widget>[
          const NotificationBell(),
          IconButton(
            icon: const Icon(Icons.add_circle_outline, size: 20),
            color: HyfaeColors.textMuted,
            tooltip: 'Join universe',
            onPressed: () => _showTagBrowser(context),
          ),
          Padding(
            padding: const EdgeInsets.only(right: 12),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: <Widget>[
                _relayDot(HyfaeColors.accent),
                const SizedBox(width: 6),
                _relayDot(HyfaeColors.accent),
                const SizedBox(width: 6),
                _relayDot(HyfaeColors.amber),
                const SizedBox(width: 6),
                _relayDot(HyfaeColors.textMuted),
              ],
            ),
          ),
        ],
      ),
      body: feedState.loading && feedState.posts.isEmpty
          ? const Center(
              child: CircularProgressIndicator(color: HyfaeColors.accent),
            )
          : CustomScrollView(
              controller: _scrollController,
              slivers: <Widget>[
                if (tabIndex >= 2)
                  SliverToBoxAdapter(
                    child: BackfillStatusBar(queryId: _activeBackfillQueryId),
                  ),
                if (filteredPosts.isEmpty)
                  SliverFillRemaining(
                    hasScrollBody: false,
                    child: EmptyStatePlaceholder(
                      message: _emptyMessage(tabIndex, pinnedTags),
                    ),
                  ),
                SliverList(
                  delegate: SliverChildBuilderDelegate(
                    (BuildContext context, int index) {
                      final post = filteredPosts[index];
                      return TwitterPostCard(
                        post: post,
                        // A rating changes the post's aggregate; re-run the
                        // feed query so the compass badge re-renders
                        // (lvp-finishing ticket 03, symptom A).
                        onRated: () => ref.read(twitterFeedProvider.notifier).refreshFeed(),
                        onOpen: () => Navigator.of(context).push(
                          MaterialPageRoute<void>(
                            builder: (_) =>
                                TwitterPostScreen(postId: post.id),
                          ),
                        ),
                        onTapAuthor: (author) {
                          Navigator.of(context).push(
                            MaterialPageRoute<void>(
                              builder: (_) =>
                                  ProfileScreen(authorPubkey: author.pubkey),
                            ),
                          );
                        },
                        onTapTag: (tag) => _pinAndSwitchToTag(tag, pinnedTags),
                      );
                    },
                    childCount: filteredPosts.length,
                  ),
                ),
              ],
            ),
      floatingActionButton: FloatingActionButton(
        heroTag: 'feed_fab',
        onPressed: () {
          Navigator.of(context).push(
            MaterialPageRoute<void>(
              builder: (_) => const TwitterComposeScreen(),
            ),
          );
        },
        backgroundColor: HyfaeColors.accent,
        child: const Icon(Icons.add, color: HyfaeColors.bg),
      ),
    );
  }

  String _emptyMessage(int tabIndex, List<String> pinnedTags) {
    if (tabIndex == 0) return 'No posts yet. Tap + to post.';
    if (tabIndex == 1) {
      return 'No posts from follows yet.\nFollow people to see their posts.';
    }
    final tag = pinnedTags[tabIndex - 2];
    return 'No posts in #$tag yet.\nBe the first to post here.';
  }

  void _pinAndSwitchToTag(String tag, List<String> pinnedTags) {
    final existingIndex = pinnedTags.indexOf(tag);
    if (existingIndex >= 0) {
      _tabController?.animateTo(existingIndex + 2);
      setState(() {});
    } else {
      ref.read(pinnedTagsProvider.notifier).pinTag(tag);
    }
  }

  void _showTagBrowser(BuildContext context) {
    // The tag browser's source is the local recent-tags list — flat tags
    // with no registry (ticket 29); typing any tag still pins it.
    final recent = ref.read(tagSuggestionsProvider);
    final pinned = ref.read(pinnedTagsProvider);

    showModalBottomSheet<void>(
      context: context,
      backgroundColor: HyfaeColors.card,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(16)),
      ),
      builder: (context) => _TagBrowserSheet(
        recentTags: recent,
        pinned: pinned,
        onPin: (tag) {
          ref.read(pinnedTagsProvider.notifier).pinTag(tag);
          Navigator.of(context).pop();
        },
        onUnpin: (tag) {
          ref.read(pinnedTagsProvider.notifier).unpinTag(tag);
          Navigator.of(context).pop();
        },
      ),
    );
  }

  static Widget _relayDot(Color color) {
    return Container(
      width: 6,
      height: 6,
      decoration: BoxDecoration(shape: BoxShape.circle, color: color),
    );
  }
}

class _TagBrowserSheet extends StatefulWidget {
  const _TagBrowserSheet({
    required this.recentTags,
    required this.pinned,
    required this.onPin,
    required this.onUnpin,
  });

  final List<String> recentTags;
  final List<String> pinned;
  final void Function(String) onPin;
  final void Function(String) onUnpin;

  @override
  State<_TagBrowserSheet> createState() => _TagBrowserSheetState();
}

class _TagBrowserSheetState extends State<_TagBrowserSheet> {
  String _query = '';

  @override
  Widget build(BuildContext context) {
    final String normalizedQuery = _query.trim().toLowerCase();
    final List<String> filtered = normalizedQuery.isEmpty
        ? widget.recentTags
        : widget.recentTags
            .where((t) => t.contains(normalizedQuery))
            .toList(growable: false);
    // Free-text tags have no registry — the typed query itself is always
    // pinnable, listed first when it isn't among the suggestions.
    final bool queryIsNew = normalizedQuery.isNotEmpty &&
        !widget.recentTags.contains(normalizedQuery) &&
        !widget.pinned.contains(normalizedQuery);

    return Padding(
      padding: const EdgeInsets.all(16),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Text(
            'Discover Universes',
            style: TextStyle(
              color: HyfaeColors.text,
              fontSize: 16,
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 12),
          TextField(
            onChanged: (v) => setState(() => _query = v),
            style: const TextStyle(color: HyfaeColors.text, fontSize: 12),
            decoration: InputDecoration(
              hintText: 'Search tags...',
              hintStyle: TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
              prefixIcon: const Icon(Icons.search, size: 16, color: HyfaeColors.textMuted),
              isDense: true,
              contentPadding: const EdgeInsets.symmetric(vertical: 8, horizontal: 12),
              border: OutlineInputBorder(
                borderRadius: BorderRadius.circular(8),
                borderSide: BorderSide(color: HyfaeColors.border),
              ),
            ),
          ),
          const SizedBox(height: 12),
          Flexible(
            child: Material(
              color: Colors.transparent,
              child: ListView(
                shrinkWrap: true,
                children: <Widget>[
                  if (queryIsNew)
                    ListTile(
                      dense: true,
                      visualDensity: VisualDensity.compact,
                      leading: const Icon(Icons.add,
                          size: 16, color: HyfaeColors.accent),
                      title: Text(
                        'Pin #$normalizedQuery',
                        style: const TextStyle(
                          color: HyfaeColors.accent,
                          fontSize: 13,
                        ),
                      ),
                      onTap: () => widget.onPin(normalizedQuery),
                    ),
                  ...filtered.map((tag) {
                    final isPinned = widget.pinned.contains(tag);
                    return ListTile(
                      dense: true,
                      visualDensity: VisualDensity.compact,
                      leading: Icon(
                        isPinned ? Icons.push_pin : Icons.tag,
                        size: 16,
                        color: isPinned
                            ? HyfaeColors.accent
                            : HyfaeColors.textMuted,
                      ),
                      title: Text(
                        '#$tag',
                        style: TextStyle(
                          color: isPinned ? HyfaeColors.accent : HyfaeColors.text,
                          fontSize: 13,
                        ),
                      ),
                      trailing: isPinned
                          ? TextButton(
                              onPressed: () => widget.onUnpin(tag),
                              child: const Text(
                                'Leave',
                                style: TextStyle(
                                    color: HyfaeColors.textMuted, fontSize: 11),
                              ),
                            )
                          : TextButton(
                              onPressed: () => widget.onPin(tag),
                              child: const Text(
                                'Join',
                                style: TextStyle(
                                    color: HyfaeColors.accent, fontSize: 11),
                              ),
                            ),
                    );
                  }),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}
