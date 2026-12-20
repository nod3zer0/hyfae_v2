import 'package:flutter/material.dart';

import '../theme/app_theme.dart';

/// The shared feed-card surface used by public and circle posts.
class FeedCardSurface extends StatelessWidget {
  const FeedCardSurface({super.key, required this.child, this.accent = false});

  final Widget child;
  final bool accent;

  @override
  Widget build(BuildContext context) {
    return Material(
      type: MaterialType.transparency,
      child: Container(
        margin: const EdgeInsets.symmetric(
          horizontal: HyfaeTokens.space2,
          vertical: HyfaeTokens.space1,
        ),
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        decoration: BoxDecoration(
          color: HyfaeTokens.surfaceHigh,
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
          border: Border.all(
            color: accent ? HyfaeTokens.accent : HyfaeTokens.outline,
            width: accent ? 1.0 : 0.5,
          ),
        ),
        child: child,
      ),
    );
  }
}
