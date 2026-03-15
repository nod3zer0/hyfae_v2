import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/models/wiki_version.dart';
import '../../shared/models/wot_rating.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/post_preview_widget.dart';
import '../../shared/widgets/wot_rating_hold_wrapper.dart';
import '../../shared/widgets/wot_rating_sheet.dart';
import 'wiki_providers.dart';

class WikiEditScreen extends ConsumerStatefulWidget {
  const WikiEditScreen({
    super.key,
    required this.articleId,
    this.boundPostId,
    this.boundPostSnippet,
  });

  final String articleId;
  /// If this article was created from a post, both should be non-null.
  final String? boundPostId;
  final String? boundPostSnippet;

  @override
  ConsumerState<WikiEditScreen> createState() => _WikiEditScreenState();
}

class _WikiEditScreenState extends ConsumerState<WikiEditScreen> {
  final TextEditingController _titleController = TextEditingController();
  final TextEditingController _markdownController = TextEditingController();
  bool _preview = false;

  // Mock contributor count — in production pulled from wikiVersionsProvider
  final int _contributorCount = 3;

  @override
  void dispose() {
    _titleController.dispose();
    _markdownController.dispose();
    super.dispose();
  }

  /// Insert markdown syntax around the current selection or at cursor.
  void _insertMarkdown(String prefix, [String suffix = '']) {
    final TextEditingValue v = _markdownController.value;
    final TextSelection sel = v.selection;
    final String text = v.text;

    final String before = text.substring(0, sel.start < 0 ? 0 : sel.start);
    final String selected =
        sel.isValid ? text.substring(sel.start, sel.end) : '';
    final String after =
        sel.isValid ? text.substring(sel.end) : text.substring(sel.start < 0 ? 0 : sel.start);

    final String replacement = '$prefix$selected$suffix';
    final int newCursor = before.length + replacement.length;

    _markdownController.value = v.copyWith(
      text: '$before$replacement$after',
      selection: TextSelection.collapsed(offset: newCursor),
    );
  }

