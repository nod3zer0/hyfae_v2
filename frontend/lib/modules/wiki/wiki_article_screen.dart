import 'package:flutter/material.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/add_context_sheet.dart';
import '../../shared/widgets/wot_score_badge.dart';
import 'widgets/wiki_alternate_versions_sheet.dart';
import 'wiki_edit_screen.dart';
import 'wiki_revision_screen.dart';
import '../../shared/models/wiki_version.dart';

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
      body: SingleChildScrollView(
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
                          targetContent: 'Article $articleId — Overview section',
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
                          final selected = await WikiAlternateVersionsSheet.show(context, articleId);
                          if (selected != null && context.mounted) {
                            ScaffoldMessenger.of(context).showSnackBar(
                              SnackBar(
                                content: Text('Switched to ${selected.authorNickname}\'s version'),
                                duration: const Duration(seconds: 2),
                              ),
                            );
                          }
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
                      const WotScoreBadge(score: wot),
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
            const SizedBox(height: 20),
            // Example Section with Author Indicator
            _WikiSection(
              section: const WikiSection(
                id: 'sec1',
                title: 'Overview',
                content: 'This section provides an overview of the topic from Alice\'s perspective.',
              ),
              authorNickname: 'Alice',
              authorAvatar: null,
            ),
            const SizedBox(height: 16),
            _WikiSection(
              section: const WikiSection(
                id: 'sec2',
                title: 'Implementation',
                content: 'The implementation details follow Bob\'s suggested architectural patterns.',
              ),
              authorNickname: 'Bob',
              authorAvatar: null,
            ),
          ],
        ),
      ),
    );
  }
}

class _WikiSection extends StatelessWidget {
  const _WikiSection({
    required this.section,
    required this.authorNickname,
    this.authorAvatar,
  });

  final WikiSection section;
  final String authorNickname;
  final String? authorAvatar;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          crossAxisAlignment: CrossAxisAlignment.center,
          children: [
            Text(
              section.title,
              style: const TextStyle(
                color: HyfaeColors.text,
                fontSize: 14,
                fontWeight: FontWeight.bold,
              ),
            ),
            const Spacer(),
            AvatarWidget(
              url: authorAvatar,
              radius: 10,
              initials: authorNickname.substring(0, 1).toUpperCase(),
            ),
            const SizedBox(width: 6),
            Text(
              authorNickname,
              style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
            ),
          ],
        ),
        const SizedBox(height: 8),
        Text(
          section.content,
          style: const TextStyle(
            color: HyfaeColors.textDim,
            fontSize: 12,
            height: 1.5,
          ),
        ),
        const SizedBox(height: 6),
        GestureDetector(
          onTap: () => AddContextSheet.show(
            context,
            targetId: section.id,
            targetNickname: authorNickname,
            targetContent: '${section.title}: ${section.content}',
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: const [
              Icon(Icons.add_comment_outlined, size: 12, color: HyfaeColors.textDim),
              SizedBox(width: 4),
              Text(
                'Add Context to Section',
                style: TextStyle(color: HyfaeColors.textDim, fontSize: 10),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
