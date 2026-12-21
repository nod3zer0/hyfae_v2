import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/retention_provider.dart';
import '../../shared/providers/storage_provider.dart';
import '../../shared/theme/app_theme.dart';
import 'storage_actions.dart';
import 'storage_settings_screen.dart';

/// Common retention controls. Count budgets, accepted groups, purge previews,
/// and physical inventory stay in the existing full storage screen one level down.
class SharingStorageScreen extends ConsumerWidget {
  const SharingStorageScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final config = ref.watch(retentionProvider);
    return config.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (error, _) => Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Text(l10n.storageActionFailed(error.toString())),
            const SizedBox(height: HyfaeTokens.space3),
            OutlinedButton(
              onPressed: () => ref.invalidate(retentionProvider),
              child: Text(l10n.commonRetry),
            ),
          ],
        ),
      ),
      data: (value) => ListView(
        padding: const EdgeInsets.only(bottom: HyfaeTokens.space6),
        children: <Widget>[
          StorageSection(
            title: l10n.sharingStorageTitle,
            subtitle: l10n.sharingStorageIntro,
            children: <Widget>[
              _LimitTile(
                icon: Icons.person_outline,
                title: l10n.storagePersonDefaultLimits,
                value: _age(value.personDefaults, l10n),
                onTap: () => _edit(context, ref, RetentionDefaultKind.person),
              ),
              _LimitTile(
                icon: Icons.tag,
                title: l10n.storageTagDefaultLimits,
                value: _age(value.tagDefaults, l10n),
                onTap: () => _edit(context, ref, RetentionDefaultKind.tag),
              ),
              _LimitTile(
                icon: Icons.storage_outlined,
                title: l10n.sharingStorageMediaLimit,
                value: value.global.maxEvictableMediaBytes == null
                    ? l10n.sharingNoLimit
                    : formatStorageBytes(
                        value.global.maxEvictableMediaBytes!,
                        l10n.localeName,
                      ),
                onTap: () => _edit(
                  context,
                  ref,
                  RetentionDefaultKind.global,
                  mediaOnly: true,
                ),
              ),
            ],
          ),
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: HyfaeTokens.space4,
              vertical: HyfaeTokens.space3,
            ),
            child: OutlinedButton.icon(
              icon: const Icon(Icons.tune_outlined),
              label: Text(l10n.sharingStorageOverrides),
              onPressed: () => Navigator.of(context).push(
                MaterialPageRoute<void>(
                  settings: const RouteSettings(name: 'storage-overrides'),
                  builder: (_) => const StorageSettingsScreen(),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }

  String _age(RetentionLimits limits, AppLocalizations l10n) {
    final seconds = limits.maxAuthoredAgeSeconds;
    if (seconds == null) return l10n.sharingNoLimit;
    return l10n.sharingRetentionDays(seconds ~/ 86400);
  }

  Future<void> _edit(
    BuildContext context,
    WidgetRef ref,
    RetentionDefaultKind kind, {
    bool mediaOnly = false,
  }) async {
    final l10n = AppLocalizations.of(context);
    final config = ref.read(retentionProvider).value;
    if (config == null) return;
    await showRetentionLimitsDialog(
      context,
      defaultKind: kind,
      current: switch (kind) {
        RetentionDefaultKind.global => config.global,
        RetentionDefaultKind.person => config.personDefaults,
        RetentionDefaultKind.tag => config.tagDefaults,
      },
      title: switch (kind) {
        RetentionDefaultKind.global => l10n.sharingStorageMediaLimit,
        RetentionDefaultKind.person => l10n.storagePersonDefaultLimits,
        RetentionDefaultKind.tag => l10n.storageTagDefaultLimits,
      },
      ageOnly: !mediaOnly,
      mediaOnly: mediaOnly,
    );
    invalidateStorage(ref);
  }
}

class _LimitTile extends StatelessWidget {
  const _LimitTile({
    required this.icon,
    required this.title,
    required this.value,
    required this.onTap,
  });

  final IconData icon;
  final String title;
  final String value;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Card(
      child: ListTile(
        leading: Icon(icon, color: HyfaeTokens.accent),
        title: Text(title),
        subtitle: Text(value),
        trailing: const Icon(Icons.chevron_right),
        onTap: onTap,
      ),
    );
  }
}
