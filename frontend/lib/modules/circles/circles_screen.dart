import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/data_refresh_button.dart';
import 'circle_models.dart';
import 'circle_providers.dart';
import 'circle_create_screen.dart';
import 'circle_detail_screen.dart';
import 'local_group_detail_screen.dart';
import 'local_group_editor_screen.dart';
import 'widgets/circle_membership_panel.dart';

Future<void> _refreshCircleData(WidgetRef ref) {
  return Future.wait<void>(<Future<void>>[
    ref.read(localGroupsProvider.notifier).refresh(),
    ref.read(localGroupConflictsProvider.notifier).refresh(),
    ref.read(circlesProvider.notifier).refresh(),
    ref.read(membershipStateProvider.notifier).refresh(),
  ]);
}

/// The circles screen: device-local groups and shared circles on one
/// surface. Both lists read the engine's state directly — a second
/// device of the same social key sees the same rows because the
/// backend's envelopes carry them.
class CirclesScreen extends ConsumerWidget {
  const CirclesScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.circlesTitle),
        actions: [DataRefreshButton(onRefresh: () => _refreshCircleData(ref))],
      ),
      body: RefreshIndicator(
        onRefresh: () => _refreshCircleData(ref),
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.only(bottom: HyfaeTokens.space6),
          children: [
            _SectionHeader(label: l10n.circlesSectionLocal),
            const _LocalGroupsSection(),
            _SectionHeader(label: l10n.circlesSectionShared),
            const CircleMembershipPanel(pendingOnly: true),
            const _SharedCirclesSection(),
          ],
        ),
      ),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () => _pickCreate(context, ref),
        icon: const Icon(Icons.add),
        label: Text(l10n.circlesCreateShared),
      ),
    );
  }

  Future<void> _pickCreate(BuildContext context, WidgetRef ref) async {
    final l10n = AppLocalizations.of(context);
    final choice = await showModalBottomSheet<String>(
      context: context,
      builder: (context) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              leading: const Icon(Icons.bookmark_border),
              title: Text(l10n.circlesCreateLocal),
              onTap: () => Navigator.of(context).pop('local'),
            ),
            ListTile(
              leading: const Icon(Icons.group_add),
              title: Text(l10n.circlesCreateShared),
              onTap: () => Navigator.of(context).pop('shared'),
            ),
          ],
        ),
      ),
    );
    if (choice == null || !context.mounted) return;
    final bool created =
        (await Navigator.of(context).push<bool>(
          MaterialPageRoute(
            builder: (_) => choice == 'local'
                ? const LocalGroupEditorScreen()
                : const CircleCreateScreen(),
          ),
        )) ==
        true;
    if (created && context.mounted) {
      ref.invalidate(localGroupsProvider);
      ref.invalidate(circlesProvider);
    }
  }
}

class _SectionHeader extends StatelessWidget {
  const _SectionHeader({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        HyfaeTokens.space4,
        HyfaeTokens.space4,
        HyfaeTokens.space4,
        HyfaeTokens.space1,
      ),
      child: Text(label, style: HyfaeText.heading),
    );
  }
}

