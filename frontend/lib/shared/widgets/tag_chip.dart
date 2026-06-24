import 'package:flutter/material.dart';
import '../theme/app_theme.dart';

/// Reusable tag/hashtag chip widget
///
/// Displays tags with consistent styling across posts and profiles
class TagChip extends StatelessWidget {
  final String tag;
  final VoidCallback? onTap;

  const TagChip({
    super.key,
    required this.tag,
    this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final widget = Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      decoration: BoxDecoration(
        color: HyfaeColors.spore,
        borderRadius: BorderRadius.circular(4),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Text(
        '#$tag',
        style: const TextStyle(fontSize: 11, color: HyfaeColors.accent),
      ),
    );

    if (onTap != null) {
      return GestureDetector(onTap: onTap, child: widget);
    }
    return widget;
  }
}
