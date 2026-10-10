import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/post.dart';
import '../../shared/theme/app_theme.dart';
import '../providers/shelf_provider.dart';

/// One author's public activity page — the shelf (story 2/3). Renders the
/// author's posts as a vertical list, newest first, optionally scoped to a
/// single [tag] filter (the dropdown lives on the caller). Ships as a
/// widget so the profile screen's Posts tab and any other surface can
/// host a shelf without re-deriving the same code.
class ShelfList extends ConsumerWidget {
  const ShelfList({
    super.key,
    required this.author,
    this.tag,
    this.onOpenPost,
  });

  final String author;
  final String? tag;
  final void Function(Post post)? onOpenPost;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final shelf = ref.watch(shelfProvider(ShelfKey(author: author, tag: tag)));
    return shelf.when(
      loading: () => const Padding(
        padding: EdgeInsets.all(24),
        child: Center(
          child: CircularProgressIndicator(color: HyfaeColors.accent),
        ),
      ),
      error: (err, st) => Padding(
        padding: const EdgeInsets.all(24),
        child: Text(
          l10n.shelfLoadFailed('$err'),
          style: const TextStyle(color: HyfaeColors.red, fontSize: 12),
        ),
      ),
      data: (posts) {
        if (posts.isEmpty) {
          return Padding(
            padding: const EdgeInsets.all(24),
            child: Center(
              child: Text(
                tag == null ? l10n.shelfEmpty : l10n.shelfEmptyTagged(tag!),
                style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
              ),
            ),
          );
        }
        return Column(
          children: <Widget>[
            for (final post in posts)
              _ShelfRow(
                post: post,
                onOpen: onOpenPost == null ? null : () => onOpenPost!(post),
              ),
          ],
        );
      },
    );
  }
}

class _ShelfRow extends StatelessWidget {
  const _ShelfRow({required this.post, this.onOpen});

  final Post post;
  final VoidCallback? onOpen;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final String nickname = (post.author.nickname ?? '').isNotEmpty
        ? post.author.nickname!
        : (post.author.pubkey.length > 8
            ? '${post.author.pubkey.substring(0, 8)}…'
            : post.author.pubkey);
    return InkWell(
      onTap: onOpen,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(
              nickname,
              style: theme.textTheme.labelSmall?.copyWith(
                color: theme.colorScheme.primary,
                fontWeight: FontWeight.w600,
              ),
            ),
            const SizedBox(height: 4),
            Text(
              post.content,
              style: theme.textTheme.bodySmall,
              maxLines: 3,
              overflow: TextOverflow.ellipsis,
            ),
            if (post.tags.isNotEmpty) ...[
              const SizedBox(height: 4),
              Wrap(
                spacing: 4,
                children: post.tags.map((tag) {
                  return Text(
                    '#$tag',
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: theme.colorScheme.primary.withValues(alpha: 0.6),
                    ),
                  );
                }).toList(),
              ),
            ],
          ],
        ),
      ),
    );
  }
}
