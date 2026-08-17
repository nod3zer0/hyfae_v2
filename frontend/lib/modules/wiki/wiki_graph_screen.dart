import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:graphview/GraphView.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/utils/wikilink_parser.dart';
import 'wiki_article_screen.dart';
import 'wiki_providers.dart';

/// A per-article local link graph: this article, everything that links here
/// (backlinks - forks/defers of this exact revision, plus other articles'
/// [[wikilink]] mentions), and everything this article links out to. Deliberately
/// scoped to one article's immediate neighborhood rather than the whole wiki's link
/// graph - Obsidian's "local graph" mode is explicitly the practically useful one once
/// a vault grows past a handful of notes, versus a global hairball nobody can read.
/// This is a different graph from [WikiRevisionScreen]'s DAG: that one shows every
/// *revision* of a single d-tag; this one shows *other articles* connected to it.
class WikiGraphScreen extends ConsumerWidget {
  const WikiGraphScreen({super.key, required this.articleId});

  final String articleId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final WikiArticleState article = ref.watch(wikiArticleProvider(articleId));
    final List<WikiLibraryEntry> backlinks = ref.watch(wikiBacklinksProvider(articleId));
    final List<WikilinkTarget> outbound =
        article.primary != null ? extractWikilinks(article.primary!.content) : const <WikilinkTarget>[];

    final Map<String, String> labelsById = <String, String>{
      articleId: article.primary?.title.isNotEmpty == true ? article.primary!.title : articleId,
      for (final WikiLibraryEntry b in backlinks) b.id: b.title,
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
    for (final WikiLibraryEntry b in backlinks) {
      graph.addEdge(
        Node.Id(b.id),
        Node.Id(articleId),
        paint: Paint()
          ..color = HyfaeColors.border
          ..strokeWidth = 1.5
          ..style = PaintingStyle.stroke,
      );
    }
    for (final WikilinkTarget o in outbound) {
      graph.addEdge(
        Node.Id(articleId),
        Node.Id(o.dTag),
        paint: Paint()
          ..color = HyfaeColors.textMuted
          ..strokeWidth = 1.5
          ..style = PaintingStyle.stroke,
      );
    }

    return Scaffold(
      appBar: AppBar(title: const Text('Local graph')),
      body: labelsById.length <= 1
          ? const Center(
              child: Text(
                'No links yet - use [[Article Title]] in the body to connect articles.',
                style: TextStyle(color: HyfaeColors.textMuted),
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
                  final bool isCenter = id == articleId;
                  return _GraphNode(
                    label: labelsById[id] ?? id,
                    isCenter: isCenter,
                    onTap: isCenter
                        ? null
                        : () => Navigator.of(context).push(
                              MaterialPageRoute<void>(
                                builder: (_) => WikiArticleScreen(articleId: id),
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
