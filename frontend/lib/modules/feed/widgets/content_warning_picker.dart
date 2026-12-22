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
  final TextEditingController _search = TextEditingController();
  bool _adding = false;

  @override
  void dispose() {
    _custom.dispose();
    _search.dispose();
    super.dispose();
  }

  void _add(String text, Map<String, String> synonyms) {
    final category = canonicalCwCategory(text, synonyms);
    if (category.isEmpty) return;
    widget.onSelected(category);
    setState(() {
      _adding = false;
      _custom.clear();
    });
  }

  Widget _chip(String category, AppLocalizations l10n) {
    final canonical = widget.selected.contains(category);
    return ChoiceChip(
      label: Text(cwCategoryLabel(l10n, category)),
      selected: canonical,
      onSelected: (_) => canonical
          ? widget.onDeselected(category)
          : widget.onSelected(category),
    );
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
    final query = normalizeCwCategory(_search.text);
    final standards = standardCwCategories
        .where(
          (category) =>
              query.isEmpty ||
              category.contains(query) ||
              cwCategoryLabel(l10n, category).toLowerCase().contains(query),
        )
        .toList(growable: false);
    final customs = custom
        .where((category) => query.isEmpty || category.contains(query))
        .toList(growable: false);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(l10n.moderationCwSection, style: HyfaeText.label),
        const SizedBox(height: HyfaeTokens.space1),
        TextField(
          controller: _search,
          decoration: InputDecoration(
            hintText: l10n.moderationCwSearchHint,
            isDense: true,
            prefixIcon: const Icon(Icons.search, size: 18),
          ),
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: HyfaeTokens.space2),
        if (query.isNotEmpty)
          Wrap(
            spacing: HyfaeTokens.space2,
            runSpacing: HyfaeTokens.space1,
            children: [
              for (final category in [...standards, ...customs])
                _chip(category, l10n),
            ],
          )
        else ...[
          for (final group in CwGroup.values)
            if (standardCwDefinitions.any(
              (definition) => definition.group == group,
            ))
              ExpansionTile(
                tilePadding: EdgeInsets.zero,
                childrenPadding: EdgeInsets.zero,
                dense: true,
                title: Text(
                  cwGroupLabel(l10n, group),
                  style: HyfaeText.bodySmall,
                ),
                children: [
                  Align(
                    alignment: Alignment.centerLeft,
                    child: Wrap(
                      spacing: HyfaeTokens.space2,
                      runSpacing: HyfaeTokens.space1,
                      children: [
                        for (final definition in standardCwDefinitions.where(
                          (item) => item.group == group,
                        ))
                          _chip(definition.category, l10n),
                      ],
                    ),
                  ),
                ],
              ),
          if (custom.isNotEmpty)
            ExpansionTile(
              initiallyExpanded: true,
              tilePadding: EdgeInsets.zero,
              childrenPadding: EdgeInsets.zero,
              dense: true,
              title: Text(
                l10n.moderationCwSeenSection,
                style: HyfaeText.bodySmall,
              ),
              children: [
                Align(
                  alignment: Alignment.centerLeft,
                  child: Wrap(
                    spacing: HyfaeTokens.space2,
                    runSpacing: HyfaeTokens.space1,
                    children: [
                      for (final category in custom) _chip(category, l10n),
                    ],
                  ),
                ),
              ],
            ),
        ],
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
                  onSubmitted: (text) => _add(text, synonyms),
                ),
              ),
              IconButton(
                tooltip: l10n.moderationCwAdd,
                onPressed: () => _add(_custom.text, synonyms),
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
