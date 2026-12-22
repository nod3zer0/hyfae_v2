import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/providers/cw_categories_provider.dart';
import '../../../shared/providers/cw_preferences_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../../moderation/content_warning_vocabulary.dart';

export '../../moderation/content_warning_vocabulary.dart'
    show normalizeCwCategory;

class ContentWarningPicker extends ConsumerStatefulWidget {
  const ContentWarningPicker({
    super.key,
    required this.selected,
    required this.onSelected,
    required this.onDeselected,
  });

  final Set<String> selected;
  final ValueChanged<String> onSelected;
  final ValueChanged<String> onDeselected;

  @override
  ConsumerState<ContentWarningPicker> createState() =>
      _ContentWarningPickerState();
}

class _ContentWarningPickerState extends ConsumerState<ContentWarningPicker> {
  final TextEditingController _custom = TextEditingController();
  bool _adding = false;

  @override
  void dispose() {
    _custom.dispose();
    super.dispose();
  }

  void _addCustom(String text, Map<String, String> synonyms) {
    final category = canonicalCwCategory(text, synonyms);
    if (category.isEmpty) return;
    widget.onSelected(category);
    setState(() {
      _adding = false;
      _custom.clear();
    });
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final seen =
        ref.watch(seenCwCategoriesProvider).value ?? const <SeenCwCategory>[];
    final synonyms =
        ref.watch(cwPreferencesProvider).value?.synonyms ??
        const <String, String>{};
    final custom =
        <String>{
          for (final item in seen) canonicalCwCategory(item.category, synonyms),
          ...widget.selected,
        }..removeWhere(
          (category) =>
              category.isEmpty || standardCwCategories.contains(category),
        );
    final categories = <String>[...standardCwCategories, ...custom];

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(l10n.moderationCwSection, style: HyfaeText.label),
        if (widget.selected.isNotEmpty) ...[
          const SizedBox(height: HyfaeTokens.space1),
          Wrap(
            spacing: HyfaeTokens.space2,
            runSpacing: HyfaeTokens.space1,
            children: [
              for (final category in widget.selected)
                InputChip(
                  label: Text(cwCategoryLabel(l10n, category)),
                  selected: true,
                  showCheckmark: true,
                  onDeleted: () => widget.onDeselected(category),
                ),
            ],
          ),
        ],
        const SizedBox(height: HyfaeTokens.space1),
        DropdownButtonFormField<String>(
          isExpanded: true,
          decoration: InputDecoration(
            labelText: l10n.moderationCwSelectCategory,
            border: const OutlineInputBorder(),
            isDense: true,
          ),
          hint: Text(l10n.moderationCwSelectCategory),
          items: [
            for (final category in categories)
              DropdownMenuItem<String>(
                value: category,
                enabled: !widget.selected.contains(category),
                child: Text(cwCategoryLabel(l10n, category)),
              ),
          ],
          onChanged: (category) {
            if (category != null) widget.onSelected(category);
          },
        ),
        if (_adding)
          Row(
            children: [
              Expanded(
                child: TextField(
                  controller: _custom,
                  autofocus: true,
                  decoration: InputDecoration(
                    hintText: l10n.moderationCwCustomHint,
                    border: const OutlineInputBorder(),
                    isDense: true,
                  ),
                  onSubmitted: (text) => _addCustom(text, synonyms),
                ),
              ),
              IconButton(
                tooltip: l10n.moderationCwAdd,
                onPressed: () => _addCustom(_custom.text, synonyms),
                icon: const Icon(Icons.check, color: HyfaeTokens.accent),
              ),
            ],
          )
        else
          TextButton.icon(
            onPressed: () => setState(() => _adding = true),
            icon: const Icon(Icons.add, size: 18),
            label: Text(l10n.moderationCwAdd),
          ),
      ],
    );
  }
}
