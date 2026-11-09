import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/l10n/locale_provider.dart';
import '../../shared/l10n/relative_time.dart';
import '../../shared/models/storage_models.dart';
import '../../shared/providers/retention_provider.dart';
import '../../shared/providers/storage_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import 'storage_actions.dart';
import 'storage_subscriptions.dart';

/// Complete media.stats and storage.media facts, with targeted local actions.
class CachedMediaScreen extends ConsumerStatefulWidget {
  const CachedMediaScreen({super.key});

  @override
  ConsumerState<CachedMediaScreen> createState() => _CachedMediaScreenState();
}

class _CachedMediaScreenState extends ConsumerState<CachedMediaScreen> {
  PurgeResult? _result;

  Future<void> _delete(StoredMediaItem item) async {
    final result = await showStoragePurgeDialog(
      context,
      request: PurgeRequest(
        scope: 'media-item',
        cid: item.cid,
        sha256: item.sha256,
      ),
      allowSharedMedia: true,
      allowPinnedMedia: item.pinned,
    );
    if (result != null && mounted) setState(() => _result = result);
  }

  Future<void> _pin(StoredMediaItem item, bool pinned) async {
    final l10n = AppLocalizations.of(context);
    try {
      await ref.read(storageServiceProvider).setMediaPinned(item, pinned);
      if (mounted) {
        invalidateStorage(ref);
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(l10n.storagePinChanged)));
      }
    } catch (error) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: CopyableErrorText(l10n.storageActionFailed(error.toString()))),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final languageCode = ref.watch(effectiveLocaleProvider).languageCode;
    final media = ref.watch(storageMediaProvider);
    final stats = ref.watch(mediaStatsProvider);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.cachedMediaTitle),
        actions: <Widget>[
          IconButton(
            tooltip: l10n.storageMediaCacheSettings,
            icon: const Icon(Icons.tune),
            onPressed: () async {
              await showRetentionLimitsDialog(
                context,
                defaultKind: RetentionDefaultKind.global,
                current: ref.read(retentionProvider).value?.global,
                title: l10n.storageMediaCacheSettings,
                onManageSubscriptions: () => showStorageSubscriptions(context),
              );
              invalidateStorage(ref);
            },
          ),
          IconButton(
            tooltip: l10n.storageRefreshTooltip,
            onPressed: () => invalidateStorage(ref),
            icon: const Icon(Icons.refresh),
          ),
        ],
      ),
      body: RefreshIndicator(
        onRefresh: () async {
          invalidateStorage(ref);
          await ref.read(storageMediaProvider.future);
        },
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          children: <Widget>[
            stats.when(
              loading: () => StorageLoading(label: l10n.storagePreviewLoading),
              error: (error, _) => StorageErrorPanel(
                message: l10n.storageActionFailed(error.toString()),
                onRetry: () => ref.invalidate(mediaStatsProvider),
              ),
              data: (value) => _Stats(stats: value, languageCode: languageCode),
            ),
            const SizedBox(height: HyfaeTokens.space3),
            Text(l10n.storagePinProvenance, style: HyfaeText.bodySmall),
            if (_result != null) ...<Widget>[
              const SizedBox(height: HyfaeTokens.space3),
              PurgeResultPanel(result: _result!),
            ],
            const SizedBox(height: HyfaeTokens.space3),
            media.when(
              loading: () => StorageLoading(label: l10n.storagePreviewLoading),
              error: (error, _) => StorageErrorPanel(
                message: l10n.storageActionFailed(error.toString()),
                onRetry: () => ref.invalidate(storageMediaProvider),
              ),
              data: (page) {
                if (page.items.isEmpty) {
                  return Padding(
                    padding: const EdgeInsets.all(HyfaeTokens.space5),
                    child: Text(
                      l10n.cachedMediaEmpty,
                      textAlign: TextAlign.center,
                      style: HyfaeText.body,
                    ),
                  );
                }
                return Column(
                  children: <Widget>[
                    for (final item in page.items)
                      _StoredMediaCard(
                        item: item,
                        languageCode: languageCode,
                        onDelete: () => _delete(item),
                        onPin: () => _pin(item, !item.pinned),
                      ),
                  ],
                );
              },
            ),
          ],
        ),
      ),
    );
  }
}

