import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../circle_models.dart';
import '../circle_providers.dart';

class GroupPickerResult {
  const GroupPickerResult({required this.group, required this.filter});

  final LocalGroup group;
  final bool filter;
}

/// Group chooser used by a subscribed tag: open the group, or restrict the
/// tag to its effective members.
class GroupPickerSheet extends ConsumerWidget {
  const GroupPickerSheet({super.key});

  static Future<GroupPickerResult?> show(BuildContext context) {
    return showModalBottomSheet<GroupPickerResult>(
      context: context,
      isScrollControlled: true,
      builder: (_) => const GroupPickerSheet(),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final groups = ref.watch(localGroupsProvider);
    return SafeArea(
      child: SizedBox(
        height: MediaQuery.sizeOf(context).height * 0.6,
        child: groups.when(
          skipError: groups.hasValue,
          loading: () => const Center(child: CircularProgressIndicator()),
          error: (error, _) => Center(child: Text(error.toString())),
          data: (rows) => ListView(
            padding: const EdgeInsets.all(HyfaeTokens.space4),
            children: [
              Text(l10n.circlesFilterByGroup, style: HyfaeText.title),
              const SizedBox(height: HyfaeTokens.space3),
              if (rows.isEmpty)
                Text(l10n.circlesLocalEmpty, style: HyfaeText.body),
              for (final group in rows)
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Icons.group_outlined),
                  title: Text(group.name),
                  subtitle: group.trustTags.isEmpty
                      ? null
                      : Text(
                          l10n.circlesSmartGroupSummary(
                            group.trustTags.map((tag) => '#$tag').join(', '),
                            (group.minimumTrust * 100).round(),
                          ),
                        ),
                  onTap: () => Navigator.of(
                    context,
                  ).pop(GroupPickerResult(group: group, filter: false)),
                  trailing: IconButton(
                    tooltip: l10n.circlesFilterByGroup,
                    icon: const Icon(Icons.filter_alt_outlined),
                    onPressed: () => Navigator.of(
                      context,
                    ).pop(GroupPickerResult(group: group, filter: true)),
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}
