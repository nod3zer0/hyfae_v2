import 'package:flutter/material.dart';

import '../../shared/theme/app_theme.dart';
import '../twitter/twitter_feed_screen.dart';
import '../twitter/widgets/tag_alias_sheet.dart';
import '../twitter/widgets/tag_subscriptions_sheet.dart';

/// The existing subscription-management surface, without changing any interest
/// as a side effect of a purge or a limit preview.
void showStorageSubscriptions(BuildContext context) {
  showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    backgroundColor: HyfaeTokens.surface,
    builder: (sheetContext) => FractionallySizedBox(
      heightFactor: 0.94,
      child: TagSubscriptionsSheet(
        onOpenTag: (tag) {
          Navigator.of(sheetContext).pop();
          Navigator.of(context).push(
            MaterialPageRoute<void>(
              builder: (_) => TwitterFeedScreen(initialTag: tag),
            ),
          );
        },
        onManageAliases: (tag) => TagAliasSheet.show(context, seedTag: tag),
        onOpenAggregate: (group) {
          Navigator.of(sheetContext).pop();
          if (group.tags.isNotEmpty) {
            TagAliasSheet.show(context, seedTag: group.tags.first);
          }
        },
      ),
    ),
  );
}
