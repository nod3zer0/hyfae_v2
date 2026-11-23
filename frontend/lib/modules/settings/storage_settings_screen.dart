import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/storage_models.dart';
import '../../shared/providers/author_profiles_provider.dart';
import '../../shared/providers/retention_provider.dart';
import '../../shared/providers/storage_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/utils/npub.dart' as npub;
import '../profile/profile_screen.dart';
import 'cached_media_screen.dart';
import 'storage_actions.dart';
import 'storage_scope_screen.dart';
import 'storage_subscriptions.dart';

/// Active-account physical inventory, non-additive attribution and cache policy.
class StorageSettingsScreen extends ConsumerStatefulWidget {
  const StorageSettingsScreen({super.key});

  @override
  ConsumerState<StorageSettingsScreen> createState() =>
      _StorageSettingsScreenState();
}

class _StorageSettingsScreenState extends ConsumerState<StorageSettingsScreen> {
  PurgeResult? _lastResult;

  void _refresh() => invalidateStorage(ref);

  Future<void> _purge(PurgeRequest request) async {
    final result = await showStoragePurgeDialog(
      context,
      request: request,
      allowSharedMedia: request.scope == 'media',
      onManageSubscriptions: () => showStorageSubscriptions(context),
    );
    if (result != null && mounted) setState(() => _lastResult = result);
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final summary = ref.watch(storageSummaryProvider);
    final config = ref.watch(retentionProvider);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.storageTitle),
        actions: <Widget>[
          IconButton(
            tooltip: l10n.storageRefreshTooltip,
            onPressed: _refresh,
            icon: const Icon(Icons.refresh),
          ),
        ],
      ),
      body: RefreshIndicator(
        onRefresh: () async {
          _refresh();
          await ref.read(storageSummaryProvider.future);
        },
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.only(bottom: HyfaeTokens.space6),
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.fromLTRB(
                HyfaeTokens.space4,
                HyfaeTokens.space4,
                HyfaeTokens.space4,
                0,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(l10n.storageActiveAccount, style: HyfaeText.label),
                  const SizedBox(height: HyfaeTokens.space1),
                  Text(l10n.storageOverviewIntro, style: HyfaeText.bodySmall),
                ],
              ),
            ),
            _Summary(asyncSummary: summary, languageCode: l10n.localeName),
            if (_lastResult != null)
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  HyfaeTokens.space4,
                  HyfaeTokens.space3,
                  HyfaeTokens.space4,
                  0,
                ),
                child: PurgeResultPanel(result: _lastResult!),
              ),
            StorageSection(
              title: l10n.storageLimits,
              children: <Widget>[
                _LimitsButton(
                  title: l10n.storageGlobalLimits,
                  subtitle: _limits(config.value?.global, l10n),
                  onTap: () async {
                    await showRetentionLimitsDialog(
                      context,
                      defaultKind: RetentionDefaultKind.global,
                      current: config.value?.global,
                      title: l10n.storageGlobalLimits,
                      onManageSubscriptions: () =>
                          showStorageSubscriptions(context),
                    );
                    _refresh();
                  },
                ),
                _LimitsButton(
                  title: l10n.storagePersonDefaultLimits,
                  subtitle: _limits(config.value?.personDefaults, l10n),
                  onTap: () async {
                    await showRetentionLimitsDialog(
                      context,
                      defaultKind: RetentionDefaultKind.person,
                      current: config.value?.personDefaults,
                      title: l10n.storagePersonDefaultLimits,
                      onManageSubscriptions: () =>
                          showStorageSubscriptions(context),
                    );
                    _refresh();
                  },
                ),
                _LimitsButton(
                  title: l10n.storageTagDefaultLimits,
                  subtitle: _limits(config.value?.tagDefaults, l10n),
                  onTap: () async {
                    await showRetentionLimitsDialog(
                      context,
                      defaultKind: RetentionDefaultKind.tag,
                      current: config.value?.tagDefaults,
                      title: l10n.storageTagDefaultLimits,
                      onManageSubscriptions: () =>
                          showStorageSubscriptions(context),
                    );
                    _refresh();
                  },
                ),
              ],
            ),
            StorageSection(
              title: l10n.storagePeople,
              subtitle: l10n.storageNonAdditive,
              children: <Widget>[
                AsyncValueSection<PersonUsage>(
                  value: ref.watch(storagePeopleProvider),
                  emptyText: l10n.storageEmptyPeople,
                  onRetry: () => ref.invalidate(storagePeopleProvider),
                  row: (person) => _StoragePersonRow(person: person),
                ),
              ],
            ),
            StorageSection(
              title: l10n.storageTags,
              subtitle: l10n.storageNonAdditive,
              children: <Widget>[
                AsyncValueSection<TagUsage>(
                  value: ref.watch(storageTagsProvider),
                  emptyText: l10n.storageEmptyTags,
                  onRetry: () => ref.invalidate(storageTagsProvider),
                  row: (tag) => ListTile(
                    contentPadding: EdgeInsets.zero,
                    leading: const Icon(Icons.tag, color: HyfaeTokens.accent),
                    title: Text(
                      tag.isExactTag
                          ? '#${tag.exactTags.single}'
                          : tag.isAcceptedGroup
                          ? tag.exactTags
                                .map((member) => '#$member')
                                .join(' + ')
                          : tag.groupId,
                    ),
                    subtitle: Text(usageText(tag.usage, l10n)),
                    trailing: tag.isExactTag || tag.isAcceptedGroup
                        ? const Icon(Icons.chevron_right)
                        : null,
                    onTap: tag.isExactTag || tag.isAcceptedGroup
                        ? () => Navigator.of(context).push(
                            MaterialPageRoute<void>(
                              settings: RouteSettings(
                                name: 'storage-tag-${tag.groupId}',
                              ),
                              builder: (_) => tag.isAcceptedGroup
                                  ? StorageScopeScreen.group(
                                      tag.groupId,
                                      tag.exactTags,
                                    )
                                  : StorageScopeScreen.tag(
                                      tag.exactTags.single,
                                    ),
                            ),
                          )
                        : null,
                  ),
                ),
              ],
            ),
            StorageSection(
              title: l10n.storageCategories,
              subtitle: l10n.storageNonAdditive,
              children: <Widget>[
                AsyncValueSection<CategoryUsage>(
                  value: ref.watch(storageCategoriesProvider),
                  emptyText: l10n.storageEmptyCategories,
                  onRetry: () => ref.invalidate(storageCategoriesProvider),
                  row: (category) => ListTile(
                    contentPadding: EdgeInsets.zero,
                    leading: const Icon(
                      Icons.folder_outlined,
                      color: HyfaeTokens.accent,
                    ),
                    title: Text(category.category),
                    subtitle: Text(
                      '${usageText(category.usage, l10n)}\n${category.includes}',
                    ),
                    isThreeLine: true,
                    trailing: const Icon(Icons.chevron_right),
                    onTap: () => Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        settings: RouteSettings(
                          name: 'storage-category-${category.category}',
                        ),
                        builder: (_) =>
                            StorageScopeScreen.category(category.category),
                      ),
                    ),
                  ),
                ),
              ],
            ),
            StorageSection(
              title: l10n.settingsSectionMedia,
              children: <Widget>[
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(
                    Icons.perm_media_outlined,
                    color: HyfaeTokens.accent,
                  ),
                  title: Text(l10n.storageCachedMediaLink),
                  subtitle: Text(l10n.storageMediaUsage),
                  trailing: const Icon(Icons.chevron_right),
                  onTap: () => Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      settings: const RouteSettings(name: 'cached-media'),
                      builder: (_) => const CachedMediaScreen(),
                    ),
                  ),
                ),
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(
                    Icons.delete_sweep_outlined,
                    color: HyfaeTokens.red,
                  ),
                  title: Text(l10n.storagePurgeMedia),
                  onTap: () => _purge(const PurgeRequest(scope: 'media')),
                ),
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(
                    Icons.delete_forever_outlined,
                    color: HyfaeTokens.red,
                  ),
                  title: Text(l10n.storagePurgeAll),
                  subtitle: Text(l10n.storageProtectedUsage),
                  onTap: () => _purge(
                    const PurgeRequest(scope: 'all-refetchable-cache'),
                  ),
                ),
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(
                    Icons.compress,
                    color: HyfaeTokens.accent,
                  ),
                  title: Text(l10n.storageCompactLink),
                  subtitle: Text(l10n.storagePhysicalSavingsNotClaimed),
                  trailing: const Icon(Icons.chevron_right),
                  onTap: () => showStorageCompactDialog(context),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  String _limits(RetentionLimits? limits, AppLocalizations l10n) {
    if (limits == null) return l10n.storageInherited;
    return l10n.storageLimitsSummary(
      limits.maxAuthoredAgeSeconds == null
          ? l10n.storageInherited
          : '${limits.maxAuthoredAgeSeconds! ~/ 86400}',
      limits.maxUniqueItems?.toString() ?? l10n.storageInherited,
      limits.maxEvictableMediaBytes == null
          ? l10n.storageInherited
          : formatStorageBytes(limits.maxEvictableMediaBytes!, l10n.localeName),
    );
  }
}

