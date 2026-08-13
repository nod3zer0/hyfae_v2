import 'package:flutter/material.dart';
import 'package:pretty_diff_text/pretty_diff_text.dart';

import '../../shared/theme/app_theme.dart';

/// Diffs an alternate DAG node's content against the reader's current primary
/// revision. Takes both texts directly (already available client-side from
/// wikiArticleProvider/wikiDagProvider) rather than re-fetching by event id.
class WikiDiffScreen extends StatelessWidget {
  const WikiDiffScreen({
    super.key,
    required this.primaryLabel,
    required this.primaryContent,
    required this.alternateLabel,
    required this.alternateContent,
  });

  final String primaryLabel;
  final String primaryContent;
  final String alternateLabel;
  final String alternateContent;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Compare revisions')),
      body: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                _Legend(color: HyfaeColors.red, label: 'Removed from $primaryLabel'),
                const SizedBox(width: 16),
                _Legend(color: HyfaeColors.accent, label: 'Added in $alternateLabel'),
              ],
            ),
            const SizedBox(height: 16),
            Expanded(
              child: SingleChildScrollView(
                child: PrettyDiffText(
                  oldText: primaryContent,
                  newText: alternateContent,
                  defaultTextStyle: const TextStyle(
                    color: HyfaeColors.textDim,
                    fontSize: 13,
                    height: 1.6,
                  ),
                  addedTextStyle: const TextStyle(
                    color: HyfaeColors.accent,
                    backgroundColor: HyfaeColors.accentGlow,
                    fontSize: 13,
                    height: 1.6,
                  ),
                  deletedTextStyle: const TextStyle(
                    color: HyfaeColors.red,
                    decoration: TextDecoration.lineThrough,
                    fontSize: 13,
                    height: 1.6,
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

class _Legend extends StatelessWidget {
  const _Legend({required this.color, required this.label});

  final Color color;
  final String label;

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        Container(width: 10, height: 10, decoration: BoxDecoration(color: color, shape: BoxShape.circle)),
        const SizedBox(width: 6),
        Text(label, style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10)),
      ],
    );
  }
}
