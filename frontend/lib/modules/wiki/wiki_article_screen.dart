import 'package:flutter/material.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/models/wiki_version.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/wikilink_parser.dart';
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

/// The article reader. An article is (authorPubkey, dTag) — which revision to
/// render is the reader's own choice (latest by default, ADR 0016); there is
/// no server-synthesized "primary" anymore, so [selected] is whatever the
/// reader last picked via the alternate-versions sheet or the DAG inspector.
class WikiArticleScreen extends ConsumerWidget {
  const WikiArticleScreen({super.key, required this.article});

  final WikiArticleRef article;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final WikiArticleState articleState = ref.watch(wikiArticleProvider(article));
    final WikiRevision? selected = articleState.selected;

    return Scaffold(
      appBar: AppBar(
        title: const Text('article'),
        actions: <Widget>[
          IconButton(
            tooltip: 'Local graph',
            onPressed: () {
              Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => WikiGraphScreen(article: article),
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
                  builder: (_) => WikiRevisionScreen(article: article),
                ),
              );
            },
            icon: const Icon(Icons.history),
          ),
          IconButton(
            tooltip: 'Save to library',
            onPressed: () async {
              try {
                await ref
                    .read(wikiLibraryProvider.notifier)
                    .save(article.authorPubkey, article.dTag);
                if (!context.mounted) return;
                ScaffoldMessenger.of(context).showSnackBar(
                  const SnackBar(
                      content: Text('Saved to your library'),
                      duration: Duration(seconds: 2)),
                );
              } on Exception catch (e) {
                if (!context.mounted) return;
                ScaffoldMessenger.of(context).showSnackBar(
                  SnackBar(
                      content: Text('Failed to save: $e'),
                      backgroundColor: HyfaeColors.red),
                );
              }
            },
            icon: const Icon(Icons.bookmark_add_outlined),
          ),
          IconButton(
            tooltip: 'Merge requests',
            onPressed: () {
              Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => WikiMergeRequestsScreen(article: article),
                ),
              );
            },
            icon: const Icon(Icons.call_merge),
          ),
          IconButton(
            tooltip: 'Edit article',
            onPressed: selected == null
                ? null
                : () {
                    // Editing someone else's article is a fork (this node
                    // publishes under its own pubkey); editing your own is a
                    // new revision of it. WikiEditScreen decides from the
                    // revision's author.
                    Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) => WikiEditScreen(
                          article: article,
                          initialTitle: selected.title,
                          initialContent: selected.content,
                        ),
                      ),
                    );
                  },
            icon: const Icon(Icons.edit_outlined),
          ),
        ],
      ),
      body: articleState.loading && selected == null
          ? const Center(child: CircularProgressIndicator(color: HyfaeColors.accent))
          : articleState.error != null && selected == null
              ? Center(
                  child: Text(
                    'Failed to load: ${articleState.error}',
                    style: const TextStyle(color: HyfaeColors.textMuted),
                    textAlign: TextAlign.center,
                  ),
                )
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
                              children: const <Widget>[
                                Text(
                                  'network accuracy',
                                  style: TextStyle(
                                    color: HyfaeColors.textMuted,
                                    fontSize: 10,
                                  ),
                                ),
                              ],
                            ),
                            const SizedBox(height: 4),
                            Row(
                              mainAxisAlignment: MainAxisAlignment.spaceBetween,
                              children: <Widget>[
                                // Subjective view: pick which revision to read.
                                GestureDetector(
                                  onTap: () async {
                                    await ref
                                        .read(wikiVersionsProvider.notifier)
                                        .fetchVersions(article);
                                    if (!context.mounted) return;
                                    final selection =
                                        await WikiAlternateVersionsSheet.show(context);
                                    if (selection == null || !context.mounted) return;
                                    await _handleVersionSelection(
                                        context, ref, selection, selected);
                                  },
                                  child: Container(
                                    padding: const EdgeInsets.symmetric(
                                        horizontal: 8, vertical: 4),
                                    decoration: BoxDecoration(
                                      color: HyfaeColors.accentGlow,
                                      borderRadius: BorderRadius.circular(6),
                                      border: Border.all(
                                          color: HyfaeColors.accentDim, width: 0.5),
                                    ),
                                    child: Row(
                                      children: const <Widget>[
                                        Icon(Icons.visibility_outlined,
                                            size: 12, color: HyfaeColors.accent),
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
                                // This view carries no per-article WoT read
                                // (only trending rows and DAG nodes do) —
                                // honestly unrated, not a fabricated score.
                                const WotScoreBadge(score: null),
                              ],
                            ),
                          ],
                        ),
                      ),
                      const SizedBox(height: 16),
                      Text(
                        selected?.title.isNotEmpty == true
                            ? selected!.title
                            : article.dTag,
                        style: const TextStyle(
                          color: HyfaeColors.text,
                          fontSize: 16,
                          fontWeight: FontWeight.w500,
                        ),
                      ),
                      const SizedBox(height: 8),
                      if (selected != null)
                        Row(
                          children: <Widget>[
                            AvatarWidget(radius: 10, initials: _initialFor(selected.authorPubkey)),
                            const SizedBox(width: 6),
                            Expanded(
                              child: Text(
                                selected.authorPubkey,
                                style: const TextStyle(
                                    color: HyfaeColors.textMuted, fontSize: 10),
                                overflow: TextOverflow.ellipsis,
                              ),
                            ),
                            const SizedBox(width: 8),
                            Text(
                              '${articleState.authorCount} author'
                              '${articleState.authorCount == 1 ? '' : 's'}, '
                              '${articleState.revisions.length} revision'
                              '${articleState.revisions.length == 1 ? '' : 's'}',
                              style: const TextStyle(
                                  color: HyfaeColors.textMuted, fontSize: 10),
                            ),
                          ],
                        ),
                      const SizedBox(height: 16),
                      if (selected == null)
                        Padding(
                          padding: const EdgeInsets.symmetric(vertical: 20),
                          child: Center(
                            child: Text(
                              articleState.error == null
                                  ? 'No revisions yet. Be the first to write this article.'
                                  : 'Try again once the node is reachable.',
                              style: const TextStyle(color: HyfaeColors.textMuted),
                            ),
                          ),
                        )
                      else ...<Widget>[
                        MarkdownBody(
                          data: preprocessWikilinks(selected.content),
                          styleSheet: MarkdownStyleSheet(
                            p: const TextStyle(
                                color: HyfaeColors.textDim,
                                fontSize: 13,
                                height: 1.6),
                            h1: const TextStyle(
                                color: HyfaeColors.text,
                                fontSize: 20,
                                fontWeight: FontWeight.bold),
                            h2: const TextStyle(
                                color: HyfaeColors.text,
                                fontSize: 17,
                                fontWeight: FontWeight.bold),
                            h3: const TextStyle(
                                color: HyfaeColors.text,
                                fontSize: 15,
                                fontWeight: FontWeight.bold),
                            a: const TextStyle(
                                color: HyfaeColors.accent,
                                decoration: TextDecoration.underline),
                          ),
                          onTapLink: (String text, String? href, String title) {
                            // A wikilink names only the target article's
                            // d-tag — there's no author on the link itself,
                            // so the reader can't know whose revision to
                            // open. Search for the d-tag and show the
                            // best-matching article instead of guessing.
                            final String? linkedDTag = wikiLinkArticleId(href);
                            if (linkedDTag == null || linkedDTag.isEmpty) return;
                            Navigator.of(context).push(
                              MaterialPageRoute<void>(
                                builder: (_) => WikiDTagSearchScreen(dTag: linkedDTag),
                              ),
                            );
                          },
                        ),
                        const SizedBox(height: 16),
                        WikiBacklinksPanel(article: article),
                      ],
                    ],
                  ),
                ),
    );
  }

  String _initialFor(String pubkey) =>
      pubkey.isEmpty ? '?' : pubkey.substring(0, 1).toUpperCase();

  Future<void> _handleVersionSelection(
    BuildContext context,
    WidgetRef ref,
    WikiVersionSelection selection,
    WikiRevision? selected,
  ) async {
    final WikiVersion version = selection.version;
    switch (selection.action) {
      case WikiVersionAction.use:
        // Score 5 (maximum): explicitly choosing a specific version is itself
        // the strongest possible trust signal — no need for a second "how
        // much do you trust this" prompt on top of it. This is the per-reader
        // explicit revision choice (the interim behavior until ticket 19
        // group B's WoT-weighted accept lands).
        try {
          await ref
              .read(wikiVersionsProvider.notifier)
              .acceptVersion(version.eventId, 5);
        } on Exception catch (e) {
          if (context.mounted) {
            ScaffoldMessenger.of(context).showSnackBar(
              SnackBar(
                  content: Text('Failed to switch version: $e'),
                  backgroundColor: HyfaeColors.red),
            );
          }
          return;
        }
        // Switch the reader's own current view to the chosen revision.
        await ref
            .read(wikiArticleProvider(article).notifier)
            .selectRevision(version.eventId);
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
              article: article,
              forkOfRevision: WikiRevision(
                id: version.eventId,
                dTag: version.dTag,
                title: version.title,
                content: version.content,
                authorPubkey: version.authorPub,
                createdAt: version.createdAt,
              ),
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
              primaryContent: selected?.content ?? '',
              alternateLabel: version.authorNickname,
              alternateContent: version.content,
            ),
          ),
        );
        // A resolution was picked — offer to continue as a fork seeded from
        // it, rather than discarding the reader's cherry-picked choices.
        if (resolved == null || !context.mounted) return;
        Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => WikiEditScreen(
              article: article,
              forkOfRevision: WikiRevision(
                id: version.eventId,
                dTag: version.dTag,
                title: version.title,
                content: version.content,
                authorPubkey: version.authorPub,
                createdAt: version.createdAt,
              ),
              initialTitle: version.title,
              initialContent: resolved,
            ),
          ),
        );
        return;
    }
  }
}