class _Summary extends ConsumerWidget {
  const _Summary({required this.asyncSummary, required this.languageCode});
  final AsyncValue<StorageSummary> asyncSummary;
  final String languageCode;
  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    return Padding(
      padding: const EdgeInsets.all(HyfaeTokens.space4),
      child: Card(
        child: Padding(
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          child: asyncSummary.when(
            loading: () => StorageLoading(label: l10n.storagePreviewLoading),
            error: (error, _) => StorageErrorPanel(
              message: l10n.storageActionFailed(error.toString()),
              onRetry: () => ref.invalidate(storageSummaryProvider),
            ),
            data: (summary) => Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(l10n.storagePhysicalUsage, style: HyfaeText.label),
                const SizedBox(height: HyfaeTokens.space1),
                Text(
                  measurementText(
                    summary.physical.totalBytes,
                    l10n,
                    languageCode,
                  ),
                  style: HyfaeText.display,
                ),
                const SizedBox(height: HyfaeTokens.space3),
                _SummaryLine(
                  icon: Icons.storage_outlined,
                  text: l10n.storageLogicalUsage,
                  value:
                      '${summary.logical.uniqueObjectCount} · ${formatStorageBytes(summary.logical.uniqueContentBytes, languageCode)}',
                ),
                _SummaryLine(
                  icon: Icons.verified_user_outlined,
                  text: l10n.storageProtectedUsage,
                  value: l10n.storageObjectsCount(
                    summary.logical.protectedObjectCount,
                  ),
                ),
                _SummaryLine(
                  icon: Icons.cloud_download_outlined,
                  text: l10n.storageRefetchableUsage,
                  value: l10n.storageObjectsCount(
                    summary.logical.refetchableObjectCount,
                  ),
                ),
                _SummaryLine(
                  icon: Icons.perm_media_outlined,
                  text: l10n.storageMediaUsage,
                  value:
                      '${l10n.storageMediaCount(summary.logical.uniqueMediaCount)} · ${measurementText(summary.physical.media.payloadBytes, l10n, languageCode)}',
                ),
                if (summary.physical.totalBytes.bytes == null)
                  Text(
                    l10n.storageMediaMeasurementUnavailable,
                    style: HyfaeText.bodySmall,
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _SummaryLine extends StatelessWidget {
  const _SummaryLine({
    required this.icon,
    required this.text,
    required this.value,
  });
  final IconData icon;
  final String text;
  final String value;
  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: HyfaeTokens.space1),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Icon(icon, size: 18, color: HyfaeTokens.textSecondary),
          const SizedBox(width: HyfaeTokens.space2),
          Expanded(child: Text(text, style: HyfaeText.bodySmall)),
          const SizedBox(width: HyfaeTokens.space2),
          Flexible(
            child: Text(
              value,
              textAlign: TextAlign.end,
              style: HyfaeText.bodySmall,
            ),
          ),
        ],
      ),
    );
  }
}

class _LimitsButton extends StatelessWidget {
  const _LimitsButton({
    required this.title,
    required this.subtitle,
    required this.onTap,
  });
  final String title;
  final String subtitle;
  final VoidCallback onTap;
  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return ListTile(
      contentPadding: EdgeInsets.zero,
      leading: const Icon(Icons.tune, color: HyfaeTokens.accent),
      title: Text(title),
      subtitle: Text(subtitle),
      trailing: TextButton(
        onPressed: onTap,
        child: Text(l10n.storageEditLimits),
      ),
      onTap: onTap,
    );
  }
}