  @override
  Widget build(BuildContext context) {
    final bool saving = ref.watch(wikiEditProvider);
    final WikiEditController controller =
        ref.read(wikiEditProvider.notifier);

    final List<WikiVersion> pendingVersions = ref.watch(wikiVersionsProvider);

    return Scaffold(
      appBar: AppBar(
        title: const Text('Edit article'),
        actions: <Widget>[
          if (pendingVersions.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(right: 8),
              child: InkWell(
                borderRadius: BorderRadius.circular(12),
                onTap: () {
                  ScaffoldMessenger.of(context).showSnackBar(
                    SnackBar(
                      content: Text(
                        '${pendingVersions.length} pending version'
                        '${pendingVersions.length > 1 ? 's' : ''} from your network',
                      ),
                    ),
                  );
                },
                child: Container(
                  padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                  decoration: BoxDecoration(
                    color: HyfaeColors.amber.withValues(alpha: 0.12),
                    borderRadius: BorderRadius.circular(12),
                    border: Border.all(color: HyfaeColors.amber, width: 0.5),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: <Widget>[
                      const Icon(Icons.people_outline,
                          size: 14, color: HyfaeColors.amber),
                      const SizedBox(width: 4),
                      Text(
                        '${pendingVersions.length} pending',
                        style: const TextStyle(
                            color: HyfaeColors.amber, fontSize: 11),
                      ),
                    ],
                  ),
                ),
              ),
            ),
        ],
      ),
      body: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            // ── Article metadata header ─────────────────────────────────
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: HyfaeColors.card,
                borderRadius: BorderRadius.circular(10),
                border: Border.all(color: HyfaeColors.border, width: 0.5),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  TextField(
                    controller: _titleController,
                    style: const TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 16,
                      fontWeight: FontWeight.w600,
                    ),
                    decoration: InputDecoration(
                      hintText: 'Article title',
                      hintStyle: const TextStyle(color: HyfaeColors.textMuted),
                      border: InputBorder.none,
                      isDense: true,
                      contentPadding: EdgeInsets.zero,
                      suffixIcon: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: <Widget>[
                          const Icon(Icons.people_outline,
                              size: 14, color: HyfaeColors.textDim),
                          const SizedBox(width: 4),
                          Text(
                            '$_contributorCount contributors',
                            style: const TextStyle(
                                color: HyfaeColors.textDim, fontSize: 10),
                          ),
                          const SizedBox(width: 12),
                        ],
                      ),
                    ),
                  ),
                  if (widget.boundPostId != null) ...<Widget>[
                    const SizedBox(height: 8),
                    Container(
                      padding:
                          const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                      decoration: BoxDecoration(
                        color: HyfaeColors.accentGlow,
                        borderRadius: BorderRadius.circular(6),
                        border:
                            Border.all(color: HyfaeColors.accentDim, width: 0.5),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: <Widget>[
                          const Icon(Icons.link, size: 12, color: HyfaeColors.accent),
                          const SizedBox(width: 4),
                          Text(
                            'Bound to post: ${widget.boundPostId}',
                            style: const TextStyle(
                              color: HyfaeColors.accent,
                              fontSize: 10,
                            ),
                          ),
                        ],
                      ),
                    ),
                    if (widget.boundPostSnippet != null) ...<Widget>[
                      const SizedBox(height: 6),
                      PostPreviewWidget(
                        nickname: 'Source post',
                        contentSnippet: widget.boundPostSnippet!,
                      ),
                    ],
                  ],
                ],
              ),
            ),

            const SizedBox(height: 12),

            // ── Edit / Preview toggle ───────────────────────────────────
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

            if (!_preview) ...<Widget>[
              const SizedBox(height: 8),
              // ── Markdown toolbar ──────────────────────────────────────
              Container(
                decoration: const BoxDecoration(
                  border: Border(
                    bottom: BorderSide(color: HyfaeColors.border, width: 0.5),
                  ),
                ),
                child: SingleChildScrollView(
                  scrollDirection: Axis.horizontal,
                  child: Row(
                    children: <Widget>[
                      _ToolbarButton(
                        label: 'H1',
                        tooltip: 'Heading 1',
                        onTap: () => _insertMarkdown('# '),
                      ),
                      _ToolbarButton(
                        label: 'H2',
                        tooltip: 'Heading 2',
                        onTap: () => _insertMarkdown('## '),
                      ),
                      _ToolbarButton(
                        label: 'H3',
                        tooltip: 'Heading 3',
                        onTap: () => _insertMarkdown('### '),
                      ),
                      _ToolbarIconButton(
                        icon: Icons.format_bold,
                        tooltip: 'Bold',
                        onTap: () => _insertMarkdown('**', '**'),
                      ),
                      _ToolbarIconButton(
                        icon: Icons.format_italic,
                        tooltip: 'Italic',
                        onTap: () => _insertMarkdown('_', '_'),
                      ),
                      _ToolbarIconButton(
                        icon: Icons.link,
                        tooltip: 'Link',
                        onTap: () => _insertMarkdown('[', '](url)'),
                      ),
                      _ToolbarIconButton(
                        icon: Icons.format_list_bulleted,
                        tooltip: 'Bullet list',
                        onTap: () => _insertMarkdown('- '),
                      ),
                      _ToolbarIconButton(
                        icon: Icons.format_quote,
                        tooltip: 'Blockquote',
                        onTap: () => _insertMarkdown('> '),
                      ),
                      _ToolbarIconButton(
                        icon: Icons.code,
                        tooltip: 'Code',
                        onTap: () => _insertMarkdown('`', '`'),
                      ),
                    ],
                  ),
                ),
              ),
            ],

            const SizedBox(height: 8),

            // ── Editor / Preview ────────────────────────────────────────
            Expanded(
              child: _preview
                  ? SingleChildScrollView(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: <Widget>[
                          if (_titleController.text.isNotEmpty)
                            Text(
                              _titleController.text,
                              style: const TextStyle(
                                color: HyfaeColors.text,
                                fontSize: 18,
                                fontWeight: FontWeight.bold,
                              ),
                            ),
                          const SizedBox(height: 12),
                          Text(
                            _markdownController.text.isEmpty
                                ? '(no content yet)'
                                : _markdownController.text,
                            style: const TextStyle(
                              color: HyfaeColors.textDim,
                              fontSize: 13,
                              height: 1.6,
                            ),
                          ),
                        ],
                      ),
                    )
                  : TextField(
                      controller: _markdownController,
                      maxLines: null,
                      expands: true,
                      decoration: const InputDecoration(
                        hintText: 'Markdown content…\n\nTip: use # for sections',
                        border: OutlineInputBorder(),
                      ),
                    ),
            ),

            const SizedBox(height: 12),

            // ── Submit ─────────────────────────────────────────────────
            WotRatingHoldWrapper(
              onRatingSelected: (rating) async {
                await controller.submitEdit(
                  articleId: widget.articleId,
                  markdown: _markdownController.text,
                  rating: rating.score,
                );
              },
              child: Align(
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
                          if (!context.mounted) return;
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
            ),
          ],
        ),
      ),
    );
  }
}

class _ToolbarButton extends StatelessWidget {
  const _ToolbarButton({
    required this.label,
    required this.onTap,
    this.tooltip,
  });

  final String label;
  final VoidCallback onTap;
  final String? tooltip;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tooltip ?? label,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(4),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
          child: Text(
            label,
            style: const TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 12,
              fontWeight: FontWeight.bold,
            ),
          ),
        ),
      ),
    );
  }
}

class _ToolbarIconButton extends StatelessWidget {
  const _ToolbarIconButton({
    required this.icon,
    required this.onTap,
    this.tooltip,
  });

  final IconData icon;
  final VoidCallback onTap;
  final String? tooltip;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tooltip ?? '',
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(4),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 6),
          child: Icon(icon, size: 16, color: HyfaeColors.textDim),
        ),
      ),
    );
  }
}
