import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/models/post.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/providers/saved_posts_provider.dart';

/// The evidence picker (pins-and-saves ticket 03): a full-height sheet
/// listing one author's held posts and comments as multi-select rows.
/// Opened from the report sheet's author target, it returns the set of
/// note ids the flagger marked as what their flag concerns.
///
/// The list reads this node's store - the same held rows the profile
/// page lists - through post.personContent (posts and comments capped
/// per kind). An author with no held content here renders the empty
/// note: the flag fires alone, evidence is optional by design.
class EvidencePickerSheet extends ConsumerStatefulWidget {
  const EvidencePickerSheet({super.key, required this.authorPubkey});

  final String authorPubkey;

  /// Opens the picker and returns the selected note ids (empty set when
  /// the flagger closed it without selecting - evidence stays optional).
  static Future<Set<String>> show(BuildContext context, String authorPubkey) {
    return showModalBottomSheet<Set<String>>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      backgroundColor: HyfaeColors.card,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(16)),
      ),
      builder: (_) => EvidencePickerSheet(authorPubkey: authorPubkey),
    ).then((value) => value ?? <String>{});
  }

  @override
  ConsumerState<EvidencePickerSheet> createState() =>
      _EvidencePickerSheetState();
}

class _EvidencePickerSheetState extends ConsumerState<EvidencePickerSheet> {
  final Set<String> _selected = <String>{};

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final content = ref.watch(personContentProvider(widget.authorPubkey));
    return SizedBox(
      height: MediaQuery.heightOf(context) * 0.85,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 16, 16, 8),
            child: Row(
              children: <Widget>[
                Expanded(
                  child: Text(
                    l10n.evidencePickerTitle,
                    style: const TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 16,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ),
                Text(
                  l10n.evidencePickerCount(_selected.length),
                  style: const TextStyle(
                    color: HyfaeColors.textMuted,
                    fontSize: 13,
                  ),
                ),
              ],
            ),
          ),
          const Divider(height: 1),
          Expanded(
            child: content.when(
              loading: () => const Center(child: CircularProgressIndicator()),
              error: (error, _) => Padding(
                padding: const EdgeInsets.all(16),
                child: Text(
                  l10n.evidencePickerLoadFailed('$error'),
                  style: const TextStyle(
                    color: HyfaeColors.textMuted,
                    fontSize: 13,
                  ),
                ),
              ),
              data: (content) {
                final rows = <(Post, bool)>[
                  for (final note in content.posts) (note, true),
                  for (final note in content.comments) (note, false),
                ];
                if (rows.isEmpty) {
                  return Padding(
                    padding: const EdgeInsets.all(16),
                    child: Text(
                      l10n.evidencePickerEmpty,
                      style: const TextStyle(
                        color: HyfaeColors.textMuted,
                        fontSize: 13,
                      ),
                    ),
                  );
                }
                return ListView.builder(
                  itemCount: rows.length,
                  itemBuilder: (context, index) {
                    final (item, isPost) = rows[index];
                    final selected = _selected.contains(item.id);
                    return CheckboxListTile(
                      value: selected,
                      controlAffinity: ListTileControlAffinity.leading,
                      title: Text(
                        item.content,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          color: HyfaeColors.text,
                          fontSize: 13,
                        ),
                      ),
                      subtitle: Text(
                        isPost
                            ? l10n.evidencePickerKindPost
                            : l10n.evidencePickerKindComment,
                        style: const TextStyle(
                          color: HyfaeColors.textMuted,
                          fontSize: 11,
                        ),
                      ),
                      onChanged: (checked) {
                        setState(() {
                          if (checked ?? false) {
                            _selected.add(item.id);
                          } else {
                            _selected.remove(item.id);
                          }
                        });
                      },
                    );
                  },
                );
              },
            ),
          ),
          const Divider(height: 1),
          Padding(
            padding: const EdgeInsets.all(12),
            child: Row(
              children: <Widget>[
                Expanded(
                  child: OutlinedButton(
                    onPressed: () => Navigator.of(context).pop(<String>{}),
                    child: Text(l10n.commonCancel),
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: FilledButton(
                    onPressed: () =>
                        Navigator.of(context).pop(Set<String>.of(_selected)),
                    child: Text(l10n.evidencePickerDone(_selected.length)),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
