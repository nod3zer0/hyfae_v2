import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/wiki_version.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/identity/identity_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/wikilink_parser.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/post_preview_widget.dart';
import '../twitter/post_wiki_context_provider.dart';
import 'models/wiki_block.dart';
import 'wiki_article_screen.dart';
import 'wiki_providers.dart';
import 'widgets/wiki_wikilink_autocomplete.dart';

// TODO: this editor is a plain textarea — a first pass, not the end state. It
// should eventually let a user select a passage of the draft and attach
// context/links to that specific selection, and start a reference thread
// scoped to it, rather than only supporting whole-article editing.
class WikiEditScreen extends ConsumerStatefulWidget {
  const WikiEditScreen({
    super.key,
    this.article,
    this.boundPostId,
    this.boundPostSnippet,
    this.forkOfRevision,
    this.initialTitle,
    this.initialContent,
    this.initialTags = const <String>[],
    this.initialSelection,
    this.isNewArticle = false,
  });

  /// The article being edited, when known (an existing article or a wikilink
  /// target). Null for a brand-new article whose d-tag derives from the title.
  final WikiArticleRef? article;

  /// If this article was created from a post, both should be non-null.
  final String? boundPostId;
  final String? boundPostSnippet;

  /// If this edit is a fork of an existing revision (opened from the multiverse
  /// DAG inspector's "Fork this revision" action), the revision being forked.
  final WikiRevision? forkOfRevision;

  /// Pre-fills the title field — used when creating a brand-new article from
  /// the wiki home screen's "New article" action or the Add Context sheet,
  /// where the title was already entered; also used when editing an existing
  /// article or forking a specific revision, so the editor doesn't open blank
  /// and silently discard whatever was already there.
  final String? initialTitle;

  /// Pre-fills the markdown body — required when editing an existing article's
  /// current revision, or forking a specific DAG node, so the author starts
  /// from the real content instead of an empty editor.
  final String? initialContent;

  /// Pre-fills the tags field — the source revision's tags when editing an
  /// existing article or forking, so the fork path ships what the reader
  /// sees rather than silently dropping the source's tags (the backend
  /// only inherits on a nil tags key, which the UI never sends).
  final List<String> initialTags;

  /// A passage of the pre-filled content to select when the editor opens
  /// (the suggest-a-fix flow hands over the reader's selection so the
  /// author lands on the exact span to retype). Purely a focus
  /// convenience — no content is derived from it.
  final TextRange? initialSelection;

  /// True when opened from a "New article" action rather than an existing
  /// article's edit icon — only affects the submit button's label.
  final bool isNewArticle;

  @override
  ConsumerState<WikiEditScreen> createState() => _WikiEditScreenState();
}

class _WikiEditScreenState extends ConsumerState<WikiEditScreen> {
  final TextEditingController _titleController = TextEditingController();
  final TextEditingController _markdownController = TextEditingController();
  final ScrollController _markdownScrollController = ScrollController();
  final TextEditingController _tagInputController = TextEditingController();
  final FocusNode _tagInputFocus = FocusNode();
  // The draft's tags: trim + lowercase + dedupe on insert, mirroring the
  // backend's normalizeTags (wiki.go) so what the chips show is what the
  // wire ships.
  final List<String> _selectedTags = <String>[];
  bool _preview = false;
  // Defaults on for a fork: publishing the fork and proposing it back to the original
  // author is the common case this editor exists to make cheap, not a rare extra step.
  bool _alsoPropose = true;
  // Same default for the post-bound fork's attach-back (post-improve-flow
  // ticket 04): from an Improve sheet the fork IS the context candidate,
  // so publishing without attaching would strand it one verb short of the
  // competition. Kind 30007 makes the attach replace my previous one.
  bool _alsoAttach = true;

  // ── [[ autocomplete state ──────────────────────────────────────────
  // While the caret sits inside a [[...]] span, locally-held articles
  // matching the typed label are offered; tapping one replaces the span
  // with [[Title@<revision id>]] — the collision-proof link form.
  List<WikilinkSuggestion>? _wikilinkSuggestions;
  Timer? _wikilinkDebounce;

