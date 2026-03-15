import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/models/wot_rating.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/post_preview_widget.dart';
import '../../shared/widgets/wot_rating_hold_wrapper.dart';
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
  
  final List<Map<String, dynamic>> _comments = [
    {'author': 'alice', 'content': 'Top comment', 'depth': 0},
    {'author': 'bob', 'content': 'Nested reply', 'depth': 1},
    {'author': 'carol', 'content': 'Nested reply 2', 'depth': 2},
    {'author': 'dave', 'content': 'Nested reply 3', 'depth': 3},
    {'author': 'erin', 'content': 'Collapsed at max depth', 'depth': 5},
  ];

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
            title: Text(
              'Post ${widget.postId}',
              style: const TextStyle(
                color: HyfaeColors.text,
                fontSize: 14,
                fontWeight: FontWeight.w500,
              ),
            ),
            subtitle: const Text(
              'Thread and nested comments',
              style: TextStyle(color: HyfaeColors.textMuted, fontSize: 11),
            ),
          ),
          const Divider(height: 1),
          Expanded(
            child: ListView.builder(
              itemCount: _comments.length,
              itemBuilder: (context, index) {
                final comment = _comments[index];
                return RedditCommentWidget(
                  author: comment['author'] as String,
                  content: comment['content'] as String,
                  depth: comment['depth'] as int,
                );
              },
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
                WotRatingHoldWrapper(
                  onRatingSelected: (rating) async {
                    if (_commentController.text.trim().isEmpty) return;
                    await controller.sendAction(
                      postId: widget.postId,
                      operation: 'post.comment',
                      content: _commentController.text,
                      rating: rating.score,
                    );
                    if (context.mounted) {
                      setState(() {
                        _comments.add({
                          'author': 'you',
                          'content': _commentController.text,
                          'depth': 0,
                        });
                        _commentController.clear();
                        FocusScope.of(context).unfocus();
                      });
                    }
                  },
                  child: FilledButton(
                    onPressed: loading
                        ? null
                        : () async {
                            if (_commentController.text.trim().isEmpty) return;

                            final WotRatingValue? rating =
                                await WotRatingSheet.show(
                                  context,
                                  action: WotAction.comment,
                                  targetPreview: PostPreviewWidget(
                                    nickname: 'Thread',
                                    contentSnippet: 'Replying to post ${widget.postId}',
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
                            
                            if (context.mounted) {
                              setState(() {
                                _comments.add({
                                  'author': 'you',
                                  'content': _commentController.text,
                                  'depth': 0,
                                });
                                _commentController.clear();
                                FocusScope.of(context).unfocus();
                              });
                            }
                          },
                    child: loading 
                      ? const SizedBox(width: 14, height: 14, child: CircularProgressIndicator(strokeWidth: 2, color: HyfaeColors.accent))
                      : const Text('Comment'),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
