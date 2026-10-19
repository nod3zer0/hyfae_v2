import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../theme/app_theme.dart';
import '../widgets/post_preview_widget.dart';
import '../widgets/wot_score_badge.dart';
import '../engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../modules/wiki/wiki_article_screen.dart';
import '../../modules/wiki/wiki_edit_screen.dart';
import '../../modules/wiki/wiki_providers.dart';
import '../../modules/twitter/post_wiki_context_provider.dart';
import '../../modules/wiki/models/wiki_block.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// Shows the Add Context sheet, which exposes three modes:
/// 1. Link an existing wiki article as context
/// 2. Create a new wiki article seeded from this post
/// 3. Write a plain-text context note (a comment on the post)
class AddContextSheet extends ConsumerStatefulWidget {
  const AddContextSheet({
    super.key,
    required this.postId,
    required this.targetNickname,
    required this.targetContent,
  });

  /// The post the context attaches to. v3's post.attachContext keys the
  /// attachment on the post id — an article id is not a post id.
  final String postId;
  final String targetNickname;
  final String targetContent;

  static Future<void> show(
    BuildContext context, {
    required String postId,
    required String targetNickname,
    required String targetContent,
  }) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (_) => AddContextSheet(
        postId: postId,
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
  final List<WikiArticleSummary> _searchResults = <WikiArticleSummary>[];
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
    // Seed the list from trending (the discover tab's own data) so tab 0 has
    // something to show before the first search.
    Future.microtask(() => _runSearch(''));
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
    try {
      if (query.trim().isEmpty) {
        await ref.read(wikiTrendingProvider.notifier).refresh();
      } else {
        await ref.read(wikiTrendingProvider.notifier).search(query);
      }
      if (!mounted) return;
      setState(() {
        _searchResults
          ..clear()
          ..addAll(ref.read(wikiTrendingProvider).articles);
        _searching = false;
      });
    } on Exception {
      if (mounted) setState(() => _searching = false);
    }
  }

  bool _isAlreadyAttached(WikiArticleSummary article) {
    final attached =
        ref.read(postWikiContextProvider(widget.postId)).value ?? const <WikiBlock>[];
    // The post's context list is keyed by revision id; an article is
    // attached when the pinned revision is its current latest.
    return attached.any((b) => b.id == article.revision.id);
  }