class _Stats extends StatelessWidget {
  const _Stats({required this.stats, required this.languageCode});
  final MediaStats stats;
  final String languageCode;
  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final time = stats.latestLastAccessUnix > 0
        ? formatRelative(
            DateTime.fromMillisecondsSinceEpoch(
              stats.latestLastAccessUnix * 1000,
            ),
            languageCode: languageCode,
          )
        : l10n.storageNeverAccessed;
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(l10n.storageActualPayloadUsage, style: HyfaeText.label),
            const SizedBox(height: HyfaeTokens.space1),
            Text(
              measurementText(stats.physical.payloadBytes, l10n, languageCode),
              style: HyfaeText.title,
            ),
            const SizedBox(height: HyfaeTokens.space3),
            _StatLine(l10n.storageUniqueLogicalMedia, '${stats.totalCount}'),
            _StatLine(
              l10n.storagePinnedCount,
              '${stats.pinnedCount} · ${formatStorageBytes(stats.pinnedBytes, languageCode)}',
            ),
            _StatLine(l10n.storageUnpinnedCount, '${stats.cacheCount}'),
            _StatLine(
              l10n.storageActualPayloadUsage,
              measurementText(stats.physical.payloadBytes, l10n, languageCode),
            ),
            _StatLine(l10n.storageLastAccessed, time),
            Text(
              l10n.storageLogicalBytes(
                formatStorageBytes(stats.totalBytes, languageCode),
              ),
              style: HyfaeText.bodySmall,
            ),
          ],
        ),
      ),
    );
  }
}

class _StatLine extends StatelessWidget {
  const _StatLine(this.label, this.value);
  final String label;
  final String value;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(vertical: HyfaeTokens.space1),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Expanded(child: Text(label, style: HyfaeText.bodySmall)),
        const SizedBox(width: HyfaeTokens.space3),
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

class _StoredMediaCard extends StatelessWidget {
  const _StoredMediaCard({
    required this.item,
    required this.languageCode,
    required this.onDelete,
    required this.onPin,
  });
  final StoredMediaItem item;
  final String languageCode;
  final VoidCallback onDelete;
  final VoidCallback onPin;
  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final identity = item.sha256.isNotEmpty ? item.sha256 : item.cid;
    final short = identity.length > 16
        ? '${identity.substring(0, 12)}…${identity.substring(identity.length - 6)}'
        : identity;
    final accessed = item.lastAccessUnix > 0
        ? formatRelative(
            DateTime.fromMillisecondsSinceEpoch(item.lastAccessUnix * 1000),
            languageCode: languageCode,
          )
        : l10n.storageNeverAccessed;
    return Card(
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space3),
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                const Icon(
                  Icons.insert_drive_file_outlined,
                  color: HyfaeTokens.accent,
                ),
                const SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(short, style: HyfaeText.body),
                      Text(
                        '${measurementText(item.actualBytes, l10n, languageCode)} · ${l10n.storageLastAccessed}: $accessed',
                        style: HyfaeText.bodySmall,
                      ),
                    ],
                  ),
                ),
                PopupMenuButton<String>(
                  tooltip: l10n.storageExactTagControl,
                  onSelected: (value) =>
                      value == 'delete' ? onDelete() : onPin(),
                  itemBuilder: (_) => <PopupMenuEntry<String>>[
                    PopupMenuItem<String>(
                      value: 'pin',
                      child: Text(
                        item.pinned
                            ? l10n.storageUnpinAction
                            : l10n.storagePinAction,
                      ),
                    ),
                    PopupMenuItem<String>(
                      value: 'delete',
                      child: Text(
                        l10n.storageDeleteMediaItem,
                        style: const TextStyle(color: HyfaeTokens.red),
                      ),
                    ),
                  ],
                ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space2),
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Icon(
                  item.pinned ? Icons.push_pin : Icons.push_pin_outlined,
                  size: 16,
                  color: item.pinned
                      ? HyfaeTokens.accent
                      : HyfaeTokens.textSecondary,
                ),
                const SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Text(
                    item.pinned ? l10n.storagePinned : l10n.storageUnpinned,
                    style: HyfaeText.bodySmall,
                  ),
                ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space2),
            Text(l10n.storageAttachmentAttributions, style: HyfaeText.label),
            if (item.attributions.isEmpty)
              Text(l10n.storageNoAttributions, style: HyfaeText.bodySmall)
            else
              for (final attribution in item.attributions)
                Text(
                  <String>[
                    if (attribution.author.isNotEmpty) attribution.author,
                    ...attribution.exactTags.map((tag) => '#$tag'),
                  ].join(' · '),
                  style: HyfaeText.bodySmall,
                ),
          ],
        ),
      ),
    );
  }
}
