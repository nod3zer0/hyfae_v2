import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import '../theme/app_theme.dart';

/// A WoT accuracy chip. A null score is honestly "unrated" — 0 would read as
/// the red distrust cross, fabricating a rating the network never made.
class WotScoreBadge extends StatelessWidget {
  const WotScoreBadge({super.key, required this.score});

  final double? score;

  @override
  Widget build(BuildContext context) {
    if (score == null) {
      return Container(
        padding: const EdgeInsets.symmetric(horizontal: 6.0, vertical: 2.0),
        decoration: BoxDecoration(
          color: HyfaeColors.spore,
          borderRadius: BorderRadius.circular(6.0),
          border: Border.all(color: HyfaeColors.border, width: 0.5),
        ),
        child: Text(
          AppLocalizations.of(context).wotScoreUnrated,
          style: TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
        ),
      );
    }

    final Color scoreColor = score! >= 4
        ? HyfaeColors.accent
        : score! >= 3
            ? HyfaeColors.amber
            : HyfaeColors.red;

    final String icon = score! >= 4
        ? '★'
        : score! >= 3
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
            score!.toStringAsFixed(1),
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
