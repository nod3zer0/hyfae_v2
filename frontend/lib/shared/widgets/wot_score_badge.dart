import 'package:flutter/material.dart';

class WotScoreBadge extends StatelessWidget {
  const WotScoreBadge({super.key, required this.score});

  final double score;

  @override
  Widget build(BuildContext context) {
    // 1-2: Red, 3: Yellow, 4-5: Green
    final Color scoreColor = score < 3
        ? Colors.red
        : score < 4
        ? Colors.orange
        : Colors.green;

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6.0, vertical: 2.0),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(12.0),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Icon(Icons.star, size: 12, color: scoreColor),
          const SizedBox(width: 4),
          Text(
            score.toStringAsFixed(1),
            style: Theme.of(context).textTheme.labelSmall?.copyWith(
              color: scoreColor,
              fontWeight: FontWeight.bold,
            ),
          ),
        ],
      ),
    );
  }
}
