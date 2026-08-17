import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:graphview/GraphView.dart';

import '../../shared/engine_provider.dart';
import '../../shared/providers/backfill_status_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import 'wiki_dag_style.dart';
import 'wiki_diff_screen.dart';
import 'wiki_edit_screen.dart';
import 'wiki_providers.dart';
import 'widgets/wiki_alternate_versions_sheet.dart' show WikiVersionAction;

/// The "multiverse" branch inspector — a visual DAG of every revision published under
/// one d-tag, color-coded by WoT trust score and sized by net endorsements. Explicit
/// fork/defer tags become edges; a plain re-edit with no lineage tag is chained to
/// that same author's immediately preceding revision (edge kind "revision") so a
/// linear edit history doesn't render as disconnected, overlapping nodes. Nodes
/// referenced only via a fork/defer tag but not yet fetched locally render as dashed
/// "ghost" nodes with a Fetch action (wantlist d-tag want). Tapping any real node opens
/// an action sheet: compare with the current primary, adopt it as primary, or fork
/// from it.
class WikiRevisionScreen extends ConsumerWidget {
  const WikiRevisionScreen({super.key, required this.articleId});

  final String articleId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final WikiDagState dag = ref.watch(wikiDagProvider(articleId));
    final WikiArticleState article = ref.watch(wikiArticleProvider(articleId));

    final graph = Graph()..isTree = false;
    final builder = SugiyamaConfiguration()
      ..nodeSeparation = 24
      ..levelSeparation = 40
      ..orientation = SugiyamaConfiguration.ORIENTATION_TOP_BOTTOM;

    final Map<String, WikiDagNode> nodesById = {for (final n in dag.nodes) n.eventId: n};
    for (final n in dag.nodes) {
      graph.addNode(Node.Id(n.eventId));
    }
    for (final ghostId in dag.ghostEventIds) {
      graph.addNode(Node.Id(ghostId));
    }
    for (final e in dag.edges) {
      graph.addEdge(
        Node.Id(e.from),
        Node.Id(e.to),
        paint: Paint()
          ..color = e.kind == 'revision' ? HyfaeColors.textMuted : HyfaeColors.border
          ..strokeWidth = e.kind == 'defer' ? 1 : 1.5
          ..style = PaintingStyle.stroke,
      );
    }

    return Scaffold(
      appBar: AppBar(
        title: Text('${dag.nodes.length} revision${dag.nodes.length == 1 ? '' : 's'} for $articleId'),
      ),
      body: dag.loading && dag.nodes.isEmpty
          ? const Center(child: CircularProgressIndicator(color: HyfaeColors.accent))
          : dag.nodes.isEmpty
              ? const Center(
                  child: Text('No revisions yet.', style: TextStyle(color: HyfaeColors.textMuted)),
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
                      final String eventId = node.key!.value as String;
                      final WikiDagNode? data = nodesById[eventId];
                      if (data == null) {
                        return _GhostNodeWidget(
                          eventId: eventId,
                          articleId: articleId,
                          engine: ref.read(engineProvider),
                        );
                      }
                      return _RevisionNodeWidget(
                        node: data,
                        onTap: () => _showNodeActions(context, ref, articleId, data, article.primary),
                      );
                    },
                  ),
                ),
    );
  }
}

