import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/models/wot_rating.dart';
import '../../shared/widgets/post_preview_widget.dart';
import '../../shared/widgets/wot_rating_sheet.dart';
import 'reddit_post_provider.dart';
import 'widgets/reddit_comment_widget.dart';

class RedditPostScreen extends ConsumerStatefulWidget {
  const RedditPostScreen({super.key, required this.postId});

  final String postId;

  @override
  ConsumerState<RedditPostScreen> createState() => _RedditPostScreenState();
}

class _RedditPostScreenState extends ConsumerState<RedditPostScreen> {
  final TextEditingController _commentController = TextEditingController();

  @override
  void dispose() {
    _commentController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final bool loading = ref.watch(redditPostActionProvider);
    final RedditPostActionController controller = ref.read(
      redditPostActionProvider.notifier,
    );

    return Scaffold(
      appBar: AppBar(title: const Text('Post')),
      body: Column(
        children: <Widget>[
          ListTile(
            title: Text('Post ${widget.postId}'),
            subtitle: const Text('Thread and nested comments'),
          ),
          const Divider(height: 1),
          const Expanded(
            child: SingleChildScrollView(
              child: Column(
                children: <Widget>[
                  RedditCommentWidget(
                    author: 'alice',
                    content: 'Top comment',
                    depth: 0,
                  ),
                  RedditCommentWidget(
                    author: 'bob',
                    content: 'Nested reply',
                    depth: 1,
                  ),
                  RedditCommentWidget(
                    author: 'carol',
                    content: 'Nested reply 2',
                    depth: 2,
                  ),
                  RedditCommentWidget(
                    author: 'dave',
                    content: 'Nested reply 3',
                    depth: 3,
                  ),
                  RedditCommentWidget(
                    author: 'erin',
                    content: 'Collapsed at max depth',
                    depth: 5,
                  ),
                ],
              ),
            ),
          ),
          Padding(
            padding: const EdgeInsets.all(12.0),
            child: Row(
              children: <Widget>[
                Expanded(
                  child: TextField(
                    controller: _commentController,
                    decoration: const InputDecoration(
                      hintText: 'Write a comment',
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                FilledButton(
                  onPressed: loading
                      ? null
                      : () async {
                          final WotRatingValue? rating =
                              await WotRatingSheet.show(
                                context,
                                action: WotAction.comment,
                                targetPreview: PostPreviewWidget(
                                  nickname: 'r/post',
                                  contentSnippet: _commentController.text,
                                ),
                              );
                          if (!context.mounted) {
                            return;
                          }
                          await controller.sendAction(
                            postId: widget.postId,
                            operation: 'post.comment',
                            content: _commentController.text,
                            rating: rating?.score,
                          );
                        },
                  child: const Text('Comment'),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
