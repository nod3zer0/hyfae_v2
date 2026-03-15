import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../stories/stories_bar_provider.dart';
import '../stories/stories_bar_widget.dart';
import '../stories/story_view_screen.dart';
import '../../shared/models/wot_rating.dart';
import '../../shared/widgets/post_preview_widget.dart';
import '../../shared/widgets/wot_rating_sheet.dart';
import 'twitter_compose_screen.dart';
import 'twitter_feed_provider.dart';
import 'twitter_post_screen.dart';
import 'widgets/twitter_post_card.dart';

class TwitterFeedScreen extends ConsumerWidget {
  const TwitterFeedScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final TwitterFeedState feedState = ref.watch(twitterFeedProvider);
    final TwitterFeedController controller = ref.read(
      twitterFeedProvider.notifier,
    );
    final List<StoryBarItem> stories = ref.watch(storiesBarProvider);

    return Scaffold(
      appBar: AppBar(
        title: const Text('hyfae'),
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
                if (feedState.posts.isEmpty)
                  const SliverFillRemaining(
                    hasScrollBody: false,
                    child: Center(
                      child: Text(
                        'No posts yet. Tap Compose to post.',
                        style: TextStyle(color: HyfaeColors.textDim),
                      ),
                    ),
                  ),
                SliverList(
                  delegate: SliverChildBuilderDelegate((
                    BuildContext context,
                    int index,
                  ) {
                    final post = feedState.posts[index];
                    return TwitterPostCard(
                      post: post,
                      onOpen: () => Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => TwitterPostScreen(postId: post.id),
                        ),
                      ),
                      onAction: (WotAction action, {WotRatingValue? rating}) async {
                        WotRatingValue? finalRating = rating;
                        if (finalRating == null) {
                          finalRating = await WotRatingSheet.show(
                            context,
                            action: action,
                            targetPreview: PostPreviewWidget(
                              nickname: post.author.nickname ?? 'anon',
                              avatarUrl: post.author.avatarUrl,
                              contentSnippet: _snippet(post.content),
                            ),
                          );
                        }

                        if (context.mounted) {
                          await controller.sendAction(
                            operation: _actionToOperation(action),
                            postId: post.id,
                            rating: finalRating?.score,
                          );

                          if (context.mounted) {
                            ScaffoldMessenger.of(context).showSnackBar(
                              SnackBar(
                                duration: const Duration(milliseconds: 900),
                                content: Text(
                                  '${_labelForAction(action)} sent'
                                  '${finalRating != null ? ' • WoT ${finalRating.score}' : ''}',
                                ),
                              ),
                            );
                          }
                        }
                      },
                    );
                  }, childCount: feedState.posts.length),
                ),

                // Compose box at bottom of feed
                SliverToBoxAdapter(
                  child: GestureDetector(
                    onTap: () {
                      Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => const TwitterComposeScreen(),
                        ),
                      );
                    },
                    child: Container(
                      margin: const EdgeInsets.all(10),
                      padding: const EdgeInsets.all(10),
                      decoration: BoxDecoration(
                        color: HyfaeColors.card,
                        borderRadius: BorderRadius.circular(10),
                        border: Border.all(
                          color: HyfaeColors.borderActive,
                          width: 0.5,
                        ),
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: <Widget>[
                          const Text(
                            "What's growing?",
                            style: TextStyle(
                              color: HyfaeColors.text,
                              fontSize: 12,
                              height: 1.5,
                            ),
                          ),
                          const SizedBox(height: 8),
                          Row(
                            mainAxisAlignment: MainAxisAlignment.spaceBetween,
                            children: <Widget>[
                              const Text(
                                '0 / 280',
                                style: TextStyle(
                                  color: HyfaeColors.textMuted,
                                  fontSize: 10,
                                ),
                              ),
                              Container(
                                padding: const EdgeInsets.symmetric(
                                  horizontal: 14,
                                  vertical: 5,
                                ),
                                decoration: BoxDecoration(
                                  color: HyfaeColors.accentDim,
                                  borderRadius: BorderRadius.circular(8),
                                  border: Border.all(
                                    color: HyfaeColors.accent,
                                    width: 0.5,
                                  ),
                                ),
                                child: const Text(
                                  'Sprout',
                                  style: TextStyle(
                                    color: HyfaeColors.accent,
                                    fontSize: 11,
                                    fontWeight: FontWeight.w500,
                                  ),
                                ),
                              ),
                            ],
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
              ],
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

  String _snippet(String text) {
    if (text.length <= 80) {
      return text;
    }
    return '${text.substring(0, 80)}...';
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
