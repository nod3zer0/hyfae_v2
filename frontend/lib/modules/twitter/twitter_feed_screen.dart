import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../stories/stories_bar_provider.dart';
import '../stories/stories_bar_widget.dart';
import '../stories/story_view_screen.dart';
import '../../shared/models/wot_rating.dart';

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

    // Always use main feed controller for actions (actions don't depend on filtering)
    final TwitterFeedController controller = ref.read(twitterFeedProvider.notifier);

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
                    child: Center(
                      child: Text(
                        _tabController.index == 0
                            ? 'No posts yet. Tap + to post.'
                            : 'No posts from friends yet.\nAdd friends to see their posts.',
                        textAlign: TextAlign.center,
                        style: const TextStyle(color: HyfaeColors.textDim),
                      ),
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
                        // Navigate to profile screen for this author
                        Navigator.of(context).push(
                          MaterialPageRoute<void>(
                            builder: (_) => ProfileScreen(authorPubkey: author.pubkey),
                          ),
                        );
                      },
                      onAction: (WotAction action, {WotRatingValue? rating}) async {
                        if (!context.mounted) return;

                        try {
                          print('[Feed] Sending action: ${_actionToOperation(action)} for post ${post.id}');
                          await controller.sendAction(
                            operation: _actionToOperation(action),
                            postId: post.id,
                            rating: rating?.score,
                          );
                          print('[Feed] Action sent successfully');

                          if (context.mounted) {
                            ScaffoldMessenger.of(context).showSnackBar(
                              SnackBar(
                                duration: const Duration(milliseconds: 900),
                                content: Text(
                                  '${_labelForAction(action)} sent'
                                  '${rating != null ? ' • WoT ${rating.score}' : ''}',
                                ),
                              ),
                            );
                          }
                        } catch (e, stack) {
                          final errorMsg = 'Error: $e\nStack: $stack';
                          print('[Feed] ERROR sending action: $errorMsg');

                          if (context.mounted) {
                            ScaffoldMessenger.of(context).showSnackBar(
                              SnackBar(
                                duration: const Duration(seconds: 10),
                                backgroundColor: HyfaeColors.red,
                                content: Column(
                                  mainAxisSize: MainAxisSize.min,
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Text('Failed to ${_labelForAction(action)}: $e'),
                                    const SizedBox(height: 4),
                                    TextButton.icon(
                                      onPressed: () {
                                        Clipboard.setData(ClipboardData(text: errorMsg));
                                        ScaffoldMessenger.of(context).showSnackBar(
                                          const SnackBar(content: Text('Error copied to clipboard')),
                                        );
                                      },
                                      icon: const Icon(Icons.copy, size: 16, color: Colors.white),
                                      label: const Text('Copy error', style: TextStyle(color: Colors.white)),
                                    ),
                                  ],
                                ),
                              ),
                            );
                          }
                        }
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

  String _actionToOperation(WotAction action) {
    switch (action) {
      case WotAction.like:
        return 'post.like';
      case WotAction.repost:
        return 'post.repost';
      case WotAction.comment:
        return 'post.comment';
      case WotAction.reply:
        return 'post.reply';
    }
  }

  String _labelForAction(WotAction action) {
    switch (action) {
      case WotAction.like:
        return 'Like';
      case WotAction.repost:
        return 'Repost';
      case WotAction.comment:
        return 'Comment';
      case WotAction.reply:
        return 'Reply';
    }
  }
}
