import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../stories/stories_bar_provider.dart';
import '../stories/stories_bar_widget.dart';
import '../stories/story_view_screen.dart';
import '../../shared/models/wot_rating.dart';
import '../../shared/widgets/post_preview_widget.dart';
import '../../shared/widgets/wot_rating_sheet.dart';
import 'twitter_compose_screen.dart';
import 'twitter_feed_provider.dart';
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
      appBar: AppBar(title: const Text('Hyfae Feed')),
      body: feedState.loading
          ? const Center(child: CircularProgressIndicator())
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
                SliverList(
                  delegate: SliverChildBuilderDelegate((
                    BuildContext context,
                    int index,
                  ) {
                    final post = feedState.posts[index];
                    return TwitterPostCard(
                      post: post,
                      onAction: (WotAction action) async {
                        final WotRatingValue? rating =
                            await WotRatingSheet.show(
                              context,
                              action: action,
                              targetPreview: PostPreviewWidget(
                                nickname: post.author.nickname ?? 'anon',
                                avatarUrl: post.author.avatarUrl,
                                contentSnippet: _snippet(post.content),
                              ),
                            );

                        if (context.mounted) {
                          await controller.sendAction(
                            operation: _actionToOperation(action),
                            postId: post.id,
                            rating: rating?.score,
                          );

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
                      },
                    );
                  }, childCount: feedState.posts.length),
                ),
              ],
            ),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () {
          Navigator.of(context).push(
            MaterialPageRoute<void>(
              builder: (_) => const TwitterComposeScreen(),
            ),
          );
        },
        icon: const Icon(Icons.edit),
        label: const Text('Compose'),
      ),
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
