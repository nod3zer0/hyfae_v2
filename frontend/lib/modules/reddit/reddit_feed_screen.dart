import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/models/post.dart';
import '../../shared/models/wot_rating.dart';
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
      appBar: AppBar(title: Text('r/$community')),
      body: Column(
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 8, 12, 8),
            child: Row(
              children: <Widget>[
                const Chip(
                  avatar: Icon(Icons.trending_up, size: 16),
                  label: Text('Sorted by WoT'),
                ),
                const SizedBox(width: 8),
                Chip(
                  avatar: const Icon(Icons.people_alt_outlined, size: 16),
                  label: Text('r/$community'),
                ),
              ],
            ),
          ),
          Expanded(
            child: posts.isEmpty
                ? const Center(child: Text('No posts in this community yet'))
                : ListView.builder(
                    itemCount: posts.length,
                    itemBuilder: (BuildContext context, int index) {
                      final Post post = posts[index];
                      return RedditPostCard(
                        title: post.content,
                        author: post.author.nickname ?? 'anon',
                        community: community,
                        comments: post.replyCount,
                        wotScore: post.wotScore,
                        onOpen: () {
                          Navigator.of(context).push(
                            MaterialPageRoute<void>(
                              builder: (_) => RedditPostScreen(postId: post.id),
                            ),
                          );
                        },
                        onUpvote: () async {
                          final WotRatingValue? rating =
                              await WotRatingSheet.show(
                                context,
                                action: WotAction.like,
                                targetPreview: PostPreviewWidget(
                                  nickname: post.author.nickname ?? 'anon',
                                  avatarUrl: post.author.avatarUrl,
                                  contentSnippet: _snippet(post.content),
                                ),
                              );

                          if (!context.mounted) {
                            return;
                          }

                          await controller.vote(
                            postId: post.id,
                            direction: 'up',
                            rating: rating?.score,
                          );

                          if (!context.mounted) {
                            return;
                          }

                          ScaffoldMessenger.of(context).showSnackBar(
                            SnackBar(
                              duration: const Duration(milliseconds: 900),
                              content: Text(
                                'Vote sent${rating != null ? ' • WoT ${rating.score}' : ''}',
                              ),
                            ),
                          );
                        },
                        onDownvote: () async {
                          final WotRatingValue? rating =
                              await WotRatingSheet.show(
                                context,
                                action: WotAction.reply,
                                targetPreview: PostPreviewWidget(
                                  nickname: post.author.nickname ?? 'anon',
                                  avatarUrl: post.author.avatarUrl,
                                  contentSnippet: _snippet(post.content),
                                ),
                              );

                          if (!context.mounted) {
                            return;
                          }

                          await controller.vote(
                            postId: post.id,
                            direction: 'down',
                            rating: rating?.score,
                          );

                          if (!context.mounted) {
                            return;
                          }

                          ScaffoldMessenger.of(context).showSnackBar(
                            SnackBar(
                              duration: const Duration(milliseconds: 900),
                              content: Text(
                                'Vote sent${rating != null ? ' • WoT ${rating.score}' : ''}',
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
