import 'package:flutter/material.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/wot_score_badge.dart';
import 'wiki_edit_screen.dart';
import 'wiki_revision_screen.dart';

class WikiArticleScreen extends StatelessWidget {
  const WikiArticleScreen({super.key, required this.articleId});

  final String articleId;

  @override
  Widget build(BuildContext context) {
    const double wot = 4.2;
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
                    mainAxisAlignment: MainAxisAlignment.end,
                    children: const <Widget>[
                      WotScoreBadge(score: wot),
                    ],
                  ),
                ],
              ),
            ),
            const SizedBox(height: 16),
            Text(
              'Article $articleId',
              style: const TextStyle(
                color: HyfaeColors.text,
                fontSize: 16,
                fontWeight: FontWeight.w500,
              ),
            ),
            const SizedBox(height: 12),
            const Expanded(
              child: SingleChildScrollView(
                child: Text(
                  'Markdown-rendered article body goes here.\n\n'
                  'This screen now includes trust indicator, revisions, and edit entry points.',
                  style: TextStyle(
                    color: HyfaeColors.textDim,
                    fontSize: 12,
                    height: 1.5,
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
