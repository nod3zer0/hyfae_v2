import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:graphview/GraphView.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/backfill_status_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/network_ask_consent.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import '../../src/core/identity/identity_provider.dart';
import 'wiki_dag_style.dart';
import 'wiki_diff_screen.dart';
import 'wiki_edit_screen.dart';
import 'wiki_my_version_provider.dart';
import 'wiki_providers.dart';
import 'widgets/wiki_alternate_versions_sheet.dart' show WikiVersionAction;

/// The "multiverse" branch inspector — a visual DAG of every revision published under
/// one article, color-coded by WoT trust score and sized by net endorsements, with
/// high-disagreement revisions (debunks outweighing endorsements) ringed red — the
/// ADR 0026 visibility half of optimistic automerge: what merges without review is
/// always visible as flagged, diffable, forking-able. Explicit
/// fork tags become edges; a plain re-edit with no lineage tag is chained to
/// that same author's immediately preceding revision (edge kind "revision") so a
/// linear edit history doesn't render as disconnected, overlapping nodes. Nodes
/// referenced only via a fork tag but not yet fetched locally render as dashed
/// "ghost" nodes with a Fetch action (wantlist d-tag want). Tapping any real node opens
/// an action sheet: compare with any revision, adopt it as your
/// current view, or fork from it.
class WikiRevisionScreen extends ConsumerWidget {
  const WikiRevisionScreen({super.key, required this.article});

  final WikiArticleRef article;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final WikiDagState dag = ref.watch(wikiDagProvider(article));
    final WikiArticleState articleState = ref.watch(
      wikiArticleProvider(article),
    );
    // The resolutions overlay (fact-checks ticket 09, kind 8822): who
    // honors which revision. The reader's own row, when present, rings
    // their honored node so "my current" is visible in the graph.
    final String? selfPubkey =
        (ref.read(identityProvider).value?['pubkey']) as String?;

    final graph = Graph()..isTree = false;
    final builder = SugiyamaConfiguration()
      ..nodeSeparation = 24
      ..levelSeparation = 40
      ..orientation = SugiyamaConfiguration.ORIENTATION_TOP_BOTTOM;

    final Map<String, WikiDagNode> nodesById = {
      for (final n in dag.nodes) n.eventId: n,
    };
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
          ..color = e.kind == 'revision'
              ? HyfaeColors.textMuted
              : HyfaeColors.border
          ..strokeWidth = e.kind == 'defer' ? 1 : 1.5
          ..style = PaintingStyle.stroke,
      );
    }

    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.wikiRevisionsFor(dag.nodes.length, article.dTag)),
      ),
      body: dag.loading && dag.nodes.isEmpty
          ? const Center(
              child: CircularProgressIndicator(color: HyfaeColors.accent),
            )
          : dag.error != null
          ? Center(
              child: Text(
                l10n.wikiDagLoadFailed('${dag.error}'),
                style: const TextStyle(color: HyfaeColors.textMuted),
                textAlign: TextAlign.center,
              ),
            )
          : dag.nodes.isEmpty
          ? Center(
              child: Text(
                l10n.wikiNoRevisionsYetShort,
                style: const TextStyle(color: HyfaeColors.textMuted),
              ),
            )
          : Column(
              children: <Widget>[
                if (dag.hasMore)
                  Padding(
                    padding: const EdgeInsets.all(8),
                    child: OutlinedButton(
                      onPressed: dag.loadingMore
                          ? null
                          : () => ref
                                .read(wikiDagProvider(article).notifier)
                                .loadMore(),
                      child: Text(l10n.wikiLoadMore),
                    ),
                  ),
                Expanded(
                  child: InteractiveViewer(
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
                            article: article,
                            engine: ref.read(engineProvider),
                          );
                        }
                        return _RevisionNodeWidget(
                          node: data,
                          // The resolutions overlay (fact-checks ticket
                          // 09): how many viewers honor this revision,
                          // and whether this reader is one of them.
                          resolverCount: dag.resolversOf(data.eventId).length,
                          honoredBySelf:
                              selfPubkey != null &&
                              dag.resolutions.any(
                                (WikiDagResolution r) =>
                                    r.resolverPubkey == selfPubkey &&
                                    r.revisionId == data.eventId,
                              ),
                          onTap: () => _showNodeActions(
                            context,
                            ref,
                            article,
                            data,
                            articleState.selected,
                            dag.nodes,
                            dag.resolversOf(data.eventId),
                          ),
                        );
                      },
                    ),
                  ),
                ),
              ],
            ),
      // The visibility legend (ADR 0026): what the color-coding means,
      // visible on the screen that uses it.
      persistentFooterButtons: <Widget>[
        Text(
          l10n.wikiDagLegendTrust,
          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
        ),
        Text(
          l10n.wikiDagLegendSize,
          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
        ),
        Text(
          l10n.wikiDagLegendDebunked,
          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
        ),
        Text(
          l10n.wikiDagLegendResolutions,
          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
        ),
      ],
    );
  }
}

