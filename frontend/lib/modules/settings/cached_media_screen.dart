import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/l10n/locale_provider.dart';
import '../../shared/l10n/relative_time.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/providers/swarm_provider.dart';

/// Shows the actual file-level content this node currently has stored and
/// is serving to other peers over Bitswap — pinned (this device's own
/// uploads) and cached (fetched from someone else) — so it's possible to
/// see concretely what's being cached/provided instead of just aggregate
/// byte counters.
class CachedMediaScreen extends ConsumerWidget {
  const CachedMediaScreen({super.key});

  String _formatBytes(int bytes) {
    if (bytes < 1024) return '$bytes B';
    if (bytes < 1024 * 1024) return '${(bytes / 1024).toStringAsFixed(1)} KB';
    if (bytes < 1024 * 1024 * 1024) {
      return '${(bytes / (1024 * 1024)).toStringAsFixed(1)} MB';
    }
    return '${(bytes / (1024 * 1024 * 1024)).toStringAsFixed(2)} GB';
  }

  String _formatAge(int createdAtEpochSeconds, String languageCode) {
    if (createdAtEpochSeconds <= 0) return '';
    // The shared localized formatter rather than a private `2d ago`:
    // this is the third hand-rolled English relative-time formatter the
    // screenshot pass turned up (post cards, wiki teasers, here), and
    // each one rendered English ages on the Czech build.
    return formatRelative(
      DateTime.fromMillisecondsSinceEpoch(createdAtEpochSeconds * 1000),
      languageCode: languageCode,
    );
  }

  IconData _iconFor(String mimeType) {
    if (mimeType.startsWith('image/')) return Icons.image_outlined;
    if (mimeType.startsWith('video/')) return Icons.videocam_outlined;
    if (mimeType.startsWith('audio/')) return Icons.audiotrack_outlined;
    return Icons.insert_drive_file_outlined;
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final mediaAsync = ref.watch(swarmCachedMediaProvider);
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String ageLocale = ref.watch(effectiveLocaleProvider).languageCode;

    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.cachedMediaTitle),
        actions: [
          IconButton(
            icon: const Icon(Icons.refresh, size: 20),
            onPressed: () => ref.invalidate(swarmCachedMediaProvider),
          ),
        ],
      ),
      body: mediaAsync.when(
        data: (items) {
          if (items.isEmpty) {
            return Center(
              child: Padding(
                padding: const EdgeInsets.all(24),
                child: Text(
                  l10n.cachedMediaEmpty,
                  textAlign: TextAlign.center,
                  style: const TextStyle(
                    color: HyfaeColors.textMuted,
                    fontSize: 12,
                  ),
                ),
              ),
            );
          }

          final pinnedCount = items.where((m) => m.pinned).length;
          final totalBytes = items.fold<int>(0, (sum, m) => sum + m.sizeBytes);

          return ListView(
            padding: const EdgeInsets.all(16),
            children: [
              Container(
                padding: const EdgeInsets.all(12),
                decoration: BoxDecoration(
                  color: HyfaeColors.card,
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(color: HyfaeColors.border, width: 0.5),
                ),
                child: Row(
                  mainAxisAlignment: MainAxisAlignment.spaceAround,
                  children: [
                    _SummaryStat(
                      label: l10n.cachedMediaItems,
                      value: '${items.length}',
                    ),
                    _SummaryStat(
                      label: l10n.cachedMediaOwnUploads,
                      value: '$pinnedCount',
                    ),
                    _SummaryStat(
                      label: l10n.cachedMediaFromPeers,
                      value: '${items.length - pinnedCount}',
                    ),
                    _SummaryStat(
                      label: l10n.cachedMediaTotal,
                      value: _formatBytes(totalBytes),
                    ),
                  ],
                ),
              ),
              const SizedBox(height: 16),
              Container(
                decoration: BoxDecoration(
                  color: HyfaeColors.card,
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(color: HyfaeColors.border, width: 0.5),
                ),
                child: Column(
                  children: [
                    for (int i = 0; i < items.length; i++) ...[
                      if (i > 0) const Divider(height: 1),
                      _MediaRow(
                        item: items[i],
                        icon: _iconFor(items[i].mimeType),
                        formatBytes: _formatBytes,
                        formatAge: (int seconds) => _formatAge(
                          seconds,
                          ageLocale,
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            ],
          );
        },
        loading: () => const Center(
          child: CircularProgressIndicator(color: HyfaeColors.accent),
        ),
        error: (err, _) => Center(
          child: Text(
            l10n.swarmLoadError('$err'),
            style: const TextStyle(color: Colors.redAccent, fontSize: 12),
          ),
        ),
      ),
    );
  }
}

class _SummaryStat extends StatelessWidget {
  const _SummaryStat({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        Text(
          value,
          style: const TextStyle(
            color: HyfaeColors.text,
            fontSize: 15,
            fontWeight: FontWeight.bold,
          ),
        ),
        Text(
          label,
          style: const TextStyle(color: HyfaeColors.textDim, fontSize: 10),
        ),
      ],
    );
  }
}

class _MediaRow extends StatelessWidget {
  const _MediaRow({
    required this.item,
    required this.icon,
    required this.formatBytes,
    required this.formatAge,
  });

  final CachedMediaItem item;
  final IconData icon;
  final String Function(int) formatBytes;
  final String Function(int) formatAge;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final shaShort = item.sha256.length > 8
        ? item.sha256.substring(0, 8)
        : item.sha256;
    final authorShort = item.authorPub.length > 8
        ? item.authorPub.substring(0, 8)
        : item.authorPub;

    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      child: Row(
        children: [
          Icon(icon, color: HyfaeColors.accent, size: 20),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  shaShort,
                  style: const TextStyle(
                    color: HyfaeColors.text,
                    fontSize: 12,
                    fontFamily: 'monospace',
                  ),
                ),
                Text(
                  '${item.mimeType.isEmpty ? l10n.cachedMediaUnknownType : item.mimeType}  |  '
                  '${formatBytes(item.sizeBytes)}  |  ${l10n.cachedMediaFromAuthor(authorShort)}'
                  '${item.createdAt > 0 ? '  |  ${formatAge(item.createdAt)}' : ''}',
                  style: const TextStyle(
                    color: HyfaeColors.textMuted,
                    fontSize: 10,
                  ),
                ),
              ],
            ),
          ),
          _PinBadge(pinned: item.pinned),
        ],
      ),
    );
  }
}

class _PinBadge extends StatelessWidget {
  const _PinBadge({required this.pinned});

  final bool pinned;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final color = pinned ? HyfaeColors.accent : HyfaeColors.amber;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.15),
        borderRadius: BorderRadius.circular(4),
        border: Border.all(color: color.withValues(alpha: 0.4), width: 0.5),
      ),
      child: Text(
        pinned ? l10n.cachedMediaMineBadge : l10n.cachedMediaBadge,
        style: TextStyle(
          color: color,
          fontSize: 9,
          fontWeight: FontWeight.bold,
        ),
      ),
    );
  }
}
