import 'package:flutter/material.dart';
import 'package:frontend/src/core/domain/feed_models.dart';
import 'package:timeago/timeago.dart' as timeago;

class FeedCard extends StatelessWidget {
  const FeedCard({required this.item, required this.onAction, super.key});

  final FeedItem item;
  final ValueChanged<String> onAction;

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: const EdgeInsets.symmetric(vertical: 6),
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            _AuthorHeader(item: item),
            if (item.metadata.containsKey('subheader')) ...<Widget>[
              const SizedBox(height: 4),
              Text(
                item.metadata['subheader'] as String,
                style: Theme.of(context).textTheme.labelSmall?.copyWith(
                  color: Theme.of(context).colorScheme.tertiary,
                ),
              ),
            ],
            const SizedBox(height: 8),
            Text(
              item.content,
              style: Theme.of(
                context,
              ).textTheme.bodyMedium?.copyWith(height: 1.4),
            ),
            if (item.type == FeedItemType.wikiPage) ...<Widget>[
              const SizedBox(height: 8),
              Container(
                padding: const EdgeInsets.all(8),
                decoration: BoxDecoration(
                  color: Theme.of(context).colorScheme.surfaceContainerHighest,
                  borderRadius: BorderRadius.circular(8),
                ),
                child: const Row(
                  children: <Widget>[
                    Icon(Icons.edit_note, size: 16),
                    SizedBox(width: 8),
                    Text('Wiki Edit'),
                  ],
                ),
              ),
            ],
            const SizedBox(height: 12),
            _ActionRow(stats: item.stats, onAction: onAction),
          ],
        ),
      ),
    );
  }
}

class _AuthorHeader extends StatelessWidget {
  const _AuthorHeader({required this.item});

  final FeedItem item;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: <Widget>[
        CircleAvatar(
          radius: 18,
          backgroundColor: Theme.of(context).colorScheme.primaryContainer,
          backgroundImage: item.author.avatarUrl != null
              ? NetworkImage(item.author.avatarUrl!)
              : null,
          child: item.author.avatarUrl == null
              ? Text(
                  item.author.displayName[0].toUpperCase(),
                  style: TextStyle(
                    color: Theme.of(context).colorScheme.onPrimaryContainer,
                  ),
                )
              : null,
        ),
        const SizedBox(width: 10),
        Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Text(
                  item.author.displayName,
                  style: const TextStyle(fontWeight: FontWeight.bold),
                ),
                const SizedBox(width: 4),
                Text(
                  '@${item.author.handle}',
                  style: Theme.of(context).textTheme.bodySmall?.copyWith(
                    color: Theme.of(context).colorScheme.outline,
                  ),
                ),
              ],
            ),
            Text(
              timeago.format(item.timestamp),
              style: Theme.of(context).textTheme.labelSmall?.copyWith(
                color: Theme.of(context).colorScheme.outline,
              ),
            ),
          ],
        ),
        const Spacer(),
        IconButton(
          icon: const Icon(Icons.more_horiz, size: 20),
          onPressed: () {},
          visualDensity: VisualDensity.compact,
        ),
      ],
    );
  }
}

class _ActionRow extends StatelessWidget {
  const _ActionRow({required this.stats, required this.onAction});

  final FeedStats stats;
  final ValueChanged<String> onAction;

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: <Widget>[
        _ActionButton(
          icon: Icons.chat_bubble_outline,
          label: stats.comments > 0 ? '${stats.comments}' : '',
          onTap: () => onAction('reply'),
        ),
        _ActionButton(
          icon: Icons.repeat,
          label: stats.reposts > 0 ? '${stats.reposts}' : '',
          onTap: () => onAction('repost'),
        ),
        _ActionButton(
          icon: Icons.favorite_border,
          label: stats.likes > 0 ? '${stats.likes}' : '',
          onTap: () => onAction('like'),
        ),
        _ActionButton(
          icon: Icons.share_outlined,
          onTap: () => onAction('share'),
        ),
      ],
    );
  }
}

class _ActionButton extends StatelessWidget {
  const _ActionButton({required this.icon, required this.onTap, this.label});

  final IconData icon;
  final VoidCallback onTap;
  final String? label;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(16),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
        child: Row(
          children: <Widget>[
            Icon(
              icon,
              size: 18,
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
            if (label != null && label!.isNotEmpty) ...<Widget>[
              const SizedBox(width: 4),
              Text(
                label!,
                style: Theme.of(context).textTheme.labelSmall?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}
