import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/models/post.dart';
import '../../shared/models/wot_rating.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/post_preview_widget.dart';
import '../../shared/widgets/wot_rating_sheet.dart';
import 'reddit_post_screen.dart';
import 'reddit_providers.dart';
import 'widgets/reddit_post_card.dart';

class RedditFeedScreen extends ConsumerWidget {
  const RedditFeedScreen({super.key, required this.community});

  final String community;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final List<Post> posts = ref.watch(redditFeedProvider(community));
    final RedditFeedController controller = ref.read(
      redditFeedProvider(community).notifier,
    );

    return Scaffold(
      appBar: AppBar(title: Text('n/$community')),
      body: Column(
        children: <Widget>[
          // Filter chips
          Padding(
            padding: const EdgeInsets.fromLTRB(10, 6, 10, 6),
            child: Row(
              children: <Widget>[
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 9,
                    vertical: 4,
                  ),
                  decoration: BoxDecoration(
                    color: HyfaeColors.spore,
                    borderRadius: BorderRadius.circular(12),
                    border: Border.all(
                      color: HyfaeColors.accentDim,
                      width: 0.5,
                    ),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: const <Widget>[
                      Icon(
                        Icons.trending_up,
                        size: 12,
                        color: HyfaeColors.accent,
                      ),
                      SizedBox(width: 4),
                      Text(
                        'Sorted by WoT',
                        style: TextStyle(
                          color: HyfaeColors.accent,
                          fontSize: 10,
                        ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(width: 8),
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 9,
                    vertical: 4,
                  ),
                  decoration: BoxDecoration(
                    color: HyfaeColors.spore,
                    borderRadius: BorderRadius.circular(12),
                    border: Border.all(
                      color: HyfaeColors.border,
                      width: 0.5,
                    ),
                  ),
                  child: Text(
                    'n/$community',
                    style: const TextStyle(
                      color: HyfaeColors.textDim,
                      fontSize: 10,
                    ),
                  ),
                ),
              ],
            ),
          ),
          Expanded(
            child: posts.isEmpty
                ? const Center(
                    child: Text(
                      'No posts in this community yet',
                      style: TextStyle(color: HyfaeColors.textDim),
                    ),
                  )
                : ListView.builder(
                    itemCount: posts.length,
                    itemBuilder: (BuildContext context, int index) {
                      final Post post = posts[index];
                      return RedditPostCard(
                        title: post.content,
                        author: post.author.nickname ?? 'anon',
                        community: community,
                        comments: post.replyCount,
                        voteCount: post.likeCount,
                        wotScore: post.wotScore,
                        onOpen: () {
                          Navigator.of(context).push(
                            MaterialPageRoute<void>(
                              builder: (_) =>
                                  RedditPostScreen(postId: post.id),
                            ),
                          );
                        },
                        onUpvote: ({WotRatingValue? rating}) async {
                          WotRatingValue? finalRating = rating;
                          if (finalRating == null) {
                            finalRating = await WotRatingSheet.show(
                              context,
                              action: WotAction.like,
                              targetPreview: PostPreviewWidget(
                                nickname: post.author.nickname ?? 'anon',
                                avatarUrl: post.author.avatarUrl,
                                contentSnippet: _snippet(post.content),
                              ),
                            );
                          }

                          if (!context.mounted) {
                            return;
                          }

                          await controller.vote(
                            postId: post.id,
                            direction: 'up',
                            rating: finalRating?.score,
                          );

                          if (!context.mounted) {
                            return;
                          }

                          ScaffoldMessenger.of(context).showSnackBar(
                            SnackBar(
                              duration: const Duration(milliseconds: 900),
                              content: Text(
                                'Vote sent${finalRating != null ? ' • WoT ${finalRating.score}' : ''}',
                              ),
                            ),
                          );
                        },
                        onDownvote: ({WotRatingValue? rating}) async {
                          WotRatingValue? finalRating = rating;
                          if (finalRating == null) {
                            finalRating = await WotRatingSheet.show(
                              context,
                              action: WotAction.like,
                              targetPreview: PostPreviewWidget(
                                nickname: post.author.nickname ?? 'anon',
                                avatarUrl: post.author.avatarUrl,
                                contentSnippet: _snippet(post.content),
                              ),
                            );
                          }

                          if (!context.mounted) {
                            return;
                          }

                          await controller.vote(
                            postId: post.id,
                            direction: 'down',
                            rating: finalRating?.score,
                          );

                          if (!context.mounted) {
                            return;
                          }

                          ScaffoldMessenger.of(context).showSnackBar(
                            SnackBar(
                              duration: const Duration(milliseconds: 900),
                              content: Text(
                                'Vote sent${finalRating != null ? ' • WoT ${finalRating.score}' : ''}',
                              ),
                            ),
                          );
                        },
                      );
                    },
                  ),
          ),
        ],
      ),
    );
  }

  String _snippet(String text) {
    if (text.length <= 80) {
      return text;
    }
    return '${text.substring(0, 80)}...';
  }
}
