import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/saved_posts_provider.dart';
import '../../shared/models/local_event.dart';
import '../../shared/models/post.dart';
import '../../shared/widgets/async_screen_view.dart';
import '../../shared/widgets/data_refresh_button.dart';
import '../../shared/theme/app_theme.dart';
import '../events/event_card.dart';
import '../events/event_details_screen.dart';
import 'widgets/post_card.dart';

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
        actions: [
          DataRefreshButton(
            onRefresh: () => ref.read(savedPostsProvider.notifier).refresh(),
          ),
        ],
      ),
      body: AsyncScreenView(
        value: saved.toViewValue(),
        onRetry: () => ref.read(savedPostsProvider.notifier).refresh(),
        emptyMessage: l10n.savedScreenEmpty,
        data: (context, items) => RefreshIndicator(
          onRefresh: () => ref.read(savedPostsProvider.notifier).refresh(),
          child: ListView.separated(
            itemCount: items.length,
            separatorBuilder: (_, _) => const SizedBox(height: 4),
            itemBuilder: (context, index) {
              final item = items[index];
              if (item is LocalEvent) {
                return EventCard(
                  event: item,
                  onOpen: () => Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      builder: (_) => EventDetailsScreen(eventId: item.id),
                    ),
                  ),
                );
              }
              return PostCard(post: item as Post);
            },
          ),
        ),
      ),
    );
  }
}