class _LocalGroupsSection extends ConsumerWidget {
  const _LocalGroupsSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final groups = ref.watch(localGroupsProvider);
    final conflicts = ref.watch(localGroupConflictsProvider);
    return groups.when(
      skipError: groups.hasValue,
      loading: () => const Center(
        child: Padding(
          padding: EdgeInsets.all(HyfaeTokens.space4),
          child: CircularProgressIndicator(),
        ),
      ),
      error: (Object error, _) => Center(
        child: Padding(
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          child: CopyableErrorText(error.toString()),
        ),
      ),
      data: (List<LocalGroup> data) => Column(
        children: [
          conflicts.maybeWhen(
            data: (List<LocalGroupConflict> rows) => rows.isEmpty
                ? const SizedBox.shrink()
                : _ConflictsBanner(count: rows.length),
            orElse: () => const SizedBox.shrink(),
          ),
          if (data.isEmpty)
            Padding(
              padding: const EdgeInsets.all(HyfaeTokens.space3),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      l10n.circlesLocalEmpty,
                      style: HyfaeText.bodySmall,
                    ),
                  ),
                  TextButton.icon(
                    onPressed: () async {
                      final created = await Navigator.of(context).push<bool>(
                        MaterialPageRoute(
                          builder: (_) => const LocalGroupEditorScreen(),
                        ),
                      );
                      if (created == true) {
                        ref.invalidate(localGroupsProvider);
                      }
                    },
                    icon: const Icon(Icons.add),
                    label: Text(l10n.circlesCreateLocal),
                  ),
                ],
              ),
            )
          else
            for (final LocalGroup group in data)
              ListTile(
                contentPadding: const EdgeInsets.symmetric(
                  horizontal: HyfaeTokens.space4,
                ),
                leading: const Icon(Icons.bookmark_border),
                title: Text(
                  group.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
                subtitle: Text(
                  l10n.circlesMemberCount(group.members.length),
                  style: HyfaeText.caption,
                ),
                onTap: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) =>
                        LocalGroupDetailScreen(groupId: group.groupId),
                  ),
                ),
              ),
        ],
      ),
    );
  }
}

class _ConflictsBanner extends StatelessWidget {
  const _ConflictsBanner({required this.count});

  final int count;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        HyfaeTokens.space4,
        HyfaeTokens.space2,
        HyfaeTokens.space4,
        0,
      ),
      child: Row(
        children: [
          const Icon(
            Icons.warning_amber_outlined,
            size: 18,
            color: HyfaeTokens.amber,
          ),
          const SizedBox(width: HyfaeTokens.space2),
          Expanded(
            child: Text(
              l10n.circlesConflictsWarning(count),
              style: HyfaeText.bodySmall,
            ),
          ),
        ],
      ),
    );
  }
}

class _SharedCirclesSection extends ConsumerWidget {
  const _SharedCirclesSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final circles = ref.watch(circlesProvider);
    return circles.when(
      skipError: circles.hasValue,
      loading: () => const Center(
        child: Padding(
          padding: EdgeInsets.all(HyfaeTokens.space4),
          child: CircularProgressIndicator(),
        ),
      ),
      error: (Object error, _) => Center(
        child: Padding(
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          child: CopyableErrorText(error.toString()),
        ),
      ),
      data: (List<CircleInfo> data) {
        if (data.isEmpty) {
          return Padding(
            padding: const EdgeInsets.all(HyfaeTokens.space3),
            child: Row(
              children: [
                Expanded(
                  child: Text(
                    l10n.circlesSharedEmpty,
                    style: HyfaeText.bodySmall,
                  ),
                ),
                TextButton.icon(
                  onPressed: () async {
                    final created = await Navigator.of(context).push<bool>(
                      MaterialPageRoute(
                        builder: (_) => const CircleCreateScreen(),
                      ),
                    );
                    if (created == true) ref.invalidate(circlesProvider);
                  },
                  icon: const Icon(Icons.add),
                  label: Text(l10n.circlesCreateShared),
                ),
              ],
            ),
          );
        }
        return Column(
          children: [
            for (final CircleInfo circle in data)
              ListTile(
                contentPadding: const EdgeInsets.symmetric(
                  horizontal: HyfaeTokens.space4,
                ),
                leading: Icon(
                  circle.isPublic ? Icons.public : Icons.lock_outline,
                ),
                title: Text(
                  circle.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
                subtitle: Text(
                  '${circle.isPublic ? l10n.circlesVisibilityPublic : l10n.circlesVisibilityPrivate} · ${l10n.circlesMemberCount(circle.members.length)}',
                  style: HyfaeText.caption,
                ),
                onTap: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) =>
                        CircleDetailScreen(circleId: circle.circleId),
                  ),
                ),
              ),
          ],
        );
      },
    );
  }
}
