import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import 'wiki_article_screen.dart';
import 'wiki_providers.dart';

/// "Linked from" panel: surfaces who forked this exact article, and which
/// other articles reference it via an Obsidian-style [[wikilink]] - in-place on the
/// article itself rather than only visible by opening the full revision DAG
/// (ui-ux-principles.md #6: "surface lineage in-place... so the connective tissue
/// between tiers is visible from wherever a user happens to be").
class WikiBacklinksPanel extends ConsumerWidget {
  const WikiBacklinksPanel({super.key, required this.article});

  final WikiArticleRef article;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<WikiBacklink> backlinks = ref.watch(wikiBacklinksProvider(article));
    if (backlinks.isEmpty) return const SizedBox.shrink();

    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            l10n.wikiLinkedFrom(backlinks.length),
            style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: backlinks
                .map(
                  (WikiBacklink link) => ActionChip(
                    label: Text(
                      link.title,
                      style: const TextStyle(fontSize: 11),
                    ),
                    backgroundColor: HyfaeColors.spore,
                    side: const BorderSide(color: HyfaeColors.border, width: 0.5),
                    onPressed: () => Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) => WikiArticleScreen(
                          article: WikiArticleRef(
                            authorPubkey: link.authorPubkey,
                            dTag: link.dTag,
                          ),
                        ),
                      ),
                    ),
                  ),
                )
                .toList(growable: false),
          ),
        ],
      ),
    );
  }
}
