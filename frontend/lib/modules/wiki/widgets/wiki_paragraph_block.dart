import 'package:flutter/material.dart';

import '../../../shared/theme/app_theme.dart';
import '../models/wiki_block.dart';
import 'wot_badge.dart';

/// A read-only excerpt of an attached wiki revision.
///
/// Validation belongs to the adjacent binary attachment vote row. This card
/// deliberately has no compass, hidden star slider, or implicit revision
/// verdict: clicking or long-pressing an excerpt must not rate its author.
class WikiParagraphBlock extends StatelessWidget {
  const WikiParagraphBlock({
    super.key,
    required this.block,
  });

  final WikiBlock block;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: EdgeInsets.only(bottom: HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeColors.surface,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeColors.border),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Padding(
            padding: EdgeInsets.all(HyfaeTokens.space3),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Expanded(
                  child: Text(
                    block.content,
                    style: HyfaeText.body.copyWith(color: HyfaeColors.text),
                  ),
                ),
                SizedBox(width: HyfaeTokens.space2),
                WotBadge(score: block.wotScore),
              ],
            ),
          ),
          Padding(
            padding: EdgeInsets.only(
              left: HyfaeTokens.space3,
              bottom: HyfaeTokens.space2,
            ),
            child: Text(
              '~ ${block.author}',
              style: HyfaeText.caption.copyWith(color: HyfaeColors.textMuted),
            ),
          ),
        ],
      ),
    );
  }
}
