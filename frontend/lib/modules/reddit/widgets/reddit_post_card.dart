import 'package:flutter/material.dart';

import '../../../shared/theme/app_theme.dart';
import '../../../shared/models/wot_rating.dart';
import '../../../shared/widgets/add_context_sheet.dart';
import '../../../shared/widgets/wot_rating_hold_wrapper.dart';
import '../../../shared/widgets/wot_score_badge.dart';

class RedditPostCard extends StatelessWidget {
  const RedditPostCard({
    super.key,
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
  Widget build(BuildContext context) {
    // Determine vote color based on score.
    final int votes = voteCount ?? 0;
    final Color voteColor = votes < 0
        ? HyfaeColors.red
        : votes > 100
            ? HyfaeColors.accent
            : HyfaeColors.amber;

    return GestureDetector(
      onTap: onOpen,
      child: Container(
        margin: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
        padding: const EdgeInsets.all(10),
        decoration: BoxDecoration(
          color: HyfaeColors.card,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: HyfaeColors.border, width: 0.5),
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
                    onRatingSelected: (rating) => onUpvote(rating: rating),
                    child: GestureDetector(
                      onTap: () => onUpvote(),
                      child: const Icon(
                        Icons.verified_outlined,
                        size: 16,
                        color: HyfaeColors.accent,
                      ),
                    ),
                  ),
                  const SizedBox(height: 4),
                  Text(
                    '${voteCount ?? 0}',
                    style: TextStyle(
                      color: voteColor,
                      fontSize: 11,
                      fontWeight: FontWeight.w500,
                    ),
                  ),
                  const SizedBox(height: 4),
                  WotRatingHoldWrapper(
                    onRatingSelected: (rating) => onDownvote(rating: rating),
                    child: GestureDetector(
                      onTap: () => onDownvote(),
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
                    'n/$community',
                    style: const TextStyle(
                      color: HyfaeColors.accent,
                      fontSize: 9,
                    ),
                  ),
                  const SizedBox(height: 3),
                  Text(
                    title,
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
                    '$author · $comments comments',
                    style: const TextStyle(
                      color: HyfaeColors.textMuted,
                      fontSize: 10,
                    ),
                  ),
                  const SizedBox(height: 8),
                  GestureDetector(
                    onTap: () => AddContextSheet.show(
                      context,
                      targetId: 'post_id_placeholder', // Should be passed in but Post model is available in RedditFeed
                      targetNickname: author,
                      targetContent: title,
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
              ),
            ),

            // WoT badge
            if (wotScore != null) ...<Widget>[
              const SizedBox(width: 6),
              Padding(
                padding: const EdgeInsets.only(top: 4),
                child: WotScoreBadge(score: wotScore!),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

/// Paints a small triangle arrow (up or down) used for vote buttons.
class _TrianglePainter extends CustomPainter {
  _TrianglePainter({required this.color, required this.pointUp});

  final Color color;
  final bool pointUp;

  @override
  void paint(Canvas canvas, Size size) {
    final Paint paint = Paint()..color = color;
    final Path path = Path();
    if (pointUp) {
      path.moveTo(size.width / 2, 0);
      path.lineTo(0, size.height);
      path.lineTo(size.width, size.height);
    } else {
      path.moveTo(0, 0);
      path.lineTo(size.width, 0);
      path.lineTo(size.width / 2, size.height);
    }
    path.close();
    canvas.drawPath(path, paint);
  }

  @override
  bool shouldRepaint(_TrianglePainter oldDelegate) =>
      color != oldDelegate.color || pointUp != oldDelegate.pointUp;
}
