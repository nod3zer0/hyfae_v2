import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'connected_providers.dart';

Future<Set<CuratedListRef>> showCuratedListPicker(
  BuildContext context, {
  Set<CuratedListRef> selected = const {},
}) async {
  final result = await showModalBottomSheet<Set<CuratedListRef>>(
    context: context,
    isScrollControlled: true,
    showDragHandle: true,
    builder: (_) => _CuratedListPicker(selected: selected),
  );
  return result ?? <CuratedListRef>{};
}

class _CuratedListPicker extends ConsumerStatefulWidget {
  const _CuratedListPicker({required this.selected});
  final Set<CuratedListRef> selected;
  @override
  ConsumerState<_CuratedListPicker> createState() => _CuratedListPickerState();
}

class _CuratedListPickerState extends ConsumerState<_CuratedListPicker> {
  late final Set<CuratedListRef> _selected = {...widget.selected};

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final async = ref.watch(curatedListsProvider);
    return SafeArea(
      child: Padding(
        padding: EdgeInsets.only(
          left: HyfaeTokens.space4,
          right: HyfaeTokens.space4,
          bottom: MediaQuery.viewInsetsOf(context).bottom + HyfaeTokens.space4,
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(l10n.listPickerTitle, style: HyfaeText.title),
            const SizedBox(height: HyfaeTokens.space2),
            Flexible(
              child: async.when(
                loading: () => const SizedBox(
                  height: 160,
                  child: Center(child: CircularProgressIndicator()),
                ),
                error: (error, _) => TextButton(
                  onPressed: () => ref.invalidate(curatedListsProvider),
                  child: Text(l10n.commonRetry),
                ),
                data: (lists) {
                  if (lists.isEmpty) {
                    return Padding(
                      padding: const EdgeInsets.all(HyfaeTokens.space3),
                      child: Text(l10n.listPickerEmpty),
                    );
                  }
                  return ListView.builder(
                    shrinkWrap: true,
                    itemCount: lists.length,
                    itemBuilder: (context, index) {
                      final list = lists[index];
                      final listRef = CuratedListRef(
                        author: list.author,
                        listId: list.listId,
                      );
                      return CheckboxListTile(
                        contentPadding: EdgeInsets.zero,
                        value: _selected.contains(listRef),
                        title: Text(list.name),
                        subtitle: Text(list.scope),
                        onChanged: (checked) => setState(() {
                          if (checked == true) {
                            _selected.add(listRef);
                          } else {
                            _selected.remove(listRef);
                          }
                        }),
                      );
                    },
                  );
                },
              ),
            ),
            const SizedBox(height: HyfaeTokens.space2),
            FilledButton(
              onPressed: () => Navigator.of(context).pop(_selected),
              child: Text(l10n.commonSave),
            ),
          ],
        ),
      ),
    );
  }
}

Future<int> proposeReportToLists(
  WidgetRef ref, {
  required String reportEventId,
  required Set<CuratedListRef> lists,
  String action = 'add',
  String reason = '',
}) async {
  var completed = 0;
  Object? lastError;
  for (final list in lists) {
    try {
      await connectedModerationCommand(
        ref,
        operation: BackendEndpoints.moderationCuratedListPropose,
        payload: {
          'author': list.author,
          'listId': list.listId,
          'reportEventId': reportEventId,
          'action': action,
          'reason': reason,
        },
      );
      completed++;
      ref.invalidate(curatedListDetailProvider(list));
    } catch (error) {
      lastError = error;
    }
  }
  ref.invalidate(curatedListsProvider);
  ref.invalidate(reportDetailProvider(reportEventId));
  if (completed != lists.length && lastError != null) {
    throw lastError;
  }
  return completed;
}
