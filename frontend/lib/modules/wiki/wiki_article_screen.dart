import 'package:flutter/material.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/utils/wikilink_parser.dart';
import '../../shared/widgets/add_context_sheet.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/wot_score_badge.dart';
import 'wiki_backlinks_panel.dart';
import 'wiki_diff_screen.dart';
import 'widgets/wiki_alternate_versions_sheet.dart';
import 'wiki_edit_screen.dart';
import 'wiki_graph_screen.dart';
import 'wiki_merge_requests_screen.dart';
import 'wiki_providers.dart';
import 'wiki_revision_screen.dart';

class WikiArticleScreen extends ConsumerWidget {
  const WikiArticleScreen({super.key, required this.articleId});

  final String articleId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final WikiArticleState articleState = ref.watch(wikiArticleProvider(articleId));
    final WikiArticlePrimary? primary = articleState.primary;
    final double wot = primary?.wotScore ?? 2.5;
    final Color barColor = wot >= 4
        ? HyfaeColors.accent
        : wot >= 3
            ? HyfaeColors.amber
            : HyfaeColors.red;

    return Scaffold(
      appBar: AppBar(
        title: const Text('article'),
        actions: <Widget>[
          IconButton(
            tooltip: 'Local graph',
            onPressed: () {
              Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => WikiGraphScreen(articleId: articleId),
                ),
              );
            },
            icon: const Icon(Icons.hub_outlined),
          ),
          IconButton(
            tooltip: 'Revision history',
            onPressed: () {
              Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => WikiRevisionScreen(articleId: articleId),
                ),
              );
            },
            icon: const Icon(Icons.history),
          ),
          IconButton(
            tooltip: 'Save to library',
            onPressed: () async {
              await ref.read(wikiLibraryProvider.notifier).save(articleId);
              if (!context.mounted) return;
              ScaffoldMessenger.of(context).showSnackBar(
                const SnackBar(content: Text('Saved to your library'), duration: Duration(seconds: 2)),
              );
            },
            icon: const Icon(Icons.bookmark_add_outlined),
          ),
          IconButton(
            tooltip: 'Merge requests',
            onPressed: () {
              Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => WikiMergeRequestsScreen(articleId: articleId),
                ),
              );
            },
            icon: const Icon(Icons.call_merge),
          ),
          IconButton(
            tooltip: 'Edit article',
            onPressed: () {
              Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => WikiEditScreen(
                    articleId: articleId,
                    initialTitle: primary?.title,
                    initialContent: primary?.content,
                  ),
                ),
              );
            },
            icon: const Icon(Icons.edit_outlined),
          ),
        ],
      ),
      body: articleState.loading && primary == null
          ? const Center(child: CircularProgressIndicator(color: HyfaeColors.accent))
          : SingleChildScrollView(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  // Accuracy bar
                  Container(
                    padding: const EdgeInsets.all(10),
                    decoration: BoxDecoration(
                      color: HyfaeColors.card,
                      borderRadius: BorderRadius.circular(10),
                      border: Border.all(color: HyfaeColors.border, width: 0.5),
                    ),
                    child: Column(
                      children: <Widget>[
                        Row(
                          children: <Widget>[
                            const Text(
                              'network accuracy',
                              style: TextStyle(
                                color: HyfaeColors.textMuted,
                                fontSize: 10,
                              ),
                            ),
                            const Spacer(),
                            Text(
                              '${wot.toStringAsFixed(1)} / 5',
                              style: TextStyle(color: barColor, fontSize: 10),
                            ),
                            const SizedBox(width: 8),
                            GestureDetector(
                              onTap: () => AddContextSheet.show(
                                context,
                                targetId: articleId,
                                targetNickname: 'Wiki',
                                targetContent:
                                    'Article $articleId — ${primary?.title ?? "Overview"}',
                              ),
                              child: Container(
                                padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                                decoration: BoxDecoration(
                                  color: HyfaeColors.spore,
                                  borderRadius: BorderRadius.circular(4),
                                  border: Border.all(color: HyfaeColors.border, width: 0.5),
                                ),
                                child: Row(
                                  children: const [
                                    Icon(Icons.add_comment_outlined, size: 10, color: HyfaeColors.textDim),
                                    SizedBox(width: 4),
                                    Text(
                                      'Add Context',
                                      style: TextStyle(color: HyfaeColors.textDim, fontSize: 9),
                                    ),
                                  ],
                                ),
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 4),
                        ClipRRect(
                          borderRadius: BorderRadius.circular(2),
                          child: SizedBox(
                            height: 4,
                            child: LinearProgressIndicator(
                              value: wot / 5,
                              backgroundColor: HyfaeColors.spore,
                              color: barColor,
                              minHeight: 4,
                            ),
                          ),
                        ),
                        const SizedBox(height: 8),
                        Row(
                          mainAxisAlignment: MainAxisAlignment.spaceBetween,
                          children: <Widget>[
                            GestureDetector(
                              onTap: () async {
                                await ref
                                    .read(wikiVersionsProvider.notifier)
                                    .fetchVersions(articleId);
                                if (!context.mounted) return;
                                final selection =
                                    await WikiAlternateVersionsSheet.show(context, articleId);
                                if (selection == null || !context.mounted) return;
                                await _handleVersionSelection(context, ref, selection, primary);
                              },
                              child: Container(
                                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                                decoration: BoxDecoration(
                                  color: HyfaeColors.accentGlow,
                                  borderRadius: BorderRadius.circular(6),
                                  border: Border.all(color: HyfaeColors.accentDim, width: 0.5),
                                ),
                                child: Row(
                                  children: const [
                                    Icon(Icons.visibility_outlined, size: 12, color: HyfaeColors.accent),
                                    SizedBox(width: 4),
                                    Text(
                                      'Subjective view',
                                      style: TextStyle(
                                        color: HyfaeColors.accent,
                                        fontSize: 10,
                                        fontWeight: FontWeight.bold,
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                            ),
                            WotScoreBadge(score: wot),
                          ],
                        ),
                      ],
                    ),
                  ),
                  const SizedBox(height: 16),
                  Text(
                    primary?.title.isNotEmpty == true ? primary!.title : 'Article $articleId',
                    style: const TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 16,
                      fontWeight: FontWeight.w500,
                    ),
                  ),
                  const SizedBox(height: 8),
                  if (primary != null)
                    Row(
                      children: <Widget>[
                        AvatarWidget(radius: 10, initials: _initialFor(primary.authorPub)),
                        const SizedBox(width: 6),
                        Text(
                          primary.authorPub,
                          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
                          overflow: TextOverflow.ellipsis,
                        ),
                        const SizedBox(width: 8),
                        Text(
                          '${articleState.authorCount} author'
                          '${articleState.authorCount == 1 ? '' : 's'}, '
                          '${articleState.revisionCount} revision'
                          '${articleState.revisionCount == 1 ? '' : 's'}',
                          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
                        ),
                      ],
                    ),
                  const SizedBox(height: 16),
                  if (primary == null)
                    const Padding(
                      padding: EdgeInsets.symmetric(vertical: 20),
                      child: Center(
                        child: Text(
                          'No revisions yet. Be the first to write this article.',
                          style: TextStyle(color: HyfaeColors.textMuted),
                        ),
                      ),
                    )
                  else
                    MarkdownBody(
                      data: preprocessWikilinks(primary.content),
                      styleSheet: MarkdownStyleSheet(
                        p: const TextStyle(color: HyfaeColors.textDim, fontSize: 13, height: 1.6),
                        h1: const TextStyle(color: HyfaeColors.text, fontSize: 20, fontWeight: FontWeight.bold),
                        h2: const TextStyle(color: HyfaeColors.text, fontSize: 17, fontWeight: FontWeight.bold),
                        h3: const TextStyle(color: HyfaeColors.text, fontSize: 15, fontWeight: FontWeight.bold),
                        a: const TextStyle(color: HyfaeColors.accent, decoration: TextDecoration.underline),
                      ),
                      onTapLink: (String text, String? href, String title) {
                        final String? linkedId = wikiLinkArticleId(href);
                        if (linkedId == null || linkedId.isEmpty) return;
                        Navigator.of(context).push(
                          MaterialPageRoute<void>(
                            builder: (_) => WikiArticleScreen(articleId: linkedId),
                          ),
                        );
                      },
                    ),
                  if (primary != null) ...<Widget>[
                    const SizedBox(height: 16),
                    WikiBacklinksPanel(articleId: articleId),
                  ],
                ],
              ),
            ),
    );
  }

  String _initialFor(String pubkey) => pubkey.isEmpty ? '?' : pubkey.substring(0, 1).toUpperCase();

  Future<void> _handleVersionSelection(
    BuildContext context,
    WidgetRef ref,
    WikiVersionSelection selection,
    WikiArticlePrimary? primary,
  ) async {
    final version = selection.version;
    switch (selection.action) {
      case WikiVersionAction.use:
        // Score 5 (maximum): explicitly choosing a specific version is itself the
        // strongest possible trust signal —
        // no need for a second "how much do you trust this" prompt on top of it.
        try {
          await ref.read(wikiVersionsProvider.notifier).acceptVersion(version.authorPub, articleId, 5);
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
              content: Text('Now showing ${version.authorNickname}\'s version'),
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
              forkOfEventId: version.eventId,
              forkOfAuthorPub: version.authorPub,
              initialTitle: version.title,
              initialContent: version.content,
            ),
          ),
        );
        return;
      case WikiVersionAction.compare:
        final String? resolved = await Navigator.of(context).push<String>(
          MaterialPageRoute<String>(
            builder: (_) => WikiDiffScreen(
              primaryLabel: 'your current version',
              primaryContent: primary?.content ?? '',
              alternateLabel: version.authorNickname,
              alternateContent: version.content,
            ),
          ),
        );
        // A resolution was picked - offer to continue as a fork seeded from it, rather
        // than discarding the reader's cherry-picked choices.
        if (resolved == null || !context.mounted) return;
        Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => WikiEditScreen(
              articleId: articleId,
              forkOfEventId: version.eventId,
              forkOfAuthorPub: version.authorPub,
              initialTitle: version.title,
              initialContent: resolved,
            ),
          ),
        );
        return;
    }
  }
}
