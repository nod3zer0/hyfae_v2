import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import 'connected_providers.dart';
import 'connected_widgets.dart';
import 'curated_list_detail_screen.dart';
import 'curated_list_editor_sheet.dart';

class CuratedListsScreen extends ConsumerWidget {
  const CuratedListsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final async = ref.watch(curatedListsProvider);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.curatedListsTitle)),
      floatingActionButton: FloatingActionButton(
        tooltip: l10n.listCreateTitle,
        onPressed: () => CuratedListEditorSheet.show(context),
        child: const Icon(Icons.add),
      ),
      body: async.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(
          child: TextButton(
            onPressed: () => ref.invalidate(curatedListsProvider),
            child: Text(l10n.commonRetry),
          ),
        ),
        data: (lists) {
          if (lists.isEmpty) {
            return Center(
              child: Padding(
                padding: const EdgeInsets.all(HyfaeTokens.space4),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(l10n.curatedListsEmpty, style: HyfaeText.heading),
                    const SizedBox(height: HyfaeTokens.space2),
                    Text(
                      l10n.curatedListsEmptyExplainer,
                      textAlign: TextAlign.center,
                      style: HyfaeText.bodySmall.copyWith(
                        color: HyfaeTokens.textSecondary,
                      ),
                    ),
                  ],
                ),
              ),
            );
          }
          return ListView.separated(
            padding: const EdgeInsets.all(HyfaeTokens.space3),
            itemCount: lists.length,
            separatorBuilder: (_, _) =>
                const SizedBox(height: HyfaeTokens.space3),
            itemBuilder: (context, index) {
              final list = lists[index];
              return ConnectedSection(
                title: list.name,
                subtitle: list.scope,
                onTap: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => CuratedListDetailScreen(
                      listRef: CuratedListRef(
                        author: list.author,
                        listId: list.listId,
                      ),
                    ),
                  ),
                ),
                children: [
                  const SizedBox(height: HyfaeTokens.space2),
                  Text(
                    l10n.curatedListEntriesCount(list.entries.length),
                    style: HyfaeText.bodySmall,
                  ),
                  if (list.subscription.isNotEmpty)
                    Text(
                      l10n.curatedListSubscription(list.subscription),
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textSecondary,
                      ),
                    ),
                ],
              );
            },
          );
        },
      ),
    );
  }
}
