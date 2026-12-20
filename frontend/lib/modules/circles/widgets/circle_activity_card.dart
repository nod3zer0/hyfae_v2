import 'package:flutter/material.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/widgets/relative_timestamp.dart';
import '../circle_activity_provider.dart';

/// One circle/group conversation summary used in Home and the Circles rail.
class CircleActivityCard extends StatelessWidget {
  const CircleActivityCard({
    super.key,
    required this.summary,
    required this.onOpen,
  });

  final CircleActivitySummary summary;
  final VoidCallback onOpen;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Card(
      margin: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space4,
        vertical: HyfaeTokens.space2,
      ),
      color: HyfaeTokens.surfaceHigh,
      elevation: 0,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        side: const BorderSide(color: HyfaeTokens.outline),
      ),
      child: InkWell(
        onTap: onOpen,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        child: Padding(
          padding: const EdgeInsets.all(HyfaeTokens.space3),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Icon(
                    summary.kind == circleKindShared
                        ? Icons.lock_outline
                        : Icons.group_outlined,
                    size: 18,
                    color: HyfaeTokens.accent,
                  ),
                  const SizedBox(width: HyfaeTokens.space2),
                  Expanded(child: Text(summary.name, style: HyfaeText.heading)),
                  if (summary.unreadCount > 0)
                    Text(
                      l10n.circlesUnreadCount(summary.unreadCount),
                      style: HyfaeText.label.copyWith(
                        color: HyfaeTokens.accent,
                      ),
                    ),
                ],
              ),
              const SizedBox(height: HyfaeTokens.space2),
              Text(
                summary.latestBody.isEmpty
                    ? l10n.circlesNoActivity
                    : summary.latestBody,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: HyfaeText.bodySmall,
              ),
              const SizedBox(height: HyfaeTokens.space2),
              Wrap(
                spacing: HyfaeTokens.space3,
                runSpacing: HyfaeTokens.space1,
                children: [
                  Text(
                    l10n.circlesMemberCount(summary.memberCount),
                    style: HyfaeText.caption,
                  ),
                  Text(
                    l10n.circlesCommentsCount(summary.commentCount),
                    style: HyfaeText.caption,
                  ),
                  if (summary.lastVisitedAt > 0)
                    Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text(l10n.circlesLastVisited, style: HyfaeText.caption),
                        const SizedBox(width: HyfaeTokens.space1),
                        RelativeTimestamp(
                          when: DateTime.fromMillisecondsSinceEpoch(
                            summary.lastVisitedAt * 1000,
                          ),
                          compact: true,
                          style: HyfaeText.caption,
                        ),
                      ],
                    ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}
