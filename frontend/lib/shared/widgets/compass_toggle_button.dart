import 'package:flutter/material.dart';

import '../theme/app_theme.dart';

/// The "show/hide the rating compass" toggle — previously reimplemented near-
/// identically in the quote-repost dialog and the reply compose bar.
class CompassToggleButton extends StatelessWidget {
  const CompassToggleButton({
    super.key,
    required this.active,
    required this.onTap,
    this.iconOnly = false,
    this.activeLabel = 'Rated',
    this.inactiveLabel = 'Rate this post',
    this.iconSize = 16,
  });

  final bool active;
  final VoidCallback onTap;
  final bool iconOnly;
  final String activeLabel;
  final String inactiveLabel;
  final double iconSize;

  @override
  Widget build(BuildContext context) {
    final Color color = active ? HyfaeColors.accent : HyfaeColors.textMuted;
    final Icon icon = Icon(
      active ? Icons.compass_calibration : Icons.compass_calibration_outlined,
      size: iconSize,
      color: color,
    );

    return GestureDetector(
      onTap: onTap,
      child: iconOnly
          ? icon
          : Row(
              mainAxisSize: MainAxisSize.min,
              children: <Widget>[
                icon,
                const SizedBox(width: 6),
                Text(
                  active ? activeLabel : inactiveLabel,
                  style: TextStyle(fontSize: 11, color: color),
                ),
              ],
            ),
    );
  }
}