/// Opens a discoverable action menu for one DAG node — view diff against
/// any revision, adopt it as your current view (wiki.acceptVersion + the
/// local my-version pin), or fork from it — rather than relying on a
/// hidden long-press gesture for anything beyond the default tap. The
/// branch-comparison agreement (map decision Q5's "agreedment 70%")
/// rides the sheet header so it's visible before acting.
Future<void> _showNodeActions(
  BuildContext context,
  WidgetRef ref,
  WikiArticleRef article,
  WikiDagNode data,
  WikiRevision? selected,
  List<WikiDagNode> allNodes,
  List<WikiDagResolution> resolvers,
) async {
  // Captured before the awaits: the sheet rows and every post-await
  // snackbar below read the same frame's strings.
  final AppLocalizations l10n = AppLocalizations.of(context);
  final action = await showModalBottomSheet<WikiVersionAction>(
    context: context,
    isScrollControlled: true,
    backgroundColor: HyfaeColors.card,
    builder: (sheetContext) => SafeArea(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
            child: Align(
              alignment: Alignment.centerLeft,
              child: Text(
                '${data.authorNickname} · ${_agreementText(l10n, data)}',
                style: const TextStyle(color: HyfaeColors.text, fontSize: 13),
              ),
            ),
          ),
          // The resolutions overlay's detail half (fact-checks ticket
          // 09): the world-readable "who honors this revision" list,
          // short pubkeys, most recently resolved first.
          if (resolvers.isNotEmpty)
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
              child: Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  '${l10n.wikiDagHonoredBy(resolvers.length)}: '
                  '${resolvers.map((WikiDagResolution r) => r.resolverPubkey.length > 8 ? r.resolverPubkey.substring(0, 8) : r.resolverPubkey).join(', ')}',
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeColors.textMuted,
                  ),
                ),
              ),
            ),
          ListTile(
            leading: const Icon(
              Icons.compare_arrows,
              color: HyfaeColors.textDim,
            ),
            title: Text(
              l10n.wikiCompareWithAnyRevision,
              style: const TextStyle(color: HyfaeColors.text),
            ),
            onTap: () =>
                Navigator.of(sheetContext).pop(WikiVersionAction.compare),
          ),
          ListTile(
            leading: const Icon(
              Icons.check_circle_outline,
              color: HyfaeColors.textDim,
            ),
            title: Text(
              l10n.wikiUseThisVersion,
              style: const TextStyle(color: HyfaeColors.text),
            ),
            onTap: () => Navigator.of(sheetContext).pop(WikiVersionAction.use),
          ),
          ListTile(
            leading: const Icon(Icons.call_split, color: HyfaeColors.textDim),
            title: Text(
              l10n.wikiForkFromHere,
              style: const TextStyle(color: HyfaeColors.text),
            ),
            onTap: () => Navigator.of(sheetContext).pop(WikiVersionAction.fork),
          ),
        ],
      ),
    ),
  );
  if (action == null || !context.mounted) return;

  switch (action) {
    case WikiVersionAction.compare:
      // Pick which revision to diff against — "any revision", not just
      // the currently selected one (the sketch's per-revision diff view).
      // The current selection leads the picker list.
      final WikiRevision? toCompare = await _pickRevision(
        context,
        allNodes,
        selected,
        exclude: data.revision,
      );
      if (toCompare == null || !context.mounted) return;
      final String? resolved = await Navigator.of(context).push<String>(
        MaterialPageRoute<String>(
          builder: (_) => WikiDiffScreen(
            primaryLabel: toCompare.id == selected?.id
                ? l10n.wikiCurrentLabel(toCompare.authorNickname)
                : toCompare.authorNickname,
            primaryContent: toCompare.content,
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
            article: article,
            forkOfRevision: data.revision,
            initialTitle: data.title,
            initialContent: resolved,
          ),
        ),
      );
      return;
    case WikiVersionAction.use:
      // The per-reader explicit revision choice (score 5: choosing a version
      // is the strongest possible trust signal) — the interim behavior until
      // ticket 19 group B's WoT-weighted accept lands.
      try {
        await ref
            .read(wikiVersionsProvider.notifier)
            .acceptVersion(data.eventId, 5);
      } on Exception catch (e) {
        if (context.mounted) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(
              content: Text(l10n.wikiSwitchVersionFailed('$e')),
              backgroundColor: HyfaeColors.red,
            ),
          );
        }
        return;
      }
      // Pin the choice locally too (ADR 0026: the per-reader current
      // version is device-local state, never a network claim) so it
      // survives the provider's autoDispose and the app restart.
      await ref.read(wikiMyVersionProvider.notifier).pin(article, data.eventId);
      await ref
          .read(wikiArticleProvider(article).notifier)
          .selectRevision(data.eventId);
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.wikiNowShowingVersion(data.authorNickname)),
            duration: const Duration(seconds: 2),
          ),
        );
      }
      return;
    case WikiVersionAction.fork:
      Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => WikiEditScreen(
            article: article,
            forkOfRevision: data.revision,
            initialTitle: data.title,
            initialContent: data.content,
          ),
        ),
      );
      return;
  }
}

