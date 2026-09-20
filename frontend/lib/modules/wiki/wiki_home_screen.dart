import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import 'wiki_article_screen.dart';
import 'wiki_edit_screen.dart';
import 'wiki_providers.dart';

/// The wiki's front door: a personal library (your own articles, and articles you've
/// explicitly saved) alongside network-wide discovery - an Obsidian-vault-style split
/// between "what's mine" and "what I've pulled in" rather than a single undifferentiated
/// feed, per the request for a library that distinguishes authored vs. downloaded
/// articles.
class WikiHomeScreen extends ConsumerStatefulWidget {
  const WikiHomeScreen({super.key});

  @override
  ConsumerState<WikiHomeScreen> createState() => _WikiHomeScreenState();
}

class _WikiHomeScreenState extends ConsumerState<WikiHomeScreen> {
  final TextEditingController _searchController = TextEditingController();

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  Future<void> _createNewArticle(BuildContext context) async {
    final TextEditingController titleController = TextEditingController();
    final String? title = await showDialog<String>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        backgroundColor: HyfaeColors.card,
        title: const Text('New article', style: TextStyle(color: HyfaeColors.text)),
        content: TextField(
          controller: titleController,
          autofocus: true,
          style: const TextStyle(color: HyfaeColors.text),
          decoration: const InputDecoration(hintText: 'Article title'),
          onSubmitted: (value) => Navigator.of(dialogContext).pop(value),
        ),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(titleController.text),
            child: const Text('Create'),
          ),
        ],
      ),
    );
    titleController.dispose();

    if (title == null || title.trim().isEmpty || !context.mounted) return;

    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => WikiEditScreen(
          initialTitle: title.trim(),
          isNewArticle: true,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return DefaultTabController(
      length: 3,
      child: Scaffold(
        appBar: AppBar(
          title: const Text('wiki'),
          bottom: const TabBar(
            tabs: <Widget>[
              Tab(text: 'Discover'),
              Tab(text: 'My Articles'),
              Tab(text: 'Saved'),
            ],
          ),
        ),
        floatingActionButton: FloatingActionButton(
          heroTag: 'wiki_fab',
          onPressed: () => _createNewArticle(context),
          backgroundColor: HyfaeColors.accent,
          child: const Icon(Icons.add, color: HyfaeColors.bg),
        ),
        body: TabBarView(
          children: <Widget>[
            _DiscoverTab(searchController: _searchController),
            const _LibraryTab(section: _LibrarySection.authored),
            const _LibraryTab(section: _LibrarySection.saved),
          ],
        ),
      ),
    );
  }
}

class _DiscoverTab extends ConsumerWidget {
  const _DiscoverTab({required this.searchController});

  final TextEditingController searchController;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final WikiDiscoverState discover = ref.watch(wikiTrendingProvider);

    return Column(
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.fromLTRB(10, 8, 10, 6),
          child: SearchBar(
            controller: searchController,
            hintText: 'Search articles',
            leading: const Icon(Icons.search, size: 18),
            onSubmitted: ref.read(wikiTrendingProvider.notifier).search,
          ),
        ),
        Expanded(
          child: discover.loading && discover.articles.isEmpty
              ? const Center(
                  child:
                      CircularProgressIndicator(color: HyfaeColors.accent),
                )
              : discover.error != null && discover.articles.isEmpty
                  ? Center(
                      child: Text(
                        'Failed to load: ${discover.error}',
                        style: const TextStyle(
                            color: HyfaeColors.textMuted, fontSize: 12),
                        textAlign: TextAlign.center,
                      ),
                    )
                  : discover.articles.isEmpty
                      ? const Center(
                          child: Text(
                            discoverEmptyText,
                            style: TextStyle(
                                color: HyfaeColors.textMuted),
                            textAlign: TextAlign.center,
                          ),
                        )
                      : RefreshIndicator(
                          onRefresh:
                              ref.read(wikiTrendingProvider.notifier).refresh,
                          child: ListView.builder(
                            padding:
                                const EdgeInsets.symmetric(horizontal: 10),
                            itemCount: discover.articles.length,
                            itemBuilder: (BuildContext context, int index) {
                              final WikiArticleSummary article =
                                  discover.articles[index];
                              return _WikiCard(
                                title: article.revision.title.isEmpty
                                    ? article.dTag
                                    : article.revision.title,
                                subtitle: article.revision.content,
                                wotScore: article.wotScore,
                                showAccuracy: true,
                                onTap: () => Navigator.of(context).push(
                                  MaterialPageRoute<void>(
                                    builder: (_) => WikiArticleScreen(
                                      article:
                                          WikiArticleRef.fromSummary(article),
                                    ),
                                  ),
                                ),
                              );
                            },
                          ),
                        ),
        ),
      ],
    );
  }
}

