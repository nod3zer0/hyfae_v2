import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/wiki/models/wiki_block.dart';
import '../../modules/wiki/widgets/wiki_paragraph_block.dart';
import 'compass_rating_sheet.dart';
import '../theme/app_theme.dart';

/// Renders a list of attached federated wiki blocks below a post.
class ContextListWidget extends StatelessWidget {
  const ContextListWidget({super.key, required this.blocks});

  final List<WikiBlock> blocks;

  @override
  Widget build(BuildContext context) {
    if (blocks.isEmpty) return const SizedBox.shrink();

    // Defensive: each block is keyed by id below, so duplicates (e.g. stale data from
    // before post_wiki_context's uniqueness fix) would crash with a duplicate-key
    // error rather than just rendering the same context twice.
    final uniqueBlocks = <String, WikiBlock>{for (final b in blocks) b.id: b}.values;

    // Sort by WoT score (highest first)
    final sortedBlocks = List<WikiBlock>.from(uniqueBlocks)
      ..sort((a, b) => b.wotScore.compareTo(a.wotScore));

    return Padding(
      padding: const EdgeInsets.only(top: 8.0),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.only(left: 4, bottom: 6),
            child: Text(
              AppLocalizations.of(context).attachedContextTitle,
              style: const TextStyle(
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
                CompassRatingSheet.show(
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
