import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:graphview/GraphView.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/wikilink_parser.dart';
import 'wiki_article_screen.dart';
import 'wiki_providers.dart';

/// A per-article local link graph: this article, everything that links here
/// (backlinks - forks of this article's revisions, plus other articles'
/// [[wikilink]] mentions), and everything this article links out to. Deliberately
/// scoped to one article's immediate neighborhood rather than the whole wiki's link
/// graph - Obsidian's "local graph" mode is explicitly the practically useful one once
/// a vault grows past a handful of notes, versus a global hairball nobody can read.
/// This is a different graph from [WikiRevisionScreen]'s DAG: that one shows every
/// *revision* of one article; this one shows *other articles* connected to it.
class WikiGraphScreen extends ConsumerWidget {
  const WikiGraphScreen({super.key, required this.article});

  final WikiArticleRef article;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final WikiArticleState articleState = ref.watch(wikiArticleProvider(article));
    final List<WikiBacklink> backlinks = ref.watch(wikiBacklinksProvider(article));
    final String selectedTitle = articleState.selected?.title ?? '';
    final List<WikilinkTarget> outbound = articleState.selected != null
        ? extractWikilinks(articleState.selected!.content)
        : const <WikilinkTarget>[];

    // Node keys: the center article, every backlink (an article identity
    // pair), and every outbound wikilink (a d-tag only — see below).
    final Map<String, String> labelsById = <String, String>{
      article.dTag: selectedTitle.isNotEmpty ? selectedTitle : article.dTag,
      for (final WikiBacklink b in backlinks) b.dTag: b.title,
      for (final WikilinkTarget o in outbound) o.dTag: o.label,
    };

    final Graph graph = Graph()..isTree = false;
    final SugiyamaConfiguration builder = SugiyamaConfiguration()
      ..nodeSeparation = 32
      ..levelSeparation = 60
      ..orientation = SugiyamaConfiguration.ORIENTATION_LEFT_RIGHT;

    for (final String id in labelsById.keys) {
      graph.addNode(Node.Id(id));
    }
    for (final WikiBacklink b in backlinks) {
      graph.addEdge(
        Node.Id(b.dTag),
        Node.Id(article.dTag),
        paint: Paint()
          ..color = HyfaeColors.border
          ..strokeWidth = 1.5
          ..style = PaintingStyle.stroke,
      );
    }
    for (final WikilinkTarget o in outbound) {
      graph.addEdge(
        Node.Id(article.dTag),
        Node.Id(o.dTag),
        paint: Paint()
          ..color = HyfaeColors.textMuted
          ..strokeWidth = 1.5
          ..style = PaintingStyle.stroke,
      );
    }

    return Scaffold(
      appBar: AppBar(title: Text(l10n.wikiLocalGraphTitle)),
      body: labelsById.length <= 1
          ? Center(
              child: Text(
                l10n.wikiGraphNoLinksYet,
                style: const TextStyle(color: HyfaeColors.textMuted),
                textAlign: TextAlign.center,
              ),
            )
          : InteractiveViewer(
              constrained: false,
              boundaryMargin: const EdgeInsets.all(80),
              minScale: 0.3,
              maxScale: 2.5,
              child: GraphView(
                graph: graph,
                algorithm: SugiyamaAlgorithm(builder),
                paint: Paint()
                  ..color = HyfaeColors.border
                  ..strokeWidth = 1
                  ..style = PaintingStyle.stroke,
                builder: (Node node) {
                  final String id = node.key!.value as String;
                  final bool isCenter = id == article.dTag;
                  return _GraphNode(
                    label: labelsById[id] ?? id,
                    isCenter: isCenter,
                    onTap: isCenter
                        ? null
                        // A wikilink names only a d-tag (no author), so
                        // open the d-tag search screen rather than guessing
                        // whose article the link meant.
                        : () => Navigator.of(context).push(
                              MaterialPageRoute<void>(
                                builder: (_) => WikiDTagSearchScreen(dTag: id),
                              ),
                            ),
                  );
                },
              ),
            ),
    );
  }
}

class _GraphNode extends StatelessWidget {
  const _GraphNode({required this.label, required this.isCenter, this.onTap});

  final String label;
  final bool isCenter;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final Color color = isCenter ? HyfaeColors.accent : HyfaeColors.textDim;
    return GestureDetector(
      onTap: onTap,
      child: Container(
        constraints: const BoxConstraints(maxWidth: 120),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
        decoration: BoxDecoration(
          color: isCenter ? HyfaeColors.accentGlow : HyfaeColors.card,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: color, width: isCenter ? 1.5 : 0.5),
        ),
        child: Text(
          label,
          textAlign: TextAlign.center,
          maxLines: 2,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(
            color: isCenter ? HyfaeColors.accent : HyfaeColors.text,
            fontSize: 11,
            fontWeight: isCenter ? FontWeight.bold : FontWeight.normal,
          ),
        ),
      ),
    );
  }
}