/// Opens a discoverable action menu for one DAG node — view diff vs the current
/// primary, adopt it as primary (accept_wiki_version), or fork from it — rather than
/// relying on a hidden long-press gesture for anything beyond the default tap.
Future<void> _showNodeActions(
  BuildContext context,
  WidgetRef ref,
  String articleId,
  WikiDagNode data,
  WikiArticlePrimary? primary,
) async {
  final action = await showModalBottomSheet<WikiVersionAction>(
    context: context,
    backgroundColor: HyfaeColors.card,
    builder: (sheetContext) => SafeArea(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          ListTile(
            leading: const Icon(Icons.compare_arrows, color: HyfaeColors.textDim),
            title: const Text('Compare with current', style: TextStyle(color: HyfaeColors.text)),
            onTap: () => Navigator.of(sheetContext).pop(WikiVersionAction.compare),
          ),
          ListTile(
            leading: const Icon(Icons.check_circle_outline, color: HyfaeColors.textDim),
            title: const Text('Use this version', style: TextStyle(color: HyfaeColors.text)),
            onTap: () => Navigator.of(sheetContext).pop(WikiVersionAction.use),
          ),
          ListTile(
            leading: const Icon(Icons.call_split, color: HyfaeColors.textDim),
            title: const Text('Fork from here', style: TextStyle(color: HyfaeColors.text)),
            onTap: () => Navigator.of(sheetContext).pop(WikiVersionAction.fork),
          ),
        ],
      ),
    ),
  );
  if (action == null || !context.mounted) return;

  switch (action) {
    case WikiVersionAction.compare:
      final String? resolved = await Navigator.of(context).push<String>(
        MaterialPageRoute<String>(
          builder: (_) => WikiDiffScreen(
            primaryLabel: primary?.eventId == data.eventId
                ? '${data.authorNickname} (current)'
                : 'your current version',
            primaryContent: primary?.content ?? '',
            alternateLabel: data.authorNickname,
            alternateContent: data.content,
          ),
        ),
      );
      // A resolution was picked - offer to continue as a fork seeded from it, rather
      // than discarding whatever the reader cherry-picked.
      if (resolved == null || !context.mounted) return;
      Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => WikiEditScreen(
            articleId: articleId,
            forkOfEventId: data.eventId,
            forkOfAuthorPub: data.authorPub,
            initialTitle: data.title,
            initialContent: resolved,
          ),
        ),
      );
      return;
    case WikiVersionAction.use:
      try {
        await ref.read(wikiVersionsProvider.notifier).acceptVersion(data.authorPub, articleId, 5);
      } catch (e) {
        if (context.mounted) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(content: Text('Failed to switch version: $e'), backgroundColor: HyfaeColors.red),
          );
        }
        return;
      }
      await ref.read(wikiArticleProvider(articleId).notifier).refresh();
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text('Now showing ${data.authorNickname}\'s version'),
            duration: const Duration(seconds: 2),
          ),
        );
      }
      return;
    case WikiVersionAction.fork:
      Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => WikiEditScreen(
            articleId: articleId,
            forkOfEventId: data.eventId,
            forkOfAuthorPub: data.authorPub,
            initialTitle: data.title,
            initialContent: data.content,
          ),
        ),
      );
      return;
  }
}

class _RevisionNodeWidget extends StatelessWidget {
  const _RevisionNodeWidget({required this.node, required this.onTap});

  final WikiDagNode node;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final double radius = radiusForEndorsements(node.endorseCount, node.debunkCount);
    final Color color = colorForWotScore(node.wotScore);

    return GestureDetector(
      onTap: onTap,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Container(
            width: radius * 2,
            height: radius * 2,
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              color: color.withValues(alpha: 0.18),
              border: Border.all(color: color, width: 2),
            ),
            child: Center(
              child: Text(
                node.authorNickname.isEmpty ? '?' : node.authorNickname.substring(0, 1).toUpperCase(),
                style: TextStyle(color: color, fontWeight: FontWeight.bold),
              ),
            ),
          ),
          const SizedBox(height: 4),
          SizedBox(
            width: 72,
            child: Text(
              node.authorNickname,
              textAlign: TextAlign.center,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
            ),
          ),
        ],
      ),
    );
  }
}

class _GhostNodeWidget extends StatelessWidget {
  const _GhostNodeWidget({required this.eventId, required this.articleId, required this.engine});

  final String eventId;
  final String articleId;
  final HyfaeEngine engine;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: () => WantlistBroadcaster(engine).dTag(articleId),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Container(
            width: 32,
            height: 32,
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              color: Colors.transparent,
              border: Border.all(color: HyfaeColors.textMuted, width: 1, style: BorderStyle.solid),
            ),
            child: const Icon(Icons.download_outlined, size: 14, color: HyfaeColors.textMuted),
          ),
          const SizedBox(height: 4),
          const SizedBox(
            width: 56,
            child: Text(
              'Fetch',
              textAlign: TextAlign.center,
              style: TextStyle(color: HyfaeColors.textMuted, fontSize: 9),
            ),
          ),
        ],
      ),
    );
  }
}
