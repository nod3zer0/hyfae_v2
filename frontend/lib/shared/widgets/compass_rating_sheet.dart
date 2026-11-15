import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/modules/active_modules_provider.dart';

import '../../l10n/generated/app_localizations.dart';
import '../models/trust_compass_result.dart';
import '../theme/app_theme.dart';
import 'compass_education.dart';
import 'compass_grid.dart';
import 'improve_sheet.dart';
import 'post_preview_widget.dart';

/// The universal two-axis rating sheet — replaces the old 1-5 chip picker
/// (WotRatingSheet). Same layout/entry points, compass instead of chips.
class CompassRatingSheet extends ConsumerStatefulWidget {
  const CompassRatingSheet({
    super.key,
    required this.targetId,
    required this.targetNickname,
    required this.targetContent,
    required this.onSubmit,
  });

  final String targetId;
  final String targetNickname;
  final String targetContent;
  final void Function(TrustCompassResult? result) onSubmit;

  static Future<TrustCompassResult?> show(
    BuildContext context, {
    required String targetId,
    required String targetNickname,
    required String targetContent,
  }) {
    return showModalBottomSheet<TrustCompassResult?>(
      context: context,
      isScrollControlled: true,
      enableDrag: true,
      builder: (BuildContext context) {
        return CompassRatingSheet(
          targetId: targetId,
          targetNickname: targetNickname,
          targetContent: targetContent,
          onSubmit: (TrustCompassResult? value) {
            Navigator.of(context).pop(value);
          },
        );
      },
    );
  }

  @override
  ConsumerState<CompassRatingSheet> createState() => _CompassRatingSheetState();
}

class _CompassRatingSheetState extends ConsumerState<CompassRatingSheet> {
  double _x = 0.0;
  double _y = 0.0;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.only(left: 16, right: 16, top: 8, bottom: 16),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Text(
              l10n.rateThisContent,
              style: const TextStyle(color: HyfaeColors.textDim, fontSize: 12),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 8),
            Text(
              l10n.ratingHonesty,
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 10),
            Container(
              padding: const EdgeInsets.all(8),
              decoration: BoxDecoration(
                color: HyfaeColors.spore,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: HyfaeColors.border, width: 0.5),
              ),
              child: PostPreviewWidget(
                nickname: widget.targetNickname,
                contentSnippet: widget.targetContent.length > 80
                    ? '${widget.targetContent.substring(0, 80)}...'
                    : widget.targetContent,
              ),
            ),
            const SizedBox(height: 12),
            const CompassEducation(),
            const SizedBox(height: 8),
            CompassGrid(
              x: _x,
              y: _y,
              size: 200,
              axisLabels: CompassAxisLabels(
                highQuality: l10n.compassAxisHighQuality,
                lowQuality: l10n.compassAxisLowQuality,
                disagree: l10n.compassAxisDisagree,
                agree: l10n.compassAxisAgree,
              ),
              onPositionChanged: (x, y) => setState(() {
                _x = x;
                _y = y;
              }),
            ),
            const SizedBox(height: 16),
            if (ref.watch(moduleVisibilityProvider).factChecksAvailable)
              SizedBox(
                width: double.infinity,
                child: FilledButton.icon(
                  // Post-improve-flow 05: one verb. The low-rating escape
                  // opens the same Improve sheet as the card's button; the
                  // old sheet's attach/new motions live inside it.
                  onPressed: () {
                    // Capture the Navigator BEFORE popping: showing the next
                    // sheet from this route's own context after the pop is a
                    // deactivated-ancestor lookup.
                    final NavigatorState navigator = Navigator.of(context);
                    navigator.pop();
                    ImproveSheet.show(
                      navigator.context,
                      postId: widget.targetId,
                      targetNickname: widget.targetNickname,
                      targetContent: widget.targetContent,
                    );
                  },
                  style: FilledButton.styleFrom(
                    backgroundColor: HyfaeColors.accent,
                    foregroundColor: HyfaeColors.bg,
                    padding: const EdgeInsets.symmetric(vertical: 12),
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(8),
                    ),
                  ),
                  icon: const Icon(Icons.auto_fix_high_outlined, size: 20),
                  label: Text(
                    l10n.postActionImprove,
                    style: const TextStyle(
                      fontSize: 14,
                      fontWeight: FontWeight.bold,
                    ),
                  ),
                ),
              ),
            const SizedBox(height: 12),
            Row(
              mainAxisAlignment: MainAxisAlignment.end,
              children: <Widget>[
                GestureDetector(
                  onTap: () => widget.onSubmit(null),
                  child: Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 14,
                      vertical: 7,
                    ),
                    decoration: BoxDecoration(
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(color: HyfaeColors.border, width: 0.5),
                    ),
                    child: Text(
                      l10n.commonCancel,
                      style: const TextStyle(
                        color: HyfaeColors.textDim,
                        fontSize: 12,
                      ),
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                GestureDetector(
                  onTap: () =>
                      widget.onSubmit(TrustCompassResult(x: _x, y: _y)),
                  child: Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 16,
                      vertical: 7,
                    ),
                    decoration: BoxDecoration(
                      color: HyfaeColors.accentDim,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(color: HyfaeColors.accent, width: 0.5),
                    ),
                    child: Text(
                      // Submitting a rating is this sheet's only reason to
                      // exist, and its label was accent-on-accentDim at
                      // 2.17:1 (the selected-chip pairing; see
                      // theme_contrast_test.dart).
                      l10n.submitRating,
                      style: const TextStyle(
                        color: HyfaeTokens.chipLabelSelected,
                        fontSize: 12,
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