class AsyncValueSection<T> extends StatelessWidget {
  const AsyncValueSection({
    super.key,
    required this.value,
    required this.row,
    required this.emptyText,
    required this.onRetry,
  });
  final AsyncValue<List<T>> value;
  final Widget Function(T row) row;
  final String emptyText;
  final VoidCallback onRetry;
  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return value.when(
      loading: () => StorageLoading(label: l10n.storagePreviewLoading),
      error: (error, _) => StorageErrorPanel(
        message: l10n.storageActionFailed(error.toString()),
        onRetry: onRetry,
      ),
      data: (rows) {
        if (rows.isEmpty) return Text(emptyText, style: HyfaeText.bodySmall);
        return Column(children: <Widget>[for (final item in rows) row(item)]);
      },
    );
  }
}

String usageText(StorageUsage usage, AppLocalizations l10n) {
  return <String>[
    l10n.storageObjectsCount(usage.uniqueObjectCount),
    l10n.storageProtectedCount(usage.protectedObjectCount),
    l10n.storageMediaCount(usage.uniqueMediaCount),
    if (usage.mediaPhysicalBytes.bytes != null)
      measurementText(usage.mediaPhysicalBytes, l10n, l10n.localeName),
  ].join(' · ');
}

/// One person in the storage People section: named from the shared
/// profile cache (npub fallback), avatar, the usage line — and two
/// destinations: the tile opens this person's storage scope (as
/// before), the profile icon opens the person's profile, because a
/// person a reader is auditing storage for is a person they may need
/// to see.
class _StoragePersonRow extends ConsumerWidget {
  const _StoragePersonRow({required this.person});

