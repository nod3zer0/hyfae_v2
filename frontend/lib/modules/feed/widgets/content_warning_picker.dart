import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/providers/cw_categories_provider.dart';
import '../../../shared/theme/app_theme.dart';

String normalizeCwCategory(String input) => input
    .trim()
    .toLowerCase()
    .replaceAll(RegExp(r'\s+'), '-')
    .replaceFirst(RegExp(r'^cw-'), '');

/// CW/category choice, not prose reason (moderation-ux 01). A single
/// flag can carry only one category. Seen values come from this device's
/// held labels; starters remain available on a cold node. "Add" always
/// selects the normalized existing/new category and never duplicates it.
class ContentWarningPicker extends ConsumerStatefulWidget {
  const ContentWarningPicker({
    super.key,
    required this.selected,
    required this.onSelected,
    required this.onDeselected,
  });

  /// The picked categories (multi-CW: a post can carry several
  /// warnings — gore AND flashing — each becoming its own cw-* label
  /// on submit).
  final Set<String> selected;

  /// Adds one category to the picked set.
  final ValueChanged<String> onSelected;

  /// Removes one category from the picked set.
  final ValueChanged<String> onDeselected;

  @override
  ConsumerState<ContentWarningPicker> createState() =>
      _ContentWarningPickerState();
}

class _ContentWarningPickerState extends ConsumerState<ContentWarningPicker> {
  final TextEditingController _controller = TextEditingController();
  bool _adding = false;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  void _add(String text) {
    final String category = normalizeCwCategory(text);
    if (category.isEmpty) return;
    // Collision is a selection, not an error/card: the user explicitly
    // asked not to hear "this already exists" for an identical category.
    widget.onSelected(category);
    setState(() {
      _adding = false;
      _controller.clear();
    });
  }

  String _label(String category, AppLocalizations l10n) => switch (category) {
    'violence' => l10n.moderationReasonCwViolence,
    'gore' => l10n.moderationReasonCwGore,
    'sexual' => l10n.moderationReasonCwSexual,
    _ => category,
  };

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<SeenCwCategory> seen =
        ref.watch(seenCwCategoriesProvider).value ?? const <SeenCwCategory>[];
    final Map<String, bool> names = <String, bool>{
      'violence': true,
      'gore': true,
      'sexual': true,
    };
    for (final SeenCwCategory item in seen) {
      final String normalized = normalizeCwCategory(item.category);
      if (normalized.isNotEmpty) names[normalized] = true;
      if (names.length == 8) break;
    }
    // The pending selection the typed category names is part of the
    // display set even before any label exists to be "seen": _add
    // selects it, but a category this device has never held would then
    // vanish from the Wrap (the seen list only carries held labels) —
    // the user taps +, types, and the chip they just picked is nowhere
    // on screen (the owner's "custom warning is not shown"). Merge the
    // pending selections in first so they render selected.
    final Set<String> pending = widget.selected;
    for (final String p in pending) {
      if (!names.containsKey(p)) {
        names[p] = true;
      }
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(l10n.moderationCwSection, style: HyfaeText.label),
        const SizedBox(height: HyfaeTokens.space1),
        Wrap(
          spacing: HyfaeTokens.space2,
          runSpacing: HyfaeTokens.space1,
          children: <Widget>[
            for (final category in names.keys)
              ChoiceChip(
                label: Text(_label(category, l10n)),
                selected: widget.selected.contains(category),
                onSelected: (_) => widget.selected.contains(category)
                    ? widget.onDeselected(category)
                    : widget.onSelected(category),
              ),
          ],
        ),
        if (_adding) ...<Widget>[
          const SizedBox(height: HyfaeTokens.space2),
          Row(
            children: <Widget>[
              Expanded(
                child: TextField(
                  controller: _controller,
                  autofocus: true,
                  decoration: InputDecoration(
                    hintText: l10n.moderationCwCustomHint,
                    border: const OutlineInputBorder(),
                    isDense: true,
                  ),
                  onSubmitted: _add,
                ),
              ),
              const SizedBox(width: HyfaeTokens.space2),
              IconButton(
                tooltip: l10n.moderationCwAdd,
                onPressed: () => _add(_controller.text),
                icon: const Icon(Icons.check, color: HyfaeTokens.accent),
              ),
            ],
          ),
        ] else ...<Widget>[
          const SizedBox(height: HyfaeTokens.space1),
          TextButton.icon(
            onPressed: () => setState(() => _adding = true),
            icon: const Icon(Icons.add, size: 18),
            label: Text(l10n.moderationCwAdd),
          ),
        ],
      ],
    );
  }
}
