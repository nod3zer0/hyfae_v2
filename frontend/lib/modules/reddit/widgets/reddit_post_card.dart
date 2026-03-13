import 'package:flutter/material.dart';

class RedditPostCard extends StatelessWidget {
  const RedditPostCard({
    super.key,
    required this.title,
    required this.author,
    required this.community,
    required this.comments,
    this.wotScore,
    required this.onUpvote,
    required this.onDownvote,
    this.onOpen,
  });

  final String title;
  final String author;
  final String community;
  final int comments;
  final double? wotScore;
  final VoidCallback onUpvote;
  final VoidCallback onDownvote;
  final VoidCallback? onOpen;

  @override
  Widget build(BuildContext context) {
    final ThemeData theme = Theme.of(context);

    return Card(
      margin: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
      child: InkWell(
        onTap: onOpen,
        borderRadius: BorderRadius.circular(12),
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Column(
                children: <Widget>[
                  IconButton(
                    visualDensity: VisualDensity.compact,
                    onPressed: onUpvote,
                    icon: const Icon(Icons.arrow_upward_rounded),
                    tooltip: 'Upvote',
                  ),
                  Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 8,
                      vertical: 2,
                    ),
                    decoration: BoxDecoration(
                      borderRadius: BorderRadius.circular(999),
                      color: theme.colorScheme.surfaceContainerHighest,
                    ),
                    child: Text(
                      wotScore?.toStringAsFixed(1) ?? '—',
                      style: theme.textTheme.labelMedium,
                    ),
                  ),
                  IconButton(
                    visualDensity: VisualDensity.compact,
                    onPressed: onDownvote,
                    icon: const Icon(Icons.arrow_downward_rounded),
                    tooltip: 'Downvote',
                  ),
                ],
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(
                      title,
                      maxLines: 3,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.titleMedium?.copyWith(
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                    const SizedBox(height: 6),
                    Wrap(
                      spacing: 8,
                      runSpacing: 6,
                      children: <Widget>[
                        _MetaChip(label: 'u/$author'),
                        _MetaChip(label: 'r/$community'),
                        _MetaChip(label: '$comments comments'),
                        _MetaChip(
                          label: wotScore == null
                              ? 'WoT pending'
                              : 'WoT ${wotScore!.toStringAsFixed(1)}',
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _MetaChip extends StatelessWidget {
  const _MetaChip({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(label, style: Theme.of(context).textTheme.labelSmall),
    );
  }
}
