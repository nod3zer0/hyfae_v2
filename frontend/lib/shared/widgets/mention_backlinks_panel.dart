import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../models/post.dart';
import '../providers/post_mentions_provider.dart';

/// A reader-facing panel under a post: "N posts mention this" (story 17).
/// Off the panel being collapsible there's nothing here beyond the backend's
/// `post.mentions` op; the count badge is the panel's compact state.
class MentionBacklinksPanel extends ConsumerWidget {
  const MentionBacklinksPanel({super.key, required this.postId, this.onOpenPost});

  final String postId;
  final void Function(Post post)? onOpenPost;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final links = ref.watch(postMentionBacklinksProvider(postId));
    return links.when(
      loading: () => const SizedBox.shrink(),
      error: (err, st) => const SizedBox.shrink(),
      data: (posts) {
        if (posts.isEmpty) return const SizedBox.shrink();
        return ExpansionTile(
          tilePadding: EdgeInsets.zero,
          childrenPadding: const EdgeInsets.only(bottom: 8),
          title: Text(
            AppLocalizations.of(context).mentionedByCount(posts.length),
            style: TextStyle(
              fontSize: 11,
              color: Theme.of(context).colorScheme.primary,
            ),
          ),
          children: posts.take(6).map((post) {
            final String rawNickname = post.author.nickname ?? '';
            final String nickname = rawNickname.isNotEmpty
                ? rawNickname
                : (post.author.pubkey.length > 8
                    ? '${post.author.pubkey.substring(0, 8)}…'
                    : post.author.pubkey);
            return ListTile(
              dense: true,
              visualDensity: VisualDensity.compact,
              leading: const Icon(Icons.link, size: 14),
              title: Text(
                nickname,
                style: const TextStyle(fontSize: 12),
              ),
              subtitle: Text(
                post.content,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(fontSize: 11),
              ),
              onTap: onOpenPost == null ? null : () => onOpenPost!(post),
            );
          }).toList(),
        );
      },
    );
  }
}
