import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import 'wiki_article_screen.dart';
import 'wiki_providers.dart';

/// The local tag feed: every article this node holds with a revision
/// carrying [tag] (wiki.feed, ListByTag). Unlike a d-tag lookup, a tag
/// names a topic, not an article — the feed reduces the revision rows to
/// one entry per (author, d-tag) article, keeping the newest revision
/// (the FeedResponse contract leaves that reduction to the caller).
class WikiTagFeedScreen extends ConsumerWidget {
  const WikiTagFeedScreen({super.key, required this.tag});

  final String tag;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<List<WikiRevision>> results =
        ref.watch(wikiTagFeedProvider(tag));
    return Scaffold(
      appBar: AppBar(title: Text('#$tag')),
      body: results.when(
        loading: () => const Center(
          child: CircularProgressIndicator(color: HyfaeColors.accent),
        ),
        error: (Object e, StackTrace _) => Center(
          child: Text(
            l10n.wikiTagFeedFailed('$e'),
            style: const TextStyle(color: HyfaeColors.textMuted),
            textAlign: TextAlign.center,
          ),
        ),
        data: (List<WikiRevision> revisions) => revisions.isEmpty
            ? Center(
                child: Text(
                  l10n.wikiTagFeedEmpty(tag),
                  style: const TextStyle(color: HyfaeColors.textMuted),
                  textAlign: TextAlign.center,
                ),
              )
            : ListView.builder(
                padding: const EdgeInsets.all(10),
                itemCount: revisions.length,
                itemBuilder: (BuildContext context, int index) {
                  final WikiRevision rev = revisions[index];
                  return ListTile(
                    title:
                        Text(rev.title.isEmpty ? rev.dTag : rev.title),
                    subtitle: Text(
                      l10n.wikiByAuthor(rev.authorNickname),
                      style: const TextStyle(fontSize: 11),
                    ),
                    onTap: () => Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) => WikiArticleScreen(
                          article: WikiArticleRef(
                            authorPubkey: rev.authorPubkey,
                            dTag: rev.dTag,
                          ),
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
