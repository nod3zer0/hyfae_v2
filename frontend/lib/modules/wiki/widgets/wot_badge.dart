import 'package:flutter/material.dart';

import '../../../shared/theme/app_theme.dart';

class WotBadge extends StatelessWidget {
  const WotBadge({super.key, required this.score});

  final double score;

  @override
  Widget build(BuildContext context) {
    Color badgeColor;
    if (score >= 4) {
      badgeColor = HyfaeColors.accent;
    } else if (score >= 2) {
      badgeColor = HyfaeColors.amber;
    } else {
      badgeColor = HyfaeColors.red;
    }

    final bool isLowQuality = score < 2;

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      decoration: BoxDecoration(
        color: HyfaeColors.surface,
        borderRadius: BorderRadius.circular(4),
        border: Border.all(color: badgeColor, width: 0.5),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          if (isLowQuality) ...<Widget>[
            Icon(Icons.swipe_left_outlined, size: 10, color: badgeColor),
            const SizedBox(width: 4),
          ],
          Text(
            score.toStringAsFixed(1),
            style: TextStyle(
              color: badgeColor,
              fontSize: 10,
              fontWeight: FontWeight.w600,
            ),
          ),
        ],
      ),
    );
  }
}