/// The sheet-header agreement line (map decision Q5): the share of
/// current endorse/debunk verdicts that are endorsements, with n —
/// "unrated" when nobody has verdicted, never a fabricated 0%.
String _agreementText(AppLocalizations l10n, WikiDagNode node) {
  final (double, int)? share = agreementShare(
    node.endorseCount,
    node.debunkCount,
  );
  if (share == null) return l10n.wikiUnrated;
  return l10n.wikiAgreement((share.$1 * 100).round(), share.$2);
}

/// A one-screen revision picker for the diff-against-any-revision flow:
/// current selection first, then the rest, newest first.
Future<WikiRevision?> _pickRevision(
  BuildContext context,
  List<WikiDagNode> allNodes,
  WikiRevision? selected, {
  WikiRevision? exclude,
}) {
  final AppLocalizations l10n = AppLocalizations.of(context);
  final List<WikiDagNode> ordered = <WikiDagNode>[...allNodes]
    ..sort(
      (WikiDagNode a, WikiDagNode b) =>
          b.revision.createdAt.compareTo(a.revision.createdAt),
    );
  if (selected != null) {
    ordered.removeWhere((WikiDagNode n) => n.eventId == selected.id);
    final WikiDagNode? selectedNode = allNodes
        .where((WikiDagNode n) => n.eventId == selected.id)
        .firstOrNull;
    if (selectedNode != null) ordered.insert(0, selectedNode);
  }
  ordered.removeWhere((WikiDagNode n) => n.revision == exclude);
  return showModalBottomSheet<WikiRevision>(
    context: context,
    isScrollControlled: true,
    backgroundColor: HyfaeColors.card,
    builder: (sheetContext) => SafeArea(
      child: ListView(
        shrinkWrap: true,
        padding: const EdgeInsets.symmetric(vertical: 8),
        children: <Widget>[
          for (final WikiDagNode n in ordered)
            ListTile(
              dense: true,
              title: Text(
                n.authorNickname,
                style: const TextStyle(color: HyfaeColors.text, fontSize: 13),
              ),
              subtitle: Text(
                _agreementText(l10n, n),
                style: const TextStyle(
                  color: HyfaeColors.textMuted,
                  fontSize: 10,
                ),
              ),
              trailing: n.eventId == selected?.id
                  ? Text(
                      l10n.wikiCurrentTrailing,
                      style: const TextStyle(
                        color: HyfaeColors.accent,
                        fontSize: 10,
                      ),
                    )
                  : null,
              onTap: () => Navigator.of(sheetContext).pop(n.revision),
            ),
        ],
      ),
    ),
  );
}

class _RevisionNodeWidget extends StatelessWidget {
  const _RevisionNodeWidget({
    required this.node,
    required this.onTap,
    this.resolverCount = 0,
    this.honoredBySelf = false,
  });

  final WikiDagNode node;
  final VoidCallback onTap;

