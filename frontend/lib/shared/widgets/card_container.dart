import 'package:flutter/material.dart';
import '../theme/app_theme.dart';

/// Standardized card container with consistent styling across the app
///
/// Provides the common card appearance used for posts, messages, and list items
class CardContainer extends StatelessWidget {
  final Widget child;
  final VoidCallback? onTap;
  final Color? borderColor;
  final EdgeInsets? margin;
  final EdgeInsets? padding;

  const CardContainer({
    super.key,
    required this.child,
    this.onTap,
    this.borderColor,
    this.margin,
    this.padding,
  });

  @override
  Widget build(BuildContext context) {
    final container = Container(
      margin: margin ?? const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      padding: padding ?? const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
          color: borderColor ?? HyfaeColors.border,
          width: 0.5,
        ),
      ),
      child: child,
    );

    if (onTap != null) {
      return InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(10),
        child: container,
      );
    }

    return container;
  }
}
