import 'package:flutter/material.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';

/// Names exposure lanes that could not fill their share from held posts.
/// Other lanes may fill the page; this card prevents that fallback from
/// silently masquerading as a full local neighborhood.
class LocalitySparseNotice extends StatelessWidget {
  const LocalitySparseNotice({super.key, required this.sparse});

  final List<String> sparse;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final messages = [
      for (final lane in sparse)
        switch (lane) {
          'near' => l10n.feedSparseNear,
          'wider' => l10n.feedSparseWider,
          'explore' => l10n.feedSparseExplore,
          _ => null,
        },
    ].whereType<String>().toList(growable: false);
    if (messages.isEmpty) return const SizedBox.shrink();
    return Container(
      margin: const EdgeInsets.fromLTRB(
        HyfaeTokens.space4,
        HyfaeTokens.space2,
        HyfaeTokens.space4,
        0,
      ),
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeTokens.surfaceHigh,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Icon(
            Icons.travel_explore_outlined,
            size: 18,
            color: HyfaeTokens.textSecondary,
          ),
          const SizedBox(width: HyfaeTokens.space2),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                for (final message in messages)
                  Text(
                    message,
                    style: HyfaeText.caption.copyWith(
                      color: HyfaeTokens.textSecondary,
                    ),
                  ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
