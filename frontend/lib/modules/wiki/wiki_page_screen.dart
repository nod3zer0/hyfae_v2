import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import 'models/wiki_block.dart';
import 'widgets/wiki_paragraph_block.dart';
import '../../shared/widgets/wot_rating_sheet.dart';
import '../../shared/models/wot_rating.dart';
import '../../shared/widgets/avatar_widget.dart';

// Dummy data provider for now
final wikiPageProvider = NotifierProvider<WikiPageController, List<WikiBlock>>(WikiPageController.new);

class WikiPageController extends Notifier<List<WikiBlock>> {
  @override
  List<WikiBlock> build() {
    return [
      const WikiBlock(
        id: 'block_1',
        author: 'alice_mycelium',
        content: 'Federated wikis allow for mapping distinct pathways of knowledge without forcing a single universal consensus.',
        wotScore: 4.8,
      ),
      const WikiBlock(
        id: 'block_2',
        author: 'spore_hunter',
        content: 'By fragmenting pages into paragraph-sized items, each piece of context can carry its own verifiable web-of-trust rating. This prevents localized misinformation from tainting an entire document.',
        wotScore: 4.2,
        hasForks: true,
      ),
      const WikiBlock(
        id: 'block_3',
        author: 'anon_71x',
        content: 'Actually, monolithic pages are better because they are easier to read and print as PDFs.',
        wotScore: 1.5,
        hasForks: true,
      ),
      const WikiBlock(
        id: 'block_4',
        author: 'network_node_0',
        content: 'The "Sprout" action allows any user to fork a block, rewriting it from their perspective. The network then routes readers to the version most trusted by their local graph.',
        wotScore: 3.9,
      ),
    ];
  }

  void updateBlocks(List<WikiBlock> newBlocks) {
    state = newBlocks;
  }
}

class WikiPageScreen extends ConsumerWidget {
  const WikiPageScreen({super.key, required this.pageId, required this.title});

  final String pageId;
  final String title;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final List<WikiBlock> blocks = ref.watch(wikiPageProvider);

    return Scaffold(
      backgroundColor: HyfaeColors.bg,
      appBar: AppBar(
        title: Text(title),
        actions: [
          IconButton(
            icon: const Icon(Icons.history_edu),
            onPressed: () {},
            tooltip: 'Page History',
          ),
        ],
      ),
      body: ReorderableListView.builder(
        padding: const EdgeInsets.symmetric(horizontal: 16.0, vertical: 24.0),
        itemCount: blocks.length,
        onReorder: (int oldIndex, int newIndex) {
          if (oldIndex < newIndex) {
            newIndex -= 1;
          }
          final List<WikiBlock> newBlocks = List.of(blocks);
          final WikiBlock item = newBlocks.removeAt(oldIndex);
          newBlocks.insert(newIndex, item);
          ref.read(wikiPageProvider.notifier).updateBlocks(newBlocks);
        },
        itemBuilder: (BuildContext context, int index) {
          final WikiBlock block = blocks[index];
          return WikiParagraphBlock(
            key: ValueKey(block.id),
            block: block,
            onTap: () {
              // Standard action - view history or secondary actions via WotRatingSheet
              WotRatingSheet.show(
                context,
                action: WotAction.comment,
                targetPreview: Row(
                  children: [
                    AvatarWidget(
                      initials: block.author.substring(0, 1).toUpperCase(),
                      radius: 12,
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        block.content,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          color: HyfaeColors.textDim,
                          fontSize: 12,
                        ),
                      ),
                    ),
                  ],
                ),
              );
            },
          );
        },
      ),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () {
          // Add new block
          final newBlock = WikiBlock(
            id: 'block_${DateTime.now().millisecondsSinceEpoch}',
            author: 'you',
            content: 'New sprouting thought...',
            wotScore: 3.0,
          );
          ref.read(wikiPageProvider.notifier).updateBlocks([...blocks, newBlock]);
        },
        backgroundColor: HyfaeColors.accent,
        foregroundColor: HyfaeColors.bg,
        icon: const Icon(Icons.grass),
        label: const Text('Sprout', style: TextStyle(fontWeight: FontWeight.bold)),
      ),
    );
  }
}
