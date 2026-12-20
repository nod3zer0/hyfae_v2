import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import 'circle_models.dart';
import 'circle_providers.dart';
import 'local_group_editor_screen.dart';
import 'local_group_lens_view.dart';

/// One local group's public author lens. The group is only a filter over
/// ordinary public posts; it has no private posting or recipient feed.
class LocalGroupDetailScreen extends ConsumerStatefulWidget {
  const LocalGroupDetailScreen({super.key, required this.groupId});

  final String groupId;

  @override
  ConsumerState<LocalGroupDetailScreen> createState() =>
      _LocalGroupDetailScreenState();
}

class _LocalGroupDetailScreenState
    extends ConsumerState<LocalGroupDetailScreen> {
  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final groups = ref.watch(localGroupsProvider);
    final effectiveMembers = ref.watch(
      effectiveGroupMembersProvider(widget.groupId),
    );
    return groups.when(
      loading: () =>
          const Scaffold(body: Center(child: CircularProgressIndicator())),
      error: (Object error, _) => Scaffold(
        appBar: AppBar(),
        body: Center(child: CopyableErrorText(error.toString())),
      ),
      data: (List<LocalGroup> data) {
        LocalGroup? group;
        for (final LocalGroup candidate in data) {
          if (candidate.groupId == widget.groupId) group = candidate;
        }
        if (group == null) {
          return Scaffold(
            appBar: AppBar(),
            body: Center(child: Text(l10n.circlesLocalEmpty)),
          );
        }
        return Scaffold(
          appBar: AppBar(
            title: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(group.name),
                if (group.trustTag.isNotEmpty)
                  Text(
                    l10n.circlesSmartGroupSummary(
                      group.trustTag,
                      (group.minimumTrust * 100).round(),
                    ),
                    style: HyfaeText.caption,
                  ),
              ],
            ),
            actions: [
              IconButton(
                tooltip: l10n.circlesSave,
                icon: const Icon(Icons.edit_outlined),
                onPressed: () async {
                  final LocalGroup target = group!;
                  final saved = await Navigator.of(context).push<bool>(
                    MaterialPageRoute(
                      builder: (_) => LocalGroupEditorScreen(group: target),
                    ),
                  );
                  if (saved == true && mounted) {
                    ref.invalidate(localGroupsProvider);
                  }
                },
              ),
            ],
          ),
          body: effectiveMembers.isLoading
              ? const Center(child: CircularProgressIndicator())
              : effectiveMembers.hasError
              ? Center(
                  child: CopyableErrorText(effectiveMembers.error.toString()),
                )
              : LocalGroupLensView(
                  members: effectiveMembers.value ?? const [],
                  outboundSharing: group.outboundSharing,
                ),
        );
      },
    );
  }
}
