import 'package:flutter/material.dart';
import '../theme/app_theme.dart';

/// Reusable tag/hashtag chip widget
///
/// Displays tags with consistent styling across posts and profiles.
/// With [trust] (trust-surfacing ticket 01) the chip also carries the
/// author's expertise as the viewer sees it — the viewer's trust in
/// the post's author under this very tag, color-graded like
/// WotScoreBadge (green/amber/red at 4/3 stars on the same 0-5
/// scale). Absent means unrated, never zero.
class TagChip extends StatelessWidget {
  final String tag;
  final VoidCallback? onTap;

  /// The viewer's trust in the author under [tag], on the 0..1 wire
  /// scale (0..5 stars when shown). Null when unrated — the chip
  /// then renders exactly as before, with no number attached.
  final double? trust;

  const TagChip({
    super.key,
    required this.tag,
    this.onTap,
    this.trust,
  });

  @override
  Widget build(BuildContext context) {
    final Widget chip = Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      decoration: BoxDecoration(
        color: HyfaeColors.spore,
        borderRadius: BorderRadius.circular(4),
        border: Border.all(
          color: trust == null
              ? HyfaeColors.border
              // Same thresholds as WotScoreBadge, on the *5 star scale.
              : _trustColor(trust!)!.withValues(alpha: 0.4),
          width: 0.5,
        ),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Text(
            '#$tag',
            style: const TextStyle(fontSize: 11, color: HyfaeColors.accent),
          ),
          if (trust != null) ...<Widget>[
            const SizedBox(width: 4),
            Text(
              '${_trustIcon(trust!)} ${(trust! * 5).toStringAsFixed(1)}',
              style: TextStyle(fontSize: 10, color: _trustColor(trust!)),
            ),
          ],
        ],
      ),
    );

    if (onTap != null) {
      return GestureDetector(onTap: onTap, child: chip);
    }
    return chip;
  }

  static Color? _trustColor(double t) => t * 5 >= 4
      ? HyfaeColors.accent
      : t * 5 >= 3
          ? HyfaeColors.amber
          : HyfaeColors.red;

  static String _trustIcon(double t) =>
      t * 5 >= 4 ? '★' : t * 5 >= 3 ? '?' : '✗';
}
