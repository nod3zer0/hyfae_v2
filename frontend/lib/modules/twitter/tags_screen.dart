import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/tag_counts_provider.dart';
import '../../shared/theme/app_theme.dart';
import 'twitter_feed_screen.dart';

/// The tags screen (ui-redesign, grilling settled 2026-11-19): the
/// drawer's Tags section opens here. Tags are this network's
/// subreddits - the census over held posts, most-used first, blocked
/// rows struck - and a tap opens that tag's feed slice (the search
/// screen's push-the-feed pattern: a tag feed is a slice of the feed
/// screen, not its own route).
class TagsScreen extends ConsumerWidget {
  const TagsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final counts = ref.watch(tagCountsProvider(''));
    return Scaffold(
      backgroundColor: HyfaeTokens.surface,
      appBar: AppBar(
        backgroundColor: HyfaeTokens.surface,
        title: Text(l10n.drawerTags, style: HyfaeText.title),
      ),
      body: counts.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(
          child: Padding(
            padding: const EdgeInsets.all(HyfaeTokens.space4),
            child: Text(
              l10n.evidencePickerLoadFailed('$error'),
              style: const TextStyle(
                color: HyfaeColors.textMuted,
                fontSize: 13,
              ),
            ),
          ),
        ),
        data: (rows) {
          final visible = rows
              .where((TagCountView row) => !row.blocked)
              .toList(growable: false);
          if (visible.isEmpty) {
            return Center(
              child: Padding(
                padding: const EdgeInsets.all(HyfaeTokens.space4),
                child: Text(
                  l10n.tagsScreenEmpty,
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
            onRefresh: () async => ref.invalidate(tagCountsProvider('')),
            child: ListView.separated(
              itemCount: visible.length,
              separatorBuilder: (_, _) => const Divider(height: 1),
              itemBuilder: (context, index) {
                final TagCountView row = visible[index];
                return ListTile(
                  leading: const Icon(Icons.tag, color: HyfaeColors.textMuted),
                  title: Text(
                    row.displayTag ?? '#${row.tag}',
                    style: const TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 14,
                    ),
                  ),
                  trailing: Text(
                    l10n.tagCountPosts(row.count),
                    style: const TextStyle(
                      color: HyfaeTokens.textSecondary,
                      fontSize: 12,
                    ),
                  ),
                  onTap: () => Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      builder: (_) => TwitterFeedScreen(initialTag: row.tag),
                      settings: const RouteSettings(name: 'tag-slice'),
                    ),
                  ),
                );
              },
            ),
          );
        },
      ),
    );
  }
}
