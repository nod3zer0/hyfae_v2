import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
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
  const WikiAlternateVersionsSheet({super.key, required this.articleId});

  final String articleId;

  static Future<WikiVersionSelection?> show(BuildContext context, String articleId) {
    return showModalBottomSheet<WikiVersionSelection?>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (_) => WikiAlternateVersionsSheet(articleId: articleId),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final versions = ref.watch(wikiVersionsProvider);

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
              const Text(
                'Alternate Versions',
                style: TextStyle(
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
          const Text(
            'The network contains multiple subjective views of this article. '
            'Use a version to make it your primary, or fork it to write your own take.',
            style: TextStyle(color: HyfaeColors.textDim, fontSize: 12),
          ),
          const SizedBox(height: 16),
          if (versions.isEmpty)
            const Padding(
              padding: EdgeInsets.symmetric(vertical: 20),
              child: Center(
                child: Text('No alternate versions found', style: TextStyle(color: HyfaeColors.textMuted)),
              ),
            )
          else
            ListView.separated(
              shrinkWrap: true,
              physics: const NeverScrollableScrollPhysics(),
              itemCount: versions.length,
              separatorBuilder: (_, __) => const SizedBox(height: 12),
              itemBuilder: (context, index) {
                final version = versions[index];
                return _VersionTile(
                  version: version,
                  onAction: (action) {
                    Navigator.of(context).pop(WikiVersionSelection(action, version));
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
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Row(
        children: [
          AvatarWidget(
            url: version.authorAvatar,
            radius: 16,
            initials: version.authorNickname.substring(0, 1).toUpperCase(),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  version.authorNickname,
                  style: const TextStyle(color: HyfaeColors.text, fontSize: 14, fontWeight: FontWeight.bold),
                ),
                Text(
                  'Last updated: ${_formatDate(version.createdAt)}',
                  style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
                ),
              ],
            ),
          ),
          const SizedBox(width: 8),
          WotScoreBadge(score: version.wotScore),
          PopupMenuButton<WikiVersionAction>(
            icon: const Icon(Icons.more_vert, color: HyfaeColors.textMuted, size: 20),
            onSelected: onAction,
            itemBuilder: (context) => const [
              PopupMenuItem(
                value: WikiVersionAction.use,
                child: Text('Use this version'),
              ),
              PopupMenuItem(
                value: WikiVersionAction.fork,
                child: Text('Fork from here'),
              ),
              PopupMenuItem(
                value: WikiVersionAction.compare,
                child: Text('Compare with current'),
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
