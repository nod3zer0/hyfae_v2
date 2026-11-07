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

  /// The fast path to blocking this tag (wayfinder ticket 03): a
  /// long-press on a tag chip anywhere a post's tags render. Null
  /// where blocking makes no sense (the tag-repair sheet's preview,
  /// for instance).
  final VoidCallback? onLongPress;

  /// The viewer's trust in the author under [tag], on the 0..1 wire
  /// scale (0..5 stars when shown). Null when unrated — the chip
  /// then renders exactly as before, with no number attached.
  final double? trust;

  /// A reader-relative community proposal, visually distinguished from the
  /// author's tag rather than merged into the same accent treatment.
  final bool community;

  const TagChip({
    super.key,
    required this.tag,
    this.onTap,
    this.onLongPress,
    this.trust,
    this.community = false,
  });

  @override
  Widget build(BuildContext context) {
    final Widget chip = Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      decoration: BoxDecoration(
        color: HyfaeColors.spore,
        borderRadius: BorderRadius.circular(4),
        border: Border.all(
          color: community
              ? HyfaeColors.amber.withValues(alpha: 0.4)
              : trust == null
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
            style: TextStyle(
              fontSize: 11,
              color: community ? HyfaeColors.amber : HyfaeColors.accent,
            ),
          ),
          if (trust != null) ...<Widget>[
            const SizedBox(width: 4),
            // Status by icon + text, never a pictograph glyph: the
            // trust tier is an IconData (star/help/close), the number
            // carries the exact score.
            Icon(_trustIcon(trust!), size: 10, color: _trustColor(trust!)),
            const SizedBox(width: 2),
            Text(
              (trust! * 5).toStringAsFixed(1),
              style: TextStyle(fontSize: 10, color: _trustColor(trust!)),
            ),
          ],
        ],
      ),
    );

    if (onTap != null || onLongPress != null) {
      return GestureDetector(
        onTap: onTap,
        onLongPress: onLongPress,
        child: chip,
      );
    }
    return chip;
  }

  static Color? _trustColor(double t) => t * 5 >= 4
      ? HyfaeColors.accent
      : t * 5 >= 3
      ? HyfaeColors.amber
      : HyfaeColors.red;

  static IconData _trustIcon(double t) => t * 5 >= 4
      ? Icons.star
      : t * 5 >= 3
      ? Icons.help_outline
      : Icons.close;
}