  /// How many viewers' kind:8822 resolutions honor this revision (the
  /// resolutions overlay, fact-checks ticket 09).
  final int resolverCount;

  /// Whether this reader's own resolution honors this revision —
  /// their current, ringed in the graph.
  final bool honoredBySelf;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final double radius = radiusForEndorsements(
      node.endorseCount,
      node.debunkCount,
    );
    final Color color = colorForWotScore(node.wotScore);
    // The ADR 0026 visibility half: debunks currently outweighing
    // endorsements ring the node red regardless of author trust — a
    // trusted author's debunked revision is exactly what the reader most
    // needs to see flagged.
    final bool disputed = isHighDisagreement(
      node.endorseCount,
      node.debunkCount,
    );

    return GestureDetector(
      onTap: onTap,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Stack(
            children: <Widget>[
              Container(
                width: radius * 2,
                height: radius * 2,
                decoration: BoxDecoration(
                  shape: BoxShape.circle,
                  color: color.withValues(alpha: 0.18),
                  border: Border.all(
                    color: disputed ? HyfaeColors.red : color,
                    width: disputed ? 3 : 2,
                  ),
                ),
                child: Center(
                  child: Text(
                    node.authorNickname.isEmpty
                        ? '?'
                        : node.authorNickname.substring(0, 1).toUpperCase(),
                    style: TextStyle(color: color, fontWeight: FontWeight.bold),
                  ),
                ),
              ),
              // The reader's own resolution: an accent check pinned to
              // the honored node's corner, so "my current" is visible
              // without reading anyone's pubkey.
              if (honoredBySelf)
                Positioned(
                  right: -2,
                  top: -2,
                  child: Container(
                    padding: const EdgeInsets.all(2),
                    decoration: const BoxDecoration(
                      color: HyfaeColors.surface,
                      shape: BoxShape.circle,
                    ),
                    child: const Icon(
                      Icons.check_circle,
                      size: 12,
                      color: HyfaeColors.accent,
                    ),
                  ),
                ),
            ],
          ),
          const SizedBox(height: 4),
          SizedBox(
            width: 72,
            child: Text(
              node.authorNickname,
              textAlign: TextAlign.center,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: HyfaeText.caption.copyWith(color: HyfaeColors.textMuted),
            ),
          ),
          // The resolutions count (fact-checks ticket 09): how many
          // readers honor this revision — tap the node for who.
          if (resolverCount > 0)
            SizedBox(
              width: 72,
              child: Text(
                l10n.wikiDagHonoredByCount(resolverCount),
                textAlign: TextAlign.center,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(color: HyfaeColors.textDim, fontSize: 9),
              ),
            ),
        ],
      ),
    );
  }
}

class _GhostNodeWidget extends ConsumerWidget {
  const _GhostNodeWidget({
    required this.eventId,
    required this.article,
    required this.engine,
  });

  final String eventId;
  final WikiArticleRef article;
  final HyfaeEngine engine;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return GestureDetector(
      onTap: () async {
        if (!await confirmNetworkAsk(
              context,
              ref,
              action: NetworkAskAction.wiki,
            ) ||
            !context.mounted) {
          return;
        }
        // Kind 8818: a wiki revision is a custom non-replaceable kind
        // (ADR 0016), not the broadcaster's default 30818 — a want
        // for the base-article kind never matches a revision.
        final queryId = await WantlistBroadcaster(
          engine,
        ).dTag(article.dTag, kind: 8818);
        // Locally-launched: register it so the notification center's
        // "fetching" section sees it (see markStarted's doc for why).
        ref.read(backfillStatusProvider.notifier).markStarted(queryId);
      },
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Container(
            width: 32,
            height: 32,
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              color: Colors.transparent,
              border: Border.all(
                color: HyfaeColors.textMuted,
                width: 1,
                style: BorderStyle.solid,
              ),
            ),
            child: const Icon(
              Icons.download_outlined,
              size: 14,
              color: HyfaeColors.textMuted,
            ),
          ),
          const SizedBox(height: 4),
          SizedBox(
            width: 56,
            child: Text(
              AppLocalizations.of(context).wikiFetchGhostNode,
              textAlign: TextAlign.center,
              style: HyfaeText.caption.copyWith(color: HyfaeColors.textMuted),
            ),
          ),
        ],
      ),
    );
  }
}
