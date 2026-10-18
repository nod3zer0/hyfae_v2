import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/providers/aliases_provider.dart';
import '../../../shared/engine_provider.dart';
import '../../../shared/theme/app_theme.dart';

/// A small sheet for declaring that two tags spell the same community
/// (shelf-mentions user stories 10/11) — a signed
/// `ratings.declareAlias {tagA, tagB}` that later feeds the related rail's
/// alias-expansion server-side. The sheet's job is one input-pair → one
/// declare, with a preview list of every alias already declared under
/// [seedTag] so the user sees the group they're about to extend.
class TagAliasSheet extends ConsumerStatefulWidget {
  const TagAliasSheet({super.key, required this.seedTag});

  /// The tag this sheet is pinning an alias to; the user designs the other
  /// spelling. Always set from a UI surface that already knows which tag
  /// the user is standing on (shelf filter's chip, the post tag strip).
  final String seedTag;

  static Future<void> show(BuildContext context, {required String seedTag}) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (_) => TagAliasSheet(seedTag: seedTag),
    );
  }

  @override
  ConsumerState<TagAliasSheet> createState() => _TagAliasSheetState();
}

class _TagAliasSheetState extends ConsumerState<TagAliasSheet> {
  final TextEditingController _otherController = TextEditingController();
  bool _submitting = false;

  @override
  void dispose() {
    _otherController.dispose();
    super.dispose();
  }

  Future<void> _declare() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String other = _otherController.text.trim().toLowerCase();
    if (other.isEmpty || other == widget.seedTag.toLowerCase()) {
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(l10n.tagAliasNameOtherSpelling)));
      return;
    }
    setState(() => _submitting = true);
    try {
      await declareAlias(
        ref.read(engineProvider),
        widget.seedTag.toLowerCase(),
        other,
      );
      if (mounted) {
        Navigator.of(context).pop();
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.tagAliasDeclared),
            backgroundColor: HyfaeColors.accent,
          ),
        );
      }
    } catch (e) {
      if (mounted) {
        setState(() => _submitting = false);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.tagAliasDeclareFailed(e.toString())),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final aliases = ref.watch(aliasesForProvider(widget.seedTag));
    return Padding(
      // keyboard clearance
      padding: EdgeInsets.only(
        bottom: MediaQuery.of(context).viewInsets.bottom,
      ),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 16),
        decoration: const BoxDecoration(
          color: HyfaeColors.card,
          borderRadius: BorderRadius.vertical(top: Radius.circular(14)),
          border: Border(
            top: BorderSide(color: HyfaeColors.border, width: 0.5),
          ),
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(
              l10n.tagAliasOtherSpellingsOf(widget.seedTag),
              style: const TextStyle(
                color: HyfaeColors.text,
                fontSize: 13,
                fontWeight: FontWeight.w600,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              l10n.tagAliasRailExplanation,
              style: TextStyle(
                color: HyfaeColors.textMuted,
                fontSize: 11,
                height: 1.4,
              ),
            ),
            const SizedBox(height: 10),

            // Existing declarers under this seed: the "spelling group" the
            // new declaration would extend. Declarer count on a row is the
            // raw headcount the backend gives back — trust-weighting is
            // deliberately NOT a UI-side calculation (ticket 02 discipline:
            // trust stays a backend read-side decision).
            aliases.maybeWhen(
              data: (rows) {
                if (rows.isEmpty) {
                  return Text(
                    l10n.tagAliasNoneYet,
                    style: TextStyle(
                      color: HyfaeColors.textMuted,
                      fontSize: 11,
                      fontStyle: FontStyle.italic,
                    ),
                  );
                }
                return Wrap(
                  spacing: 6,
                  runSpacing: 4,
                  children: rows.map((row) {
                    return Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 8,
                        vertical: 4,
                      ),
                      decoration: BoxDecoration(
                        color: HyfaeColors.accentDim,
                        borderRadius: BorderRadius.circular(6),
                        border: Border.all(
                          color: HyfaeColors.accent.withValues(alpha: 0.3),
                          width: 0.5,
                        ),
                      ),
                      child: Text(
                        '#${row.otherTag}',
                        // accentDim pill: the selected-chip pairing
                        // (2.17:1 as shipped, theme_contrast_test.dart).
                        style: const TextStyle(
                          color: HyfaeTokens.chipLabelSelected,
                          fontSize: 11,
                        ),
                      ),
                    );
                  }).toList(),
                );
              },
              orElse: () => const SizedBox.shrink(),
            ),

            const SizedBox(height: 12),
            TextField(
              controller: _otherController,
              autofocus: true,
              onSubmitted: (_) => _declare(),
              style: const TextStyle(color: HyfaeColors.text, fontSize: 12),
              decoration: InputDecoration(
                hintText: l10n.tagAliasOtherSpellingHint,
                hintStyle: const TextStyle(color: HyfaeColors.textMuted),
                prefixText: '#',
                prefixStyle: const TextStyle(color: HyfaeColors.textMuted),
                isDense: true,
                contentPadding: const EdgeInsets.symmetric(
                  vertical: 12,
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

            const SizedBox(height: 12),
            Align(
              alignment: Alignment.centerRight,
              child: GestureDetector(
                onTap: _submitting ? null : _declare,
                child: Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 14,
                    vertical: 8,
                  ),
                  decoration: BoxDecoration(
                    color: HyfaeColors.accentDim,
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(color: HyfaeColors.accent, width: 0.5),
                  ),
                  child: _submitting
                      ? const SizedBox(
                          height: 14,
                          width: 14,
                          child: CircularProgressIndicator(
                            strokeWidth: 1.5,
                            color: HyfaeColors.accent,
                          ),
                        )
                      : Text(
                          // accentDim fill: the selected-chip pairing.
                          l10n.tagAliasDeclareButton,
                          style: const TextStyle(
                            color: HyfaeTokens.chipLabelSelected,
                            fontSize: 12,
                            fontWeight: FontWeight.w500,
                          ),
                        ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
