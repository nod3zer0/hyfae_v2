import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../models/post.dart';
import '../providers/related_posts_provider.dart';

/// The tag-driven related-posts rail — one horizontal strip of candidates
/// matching this post's/composer's tag set, ranked by per-tag trust against
/// the viewer's follow graph (shelf-mentions spec story 4-8). The backend's
/// `post.related` does the ranking + the follow-scope; this widget is the
/// presentation only.
///
/// Shown both live in the composer (while the user is adding tags) and
/// under a published post — the same widget, keyed off the same provider;
/// composer-days have no [postId], published-day rails exclude the post
/// they're under via the key the caller passes.
class RelatedPostsRail extends ConsumerWidget {
  const RelatedPostsRail({
    super.key,
    required this.tags,
    this.postId,
    this.onOpenPost,
  });

  final List<String> tags;
  final String? postId;
  final void Function(Post post)? onOpenPost;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (tags.isEmpty) {
      // No tag, no rail — the op would return a zero-match list anyway;
      // guarding here is one less roundtrip and one less header.
      return const SizedBox.shrink();
    }
    final key = RelatedPostsKey(tags: List<String>.unmodifiable(tags), postId: postId);
    final rail = ref.watch(relatedPostsProvider(key));
    return rail.when(
      loading: () => const Padding(
        padding: EdgeInsets.symmetric(vertical: 8),
        child: SizedBox(
          height: 18, width: 18,
          child: CircularProgressIndicator(strokeWidth: 1.5),
        ),
      ),
      error: (err, st) => Padding(
        padding: const EdgeInsets.symmetric(vertical: 4),
        child: Text(
          AppLocalizations.of(context).relatedLookupFailed('$err'),
          style: TextStyle(fontSize: 11, color: Theme.of(context).colorScheme.error),
        ),
      ),
      data: (posts) {
        if (posts.isEmpty) {
          return const SizedBox.shrink();
        }
        return Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(
              AppLocalizations.of(context).relatedRailHeader,
              style: const TextStyle(fontSize: 11, color: Color(0xFF888888)),
            ),
            const SizedBox(height: 6),
            SizedBox(
              height: 96,
              child: ListView.separated(
                scrollDirection: Axis.horizontal,
                itemCount: posts.length,
                separatorBuilder: (_, __) => const SizedBox(width: 8),
                itemBuilder: (ctx, i) {
                  final entry = posts[i];
                  return _RelatedChip(
                    post: entry.post,
                    score: entry.score,
                    onTap: onOpenPost == null ? null : () => onOpenPost!(entry.post),
                  );
                },
              ),
            ),
          ],
        );
      },
    );
  }
}

class _RelatedChip extends StatelessWidget {
  const _RelatedChip({required this.post, required this.score, this.onTap});

  final Post post;
  final double score;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final String nickname = (post.author.nickname ?? '').isNotEmpty
        ? post.author.nickname!
        : (post.author.pubkey.length > 8
            ? '${post.author.pubkey.substring(0, 8)}…'
            : post.author.pubkey);
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(8),
      child: Container(
        width: 200,
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
        decoration: BoxDecoration(
          color: theme.colorScheme.surfaceContainerHighest.withValues(alpha: 0.4),
          borderRadius: BorderRadius.circular(8),
          border: Border.all(
            color: theme.colorScheme.outlineVariant.withValues(alpha: 0.4),
            width: 0.5,
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Text(
              nickname,
              style: theme.textTheme.labelSmall?.copyWith(
                color: theme.colorScheme.primary,
              ),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
            const SizedBox(height: 2),
            Text(
              post.content,
              style: theme.textTheme.bodySmall?.copyWith(fontSize: 10),
              maxLines: 3,
              overflow: TextOverflow.ellipsis,
            ),
          ],
        ),
      ),
    );
  }
}
