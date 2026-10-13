import 'package:flutter/material.dart';

import '../../../shared/theme/app_theme.dart';
import '../wiki_anchors.dart';

/// The read side of an anchored context note (ui-rework ticket 09):
/// tapping a highlighted span in the article prose opens the note(s)
/// whose quote is that span. Read-only — replies are the comment
/// thread's own surface, not this sheet's job.
class AnchoredNotesSheet extends StatelessWidget {
  const AnchoredNotesSheet({super.key, required this.notes});

  /// The notes anchored to the tapped span, oldest first.
  final List<AnchoredNote> notes;

  static Future<void> show(
    BuildContext context, {
    required List<AnchoredNote> notes,
  }) {
    return showModalBottomSheet<void>(
      context: context,
      backgroundColor: Colors.transparent,
      builder: (_) => AnchoredNotesSheet(notes: notes),
    );
  }

  @override
  Widget build(BuildContext context) {
    final List<AnchoredNote> sorted = List<AnchoredNote>.from(notes)
      ..sort((AnchoredNote a, AnchoredNote b) =>
          a.createdAt.compareTo(b.createdAt));
    return Container(
      decoration: const BoxDecoration(
        color: HyfaeTokens.surface,
        borderRadius: BorderRadius.vertical(
          top: Radius.circular(HyfaeTokens.radiusLg),
        ),
      ),
      padding: const EdgeInsets.all(HyfaeTokens.space4),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              const Icon(Icons.format_quote,
                  size: 16, color: HyfaeTokens.amber),
              SizedBox(width: HyfaeTokens.space2),
              Expanded(
                child: Text(
                  sorted.isNotEmpty ? '“${sorted.first.anchor.quote}”' : '',
                  style: HyfaeText.bodySmall.copyWith(
                      fontStyle: FontStyle.italic,
                      color: HyfaeTokens.textSecondary),
                ),
              ),
              IconButton(
                onPressed: () => Navigator.of(context).pop(),
                icon: const Icon(
                  Icons.close,
                  size: 18,
                  color: HyfaeTokens.textSecondary,
                ),
              ),
            ],
          ),
          SizedBox(height: HyfaeTokens.space3),
          for (final AnchoredNote n in sorted)
            Padding(
              padding: const EdgeInsets.only(bottom: HyfaeTokens.space3),
              child: Container(
                width: double.infinity,
                padding: const EdgeInsets.all(HyfaeTokens.space3),
                decoration: BoxDecoration(
                  color: HyfaeTokens.surfaceHigh,
                  borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                  border: Border.all(color: HyfaeTokens.outline),
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(n.authorNickname.isEmpty
                        ? (n.authorPubkey.length > 8
                            ? n.authorPubkey.substring(0, 8)
                            : n.authorPubkey)
                        : n.authorNickname, style: HyfaeText.label),
                    SizedBox(height: HyfaeTokens.space1),
                    Text(n.content, style: HyfaeText.body),
                  ],
                ),
              ),
            ),
        ],
      ),
    );
  }
}
