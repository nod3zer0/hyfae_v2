import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/saved_posts_provider.dart';
import '../../shared/theme/app_theme.dart';
import 'widgets/twitter_post_card.dart';

/// The saved-posts screen (pins-and-saves ticket 02): the drawer's
/// Saved section. Saved posts are local custody - this node's store,
/// protected from author deletions through the deletion-ask flow - so
/// the list is the reader's own shelf, newest save first, rendered
/// with the standard card.
class SavedScreen extends ConsumerWidget {
  const SavedScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final saved = ref.watch(savedPostsProvider);
    return Scaffold(
      backgroundColor: HyfaeTokens.surface,
      appBar: AppBar(
        backgroundColor: HyfaeTokens.surface,
        title: Text(l10n.savedScreenTitle, style: HyfaeText.title),
      ),
      body: saved.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(
          child: Padding(
            padding: const EdgeInsets.all(HyfaeTokens.space4),
            child: Text(
              l10n.savedScreenLoadFailed('$error'),
              style: const TextStyle(
                color: HyfaeColors.textMuted,
                fontSize: 13,
              ),
            ),
          ),
        ),
        data: (posts) {
          if (posts.isEmpty) {
            return Center(
              child: Padding(
                padding: const EdgeInsets.all(HyfaeTokens.space4),
                child: Text(
                  l10n.savedScreenEmpty,
                  textAlign: TextAlign.center,
                  style: const TextStyle(
                    color: HyfaeColors.textMuted,
                    fontSize: 13,
                  ),
                ),
              ),
            );
          }
          return RefreshIndicator(
            onRefresh: () async => ref.invalidate(savedPostsProvider),
            child: ListView.separated(
              itemCount: posts.length,
              separatorBuilder: (_, _) => const SizedBox(height: 4),
              itemBuilder: (context, index) =>
                  TwitterPostCard(post: posts[index]),
            ),
          );
        },
      ),
    );
  }
}