  @override
  void initState() {
    super.initState();
    _markdownController.addListener(_onMarkdownChanged);
    if (widget.initialTitle != null) {
      _titleController.text = widget.initialTitle!;
    }
    if (widget.initialContent != null) {
      _markdownController.text = widget.initialContent!;
    }
    _selectedTags.addAll(widget.initialTags);
    // The suggest-a-fix handoff: land the cursor on the passage the reader
    // selected. After the frame builds (the field must have laid out before
    // a scroll jump can resolve the offset), a no-op selection reapply
    // makes the span visible in the scroll view.
    final TextRange? selection = widget.initialSelection;
    if (selection != null &&
        selection.start >= 0 &&
        selection.end <= _markdownController.text.length) {
      _markdownController.selection = TextSelection(
        baseOffset: selection.start,
        extentOffset: selection.end,
      );
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted) return;
        _scrollSelectionIntoView();
      });
    }
    if (widget.article != null) {
      Future.microtask(
        () => ref
            .read(wikiVersionsProvider.notifier)
            .fetchVersions(widget.article!),
      );
    }
  }

  /// Best-effort scroll so the handed-over selection is on screen: the
  /// field's maxScrollExtent approximates the content height well enough
  /// for a jump; if the math lands short or long, the selection itself is
  /// still applied — the author can scroll manually.
  void _scrollSelectionIntoView() {
    final ScrollPosition pos = _markdownScrollController.position;
    if (!pos.hasContentDimensions) return;
    final int caret = _markdownController.selection.extentOffset;
    final int textLength = _markdownController.text.length;
    if (textLength == 0) return;
    final double fraction = caret / textLength;
    final double target = pos.maxScrollExtent * fraction;
    _markdownScrollController.position.jumpTo(
      target.clamp(pos.minScrollExtent, pos.maxScrollExtent),
    );
  }

  /// Trim + lowercase + dedupe, mirroring the backend's normalizeTags.
  void _addTag(String raw) {
    final String tag = raw.trim().toLowerCase();
    if (tag.isEmpty || _selectedTags.contains(tag)) return;
    setState(() => _selectedTags.add(tag));
    _tagInputController.clear();
  }

  @override
  void dispose() {
    _wikilinkDebounce?.cancel();
    _markdownController.removeListener(_onMarkdownChanged);
    _titleController.dispose();
    _markdownController.dispose();
    _markdownScrollController.dispose();
    _tagInputController.dispose();
    _tagInputFocus.dispose();
    super.dispose();
  }

  /// Caret moved or text changed: if the caret is inside a [[...]] span,
  /// offer articles matching the typed label (debounced — the engine
  /// query is a LIKE scan over every revision, not a keystroke-priced
  /// index); otherwise hide the overlay.
  void _onMarkdownChanged() {
    if (_preview) {
      _wikilinkSuggestions = null;
      return;
    }
    final TextSelection sel = _markdownController.selection;
    final ActiveWikilinkSpan? span = activeWikilinkAt(
      _markdownController.text,
      sel.extentOffset,
    );
    if (span == null) {
      if (_wikilinkSuggestions != null) {
        setState(() => _wikilinkSuggestions = null);
      }
      _wikilinkDebounce?.cancel();
      return;
    }
    final String query = span.query;
    _wikilinkDebounce?.cancel();
    _wikilinkDebounce = Timer(const Duration(milliseconds: 250), () {
      _queryWikilinkSuggestions(query);
    });
    // Show the (loading) overlay immediately so the affordance appears
    // with the first keystroke, not a quarter second later.
    if (_wikilinkSuggestions == null) {
      setState(() => _wikilinkSuggestions = const <WikilinkSuggestion>[]);
    }
  }

  Future<void> _queryWikilinkSuggestions(String query) async {
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiSearch,
        payload: <String, Object?>{'query': query, 'limit': 12},
      );
      if (!mounted) return;
      // The caret may have left the span (or typed on) while the query
      // was in flight — only apply results still relevant to the
      // current span.
      final ActiveWikilinkSpan? span = activeWikilinkAt(
        _markdownController.text,
        _markdownController.selection.extentOffset,
      );
      if (span == null) return;
      final Object? raw = payload['revisions'];
      final List<WikilinkSuggestion> suggestions = raw is List
          ? raw
                .whereType<Map>()
                .map(
                  (Map item) => WikilinkSuggestion.fromRevision(
                    WikiRevision.fromWire(item.cast<String, Object?>()),
                  ),
                )
                .toList(growable: false)
          : const <WikilinkSuggestion>[];
      setState(() => _wikilinkSuggestions = suggestions);
    } on Exception {
      // A failed search leaves the overlay showing its empty state —
      // the author can keep typing the bare [[Title]] form.
      if (mounted) {
        setState(() => _wikilinkSuggestions = const <WikilinkSuggestion>[]);
      }
    }
  }

  /// A suggestion was picked: replace the whole [[...]] span with the
  /// picked article's [[Title@id]] form and land the caret after the
  /// closing brackets.
  void _applyWikilinkSuggestion(WikilinkSuggestion s) {
    final ActiveWikilinkSpan? span = activeWikilinkAt(
      _markdownController.text,
      _markdownController.selection.extentOffset,
    );
    if (span == null) return;
    final String text = _markdownController.text;
    final String replacement = s.completion;
    final int start = span.span.start;
    final int end = span.span.end.clamp(start, text.length);
    final String next = text.replaceRange(start, end, replacement);
    _markdownController.value = _markdownController.value.copyWith(
      text: next,
      selection: TextSelection.collapsed(offset: start + replacement.length),
    );
    setState(() => _wikilinkSuggestions = null);
  }

  Future<void> _submit(
    BuildContext context,
    WikiEditController controller,
  ) async {
    // Captured before the awaits: snackbars after a failure read the
    // strings from the same frame either way.
    final AppLocalizations l10n = AppLocalizations.of(context);
    // Publishing always happens under the caller's own pubkey: a fresh
    // d-tag (or the same one for the caller's own article) via publish, a
    // lineage-marked copy of another author's revision via fork.
    final bool isFork = widget.forkOfRevision != null;
    final bool fromPost = widget.boundPostId != null && widget.isNewArticle;
    WikiArticleRef? resolvedArticle = widget.article;
    try {
      if (fromPost) {
        final Map<String, Object?> result = await controller.submitFromPost(
          postId: widget.boundPostId!,
          title: _titleController.text,
          markdown: _markdownController.text,
          tags: _selectedTags,
        );
        final Map<String, Object?>? rev = (result['revision'] as Map?)
            ?.cast<String, Object?>();
        if (rev != null) {
          resolvedArticle = WikiArticleRef.fromRevision(
            WikiRevision.fromWire(rev),
          );
        }
      } else {
        final Map<String, Object?> result = await controller.submitEdit(
          markdown: _markdownController.text,
          title: _titleController.text,
          // A fork keeps the forked article's d-tag by default; a plain
          // edit keeps the article's; a brand-new article derives it from
          // the title (the backend's normalizeSlug is the authority).
          dTag: isFork
              ? widget.forkOfRevision!.dTag
              : widget.article?.dTag ?? '',
          forkOf: isFork ? widget.forkOfRevision!.id : null,
          // Always the explicit list — the chips are the contract. (The
          // backend's nil-inherits fork branch is moot on the UI path;
          // pre-filling initialTags is what preserves the source's tags.)
          tags: _selectedTags,
        );
        final Map<String, Object?>? rev = (result['revision'] as Map?)
            ?.cast<String, Object?>();
        if (rev != null) {
          resolvedArticle = WikiArticleRef.fromRevision(
            WikiRevision.fromWire(rev),
          );
        }

        // The post-bound fork's second optional step (post-improve-flow
        // ticket 04): the fork published from a post's Improve sheet is a
        // context candidate, so attach it back as the caller's own context.
        // Named partial success on failure - the fork exists either way,
        // submitFromPost's own attach handling, made visible.
        if (_alsoAttach && isFork && widget.boundPostId != null) {
          final String? newRevId = (result['revision'] as Map?)?['id']
              ?.toString();
          if (newRevId != null && newRevId.isNotEmpty) {
            try {
              await EngineHelper.sendCommand(
                engine: ref.read(engineProvider),
                module: BackendEndpoints.postModule,
                operation: BackendEndpoints.postAttachWikiContext,
                payload: <String, Object?>{
                  'postId': widget.boundPostId,
                  'authorPubkey':
                      (result['revision'] as Map?)?['authorPubkey']
                          ?.toString() ??
                      '',
                  'dTag': widget.forkOfRevision!.dTag,
                  'revisionId': newRevId,
                },
              );
              ref.invalidate(postWikiContextProvider(widget.boundPostId!));
            } on Exception catch (e) {
              if (context.mounted) {
                ScaffoldMessenger.of(context).showSnackBar(
                  SnackBar(
                    content: CopyableErrorText(l10n.wikiAttachBackFailed('$e')),
                    backgroundColor: HyfaeColors.red,
                  ),
                );
              }
            }
          }
        }

        // The fork above already published unconditionally under the caller's
        // own pubkey — proposing it back is an additional, optional step asking
        // the original author to review and adopt it. Best-effort: a failed
        // proposal must not read as a failed publish (the fork exists).
        if (_alsoPropose && isFork) {
          final String? proposedId = (result['revision'] as Map?)?['id']
              ?.toString();
          if (proposedId != null && proposedId.isNotEmpty) {
            try {
              await controller.proposeMerge(
                targetDTag: widget.forkOfRevision!.dTag,
                targetAuthorPub: widget.forkOfRevision!.authorPubkey,
                baseRevisionId: widget.forkOfRevision!.id,
                proposedRevisionId: proposedId,
              );
            } on Exception catch (e) {
              if (context.mounted) {
                ScaffoldMessenger.of(context).showSnackBar(
                  SnackBar(
                    content: CopyableErrorText(l10n.wikiProposalFailed('$e')),
                    backgroundColor: HyfaeColors.red,
                  ),
                );
              }
            }
          }
        }
      }
    } on Exception catch (e) {
      if (!context.mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: CopyableErrorText(l10n.wikiPublishFailed('$e')),
          backgroundColor: HyfaeColors.red,
        ),
      );
      return;
    }

    if (!context.mounted) return;
    if (resolvedArticle == null) {
      // Publish returned no revision (or an unusable one) — nothing to open.
      Navigator.of(context).pop();
      return;
    }
    Navigator.of(context).pushReplacement(
      MaterialPageRoute<void>(
        builder: (_) => WikiArticleScreen(article: resolvedArticle!),
      ),
    );
  }

  /// Insert markdown syntax around the current selection or at cursor.
  void _insertMarkdown(String prefix, [String suffix = '']) {
    final TextEditingValue v = _markdownController.value;
    final TextSelection sel = v.selection;
    final String text = v.text;

    final String before = text.substring(0, sel.start < 0 ? 0 : sel.start);
    final String selected = sel.isValid
        ? text.substring(sel.start, sel.end)
        : '';
    final String after = sel.isValid
        ? text.substring(sel.end)
        : text.substring(sel.start < 0 ? 0 : sel.start);

    final String replacement = '$prefix$selected$suffix';
    final int newCursor = before.length + replacement.length;

    _markdownController.value = v.copyWith(
      text: '$before$replacement$after',
      selection: TextSelection.collapsed(offset: newCursor),
    );
  }

  /// Whether the viewer's own attachment already sits on the bound post
  /// (ticket 04's replace-aware wording): one slot per attacher, so any
  /// new attach replaces it, and the copy says that in plain words.
  bool get _myPriorAttachment {
    final String? boundPostId = widget.boundPostId;
    if (boundPostId == null) return false;
    final String? me = ref.watch(identityProvider).value?['pubkey'] as String?;
    if (me == null) return false;
    return (ref.watch(postWikiContextProvider(boundPostId)).value ??
            const <WikiBlock>[])
        .any((b) => b.attacher == me);
  }

  @override
  Widget build(BuildContext context) {
    final bool saving = ref.watch(wikiEditProvider);
    final WikiEditController controller = ref.read(wikiEditProvider.notifier);

    final List<WikiVersion> pendingVersions = ref.watch(wikiVersionsProvider);
    final AppLocalizations l10n = AppLocalizations.of(context);

    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.wikiEditArticleTitle),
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
                        l10n.wikiPendingVersionsFromNetwork(
                          pendingVersions.length,
                        ),
                      ),
                    ),
                  );
                },
                child: Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 10,
                    vertical: 4,
                  ),
                  decoration: BoxDecoration(
                    color: HyfaeColors.amber.withValues(alpha: 0.12),
                    borderRadius: BorderRadius.circular(12),
                    border: Border.all(color: HyfaeColors.amber, width: 0.5),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: <Widget>[
                      const Icon(
                        Icons.people_outline,
                        size: 14,
                        color: HyfaeColors.amber,
                      ),
                      const SizedBox(width: 4),
                      Text(
                        l10n.wikiPendingCount(pendingVersions.length),
                        style: const TextStyle(
                          color: HyfaeColors.amber,
                          fontSize: 11,
                        ),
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
                      hintText: l10n.wikiArticleTitleHint,
                      hintStyle: const TextStyle(color: HyfaeColors.textMuted),
                      border: InputBorder.none,
                      isDense: true,
                      contentPadding: EdgeInsets.zero,
                      suffixIcon: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: <Widget>[
                          const Icon(
                            Icons.people_outline,
                            size: 14,
                            color: HyfaeColors.textDim,
                          ),
                          const SizedBox(width: 4),
                          Text(
                            l10n.wikiContributorsCount(pendingVersions.length),
                            style: const TextStyle(
                              color: HyfaeColors.textDim,
                              fontSize: 10,
                            ),
                          ),
                          const SizedBox(width: 12),
                        ],
                      ),
                    ),
                  ),
                  if (widget.boundPostId != null) ...<Widget>[
                    const SizedBox(height: 8),
                    Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 8,
                        vertical: 4,
                      ),
                      decoration: BoxDecoration(
                        color: HyfaeColors.accentGlow,
                        borderRadius: BorderRadius.circular(6),
                        border: Border.all(
                          color: HyfaeColors.accentDim,
                          width: 0.5,
                        ),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: <Widget>[
                          const Icon(
                            Icons.link,
                            size: 12,
                            color: HyfaeColors.accent,
                          ),
                          const SizedBox(width: 4),
                          Text(
                            l10n.wikiBoundToPost(widget.boundPostId!),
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
                        nickname: l10n.wikiSourcePost,
                        contentSnippet: widget.boundPostSnippet!,
                      ),
                    ],
                  ],
                ],
              ),
            ),

            if (widget.forkOfRevision != null) ...<Widget>[
              const SizedBox(height: 8),
              CheckboxListTile(
                value: _alsoPropose,
                onChanged: (bool? value) =>
                    setState(() => _alsoPropose = value ?? false),
                contentPadding: EdgeInsets.zero,
                dense: true,
                controlAffinity: ListTileControlAffinity.leading,
                title: Text(
                  l10n.wikiAlsoProposeToAuthor,
                  style: HyfaeText.bodySmall.copyWith(
                    color: HyfaeColors.textDim,
                  ),
                ),
              ),
              // The attach-back toggle (post-improve-flow ticket 04): only a
              // fork FROM a post has a post to attach back to. The replace
              // wording appears exactly when the viewer attached one before
              // - kind 30007 replaces it, so the toggle says so in plain
              // words rather than hiding the consequence.
              if (widget.boundPostId != null)
                CheckboxListTile(
                  value: _alsoAttach,
                  onChanged: (bool? value) =>
                      setState(() => _alsoAttach = value ?? false),
                  contentPadding: EdgeInsets.zero,
                  dense: true,
                  controlAffinity: ListTileControlAffinity.leading,
                  title: Text(
                    _myPriorAttachment
                        ? l10n.wikiAttachBackToPostReplacing
                        : l10n.wikiAttachBackToPost,
                    style: HyfaeText.bodySmall.copyWith(
                      color: HyfaeColors.textDim,
                    ),
                  ),
                ),
            ],

            const SizedBox(height: 8),

            // ── Tags ─────────────────────────────────────────────────────
            // Free-form topic tags (kind 8818 t-tags). Pre-filled from the
            // source revision on edit/fork; whatever the chips show is what
            // publish/fork ships. Normalized on insert (the backend's
            // normalizeTags rules) so the wire never surprises the editor.
            Row(
              children: <Widget>[
                Icon(Icons.sell_outlined, size: 14, color: HyfaeColors.textDim),
                const SizedBox(width: 6),
                Expanded(
                  child: Wrap(
                    spacing: 6,
                    runSpacing: 4,
                    children: <Widget>[
                      for (final String tag in _selectedTags)
                        InputChip(
                          label: Text(
                            tag,
                            style: const TextStyle(fontSize: 11),
                          ),
                          visualDensity: VisualDensity.compact,
                          onDeleted: () =>
                              setState(() => _selectedTags.remove(tag)),
                        ),
                      SizedBox(
                        width: 140,
                        child: TextField(
                          controller: _tagInputController,
                          focusNode: _tagInputFocus,
                          style: const TextStyle(fontSize: 12),
                          decoration: InputDecoration(
                            hintText: l10n.wikiTagsHint,
                            hintStyle: const TextStyle(
                              color: HyfaeColors.textMuted,
                              fontSize: 11,
                            ),
                            isDense: true,
                            border: InputBorder.none,
                          ),
                          onSubmitted: _addTag,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),

            const SizedBox(height: 12),

            // ── Edit / Preview toggle ───────────────────────────────────
            Row(
              children: <Widget>[
                FilterChip(
                  selected: !_preview,
                  label: Text(l10n.wikiEditMode),
                  onSelected: (_) => setState(() => _preview = false),
                ),
                const SizedBox(width: 8),
                FilterChip(
                  selected: _preview,
                  label: Text(l10n.wikiPreviewMode),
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
                        tooltip: l10n.wikiToolbarHeading(1),
                        onTap: () => _insertMarkdown('# '),
                      ),
                      _ToolbarButton(
                        label: 'H2',
                        tooltip: l10n.wikiToolbarHeading(2),
                        onTap: () => _insertMarkdown('## '),
                      ),
                      _ToolbarButton(
                        label: 'H3',
                        tooltip: l10n.wikiToolbarHeading(3),
                        onTap: () => _insertMarkdown('### '),
                      ),
                      _ToolbarIconButton(
                        icon: Icons.format_bold,
                        tooltip: l10n.wikiToolbarBold,
                        onTap: () => _insertMarkdown('**', '**'),
                      ),
                      _ToolbarIconButton(
                        icon: Icons.format_italic,
                        tooltip: l10n.wikiToolbarItalic,
                        onTap: () => _insertMarkdown('_', '_'),
                      ),
                      _ToolbarIconButton(
                        icon: Icons.link,
                        tooltip: l10n.wikiToolbarLink,
                        onTap: () => _insertMarkdown('[', '](url)'),
                      ),
                      _ToolbarIconButton(
                        icon: Icons.format_list_bulleted,
                        tooltip: l10n.wikiToolbarBulletList,
                        onTap: () => _insertMarkdown('- '),
                      ),
                      _ToolbarIconButton(
                        icon: Icons.format_quote,
                        tooltip: l10n.wikiToolbarBlockquote,
                        onTap: () => _insertMarkdown('> '),
                      ),
                      _ToolbarIconButton(
                        icon: Icons.code,
                        tooltip: l10n.wikiToolbarCode,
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
                          _markdownController.text.isEmpty
                              ? Text(
                                  l10n.wikiPreviewEmpty,
                                  style: const TextStyle(
                                    color: HyfaeColors.textDim,
                                    fontSize: 13,
                                    height: 1.6,
                                  ),
                                )
                              : MarkdownBody(
                                  data: preprocessWikilinks(
                                    _markdownController.text,
                                  ),
                                  styleSheet: MarkdownStyleSheet(
                                    p: const TextStyle(
                                      color: HyfaeColors.textDim,
                                      fontSize: 13,
                                      height: 1.6,
                                    ),
                                  ),
                                ),
                        ],
                      ),
                    )
                  : TextField(
                      controller: _markdownController,
                      scrollController: _markdownScrollController,
                      maxLines: null,
                      expands: true,
                      decoration: InputDecoration(
                        hintText: l10n.wikiMarkdownHint,
                        border: const OutlineInputBorder(),
                      ),
                    ),
            ),

            const SizedBox(height: 12),

            // ── [[ autocomplete overlay ─────────────────────────────────
            // Rendered only while the caret is inside a [[...]] span.
            if (_wikilinkSuggestions != null)
              WikilinkAutocompleteOverlay(
                suggestions: _wikilinkSuggestions!,
                onSelected: _applyWikilinkSuggestion,
                onDismissed: () => setState(() => _wikilinkSuggestions = null),
              ),

            // ── Submit ─────────────────────────────────────────────────
            // No self-rating step here: rating your own contribution doesn't fit the
            // WoT model (trust scores come from other people's evaluations of you),
            // unlike rating someone else's post/comment elsewhere in the app.
            // The new-from-post path attaches on publish (submitFromPost): the
            // same replace sentence the fork toggle carries appears here in
            // plain words too - one wording for one truth (ticket 04).
            if (widget.isNewArticle &&
                widget.boundPostId != null &&
                _myPriorAttachment)
              Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: Text(
                  l10n.improveReplaceSentence,
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
              ),
            Align(
              alignment: Alignment.centerRight,
              child: FilledButton.icon(
                onPressed: saving ? null : () => _submit(context, controller),
                icon: saving
                    ? const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.save_outlined),
                label: Text(
                  widget.forkOfRevision != null
                      ? (_alsoPropose
                            ? l10n.wikiPublishAndPropose
                            : l10n.wikiPublishFork)
                      : widget.isNewArticle
                      ? l10n.wikiPublishArticle
                      : l10n.wikiSaveEdit,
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
