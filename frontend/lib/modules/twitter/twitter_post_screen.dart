import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/models/wot_rating.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/post_preview_widget.dart';
import '../../shared/widgets/wot_rating_hold_wrapper.dart';
import '../../shared/widgets/wot_rating_sheet.dart';
import '../reddit/widgets/reddit_comment_widget.dart';
import 'twitter_feed_provider.dart';

class TwitterPostScreen extends ConsumerStatefulWidget {
  const TwitterPostScreen({super.key, required this.postId});

  final String postId;

  @override
  ConsumerState<TwitterPostScreen> createState() => _TwitterPostScreenState();
}

class _TwitterPostScreenState extends ConsumerState<TwitterPostScreen> {
  final TextEditingController _replyController = TextEditingController();
  bool _submitting = false;

  @override
  void dispose() {
    _replyController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final TwitterFeedController controller = ref.read(twitterFeedProvider.notifier);

    return Scaffold(
      appBar: AppBar(title: const Text('Thread')),
      body: Column(
        children: <Widget>[
          // Original post
          Container(
            padding: const EdgeInsets.all(12),
            decoration: const BoxDecoration(
              border: Border(
                bottom: BorderSide(color: HyfaeColors.border, width: 0.5),
              ),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(
                  'Post ${widget.postId}',
                  style: const TextStyle(
                    color: HyfaeColors.text,
                    fontSize: 14,
                    fontWeight: FontWeight.w500,
                  ),
                ),
                const SizedBox(height: 8),
                const Text(
                  'The WoT-first approach fundamentally changes how we evaluate information quality in decentralized networks. Instead of popularity metrics, we rely on trust chains.',
                  style: TextStyle(
                    color: HyfaeColors.textDim,
                    fontSize: 12,
                    height: 1.5,
                  ),
                ),
                const SizedBox(height: 8),
                const Text(
                  'Replies',
                  style: TextStyle(
                    color: HyfaeColors.textMuted,
                    fontSize: 10,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ],
            ),
          ),
          const Expanded(
            child: SingleChildScrollView(
              child: Column(
                children: <Widget>[
                  RedditCommentWidget(
                    author: 'alice',
                    content: 'I agree, the WoT-first approach fundamentally changes how we interact.',
                    depth: 0,
                  ),
                  RedditCommentWidget(
                    author: 'bob',
                    content: 'It forces you to actually evaluate the content instead of mindless scrolling.',
                    depth: 1,
                  ),
                  RedditCommentWidget(
                    author: 'carol',
                    content: 'Exactly! High quality networks over engagement farms.',
                    depth: 2,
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
                    controller: _replyController,
                    decoration: const InputDecoration(
                      hintText: 'Post your reply',
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                WotRatingHoldWrapper(
                  onRatingSelected: (rating) async {
                    if (_replyController.text.trim().isEmpty) return;
                    setState(() => _submitting = true);
                    try {
                      await controller.sendAction(
                        postId: widget.postId,
                        operation: 'post.reply',
                        content: _replyController.text,
                        rating: rating.score,
                      );
                      if (context.mounted) {
                        _replyController.clear();
                        FocusScope.of(context).unfocus();
                        ScaffoldMessenger.of(context).showSnackBar(
                          const SnackBar(content: Text('Reply sent')),
                        );
                      }
                    } finally {
                      if (context.mounted) {
                        setState(() => _submitting = false);
                      }
                    }
                  },
                  child: FilledButton(
                    onPressed: _submitting
                        ? null
                        : () async {
                            if (_replyController.text.trim().isEmpty) return;

                            final WotRatingValue? rating =
                                await WotRatingSheet.show(
                                  context,
                                  action: WotAction.reply,
                                  targetPreview: PostPreviewWidget(
                                    nickname: 'Thread',
                                    contentSnippet: 'Replying to post ${widget.postId}',
                                  ),
                                );
                            
                            if (!context.mounted) {
                              return;
                            }

                            setState(() => _submitting = true);
                            
                            try {
                              await controller.sendAction(
                                postId: widget.postId,
                                operation: 'post.reply',
                                content: _replyController.text,
                                rating: rating?.score,
                              );
                              if (context.mounted) {
                                _replyController.clear();
                                FocusScope.of(context).unfocus();
                                ScaffoldMessenger.of(context).showSnackBar(
                                  const SnackBar(content: Text('Reply sent')),
                                );
                              }
                            } finally {
                              if (context.mounted) {
                                setState(() => _submitting = false);
                              }
                            }
                          },
                    child: _submitting 
                      ? const SizedBox(width: 14, height: 14, child: CircularProgressIndicator(strokeWidth: 2, color: HyfaeColors.accent))
                      : const Text('Reply'),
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
