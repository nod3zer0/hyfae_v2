import 'package:flutter/material.dart';

import '../../shared/widgets/wot_score_badge.dart';
import 'wiki_edit_screen.dart';
import 'wiki_revision_screen.dart';

class WikiArticleScreen extends StatelessWidget {
  const WikiArticleScreen({super.key, required this.articleId});

  final String articleId;

  @override
  Widget build(BuildContext context) {
    const double wot = 4.2;
    final Color indicatorColor = wot < 3
        ? Colors.red
        : wot < 4
        ? Colors.orange
        : Colors.green;

    return Scaffold(
      appBar: AppBar(
        title: const Text('Article'),
        actions: <Widget>[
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
            tooltip: 'Edit article',
            onPressed: () {
              Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => WikiEditScreen(articleId: articleId),
                ),
              );
            },
            icon: const Icon(Icons.edit_outlined),
          ),
        ],
      ),
      body: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Tooltip(
              message: 'Accuracy score from your network',
              child: Container(
                padding: const EdgeInsets.all(12),
                decoration: BoxDecoration(
                  borderRadius: BorderRadius.circular(12),
                  color: indicatorColor.withValues(alpha: 0.14),
                ),
                child: Row(
                  children: <Widget>[
                    Expanded(
                      child: LinearProgressIndicator(
                        value: wot / 5,
                        minHeight: 8,
                        color: indicatorColor,
                        backgroundColor: indicatorColor.withValues(alpha: 0.2),
                      ),
                    ),
                    const SizedBox(width: 12),
                    const WotScoreBadge(score: wot),
                  ],
                ),
              ),
            ),
            const SizedBox(height: 16),
            Text(
              'Article $articleId',
              style: Theme.of(context).textTheme.headlineSmall,
            ),
            const SizedBox(height: 12),
            const Expanded(
              child: SingleChildScrollView(
                child: Text(
                  'Markdown-rendered article body goes here.\n\n'
                  'This screen now includes trust indicator, revisions, and edit entry points.',
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
