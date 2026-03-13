import 'package:flutter/material.dart';

import '../../../shared/models/post.dart';
import '../../../shared/models/wot_rating.dart';
import '../../../shared/widgets/avatar_widget.dart';
import '../../../shared/widgets/wot_score_badge.dart';

class TwitterPostCard extends StatelessWidget {
  const TwitterPostCard({
    super.key,
    required this.post,
    required this.onAction,
  });

  final Post post;
  final Future<void> Function(WotAction action) onAction;

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
      child: Padding(
        padding: const EdgeInsets.all(12.0),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                AvatarWidget(url: post.author.avatarUrl),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(
                        post.author.nickname ?? 'anon',
                        style: Theme.of(context).textTheme.titleSmall,
                      ),
                      Text(
                        _timeAgo(post.timestamp),
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                    ],
                  ),
                ),
                if (post.wotScore != null) WotScoreBadge(score: post.wotScore!),
              ],
            ),
            const SizedBox(height: 10),
            Text(post.content),
            if (post.imageUrl != null) ...<Widget>[
              const SizedBox(height: 10),
              ClipRRect(
                borderRadius: BorderRadius.circular(10),
                child: Image.network(
                  post.imageUrl!,
                  fit: BoxFit.cover,
                  errorBuilder: (_, __, ___) => const SizedBox.shrink(),
                ),
              ),
            ],
            if (post.isBoostedByNetwork) ...<Widget>[
              const SizedBox(height: 8),
              Text(
                '↑ ranked by your network',
                style: Theme.of(context).textTheme.labelSmall,
              ),
            ],
            const SizedBox(height: 8),
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceAround,
              children: <Widget>[
                IconButton(
                  tooltip: 'Reply',
                  icon: const Icon(Icons.reply_outlined),
                  onPressed: () => onAction(WotAction.reply),
                ),
                IconButton(
                  tooltip: 'Repost',
                  icon: const Icon(Icons.repeat),
                  onPressed: () => onAction(WotAction.repost),
                ),
                IconButton(
                  tooltip: 'Like',
                  icon: const Icon(Icons.favorite_border),
                  onPressed: () => onAction(WotAction.like),
                ),
                IconButton(
                  tooltip: 'Share',
                  icon: const Icon(Icons.share_outlined),
                  onPressed: () {
                    ScaffoldMessenger.of(context).showSnackBar(
                      const SnackBar(
                        content: Text('Share not implemented yet'),
                      ),
                    );
                  },
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  String _timeAgo(DateTime timestamp) {
    final Duration difference = DateTime.now().difference(timestamp);
    if (difference.inMinutes < 1) {
      return 'now';
    }
    if (difference.inHours < 1) {
      return '${difference.inMinutes}m';
    }
    if (difference.inDays < 1) {
      return '${difference.inHours}h';
    }
    return '${difference.inDays}d';
  }
}