/// A wikilink knows only the target article's d-tag, not its author — this
/// screen searches for that d-tag (wiki.search on the d-tag text) and lets
/// the reader pick whose article to open, rather than silently guessing.
class WikiDTagSearchScreen extends ConsumerWidget {
  const WikiDTagSearchScreen({super.key, required this.dTag});

  final String dTag;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<List<WikiArticleSummary>> results =
        ref.watch(wikiDTagSearchProvider(dTag));
    return Scaffold(
      appBar: AppBar(title: Text(dTag)),
      body: results.when(
        loading: () => const Center(
          child: CircularProgressIndicator(color: HyfaeColors.accent),
        ),
        error: (Object e, StackTrace _) => Center(
          child: Text(
            'Search failed: $e',
            style: const TextStyle(color: HyfaeColors.textMuted),
            textAlign: TextAlign.center,
          ),
        ),
        data: (List<WikiArticleSummary> articles) => articles.isEmpty
            ? Center(
                child: Text(
                  'No local article for "$dTag" yet.',
                  style: const TextStyle(color: HyfaeColors.textMuted),
                  textAlign: TextAlign.center,
                ),
              )
            : ListView.builder(
                padding: const EdgeInsets.all(10),
                itemCount: articles.length,
                itemBuilder: (BuildContext context, int index) {
                  final WikiArticleSummary a = articles[index];
                  return ListTile(
                    title: Text(a.revision.title.isEmpty ? a.dTag : a.revision.title),
                    subtitle: Text(
                      'by ${a.authorPubkey.length > 12 ? '${a.authorPubkey.substring(0, 12)}…' : a.authorPubkey}',
                      style: const TextStyle(fontSize: 11),
                    ),
                    onTap: () => Navigator.of(context).pushReplacement(
                      MaterialPageRoute<void>(
                        builder: (_) => WikiArticleScreen(
                          article: WikiArticleRef.fromSummary(a),
                        ),
                      ),
                    ),
                  );
                },
              ),
      ),
    );
  }
}