const String discoverEmptyText =
    'No articles yet.\nPublish one with the + button.';

enum _LibrarySection { authored, saved }

class _LibraryTab extends ConsumerWidget {
  const _LibraryTab({required this.section});

  final _LibrarySection section;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final WikiLibraryState library = ref.watch(wikiLibraryProvider);
    final List<WikiLibraryEntry> entries =
        section == _LibrarySection.authored ? library.authored : library.saved;

    if (library.loading && entries.isEmpty) {
      return const Center(child: CircularProgressIndicator(color: HyfaeColors.accent));
    }
    if (library.error != null && entries.isEmpty) {
      return Center(
        child: Text(
          'Failed to load: ${library.error}',
          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
          textAlign: TextAlign.center,
        ),
      );
    }
    if (entries.isEmpty) {
      return Center(
        child: Text(
          section == _LibrarySection.authored
              ? 'You haven\'t written any articles yet.'
              : 'Save an article to build your reading library.',
          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
          textAlign: TextAlign.center,
        ),
      );
    }

    return ListView.builder(
      padding: const EdgeInsets.all(10),
      itemCount: entries.length,
      itemBuilder: (BuildContext context, int index) {
        final WikiLibraryEntry entry = entries[index];
        return _WikiCard(
          title: entry.title,
          subtitle: entry.revision?.content,
          wotScore: 0,
          onTap: () => Navigator.of(context).push(
            MaterialPageRoute<void>(
              builder: (_) => WikiArticleScreen(
                article: WikiArticleRef(
                  authorPubkey: entry.authorPubkey,
                  dTag: entry.dTag,
                ),
              ),
            ),
          ),
          trailing: section == _LibrarySection.saved
              ? IconButton(
                  tooltip: 'Remove from library',
                  icon: const Icon(Icons.bookmark_remove_outlined,
                      color: HyfaeColors.textMuted, size: 18),
                  onPressed: () => ref
                      .read(wikiLibraryProvider.notifier)
                      .unsave(entry.authorPubkey, entry.dTag),
                )
              : null,
        );
      },
    );
  }
}

class _WikiCard extends StatelessWidget {
  const _WikiCard({
    required this.title,
    required this.onTap,
    this.subtitle,
    this.wotScore,
    this.trailing,
    this.showAccuracy = false,
  });

  final String title;
  final String? subtitle;

  /// Null when no real score exists for the row — rendered "unrated",
  /// never a fabricated 0 (which would read as distrust).
  final double? wotScore;
  final VoidCallback onTap;
  final Widget? trailing;

  /// Only the discover tab carries a real per-article score (trending's
  /// WoT-aware activity); library rows honestly show none.
  final bool showAccuracy;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: onTap,
      child: Container(
        margin: const EdgeInsets.only(bottom: 8),
        padding: const EdgeInsets.all(10),
        decoration: BoxDecoration(
          color: HyfaeColors.card,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: HyfaeColors.border, width: 0.5),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Expanded(
                  child: Text(
                    title,
                    style: const TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 13,
                      fontWeight: FontWeight.w500,
                    ),
                  ),
                ),
                if (trailing != null) trailing!,
              ],
            ),
            if (showAccuracy) ...<Widget>[
              const SizedBox(height: 6),
              Row(
                children: <Widget>[
                  const Text(
                    'network accuracy',
                    style: TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
                  ),
                  const Spacer(),
                  if (wotScore == null)
                    const Text(
                      'unrated',
                      style:
                          TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
                    )
                  else
                    Text(
                      '${wotScore!.toStringAsFixed(1)} / 5',
                      style:
                          TextStyle(color: _barColor(wotScore!), fontSize: 10),
                    ),
                ],
              ),
              const SizedBox(height: 4),
              ClipRRect(
                borderRadius: BorderRadius.circular(2),
                child: SizedBox(
                  height: 4,
                  child: LinearProgressIndicator(
                    value: wotScore == null ? null : wotScore! / 5,
                    backgroundColor: HyfaeColors.spore,
                    color: wotScore == null
                        ? HyfaeColors.border
                        : _barColor(wotScore!),
                    minHeight: 4,
                  ),
                ),
              ),
            ],
            if (subtitle != null && subtitle!.isNotEmpty) ...<Widget>[
              const SizedBox(height: 8),
              Text(
                subtitle!,
                style: const TextStyle(
                  color: HyfaeColors.textDim,
                  fontSize: 11,
                  height: 1.5,
                ),
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
              ),
            ],
          ],
        ),
      ),
    );
  }

  static Color _barColor(double wotScore) => wotScore >= 4
      ? HyfaeColors.accent
      : wotScore >= 3
          ? HyfaeColors.amber
          : HyfaeColors.red;
}
