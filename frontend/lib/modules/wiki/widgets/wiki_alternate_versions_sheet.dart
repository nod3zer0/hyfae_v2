import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/widgets/avatar_widget.dart';
import '../../../shared/widgets/wot_score_badge.dart';
import '../wiki_providers.dart';
import '../../../shared/models/wiki_version.dart';

/// What the caller should do with the [WikiVersion] the reader picked.
enum WikiVersionAction { use, fork, compare }

class WikiVersionSelection {
  const WikiVersionSelection(this.action, this.version);

  final WikiVersionAction action;
  final WikiVersion version;
}

class WikiAlternateVersionsSheet extends ConsumerWidget {
  const WikiAlternateVersionsSheet({super.key});

  static Future<WikiVersionSelection?> show(BuildContext context) {
    return showModalBottomSheet<WikiVersionSelection?>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (_) => WikiAlternateVersionsSheet(),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final versions = ref.watch(wikiVersionsProvider);
    final WikiVersionController versionController = ref.read(
      wikiVersionsProvider.notifier,
    );

    return Container(
      decoration: const BoxDecoration(
        color: HyfaeColors.bg,
        borderRadius: BorderRadius.vertical(top: Radius.circular(20)),
      ),
      padding: const EdgeInsets.all(20),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Text(
                l10n.wikiAlternateVersionsTitle,
                style: const TextStyle(
                  color: HyfaeColors.text,
                  fontSize: 18,
                  fontWeight: FontWeight.bold,
                ),
              ),
              const Spacer(),
              IconButton(
                onPressed: () => Navigator.of(context).pop(),
                icon: const Icon(Icons.close, color: HyfaeColors.textMuted),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Text(
            l10n.wikiAlternateVersionsIntro,
            style: const TextStyle(color: HyfaeColors.textDim, fontSize: 12),
          ),
          const SizedBox(height: 16),
          if (versions.isEmpty)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 20),
              child: Center(
                child: Text(
                  l10n.wikiNoAlternateVersions,
                  style: const TextStyle(color: HyfaeColors.textMuted),
                ),
              ),
            )
          else
            ListView.separated(
              shrinkWrap: true,
              physics: const NeverScrollableScrollPhysics(),
              itemCount: versions.length + (versionController.hasMore ? 1 : 0),
              separatorBuilder: (_, __) => const SizedBox(height: 12),
              itemBuilder: (context, index) {
                if (index == versions.length) {
                  return OutlinedButton(
                    onPressed: versionController.loadMore,
                    child: Text(l10n.wikiLoadMore),
                  );
                }
                final version = versions[index];
                return _VersionTile(
                  version: version,
                  onAction: (action) {
                    Navigator.of(
                      context,
                    ).pop(WikiVersionSelection(action, version));
                  },
                );
              },
            ),
          const SizedBox(height: 20),
        ],
      ),
    );
  }
}

class _VersionTile extends StatelessWidget {
  const _VersionTile({required this.version, required this.onAction});

  final WikiVersion version;
  final void Function(WikiVersionAction action) onAction;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Row(
        children: [
          // The derivation moves into the widget. Worth noting what it replaces:
          // `.substring(0, 1)` throws a RangeError on the empty string, so this
          // row crashed on an author whose kind-0 name was present but blank —
          // the failure every hand-rolled initial-killer in this file family
          // carried.
          AvatarWidget(
            url: version.authorAvatar,
            radius: 16,
            name: version.authorNickname,
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  version.authorNickname,
                  style: const TextStyle(
                    color: HyfaeColors.text,
                    fontSize: 14,
                    fontWeight: FontWeight.bold,
                  ),
                ),
                Text(
                  l10n.wikiLastUpdated(_formatDate(version.createdAt)),
                  style: const TextStyle(
                    color: HyfaeColors.textMuted,
                    fontSize: 10,
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(width: 8),
          WotScoreBadge(score: version.wotScore),
          PopupMenuButton<WikiVersionAction>(
            icon: const Icon(
              Icons.more_vert,
              color: HyfaeColors.textMuted,
              size: 20,
            ),
            onSelected: onAction,
            itemBuilder: (context) => [
              PopupMenuItem(
                value: WikiVersionAction.use,
                child: Text(l10n.wikiUseThisVersion),
              ),
              PopupMenuItem(
                value: WikiVersionAction.fork,
                child: Text(l10n.wikiForkFromHere),
              ),
              PopupMenuItem(
                value: WikiVersionAction.compare,
                child: Text(l10n.wikiCompareWithCurrent),
              ),
            ],
          ),
        ],
      ),
    );
  }

  String _formatDate(DateTime date) {
    return '${date.day}/${date.month}/${date.year}';
  }
}
