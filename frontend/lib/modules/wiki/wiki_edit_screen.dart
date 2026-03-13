import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/models/wot_rating.dart';
import '../../shared/widgets/post_preview_widget.dart';
import '../../shared/widgets/wot_rating_sheet.dart';
import 'wiki_providers.dart';

class WikiEditScreen extends ConsumerStatefulWidget {
  const WikiEditScreen({super.key, required this.articleId});

  final String articleId;

  @override
  ConsumerState<WikiEditScreen> createState() => _WikiEditScreenState();
}

class _WikiEditScreenState extends ConsumerState<WikiEditScreen> {
  final TextEditingController _markdownController = TextEditingController();
  bool _preview = false;

  @override
  void dispose() {
    _markdownController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final bool saving = ref.watch(wikiEditProvider);
    final WikiEditController controller = ref.read(wikiEditProvider.notifier);

    return Scaffold(
      appBar: AppBar(title: const Text('Edit article')),
      body: Padding(
        padding: const EdgeInsets.all(16.0),
        child: Column(
          children: <Widget>[
            Row(
              children: <Widget>[
                FilterChip(
                  selected: !_preview,
                  label: const Text('Edit'),
                  onSelected: (_) => setState(() => _preview = false),
                ),
                const SizedBox(width: 8),
                FilterChip(
                  selected: _preview,
                  label: const Text('Preview'),
                  onSelected: (_) => setState(() => _preview = true),
                ),
              ],
            ),
            const SizedBox(height: 12),
            Expanded(
              child: _preview
                  ? SingleChildScrollView(child: Text(_markdownController.text))
                  : TextField(
                      controller: _markdownController,
                      maxLines: null,
                      expands: true,
                      decoration: const InputDecoration(
                        hintText: 'Markdown content',
                      ),
                    ),
            ),
            const SizedBox(height: 12),
            Align(
              alignment: Alignment.centerRight,
              child: FilledButton.icon(
                onPressed: saving
                    ? null
                    : () async {
                        final WotRatingValue? rating =
                            await WotRatingSheet.show(
                              context,
                              action: WotAction.comment,
                              targetPreview: PostPreviewWidget(
                                nickname: 'You',
                                contentSnippet: _markdownController.text,
                              ),
                            );
                        if (!context.mounted) {
                          return;
                        }
                        await controller.submitEdit(
                          articleId: widget.articleId,
                          markdown: _markdownController.text,
                          rating: rating?.score,
                        );
                      },
                icon: saving
                    ? const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.save_outlined),
                label: const Text('Submit edit'),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
