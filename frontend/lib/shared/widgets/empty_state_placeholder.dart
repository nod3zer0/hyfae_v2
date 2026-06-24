import 'package:flutter/material.dart';
import '../theme/app_theme.dart';

/// Standardized empty state placeholder widget
///
/// Displays consistent empty states across feeds, lists, and screens
class EmptyStatePlaceholder extends StatelessWidget {
  final String message;
  final IconData? icon;

  const EmptyStatePlaceholder({
    super.key,
    required this.message,
    this.icon,
  });

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          if (icon != null) ...[
            Icon(icon, size: 48, color: HyfaeColors.textMuted),
            const SizedBox(height: 16),
          ],
          Text(
            message,
            textAlign: TextAlign.center,
            style: const TextStyle(color: HyfaeColors.textDim),
          ),
        ],
      ),
    );
  }
}
