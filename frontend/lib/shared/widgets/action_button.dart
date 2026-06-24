import 'package:flutter/material.dart';
import '../theme/app_theme.dart';

/// Reusable action button with icon and label
///
/// Used for post actions like reply, repost, like, comment
/// onPressed is optional to allow wrapping in gesture wrappers like WotRatingHoldWrapper
class ActionButton extends StatelessWidget {
  final IconData icon;
  final String label;
  final VoidCallback? onPressed;
  final Color? iconColor;

  const ActionButton({
    super.key,
    required this.icon,
    required this.label,
    this.onPressed,
    this.iconColor,
  });

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onPressed,
      borderRadius: BorderRadius.circular(6),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 16, color: iconColor ?? HyfaeColors.textMuted),
            const SizedBox(width: 4),
            Text(
              label,
              style: const TextStyle(
                fontSize: 12,
                color: HyfaeColors.textDim,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
