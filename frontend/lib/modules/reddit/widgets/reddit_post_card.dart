import 'package:flutter/material.dart';

import '../../../shared/theme/app_theme.dart';
import '../../../shared/models/wot_rating.dart';
import '../../../shared/widgets/add_context_sheet.dart';
import '../../../shared/widgets/wot_rating_hold_wrapper.dart';
import '../../../shared/widgets/wot_score_badge.dart';
import '../../../shared/widgets/accuracy_slider.dart';
import '../../../shared/widgets/context_list_widget.dart';
import '../../wiki/models/wiki_block.dart';

class RedditPostCard extends StatefulWidget {
  const RedditPostCard({
    super.key,
    required this.postId,
    required this.title,
    required this.author,
    required this.community,
    required this.comments,
    this.voteCount,
    this.wotScore,
    required this.onUpvote,
    required this.onDownvote,
    this.onOpen,
  });

  final String postId;

  final String title;
  final String author;
  final String community;
  final int comments;
  final int? voteCount;
  final double? wotScore;
  final void Function({WotRatingValue? rating}) onUpvote;
  final void Function({WotRatingValue? rating}) onDownvote;
  final VoidCallback? onOpen;

  @override
  State<RedditPostCard> createState() => _RedditPostCardState();
}

class _RedditPostCardState extends State<RedditPostCard> {
  bool _isRating = false;
  double _currentRating = 3.0;

  @override
  Widget build(BuildContext context) {
    // Determine vote color based on score.
    final int votes = widget.voteCount ?? 0;
    final Color voteColor = votes < 0
        ? HyfaeColors.red
        : votes > 100
            ? HyfaeColors.accent
            : HyfaeColors.amber;

    // Dummy context blocks for demonstration
    final List<WikiBlock> dummyContext = widget.title.hashCode % 3 == 0
        ? [
            const WikiBlock(
              id: 'ctx_2',
              author: 'curator_node',
              content: 'This links directly to the verified source documentation.',
              wotScore: 4.5,
            )
          ]
        : [];

    return GestureDetector(
      onTap: () {
        if (_isRating) {
          setState(() => _isRating = false);
        } else {
          widget.onOpen?.call();
        }
      },
      onLongPress: () {
        setState(() {
          _isRating = true;
          _currentRating = widget.wotScore?.clamp(1.0, 5.0) ?? 3.0;
        });
      },
      child: Container(
        margin: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
        padding: const EdgeInsets.all(10),
        decoration: BoxDecoration(
          color: HyfaeColors.card,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(
            color: _isRating ? HyfaeColors.accent : HyfaeColors.border, 
            width: _isRating ? 1.0 : 0.5
          ),
        ),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            // Vote column
            SizedBox(
              width: 28,
              child: Column(
                children: <Widget>[
                  WotRatingHoldWrapper(
                    onRatingSelected: (rating) => widget.onUpvote(rating: rating.asWotRating),
                    child: GestureDetector(
                      onTap: () => widget.onUpvote(),
                      child: const Icon(
                        Icons.verified_outlined,
                        size: 16,
                        color: HyfaeColors.accent,
                      ),
                    ),
                  ),
                  const SizedBox(height: 4),
                  Text(
                    '${widget.voteCount ?? 0}',
                    style: TextStyle(
                      color: voteColor,
                      fontSize: 11,
                      fontWeight: FontWeight.w500,
                    ),
                  ),
                  const SizedBox(height: 4),
                  WotRatingHoldWrapper(
                    onRatingSelected: (rating) => widget.onDownvote(rating: rating.asWotRating),
                    child: GestureDetector(
                      onTap: () => widget.onDownvote(),
                      child: const Icon(
                        Icons.unpublished_outlined,
                        size: 16,
                        color: HyfaeColors.textMuted,
                      ),
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(width: 8),

            // Body
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    'b/${widget.community}',
                    style: const TextStyle(
                      color: HyfaeColors.accent,
                      fontSize: 9,
                    ),
                  ),
                  const SizedBox(height: 3),
                  Text(
                    widget.title,
                    maxLines: 3,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 12,
                      fontWeight: FontWeight.w500,
                      height: 1.3,
                    ),
                  ),
                  const SizedBox(height: 5),
                  Text(
                    '${widget.author} · ${widget.comments} comments',
                    style: const TextStyle(
                      color: HyfaeColors.textMuted,
                      fontSize: 10,
                    ),
                  ),
                  if (_isRating) ...<Widget>[
                    const SizedBox(height: 10),
                    AccuracySlider(
                      initialValue: _currentRating,
                      onChanged: (val) {
                        setState(() => _currentRating = val);
                      },
                      onSubmit: () {
                        setState(() => _isRating = false);
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(content: Text('Rated post ${_currentRating.toStringAsFixed(1)} stars.')),
                        );
                      },
                    ),
                  ] else ...<Widget>[
                    const SizedBox(height: 8),
                    GestureDetector(
                      onTap: () => AddContextSheet.show(
                        context,
                        targetId: widget.postId,
                        targetNickname: widget.author,
                        targetContent: widget.title,
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: const <Widget>[
                          Icon(Icons.add_comment_outlined, size: 12, color: HyfaeColors.textDim),
                          SizedBox(width: 4),
                          Text(
                            'Add Context',
                            style: TextStyle(
                              color: HyfaeColors.textDim,
                              fontSize: 10,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],

                  if (!_isRating && dummyContext.isNotEmpty)
                    ContextListWidget(blocks: dummyContext),
                ],
              ),
            ),

            // WoT badge
            if (widget.wotScore != null && !_isRating) ...<Widget>[
              const SizedBox(width: 6),
              Padding(
                padding: const EdgeInsets.only(top: 4),
                child: WotScoreBadge(score: widget.wotScore!),
              ),
            ],
          ],
        ),
      ),
    );
  }
}