  Future<void> _attachArticle() async {
    if (_selected == null) return;
    // Captured before the awaits below; the snackbars after them need the
    // strings even though the context is stale by then.
    final AppLocalizations l10n = AppLocalizations.of(context);

    // Already attached — attaching again would just create a duplicate row.
    // Open the existing attachment instead of re-attaching it.
    if (_isAlreadyAttached(_selected!)) {
      Navigator.of(context).pop();
      Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => WikiArticleScreen(
            article: WikiArticleRef.fromSummary(_selected!),
          ),
        ),
      );
      return;
    }

    setState(() => _submitting = true);
    try {
      // post.attachContext pins the exact revision: later edits of the
      // article never silently change what this post's context card shows.
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postAttachWikiContext,
        payload: <String, Object?>{
          'postId': widget.postId,
          'authorPubkey': _selected!.authorPubkey,
          'dTag': _selected!.dTag,
          'revisionId': _selected!.revision.id,
        },
      );
      // Invalidate so the post's context list re-fetches with the new row.
      ref.invalidate(postWikiContextProvider(widget.postId));
      if (mounted) {
        Navigator.of(context).pop();
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.contextLinkedAs(_selected!.revision.title)),
            duration: const Duration(seconds: 2),
          ),
        );
      }
    } on Exception catch (e) {
      // Ticket 22 made failures visible; an attach that fails says so
      // instead of silently claiming success.
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.contextNotLinked('$e')),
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
    Navigator.of(context).pop();
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => WikiEditScreen(
          boundPostId: widget.postId,
          boundPostSnippet: widget.targetContent,
          initialTitle: title,
          initialContent: '> ${widget.targetContent.trim()}\n\n',
          isNewArticle: true,
        ),
      ),
    );
  }

  Future<void> _submitNote() async {
    final String note = _noteController.text.trim();
    if (note.isEmpty) return;
    final AppLocalizations l10n = AppLocalizations.of(context);
    setState(() => _submitting = true);
    try {
      // A context note is a comment on the post (comment.create's
      // "discuss any event" wire format carries plain-text notes).
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.commentModule,
        operation: BackendEndpoints.commentCreate,
        payload: <String, Object?>{
          'rootId': widget.postId,
          'content': note,
        },
      );
      if (mounted) {
        Navigator.of(context).pop();
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(l10n.contextNoteAdded)),
        );
      }
    } on Exception catch (e) {
      // The _attachArticle rule: a failed note must say so instead of
      // leaving the sheet open with no explanation (an unhandled async
      // error the user never sees).
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.contextNoteFailed('$e')),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final double keyboardHeight = MediaQuery.of(context).viewInsets.bottom;
    final Set<String> attachedRevisionIds =
        (ref.watch(postWikiContextProvider(widget.postId)).value ?? const <WikiBlock>[])
            .map((b) => b.id)
            .toSet();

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
              Text(
                l10n.addContextTitle,
                style: const TextStyle(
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

          // Tabs — the tiers this sheet hand-picked (accent when selected,
          // textDim when not) are what `ThemeData.tabBarTheme` now carries,
          // so the picks are gone rather than changed: two places answering
          // one rule is how the profile came to answer it differently.
          TabBar(
            controller: _tabController,
            tabs: <Tab>[
              Tab(text: l10n.addContextTabLink),
              Tab(text: l10n.addContextTabNew),
              Tab(text: l10n.addContextTabNote),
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
                      decoration: InputDecoration(
                        hintText: l10n.addContextSearchHint,
                        prefixIcon: const Icon(Icons.search, size: 18),
                        isDense: true,
                      ),
                      onSubmitted: _runSearch,
                    ),
                    const SizedBox(height: 12),
                    Expanded(
                      child: _searching
                          ? const Center(
                              child: CircularProgressIndicator(),
                            )
                          : _searchResults.isEmpty
                              ? Center(
                                  child: Text(
                                    l10n.addContextNoArticles,
                                    style: const TextStyle(color: HyfaeColors.textDim),
                                  ),
                                )
                              : ListView.builder(
                                  itemCount: _searchResults.length,
                                  itemBuilder: (context, i) {
                                    final article = _searchResults[i];
                                    // Compare by revision id: _searchResults is
                                    // rebuilt from fresh provider instances
                                    // each search, so identity comparison
                                    // would silently drop the selection.
                                    final bool isSelected =
                                        _selected?.revision.id == article.revision.id;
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
                                                article.revision.title,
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
                          : Icon(_selected != null && attachedRevisionIds.contains(_selected!.revision.id)
                              ? Icons.open_in_new
                              : Icons.link),
                      label: Text(_selected == null
                          ? l10n.addContextSelectArticle
                          : attachedRevisionIds.contains(_selected!.revision.id)
                              ? l10n.addContextOpenArticle(_selected!.revision.title)
                              : l10n.addContextAttachArticle(_selected!.revision.title)),
                    ),
                  ],
                ),

                // ─── Tab 1: New Article ─────────────────────────────────
                SingleChildScrollView(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: <Widget>[
                      Text(
                        l10n.addContextNewArticleIntro,
                        style: const TextStyle(color: HyfaeColors.textDim, fontSize: 11),
                      ),
                      const SizedBox(height: 12),
                      TextField(
                        controller: _titleController,
                        decoration: InputDecoration(
                          hintText: l10n.addContextArticleTitleHint,
                          isDense: true,
                        ),
                      ),
                      const SizedBox(height: 12),
                      FilledButton.icon(
                        onPressed: _openArticleEditor,
                        icon: const Icon(Icons.arrow_forward),
                        label: Text(l10n.addContextContinueToEditor),
                      ),
                    ],
                  ),
                ),

                // ─── Tab 2: Write Note ─────────────────────────────────
                Column(
                  children: <Widget>[
                    Text(
                      l10n.addContextNoteIntro,
                      style: const TextStyle(color: HyfaeColors.textDim, fontSize: 11),
                    ),
                    const SizedBox(height: 12),
                    Expanded(
                      child: TextField(
                        controller: _noteController,
                        maxLines: null,
                        expands: true,
                        autofocus: false,
                        decoration: InputDecoration(
                          hintText: l10n.addContextNoteHint,
                          border: const OutlineInputBorder(),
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
                      label: Text(l10n.addContextSubmitNote),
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
