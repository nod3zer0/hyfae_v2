import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import 'wiki_article_screen.dart';
import 'wiki_edit_screen.dart';
import 'wiki_providers.dart';

/// Mirrors the backend's NormalizeSlug (pkg/wiki/events.go): lowercase, runs of
/// non-alphanumeric characters (any script) collapsed to a single '-', leading/
/// trailing dashes trimmed. Only used to derive a proposed d-tag for a brand-new
/// article before the editor opens — the backend is the source of truth and applies
/// the same normalization again on publish.
String _normalizeWikiSlug(String input) {
  final String lowered = input.trim().toLowerCase();
  final String collapsed = lowered.replaceAll(RegExp(r'[^\p{L}\p{N}]+', unicode: true), '-');
  return collapsed.replaceAll(RegExp(r'^-+|-+$'), '');
}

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

    final String dTag = _normalizeWikiSlug(title);
    if (dTag.isEmpty) return;

    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => WikiEditScreen(
          articleId: dTag,
          initialTitle: title.trim(),
          isNewArticle: true,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final List<WikiArticleSummary> articles = ref.watch(wikiTrendingProvider);
    final WikiHomeController controller = ref.read(
      wikiTrendingProvider.notifier,
    );

    return Scaffold(
      appBar: AppBar(title: const Text('wiki')),
      floatingActionButton: FloatingActionButton(
        onPressed: () => _createNewArticle(context),
        backgroundColor: HyfaeColors.accent,
        child: const Icon(Icons.add, color: HyfaeColors.bg),
      ),
      body: Column(
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(10, 8, 10, 6),
            child: SearchBar(
              controller: _searchController,
              hintText: 'Search articles',
              leading: const Icon(Icons.search, size: 18),
              onSubmitted: controller.search,
            ),
          ),
          Expanded(
            child: ListView.builder(
              padding: const EdgeInsets.symmetric(horizontal: 10),
              itemCount: articles.length,
              itemBuilder: (BuildContext context, int index) {
                final WikiArticleSummary article = articles[index];
                return _WikiCard(
                  title: article.title,
                  wotScore: article.wotScore,
                  onTap: () {
                    Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) =>
                            WikiArticleScreen(articleId: article.id),
                      ),
                    );
                  },
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}

class _WikiCard extends StatelessWidget {
  const _WikiCard({
    required this.title,
    required this.wotScore,
    required this.onTap,
  });

  final String title;
  final double wotScore;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final Color barColor = wotScore >= 4
        ? HyfaeColors.accent
        : wotScore >= 3
            ? HyfaeColors.amber
            : HyfaeColors.red;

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
            Text(
              title,
              style: const TextStyle(
                color: HyfaeColors.text,
                fontSize: 13,
                fontWeight: FontWeight.w500,
              ),
            ),
            const SizedBox(height: 6),

            // Network accuracy bar
            Row(
              children: <Widget>[
                const Text(
                  'network accuracy',
                  style: TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
                ),
                const Spacer(),
                Text(
                  '${wotScore.toStringAsFixed(1)} / 5',
                  style: TextStyle(color: barColor, fontSize: 10),
                ),
              ],
            ),
            const SizedBox(height: 4),
            ClipRRect(
              borderRadius: BorderRadius.circular(2),
              child: SizedBox(
                height: 4,
                child: LinearProgressIndicator(
                  value: wotScore / 5,
                  backgroundColor: HyfaeColors.spore,
                  color: barColor,
                  minHeight: 4,
                ),
              ),
            ),
            const SizedBox(height: 8),
            Text(
              'Tap to read article...',
              style: const TextStyle(
                color: HyfaeColors.textDim,
                fontSize: 11,
                height: 1.5,
              ),
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
            ),
          ],
        ),
      ),
    );
  }
}
