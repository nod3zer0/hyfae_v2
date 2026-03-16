import 'package:flutter/material.dart';

import '../models/wot_rating.dart';
import '../theme/app_theme.dart';
import 'post_preview_widget.dart';
import 'add_context_sheet.dart';

class WotRatingSheet extends StatefulWidget {
  const WotRatingSheet({
    super.key,
    required this.targetId,
    required this.targetNickname,
    required this.targetContent,
    required this.onSubmit,
  });

  final String targetId;
  final String targetNickname;
  final String targetContent;
  final void Function(WotRatingValue? rating) onSubmit;

  static Future<WotRatingValue?> show(
    BuildContext context, {
    required String targetId,
    required String targetNickname,
    required String targetContent,
  }) {
    return showModalBottomSheet<WotRatingValue?>(
      context: context,
      isScrollControlled: true,
      enableDrag: true,
      builder: (BuildContext context) {
        return WotRatingSheet(
          targetId: targetId,
          targetNickname: targetNickname,
          targetContent: targetContent,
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
              child: PostPreviewWidget(
                nickname: widget.targetNickname,
                contentSnippet: widget.targetContent.length > 80 
                    ? '${widget.targetContent.substring(0, 80)}...' 
                    : widget.targetContent,
              ),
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
            const SizedBox(height: 16),

            // Primary Attach Context Button
            SizedBox(
              width: double.infinity,
              child: FilledButton.icon(
                onPressed: () {
                  Navigator.of(context).pop(); // Close rating sheet
                  AddContextSheet.show(
                    context,
                    targetId: widget.targetId,
                    targetNickname: widget.targetNickname,
                    targetContent: widget.targetContent,
                  );
                },
                style: FilledButton.styleFrom(
                  backgroundColor: HyfaeColors.accent,
                  foregroundColor: HyfaeColors.bg, // Dark text on light green
                  padding: const EdgeInsets.symmetric(vertical: 12),
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(8),
                  ),
                ),
                icon: const Icon(Icons.note_add_outlined, size: 20),
                label: const Text(
                  'Attach Federated Wiki Context',
                  style: TextStyle(fontSize: 14, fontWeight: FontWeight.bold),
                ),
              ),
            ),
            const SizedBox(height: 12),

            // Action Buttons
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
                      'Cancel',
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
                      'Submit Rating',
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
