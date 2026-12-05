import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/providers/tag_aggregates_provider.dart';
import '../../../shared/theme/app_theme.dart';

/// The aggregate editor, ported verbatim from the retired subscriptions
/// sheet (the tags-screen consolidation): a name field and member tags
/// as removable chips plus a validated add field — the
/// understood-languages editor's shape (a list, an add field, removal),
/// because it is the same interaction problem. Create when [existing]
/// is null, edit otherwise.
Future<void> showAggregateEditor(
  BuildContext context,
  WidgetRef ref,
  AppLocalizations l10n, {
  TagAggregate? existing,
}) async {
  final TextEditingController nameController = TextEditingController(
    text: existing?.name ?? '',
  );
  final TextEditingController tagController = TextEditingController();
  final List<String> members = <String>[...?existing?.tags];
  bool invalidTag = false;

  await showDialog<void>(
    context: context,
    builder: (BuildContext dialogContext) => StatefulBuilder(
      builder: (BuildContext context, void Function(void Function()) setState) {
        return AlertDialog(
          title: Text(
            existing == null
                ? l10n.subscriptionsNewAggregate
                : l10n.subscriptionsEditAggregate,
          ),
          content: SizedBox(
            width: 400,
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                TextField(
                  controller: nameController,
                  decoration: InputDecoration(
                    labelText: l10n.subscriptionsAggregateNameHint,
                    isDense: true,
                  ),
                ),
                const SizedBox(height: HyfaeTokens.space2),
                if (members.isNotEmpty) ...<Widget>[
                  Wrap(
                    spacing: HyfaeTokens.space2,
                    runSpacing: HyfaeTokens.space1,
                    children: <Widget>[
                      for (final String tag in members)
                        InputChip(
                          label: Text('#$tag'),
                          onDeleted: () =>
                              setState(() => members.remove(tag)),
                        ),
                    ],
                  ),
                  const SizedBox(height: HyfaeTokens.space2),
                ],
                Row(
                  children: <Widget>[
                    Expanded(
                      child: TextField(
                        controller: tagController,
                        decoration: InputDecoration(
                          hintText: l10n.subscriptionsAddTagHint,
                          errorText: invalidTag
                              ? l10n.subscriptionsInvalidTag
                              : null,
                          isDense: true,
                        ),
                        onSubmitted: (String raw) {
                          final String normalized = raw
                              .trim()
                              .toLowerCase()
                              .replaceAll('#', '');
                          if (normalized.isEmpty ||
                              members.contains(normalized)) {
                            setState(() => invalidTag = true);
                            return;
                          }
                          setState(() {
                            members.add(normalized);
                            tagController.clear();
                            invalidTag = false;
                          });
                        },
                      ),
                    ),
                    const SizedBox(width: HyfaeTokens.space2),
                    OutlinedButton(
                      onPressed: () {
                        final String raw = tagController.text;
                        final String normalized = raw
                            .trim()
                            .toLowerCase()
                            .replaceAll('#', '');
                        if (normalized.isEmpty ||
                            members.contains(normalized)) {
                          setState(() => invalidTag = true);
                          return;
                        }
                        setState(() {
                          members.add(normalized);
                          tagController.clear();
                          invalidTag = false;
                        });
                      },
                      child: Text(l10n.filterLanguagesAdd),
                    ),
                  ],
                ),
              ],
            ),
          ),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(dialogContext).pop(),
              child: Text(l10n.subscriptionsCancel),
            ),
            FilledButton(
              onPressed: () async {
                if (existing == null) {
                  await ref
                      .read(tagAggregatesProvider.notifier)
                      .create(nameController.text, members);
                } else {
                  await ref
                      .read(tagAggregatesProvider.notifier)
                      .update(existing.id, name: nameController.text, tags: members);
                }
                if (dialogContext.mounted) {
                  Navigator.of(dialogContext).pop();
                }
              },
              child: Text(l10n.subscriptionsSave),
            ),
          ],
        );
      },
    ),
  );

  nameController.dispose();
  tagController.dispose();
}
