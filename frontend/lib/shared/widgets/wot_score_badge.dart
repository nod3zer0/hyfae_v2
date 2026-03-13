import 'package:flutter/material.dart';

import '../theme/app_theme.dart';

class WotScoreBadge extends StatelessWidget {
  const WotScoreBadge({super.key, required this.score});

  final double score;

  @override
  Widget build(BuildContext context) {
    final Color scoreColor = score >= 4
        ? HyfaeColors.accent
        : score >= 3
            ? HyfaeColors.amber
            : HyfaeColors.red;

    final String icon = score >= 4
        ? '★'
        : score >= 3
            ? '?'
            : '✗';

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6.0, vertical: 2.0),
      decoration: BoxDecoration(
        color: HyfaeColors.spore,
        borderRadius: BorderRadius.circular(6.0),
        border: Border.all(color: scoreColor.withValues(alpha: 0.4), width: 0.5),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Text(icon, style: TextStyle(color: scoreColor, fontSize: 9)),
          const SizedBox(width: 3),
          Text(
            score.toStringAsFixed(1),
            style: TextStyle(
              color: scoreColor,
              fontSize: 10,
              fontWeight: FontWeight.w500,
            ),
          ),
        ],
      ),
    );
  }
}
