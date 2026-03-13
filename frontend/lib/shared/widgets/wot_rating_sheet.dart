import 'package:flutter/material.dart';

import '../models/wot_rating.dart';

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
      showDragHandle: true,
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
          top: 24.0,
          bottom: 16.0,
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            // Preview of the target
            Container(
              padding: const EdgeInsets.all(12.0),
              decoration: BoxDecoration(
                color: Theme.of(context).colorScheme.surfaceContainerHighest,
                borderRadius: BorderRadius.circular(12.0),
              ),
              child: widget.targetPreview,
            ),
            const SizedBox(height: 24),
            Text(
              'How would you rate the quality of this content?',
              style: Theme.of(context).textTheme.titleMedium,
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 6),
            Text(
              'Action: ${widget.action.name}',
              style: Theme.of(context).textTheme.labelMedium,
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 16),
            SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: Row(
                children: WotRatingValue.values
                    .map((WotRatingValue value) {
                      final bool isSelected = _selectedRating == value;
                      return Padding(
                        padding: const EdgeInsets.only(right: 8.0),
                        child: ChoiceChip(
                          label: Text(
                            '${value.score} — ${value.icon} ${value.label}',
                          ),
                          selected: isSelected,
                          onSelected: (bool selected) {
                            setState(() {
                              _selectedRating = selected ? value : null;
                            });
                          },
                        ),
                      );
                    })
                    .toList(growable: false),
              ),
            ),
            const SizedBox(height: 24),
            Row(
              mainAxisAlignment: MainAxisAlignment.end,
              children: <Widget>[
                TextButton(
                  onPressed: () => widget.onSubmit(null),
                  child: const Text('Skip'),
                ),
                const SizedBox(width: 8),
                TextButton(
                  onPressed: () => widget.onSubmit(_selectedRating),
                  child: const Text('Submit'),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
