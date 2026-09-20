import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../theme/app_theme.dart';
import '../widgets/post_preview_widget.dart';
import '../widgets/wot_score_badge.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../modules/wiki/wiki_article_screen.dart';
import '../../modules/wiki/wiki_edit_screen.dart';
import '../../modules/wiki/wiki_providers.dart';
import '../../modules/twitter/post_wiki_context_provider.dart';

/// Shows the Add Context sheet, which exposes three modes:
/// 1. Link an existing wiki article as context
/// 2. Create a new anonymous wiki article bound to this post
/// 3. Write a plain-text context note (legacy)
class AddContextSheet extends ConsumerStatefulWidget {
  const AddContextSheet({
    super.key,
    required this.targetId,
    required this.targetNickname,
    required this.targetContent,
  });

  final String targetId;
  final String targetNickname;
  final String targetContent;

  static Future<void> show(
    BuildContext context, {
    required String targetId,
    required String targetNickname,
    required String targetContent,
  }) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (_) => AddContextSheet(
        targetId: targetId,
        targetNickname: targetNickname,
        targetContent: targetContent,
      ),
    );
  }

  @override
  ConsumerState<AddContextSheet> createState() => _AddContextSheetState();
}

class _AddContextSheetState extends ConsumerState<AddContextSheet>
    with SingleTickerProviderStateMixin {
  late final TabController _tabController;

  // Tab 0: Link Article
  final TextEditingController _searchController = TextEditingController();
  List<WikiArticleSummary> _searchResults = [];
  bool _searching = false;
  WikiArticleSummary? _selected;

  // Tab 1: New Article
  final TextEditingController _titleController = TextEditingController();

  // Tab 2: Write Note
  final TextEditingController _noteController = TextEditingController();

  bool _submitting = false;

  @override
  void initState() {
    super.initState();
    _tabController = TabController(length: 3, vsync: this);
    // Populate an initial set of articles
    _searchResults = ref.read(wikiTrendingProvider);
  }

  @override
  void dispose() {
    _tabController.dispose();
    _searchController.dispose();
    _titleController.dispose();
    _noteController.dispose();
    super.dispose();
  }

  Future<void> _runSearch(String query) async {
    setState(() => _searching = true);
    // Use engine to search; for now just filter stub list
    final all = ref.read(wikiTrendingProvider);
    await Future<void>.delayed(const Duration(milliseconds: 300));
    if (!mounted) return;
    setState(() {
      _searchResults = query.isEmpty
          ? all
          : all
              .where((a) =>
                  a.title.toLowerCase().contains(query.toLowerCase()))
              .toList();
      _searching = false;
    });
  }

  bool _isAlreadyAttached(String articleId) {
    final attached = ref.read(postWikiContextProvider(widget.targetId)).value ?? const [];
    return attached.any((b) => b.id == articleId);
  }

  Future<void> _attachArticle() async {
    if (_selected == null) return;

    // Already attached — attaching again would just create a duplicate row
    // (pre-fix, this crashed the post card's context list with a duplicate-key
    // error). Open the existing attachment instead of re-attaching it.
    if (_isAlreadyAttached(_selected!.id)) {
      Navigator.of(context).pop();
      Navigator.of(context).push(
        MaterialPageRoute<void>(builder: (_) => WikiArticleScreen(articleId: _selected!.id)),
      );
      return;
    }

    setState(() => _submitting = true);
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: 'wiki',
        operation: BackendEndpoints.postAttachWikiContext,
        payload: <String, Object?>{
          'postId': widget.targetId,
          'articleId': _selected!.id,
        },
      );
      if (mounted) {
        Navigator.of(context).pop();
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Linked "${_selected!.title}" as context')),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text('Context not linked: $e'),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  void _openArticleEditor() {
    final String title = _titleController.text.trim();
    if (title.isEmpty) return;
    final String dTag = normalizeWikiSlug(title);
    Navigator.of(context).pop();
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => WikiEditScreen(
          articleId: dTag,
          boundPostId: widget.targetId,
          boundPostSnippet: widget.targetContent,
          initialTitle: title,
          initialContent: '> ${widget.targetContent.trim()}\n\n',
          isNewArticle: true,
        ),
      ),
    );
  }

  Future<void> _submitNote() async {
    final note = _noteController.text.trim();
    if (note.isEmpty) return;
    setState(() => _submitting = true);
    try {
      // A context note is a comment on the post (the comment module
      // carries it once ticket 27's post-article context lands).
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: 'comment',
        operation: 'create',
        payload: <String, Object?>{
          'rootId': widget.targetId,
          'content': note,
        },
      );
      if (mounted) {
        Navigator.of(context).pop();
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Context note added')),
        );
      }
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final double keyboardHeight = MediaQuery.of(context).viewInsets.bottom;
    final List<String> attachedArticleIds =
        ref.watch(postWikiContextProvider(widget.targetId)).value?.map((b) => b.id).toList() ??
            const [];

    return Container(
      decoration: const BoxDecoration(
        color: HyfaeColors.bg,
        borderRadius: BorderRadius.vertical(top: Radius.circular(20)),
      ),
      padding: EdgeInsets.only(
        bottom: keyboardHeight + 20,
        top: 20,
        left: 20,
        right: 20,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          // Header
          Row(
            children: <Widget>[
              const Text(
                'Add Context',
                style: TextStyle(
                  color: HyfaeColors.text,
                  fontSize: 18,
                  fontWeight: FontWeight.bold,
                ),
              ),
              const Spacer(),
              IconButton(
                onPressed: () => Navigator.of(context).pop(),
                icon: const Icon(Icons.close, color: HyfaeColors.textMuted),
              ),
            ],
          ),

          // Target post preview
          Container(
            padding: const EdgeInsets.all(10),
            decoration: BoxDecoration(
              color: HyfaeColors.spore,
              borderRadius: BorderRadius.circular(10),
              border: Border.all(color: HyfaeColors.border, width: 0.5),
            ),
            child: PostPreviewWidget(
              nickname: widget.targetNickname,
              contentSnippet: widget.targetContent,
            ),
          ),

          const SizedBox(height: 16),

          // Tabs
          TabBar(
            controller: _tabController,
            labelColor: HyfaeColors.accent,
            unselectedLabelColor: HyfaeColors.textDim,
            indicatorColor: HyfaeColors.accent,
            tabs: const <Tab>[
              Tab(text: 'Link Article'),
              Tab(text: 'New Article'),
              Tab(text: 'Write Note'),
            ],
          ),

          const SizedBox(height: 16),

          // Tab content — not expanding so sheet stays compact
          SizedBox(
            height: 320,
            child: TabBarView(
              controller: _tabController,
              children: <Widget>[
                // ─── Tab 0: Link Article ─────────────────────────────────
                Column(
                  children: <Widget>[
                    TextField(
                      controller: _searchController,
                      decoration: const InputDecoration(
                        hintText: 'Search wiki articles…',
                        prefixIcon: Icon(Icons.search, size: 18),
                        isDense: true,
                      ),
                      onChanged: _runSearch,
                    ),
                    const SizedBox(height: 12),
                    Expanded(
                      child: _searching
                          ? const Center(
                              child: CircularProgressIndicator(),
                            )
                          : _searchResults.isEmpty
                              ? const Center(
                                  child: Text(
                                    'No articles found',
                                    style: TextStyle(color: HyfaeColors.textDim),
                                  ),
                                )
                              : ListView.builder(
                                  itemCount: _searchResults.length,
                                  itemBuilder: (context, i) {
                                    final article = _searchResults[i];
                                    final bool isSelected =
                                        _selected?.id == article.id;
                                    return GestureDetector(
                                      onTap: () => setState(
                                          () => _selected = isSelected ? null : article),
                                      child: Container(
                                        margin: const EdgeInsets.only(bottom: 8),
                                        padding: const EdgeInsets.all(10),
                                        decoration: BoxDecoration(
                                          color: isSelected
                                              ? HyfaeColors.accentGlow
                                              : HyfaeColors.card,
                                          borderRadius: BorderRadius.circular(10),
                                          border: Border.all(
                                            color: isSelected
                                                ? HyfaeColors.accentDim
                                                : HyfaeColors.border,
                                            width: isSelected ? 1 : 0.5,
                                          ),
                                        ),
                                        child: Row(
                                          children: <Widget>[
                                            Expanded(
                                              child: Text(
                                                article.title,
                                                style: TextStyle(
                                                  color: isSelected
                                                      ? HyfaeColors.accent
                                                      : HyfaeColors.text,
                                                  fontSize: 13,
                                                  fontWeight: isSelected
                                                      ? FontWeight.bold
                                                      : FontWeight.normal,
                                                ),
                                              ),
                                            ),
                                            const SizedBox(width: 8),
                                            WotScoreBadge(
                                                score: article.wotScore),
                                            if (isSelected) ...<Widget>[
                                              const SizedBox(width: 8),
                                              const Icon(
                                                Icons.check_circle,
                                                size: 16,
                                                color: HyfaeColors.accent,
                                              ),
                                            ],
                                          ],
                                        ),
                                      ),
                                    );
                                  },
                                ),
                    ),
                    FilledButton.icon(
                      onPressed: _selected == null || _submitting
                          ? null
                          : _attachArticle,
                      icon: _submitting
                          ? const SizedBox(
                              width: 14, height: 14,
                              child: CircularProgressIndicator(
                                  strokeWidth: 2, color: HyfaeColors.accent),
                            )
                          : Icon(_selected != null && attachedArticleIds.contains(_selected!.id)
                              ? Icons.open_in_new
                              : Icons.link),
                      label: Text(_selected == null
                          ? 'Select an article'
                          : attachedArticleIds.contains(_selected!.id)
                              ? 'Open "${_selected!.title}"'
                              : 'Attach "${_selected!.title}"'),
                    ),
                  ],
                ),

                // ─── Tab 1: New Article ─────────────────────────────────
                SingleChildScrollView(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: <Widget>[
                      const Text(
                        'Draft a new wiki article seeded from this post — '
                        'you\'ll write the full article next.',
                        style: TextStyle(color: HyfaeColors.textDim, fontSize: 11),
                      ),
                      const SizedBox(height: 12),
                      TextField(
                        controller: _titleController,
                        decoration: const InputDecoration(
                          hintText: 'Article title',
                          isDense: true,
                        ),
                      ),
                      const SizedBox(height: 12),
                      FilledButton.icon(
                        onPressed: _openArticleEditor,
                        icon: const Icon(Icons.arrow_forward),
                        label: const Text('Continue to editor'),
                      ),
                    ],
                  ),
                ),

                // ─── Tab 2: Write Note ─────────────────────────────────
                Column(
                  children: <Widget>[
                    const Text(
                      'Add a short context note directly to this post.',
                      style: TextStyle(color: HyfaeColors.textDim, fontSize: 11),
                    ),
                    const SizedBox(height: 12),
                    Expanded(
                      child: TextField(
                        controller: _noteController,
                        maxLines: null,
                        expands: true,
                        autofocus: false,
                        decoration: const InputDecoration(
                          hintText:
                              'Provide missing context, citations, or clarification…',
                          border: OutlineInputBorder(),
                        ),
                      ),
                    ),
                    const SizedBox(height: 12),
                    FilledButton.icon(
                      onPressed: _submitting ? null : _submitNote,
                      icon: _submitting
                          ? const SizedBox(
                              width: 14, height: 14,
                              child: CircularProgressIndicator(
                                  strokeWidth: 2, color: HyfaeColors.accent),
                            )
                          : const Icon(Icons.notes_outlined),
                      label: const Text('Submit Note'),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
