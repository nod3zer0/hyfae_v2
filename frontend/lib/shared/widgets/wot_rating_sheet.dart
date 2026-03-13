import 'package:flutter/material.dart';

import '../models/wot_rating.dart';
import '../theme/app_theme.dart';

class WotRatingSheet extends StatefulWidget {
  const WotRatingSheet({
    super.key,
    required this.action,
    required this.onSubmit,
    required this.targetPreview,
  });

  final WotAction action;
  final void Function(WotRatingValue? rating) onSubmit;
  final Widget targetPreview;

  static Future<WotRatingValue?> show(
    BuildContext context, {
    required WotAction action,
    required Widget targetPreview,
  }) {
    return showModalBottomSheet<WotRatingValue?>(
      context: context,
      isScrollControlled: true,
      enableDrag: true,
      builder: (BuildContext context) {
        return WotRatingSheet(
          action: action,
          targetPreview: targetPreview,
          onSubmit: (WotRatingValue? value) {
            Navigator.of(context).pop(value);
          },
        );
      },
    );
  }

  @override
  State<WotRatingSheet> createState() => _WotRatingSheetState();
}

class _WotRatingSheetState extends State<WotRatingSheet> {
  WotRatingValue? _selectedRating;

  @override
  Widget build(BuildContext context) {
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.only(
          left: 16.0,
          right: 16.0,
          top: 8.0,
          bottom: 16.0,
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            // Title
            const Text(
              'Rate the quality of this content',
              style: TextStyle(color: HyfaeColors.textDim, fontSize: 12),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 10),

            // Preview strip
            Container(
              padding: const EdgeInsets.all(8),
              decoration: BoxDecoration(
                color: HyfaeColors.spore,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(
                  color: HyfaeColors.border,
                  width: 0.5,
                ),
              ),
              child: widget.targetPreview,
            ),
            const SizedBox(height: 12),

            // Rating chips
            Wrap(
              spacing: 6,
              runSpacing: 6,
              alignment: WrapAlignment.center,
              children: WotRatingValue.values
                  .map((WotRatingValue value) {
                    final bool isSelected = _selectedRating == value;
                    return GestureDetector(
                      onTap: () {
                        setState(() {
                          _selectedRating =
                              _selectedRating == value ? null : value;
                        });
                      },
                      child: Container(
                        constraints: const BoxConstraints(minWidth: 52),
                        padding: const EdgeInsets.symmetric(
                          horizontal: 12,
                          vertical: 6,
                        ),
                        decoration: BoxDecoration(
                          color: isSelected
                              ? HyfaeColors.accentGlow
                              : HyfaeColors.spore,
                          borderRadius: BorderRadius.circular(20),
                          border: Border.all(
                            color: isSelected
                                ? HyfaeColors.accent
                                : HyfaeColors.border,
                            width: 1,
                          ),
                        ),
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          children: <Widget>[
                            Text(
                              value.icon,
                              style: const TextStyle(fontSize: 14, height: 1),
                            ),
                            const SizedBox(height: 3),
                            Text(
                              value.label.toLowerCase(),
                              style: TextStyle(
                                fontSize: 9,
                                color: isSelected
                                    ? HyfaeColors.accent
                                    : HyfaeColors.textDim,
                              ),
                            ),
                          ],
                        ),
                      ),
                    );
                  })
                  .toList(growable: false),
            ),
            const SizedBox(height: 12),

            // Buttons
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
                      border: Border.all(
                        color: HyfaeColors.border,
                        width: 0.5,
                      ),
                    ),
                    child: const Text(
                      'Skip',
                      style: TextStyle(
                        color: HyfaeColors.textDim,
                        fontSize: 12,
                      ),
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                GestureDetector(
                  onTap: () => widget.onSubmit(_selectedRating),
                  child: Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 16,
                      vertical: 7,
                    ),
                    decoration: BoxDecoration(
                      color: HyfaeColors.accentDim,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(
                        color: HyfaeColors.accent,
                        width: 0.5,
                      ),
                    ),
                    child: const Text(
                      'Submit',
                      style: TextStyle(
                        color: HyfaeColors.accent,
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
