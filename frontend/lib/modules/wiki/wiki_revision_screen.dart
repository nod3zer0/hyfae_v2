import 'package:flutter/material.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/wot_score_badge.dart';

class WikiRevisionScreen extends StatelessWidget {
  const WikiRevisionScreen({super.key, required this.articleId});

  final String articleId;

  @override
  Widget build(BuildContext context) {
    // Stub revision entries — real data would come from a provider
    final List<_Revision> revisions = <_Revision>[
      _Revision(
        author: 'Alice',
        summary: 'Initial draft, added overview section',
        timestamp: DateTime.now().subtract(const Duration(hours: 2)),
        wotScore: 4.5,
        isAccepted: true,
      ),
      _Revision(
        author: 'Bob',
        summary: 'Expanded implementation details, corrected link',
        timestamp: DateTime.now().subtract(const Duration(hours: 5)),
        wotScore: 3.8,
        isAccepted: false,
      ),
      _Revision(
        author: 'carol_on_mesh',
        summary: 'Minor phrasing improvements',
        timestamp: DateTime.now().subtract(const Duration(days: 1)),
        wotScore: 4.1,
        isAccepted: false,
      ),
    ];

    return Scaffold(
      appBar: AppBar(title: const Text('Revisions')),
      body: Column(
        children: <Widget>[
          // Header
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
            decoration: const BoxDecoration(
              border: Border(bottom: BorderSide(color: HyfaeColors.border, width: 0.5)),
            ),
            child: Row(
              children: <Widget>[
                const Icon(Icons.history, size: 14, color: HyfaeColors.textDim),
                const SizedBox(width: 6),
                Text(
                  '${revisions.length} revisions for $articleId',
                  style: const TextStyle(color: HyfaeColors.textDim, fontSize: 12),
                ),
                const Spacer(),
                const Text(
                  'Tap to compare',
                  style: TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
                ),
              ],
            ),
          ),

          // Revision list
          Expanded(
            child: ListView.separated(
              padding: const EdgeInsets.all(12),
              itemCount: revisions.length,
              separatorBuilder: (_, __) => const SizedBox(height: 10),
              itemBuilder: (context, i) {
                final rev = revisions[i];
                return _RevisionTile(revision: rev);
              },
            ),
          ),
        ],
      ),
    );
  }
}

class _Revision {
  _Revision({
    required this.author,
    required this.summary,
    required this.timestamp,
    required this.wotScore,
    required this.isAccepted,
  });

  final String author;
  final String summary;
  final DateTime timestamp;
  final double wotScore;
  final bool isAccepted;
}

class _RevisionTile extends StatelessWidget {
  const _RevisionTile({required this.revision});

  final _Revision revision;

  String _timeAgo(DateTime dt) {
    final Duration diff = DateTime.now().difference(dt);
    if (diff.inMinutes < 1) return 'just now';
    if (diff.inHours < 1) return '${diff.inMinutes}m ago';
    if (diff.inDays < 1) return '${diff.inHours}h ago';
    return '${diff.inDays}d ago';
  }

  @override
  Widget build(BuildContext context) {
    final String initial = revision.author.substring(0, 1).toUpperCase();

    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: revision.isAccepted ? HyfaeColors.accentGlow : HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
          color: revision.isAccepted ? HyfaeColors.accentDim : HyfaeColors.border,
          width: revision.isAccepted ? 1 : 0.5,
        ),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          AvatarWidget(radius: 16, initials: initial),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Row(
                  children: <Widget>[
                    Text(
                      'u/${revision.author}',
                      style: const TextStyle(
                        color: HyfaeColors.text,
                        fontSize: 12,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    const Spacer(),
                    Text(
                      _timeAgo(revision.timestamp),
                      style: const TextStyle(
                          color: HyfaeColors.textMuted, fontSize: 10),
                    ),
                  ],
                ),
                const SizedBox(height: 4),
                Text(
                  revision.summary,
                  style: const TextStyle(
                    color: HyfaeColors.textDim,
                    fontSize: 12,
                    height: 1.4,
                  ),
                ),
                const SizedBox(height: 6),
                Row(
                  children: <Widget>[
                    if (revision.isAccepted) ...<Widget>[
                      const Icon(Icons.check_circle, size: 12, color: HyfaeColors.accent),
                      const SizedBox(width: 4),
                      const Text(
                        'Accepted by your network',
                        style: TextStyle(color: HyfaeColors.accent, fontSize: 10),
                      ),
                      const Spacer(),
                    ] else
                      const Spacer(),
                    WotScoreBadge(score: revision.wotScore),
                  ],
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
