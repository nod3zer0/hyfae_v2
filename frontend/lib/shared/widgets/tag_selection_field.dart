import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/feed/widgets/tag_alias_sheet.dart';
import '../../shared/providers/topic_provider.dart';
import '../../shared/theme/app_theme.dart';

/// The composer's tag picker, shared with event creation: recent-tag
/// suggestions, free-text tags, multi-pick, and removable selected chips.
class TagSelectionField extends ConsumerStatefulWidget {
  const TagSelectionField({
    super.key,
    required this.selectedTags,
    required this.onChanged,
    required this.addButtonLabel,
    required this.searchHint,
    this.allowAliases = false,
  });

  final List<String> selectedTags;
  final ValueChanged<List<String>> onChanged;
  final String addButtonLabel;
  final String searchHint;
  final bool allowAliases;

  @override
  ConsumerState<TagSelectionField> createState() => _TagSelectionFieldState();
}

class _TagSelectionFieldState extends ConsumerState<TagSelectionField> {
  final _searchController = TextEditingController();
  bool _searching = false;

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  void _addTag(String value) {
    final normalized = value.trim().toLowerCase();
    if (normalized.isEmpty || widget.selectedTags.contains(normalized)) return;
    widget.onChanged([...widget.selectedTags, normalized]);
    _searchController.clear();
    setState(() {});
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final recentTags = ref.watch(tagSuggestionsProvider);
    final query = _searchController.text.trim().toLowerCase();
    final filtered = query.isEmpty
        ? recentTags
        : recentTags.where((tag) => tag.contains(query)).toList();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (widget.selectedTags.isNotEmpty) ...[
          Wrap(
            spacing: 6,
            runSpacing: 4,
            children: [
              for (final tag in widget.selectedTags)
                GestureDetector(
                  onLongPress: widget.allowAliases
                      ? () => TagAliasSheet.show(context, seedTag: tag)
                      : null,
                  child: Chip(
                    label: Text(
                      '#$tag',
                      style: const TextStyle(
                        color: HyfaeColors.accent,
                        fontSize: 11,
                      ),
                    ),
                    deleteIcon: const Icon(Icons.close, size: 14),
                    deleteIconColor: HyfaeColors.textMuted,
                    onDeleted: () => widget.onChanged(
                      widget.selectedTags
                          .where((selected) => selected != tag)
                          .toList(growable: false),
                    ),
                    backgroundColor: HyfaeColors.accentDim,
                    side: BorderSide(
                      color: HyfaeColors.accent.withValues(alpha: 0.3),
                    ),
                    visualDensity: VisualDensity.compact,
                  ),
                ),
            ],
          ),
          const SizedBox(height: 8),
        ],
        if (_searching) ...[
          TextField(
            controller: _searchController,
            autofocus: true,
            onChanged: (_) => setState(() {}),
            onSubmitted: (value) {
              if (value.trim().isNotEmpty) {
                _addTag(value);
              } else {
                setState(() => _searching = false);
              }
            },
            style: const TextStyle(color: HyfaeColors.text, fontSize: 12),
            decoration: InputDecoration(
              hintText: widget.searchHint,
              hintStyle: const TextStyle(
                color: HyfaeColors.textMuted,
                fontSize: 12,
              ),
              prefixIcon: const Icon(
                Icons.tag,
                size: 16,
                color: HyfaeColors.textMuted,
              ),
              suffixIcon: IconButton(
                icon: const Icon(Icons.close, size: 16),
                onPressed: () => setState(() {
                  _searching = false;
                  _searchController.clear();
                }),
              ),
              isDense: true,
              contentPadding: const EdgeInsets.symmetric(
                vertical: 8,
                horizontal: 12,
              ),
              border: OutlineInputBorder(
                borderRadius: BorderRadius.circular(8),
                borderSide: const BorderSide(color: HyfaeColors.border),
              ),
              enabledBorder: OutlineInputBorder(
                borderRadius: BorderRadius.circular(8),
                borderSide: const BorderSide(color: HyfaeColors.border),
              ),
              focusedBorder: OutlineInputBorder(
                borderRadius: BorderRadius.circular(8),
                borderSide: const BorderSide(color: HyfaeColors.accent),
              ),
            ),
          ),
          if (filtered.isNotEmpty || query.isNotEmpty) ...[
            const SizedBox(height: 4),
            Container(
              constraints: const BoxConstraints(maxHeight: 150),
              decoration: BoxDecoration(
                color: HyfaeColors.card,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: HyfaeColors.border, width: 0.5),
              ),
              child: Material(
                color: Colors.transparent,
                child: ListView(
                  shrinkWrap: true,
                  padding: EdgeInsets.zero,
                  children: [
                    ...filtered
                        .where((tag) => !widget.selectedTags.contains(tag))
                        .take(8)
                        .map(
                          (tag) => ListTile(
                            dense: true,
                            visualDensity: VisualDensity.compact,
                            title: Text(
                              '#$tag',
                              style: const TextStyle(
                                color: HyfaeColors.text,
                                fontSize: 12,
                              ),
                            ),
                            onTap: () => _addTag(tag),
                          ),
                        ),
                    if (query.isNotEmpty &&
                        !widget.selectedTags.contains(query))
                      ListTile(
                        dense: true,
                        visualDensity: VisualDensity.compact,
                        leading: const Icon(
                          Icons.add,
                          size: 14,
                          color: HyfaeColors.accent,
                        ),
                        title: Text(
                          l10n.composeAddTag(query),
                          style: const TextStyle(
                            color: HyfaeColors.accent,
                            fontSize: 12,
                          ),
                        ),
                        onTap: () => _addTag(query),
                      ),
                  ],
                ),
              ),
            ),
          ],
          const SizedBox(height: 8),
        ] else
          InkWell(
            onTap: () => setState(() => _searching = true),
            borderRadius: BorderRadius.circular(8),
            child: Container(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
              decoration: BoxDecoration(
                color: HyfaeColors.card,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: HyfaeColors.border, width: 0.5),
              ),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  const Icon(Icons.tag, size: 14, color: HyfaeColors.textMuted),
                  const SizedBox(width: 6),
                  Text(
                    widget.addButtonLabel,
                    style: const TextStyle(
                      fontSize: 11,
                      color: HyfaeColors.textMuted,
                    ),
                  ),
                ],
              ),
            ),
          ),
      ],
    );
  }
}
