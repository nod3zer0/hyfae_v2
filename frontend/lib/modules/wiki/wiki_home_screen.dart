import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'wiki_article_screen.dart';
import 'wiki_providers.dart';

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

  @override
  Widget build(BuildContext context) {
    final List<WikiArticleSummary> articles = ref.watch(wikiTrendingProvider);
    final WikiHomeController controller = ref.read(
      wikiTrendingProvider.notifier,
    );

    return Scaffold(
      appBar: AppBar(title: const Text('Wiki')),
      body: Column(
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 10, 12, 8),
            child: SearchBar(
              controller: _searchController,
              hintText: 'Search articles',
              leading: const Icon(Icons.search),
              onSubmitted: controller.search,
            ),
          ),
          Expanded(
            child: ListView.builder(
              itemCount: articles.length,
              itemBuilder: (BuildContext context, int index) {
                final WikiArticleSummary article = articles[index];
                return ListTile(
                  title: Text(article.title),
                  subtitle: Text('WoT ${article.wotScore.toStringAsFixed(1)}'),
                  trailing: const Icon(Icons.chevron_right),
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