  final PersonUsage person;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AuthorProfile profile =
        ref.watch(avatarAwareAuthorProvider(person.pubkey));
    final String name = profile.name?.trim().isNotEmpty == true
        ? profile.name!.trim()
        : npub.shortPubkey(person.pubkey);
    return ListTile(
      contentPadding: EdgeInsets.zero,
      leading: AvatarWidget(
        radius: 14,
        name: name,
        url: profile.avatarUrl,
        avatarSha256: profile.avatarSha256,
        avatarCid: profile.avatarCid,
        authorPubkey: person.pubkey,
      ),
      title: Text(name, overflow: TextOverflow.ellipsis),
      subtitle: Text(usageText(person.usage, l10n)),
      trailing: IconButton(
        icon: const Icon(Icons.person_outline, color: HyfaeTokens.accent),
        tooltip: l10n.storageOpenProfile,
        onPressed: () => Navigator.of(context).push(
          MaterialPageRoute<void>(
            settings: RouteSettings(name: 'profile-${person.pubkey}'),
            builder: (_) => ProfileScreen(authorPubkey: person.pubkey),
          ),
        ),
      ),
      onTap: () => Navigator.of(context).push(
        MaterialPageRoute<void>(
          settings: RouteSettings(
            name: 'storage-person-${person.pubkey}',
          ),
          builder: (_) => StorageScopeScreen.person(person.pubkey),
        ),
      ),
    );
  }
}
