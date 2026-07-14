import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/empty_state_placeholder.dart';
import '../stories/stories_bar_provider.dart';
import '../stories/stories_bar_widget.dart';
import '../stories/story_view_screen.dart';

import 'twitter_compose_screen.dart';
import 'twitter_feed_provider.dart';
import 'twitter_friends_feed_provider.dart';
import '../profile/profile_screen.dart';
import 'twitter_post_screen.dart';
import 'widgets/twitter_post_card.dart';

class TwitterFeedScreen extends ConsumerStatefulWidget {
  const TwitterFeedScreen({super.key});

  @override
  ConsumerState<TwitterFeedScreen> createState() => _TwitterFeedScreenState();
}

class _TwitterFeedScreenState extends ConsumerState<TwitterFeedScreen> with SingleTickerProviderStateMixin {
  late TabController _tabController;

  @override
  void initState() {
    super.initState();
    _tabController = TabController(length: 2, vsync: this);
  }

  @override
  void dispose() {
    _tabController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    // Use different provider based on active tab
    final bool showingFriends = _tabController.index == 1;
    final TwitterFeedState feedState = ref.watch(
      showingFriends ? twitterFriendsFeedProvider : twitterFeedProvider
    );

    final List<StoryBarItem> stories = ref.watch(storiesBarProvider);

    // No client-side filtering needed anymore - backend handles it
    final filteredPosts = feedState.posts;

    return Scaffold(
      appBar: AppBar(
        title: const Text('hyfae'),
        bottom: TabBar(
          controller: _tabController,
          indicatorColor: HyfaeColors.accent,
          labelColor: HyfaeColors.accent,
          unselectedLabelColor: HyfaeColors.textMuted,
          onTap: (_) => setState(() {}), // Trigger rebuild on tab change
          tabs: const [
            Tab(text: 'All'),
            Tab(text: 'Friends'),
          ],
        ),
        actions: <Widget>[
          // Relay status dots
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
              slivers: <Widget>[
                SliverToBoxAdapter(
                  child: StoriesBarWidget(
                    items: stories,
                    onTapStory: (StoryBarItem item) {
                      Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => StoryViewScreen(storyId: item.id),
                        ),
                      );
                    },
                  ),
                ),
                if (filteredPosts.isEmpty)
                  SliverFillRemaining(
                    hasScrollBody: false,
                    child: EmptyStatePlaceholder(
                      message: _tabController.index == 0
                          ? 'No posts yet. Tap + to post.'
                          : 'No posts from follows yet.\nFollow people to see their posts.',
                    ),
                  ),
                SliverList(
                  delegate: SliverChildBuilderDelegate((
                    BuildContext context,
                    int index,
                  ) {
                    final post = filteredPosts[index];
                    return TwitterPostCard(
                      post: post,
                      onOpen: () => Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => TwitterPostScreen(postId: post.id),
                        ),
                      ),
                      onTapAuthor: (author) {
                        Navigator.of(context).push(
                          MaterialPageRoute<void>(
                            builder: (_) => ProfileScreen(authorPubkey: author.pubkey),
                          ),
                        );
                      },
                    );
                  }, childCount: filteredPosts.length),
                ),
              ],
            ),
      floatingActionButton: FloatingActionButton(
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

  static Widget _relayDot(Color color) {
    return Container(
      width: 6,
      height: 6,
      decoration: BoxDecoration(shape: BoxShape.circle, color: color),
    );
  }

}
