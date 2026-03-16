import 'package:flutter/material.dart';

import '../../modules/wiki/models/wiki_block.dart';
import '../../modules/wiki/widgets/wiki_paragraph_block.dart';
import 'wot_rating_sheet.dart';
import '../theme/app_theme.dart';

/// Renders a list of attached federated wiki blocks below a post.
class ContextListWidget extends StatelessWidget {
  const ContextListWidget({super.key, required this.blocks});

  final List<WikiBlock> blocks;

  @override
  Widget build(BuildContext context) {
    if (blocks.isEmpty) return const SizedBox.shrink();

    // Sort by WoT score (highest first)
    final sortedBlocks = List<WikiBlock>.from(blocks)
      ..sort((a, b) => b.wotScore.compareTo(a.wotScore));

    return Padding(
      padding: const EdgeInsets.only(top: 8.0),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          const Padding(
            padding: EdgeInsets.only(left: 4, bottom: 6),
            child: Text(
              'Attached Context:',
              style: TextStyle(
                color: HyfaeColors.textDim,
                fontSize: 10,
                fontWeight: FontWeight.bold,
              ),
            ),
          ),
          ...sortedBlocks.map(
            (block) => WikiParagraphBlock(
              key: ValueKey(block.id),
              block: block,
              onTap: () {
                WotRatingSheet.show(
                  context,
                  targetId: block.id,
                  targetNickname: block.author,
                  targetContent: block.content,
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}
