import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/twitter/post_wiki_context_provider.dart';
import '../../modules/wiki/models/wiki_block.dart';
import '../../modules/wiki/wiki_edit_screen.dart';
import '../../modules/wiki/wiki_providers.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/identity/identity_provider.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../../src/core/modules/active_modules_provider.dart';
import '../theme/app_theme.dart';
import 'copyable_error_text.dart';
import '../utils/npub.dart';
import 'attachment_vote_row.dart';
import 'post_preview_widget.dart';
import 'wot_score_badge.dart';

/// The Improve sheet (post-improve-flow tickets 01+03): the one place a
/// post's escalation lives, replacing the two fork-blind verbs. It shows
/// the community's attached contexts with the verdict each earned (the
/// 02 wire facts: tier, tally, and the viewer's own vote), lets the
/// reader vote them up or down (8823, latest-per-voter) or fork one into
/// the editor, and holds the viewer's own single slot - one attachment
/// per (post, attacher), replacing on the next attach (the kind 30007
/// replace rule). The community, not the upstream author, sorts fork
/// from original through the votes themselves.
class ImproveSheet extends ConsumerStatefulWidget {
  const ImproveSheet({
    super.key,
    required this.postId,
    required this.targetNickname,
    required this.targetContent,
  });

  final String postId;
  final String targetNickname;
  final String targetContent;

  static Future<void> show(
    BuildContext context, {
    required String postId,
    required String targetNickname,
    required String targetContent,
  }) async {
    Set<String> active;
    try {
      active = await ProviderScope.containerOf(
        context,
        listen: false,
      ).read(activeModulesProvider.future);
    } catch (_) {
      active = const <String>{'__registry_unknown__'};
    }
    if (!context.mounted ||
        !active.contains('wiki') ||
        !active.contains('community')) {
      return;
    }
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      // The doctrine's sheet fill: page (bg) < sheet (surface) < cards.
      backgroundColor: HyfaeTokens.surface,
      // The menu-sheet rule: scroll-controlled, capped so the scrim
      // still reads as "tap outside" instead of the sheet filling the
      // window.
      constraints: BoxConstraints(
        maxHeight: MediaQuery.sizeOf(context).height * 0.8,
      ),
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(
          top: Radius.circular(HyfaeTokens.radiusLg),
        ),
      ),
      builder: (_) => ImproveSheet(
        postId: postId,
        targetNickname: targetNickname,
        targetContent: targetContent,
      ),
    );
  }

  @override
  ConsumerState<ImproveSheet> createState() => _ImproveSheetState();
}

class _ImproveSheetState extends ConsumerState<ImproveSheet> {
  final TextEditingController _searchController = TextEditingController();
  List<WikiRevision>? _mineResults;
  bool _searching = false;
  bool _submitting = false;
  bool _drafting = false;
  String? _detachFeedback;

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  /// The attach-mine search (01's scoped Link tab): wiki.search over the
  /// node's articles, filtered to the viewer's own - attaching somebody
  /// else's article is what the community section's rows already do.
  Future<void> _searchMine(String query) async {
    if (query.trim().isEmpty) return;
    final String? me = ref.read(identityProvider).value?['pubkey'] as String?;
    setState(() => _searching = true);
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiSearch,
        payload: <String, Object?>{'query': query, 'limit': 20},
      );
      final Object? raw = payload['revisions'];
      final List<WikiRevision> mine = raw is List
          ? raw
                .whereType<Map>()
                .map((m) => WikiRevision.fromWire(m.cast<String, Object?>()))
                .where((r) => r.authorPubkey == me)
                .toList(growable: false)
          : const <WikiRevision>[];
      if (mounted) {
        setState(() {
          _mineResults = mine;
          _searching = false;
        });
      }
    } on Exception {
      // A failed search keeps the previous result list and its field -
      // the author can fix the query and retry.
      if (mounted) setState(() => _searching = false);
    }
  }

  /// Attaches one of my articles as MY context on this post: one row per
  /// attacher, so attaching another replaces the article I attached
  /// before (the sentence the sheet says before this button exists).
  Future<void> _attachMine(WikiRevision article) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    setState(() => _submitting = true);
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postAttachWikiContext,
        payload: <String, Object?>{
          'postId': widget.postId,
          'authorPubkey': article.authorPubkey,
          'dTag': article.dTag,
          'revisionId': article.id,
        },
      );
      ref.invalidate(postWikiContextProvider(widget.postId));
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.contextLinkedAs(article.title)),
            duration: const Duration(seconds: 2),
          ),
        );
      }
    } on Exception catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: CopyableErrorText(l10n.contextNotLinked('$e')),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  /// The seeded draft (01's manual-escalation prefill): wiki.seedFromPost
  /// hands the editor the post's own content and tags, replacing the old
  /// hand-rolled quote the Improve verb and Add Context's New tab each
  /// built by hand.
  Future<void> _draftFromPost() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    setState(() => _drafting = true);
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiSeedFromPost,
        payload: <String, Object?>{'postId': widget.postId},
      );
      final String content = (payload['postContent']?.toString() ?? '').trim();
      final List<String> tags =
          (payload['tags'] as List?)?.map((t) => t.toString()).toList() ??
          const <String>[];
      final String title = content.length > 60
          ? '${content.substring(0, 60)}...'
          : content;
      if (!mounted) return;
      await Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => WikiEditScreen(
            boundPostId: widget.postId,
            boundPostSnippet: content.isEmpty ? widget.targetContent : content,
            initialTitle: title,
            initialContent: '> $content\n\n',
            initialTags: tags,
            isNewArticle: true,
          ),
        ),
      );
    } on Exception catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: CopyableErrorText(l10n.improveDraftFailed('$e')),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _drafting = false);
    }
  }

  /// Removes only the viewer's attachment to this post. The wiki article,
  /// underlying post, and everybody else's attachments are left intact.
  Future<void> _detachMine() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool? confirmed = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        backgroundColor: HyfaeColors.card,
        title: Text(
          l10n.postDetachContextConfirmTitle,
          style: const TextStyle(color: HyfaeColors.text),
        ),
        content: Text(
          l10n.postDetachContextConfirmBody,
          style: const TextStyle(color: HyfaeColors.textDim),
        ),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(l10n.commonCancel),
          ),
          TextButton.icon(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            icon: const Icon(
              Icons.link_off_outlined,
              size: 18,
              color: HyfaeColors.red,
            ),
            label: Text(
              l10n.postDetachContextConfirmAction,
              style: const TextStyle(color: HyfaeTokens.textPrimary),
            ),
          ),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    setState(() {
      _submitting = true;
      _detachFeedback = null;
    });
    try {
      // The engine resolves the viewer's single kind:30007 address. The
      // collapsed card's visible attacher can be someone more trusted, so
      // the UI must never substitute that pubkey for the deletion signer.
      final EngineEvent event = await EngineHelper.sendRequest(
        engine: ref.read(engineProvider),
        type: EngineOperationType.command,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postDetachWikiContext,
        payload: <String, Object?>{'postId': widget.postId},
      );
      if (event.type == 'error') {
        throw Exception(
          event.payload['message']?.toString() ?? 'post.detachContext failed',
        );
      }
      final bool detached = event.payload['detached'] == true;
      final bool published = event.payload['published'] == true;
      if (!mounted) return;
      ref.invalidate(postWikiContextProvider(widget.postId));
      setState(() {
        _detachFeedback = !detached
            ? l10n.postDetachContextNotDetached
            : published
            ? l10n.postDetachContextPublished
            : l10n.postDetachContextLocalOnly;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _detachFeedback = '${l10n.postDetachContextFailed}: $error';
      });
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  /// Forks the PINNED revision of a context row into the editor (the
  /// later-revision trap: the reader forks what this post actually
  /// shows, not whatever the article grew into since). Publishing the
  /// fork is the editor's own path; attaching it back as my context is
  /// ticket 04.
  void _fork(WikiBlock block) {
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => WikiEditScreen(
          article: WikiArticleRef(
            authorPubkey: block.author,
            dTag: block.dTag!,
          ),
          forkOfRevision: WikiRevision(
            id: block.id,
            dTag: block.dTag!,
            title: block.title,
            content: block.content,
            authorPubkey: block.author,
            tags: block.tags,
            createdAt: DateTime.fromMillisecondsSinceEpoch(0),
          ),
          initialTitle: block.title,
          initialContent: block.content,
          initialTags: block.tags,
          boundPostId: widget.postId,
          boundPostSnippet: widget.targetContent,
        ),
      ),
    );
  }

  Widget _contextRow(WikiBlock block) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // Reference-only (backfill ordering): the node holds the attachment's
    // coordinates but never fetched the revision, so there is no title,
    // no content - and nothing to fork.
    final bool forkable = block.title.isNotEmpty;
    final String? me = ref.watch(identityProvider).value?['pubkey'] as String?;
    final bool ownAttachment =
        block.attachedByViewer || (me != null && block.attacher == me);
    final (String label, Color color) = switch (block.tier) {
      'prominent' => (l10n.checkTierProminent, HyfaeTokens.accent),
      'plain' => (l10n.checkTierPlain, HyfaeTokens.textSecondary),
      _ => (l10n.checkTierHidden, HyfaeColors.textMuted),
    };
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              Expanded(
                child: Text(
                  block.title.isEmpty
                      ? l10n.improveUnnamedRevision
                      : block.title,
                  style: HyfaeText.heading.copyWith(
                    color: HyfaeTokens.textPrimary,
                  ),
                ),
              ),
              if (block.tier != null)
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: HyfaeTokens.space2,
                    vertical: 1,
                  ),
                  decoration: BoxDecoration(
                    color: color.withValues(alpha: 0.12),
                    borderRadius: BorderRadius.circular(HyfaeTokens.radiusFull),
                    border: Border.all(
                      color: color.withValues(alpha: 0.4),
                      width: 0.5,
                    ),
                  ),
                  child: Text(
                    label,
                    style: HyfaeText.caption.copyWith(color: color),
                  ),
                ),
            ],
          ),
          const SizedBox(height: 4),
          Row(
            children: <Widget>[
              // Both names are facts of the row: who the article is by,
              // and who attached it to this post (attaching is curation,
              // the votes judge the fit - ADR 0034).
              if (block.attacher?.isNotEmpty ?? false)
                Expanded(
                  child: Text(
                    l10n.improveRowMeta(
                      shortPubkey(block.author),
                      shortPubkey(block.attacher!),
                    ),
                    style: HyfaeText.caption.copyWith(
                      color: HyfaeColors.textDim,
                    ),
                  ),
                )
              else
                const Spacer(),
              WotScoreBadge(score: block.wotScore),
            ],
          ),
          if ((block.dTag?.isNotEmpty ?? false) &&
              (block.attacher?.isNotEmpty ?? false) &&
              block.author.isNotEmpty)
            AttachmentVoteRow(
              key: ValueKey('${block.id}-vote'),
              postId: widget.postId,
              block: block,
              initialVote: block.myVote,
            ),
          if (!forkable)
            Padding(
              padding: const EdgeInsets.only(bottom: 4),
              child: Text(
                l10n.improveForkUnavailable,
                style: HyfaeText.caption.copyWith(color: HyfaeColors.textDim),
              ),
            ),
          Wrap(
            alignment: WrapAlignment.end,
            spacing: 4,
            children: <Widget>[
              if (ownAttachment)
                TextButton.icon(
                  style: TextButton.styleFrom(
                    foregroundColor: HyfaeTokens.textPrimary,
                    minimumSize: const Size(48, 48),
                  ),
                  onPressed: _submitting ? null : _detachMine,
                  icon: const Icon(
                    Icons.link_off_outlined,
                    size: 18,
                    color: HyfaeColors.red,
                  ),
                  label: Text(l10n.postDetachContext),
                ),
              TextButton.icon(
                onPressed: forkable ? () => _fork(block) : null,
                icon: const Icon(Icons.edit_outlined, size: 18),
                label: Text(l10n.improveFork),
              ),
            ],
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String? me = ref.watch(identityProvider).value?['pubkey'] as String?;
    final List<WikiBlock> blocks =
        ref.watch(postWikiContextProvider(widget.postId)).value ??
        const <WikiBlock>[];
    // My own row belongs to the Yours section, not the community list -
    // one slot per attacher, so at most one of these is mine.
    final List<WikiBlock> mine = blocks
        .where((b) => b.attachedByViewer || (me != null && b.attacher == me))
        .toList();
    final List<WikiBlock> theirs = blocks
        .where((b) => !b.attachedByViewer && (me == null || b.attacher != me))
        .toList();

    return Padding(
      padding: EdgeInsets.only(
        bottom: MediaQuery.viewInsetsOf(context).bottom + 20,
        top: 20,
        left: 20,
        right: 20,
      ),
      child: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Row(
              children: <Widget>[
                Text(
                  l10n.improveSheetTitle,
                  style: HyfaeText.title.copyWith(
                    color: HyfaeTokens.textPrimary,
                  ),
                ),
                const Spacer(),
                IconButton(
                  onPressed: () => Navigator.of(context).pop(),
                  icon: const Icon(Icons.close, color: HyfaeColors.textMuted),
                ),
              ],
            ),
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
            Text(
              l10n.improveCommunitySection,
              style: HyfaeText.heading.copyWith(color: HyfaeTokens.textPrimary),
            ),
            const SizedBox(height: 8),
            if (theirs.isEmpty)
              Text(
                l10n.improveCommunityEmpty,
                style: HyfaeText.caption.copyWith(color: HyfaeColors.textDim),
              )
            else
              ...theirs.map(_contextRow),
            const SizedBox(height: 16),
            Text(
              l10n.improveYoursSection,
              style: HyfaeText.heading.copyWith(color: HyfaeTokens.textPrimary),
            ),
            const SizedBox(height: 8),
            ...mine.map(_contextRow),
            if (mine.isEmpty)
              Text(
                l10n.improveYoursEmpty,
                style: HyfaeText.caption.copyWith(color: HyfaeColors.textDim),
              ),
            if (_detachFeedback != null)
              Padding(
                padding: const EdgeInsets.only(bottom: 12),
                // Page SnackBars are behind the modal barrier. Keep this
                // operation's outcome in the sheet the reader can still see.
                child: Semantics(
                  key: const ValueKey('detach-context-feedback'),
                  liveRegion: true,
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      const Icon(
                        Icons.info_outline,
                        size: 18,
                        color: HyfaeTokens.textSecondary,
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          _detachFeedback!,
                          style: HyfaeText.caption.copyWith(
                            color: HyfaeTokens.textPrimary,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            const SizedBox(height: 12),
            if (mine.isNotEmpty)
              Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: Text(
                  l10n.improveReplaceSentence,
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
              ),
            TextField(
              controller: _searchController,
              decoration: InputDecoration(
                hintText: l10n.improveSearchMineHint,
                prefixIcon: const Icon(Icons.search, size: 18),
                isDense: true,
              ),
              onSubmitted: _searchMine,
            ),
            const SizedBox(height: 8),
            if (_searching)
              const Center(child: CircularProgressIndicator())
            else if (_mineResults != null) ...<Widget>[
              if (_mineResults!.isEmpty)
                Text(
                  l10n.improveNoMine,
                  style: HyfaeText.caption.copyWith(color: HyfaeColors.textDim),
                )
              else
                ..._mineResults!.map(
                  (article) => Container(
                    margin: const EdgeInsets.only(bottom: 8),
                    padding: const EdgeInsets.all(10),
                    decoration: BoxDecoration(
                      color: HyfaeColors.card,
                      borderRadius: BorderRadius.circular(10),
                      border: Border.all(color: HyfaeColors.border, width: 0.5),
                    ),
                    child: Row(
                      children: <Widget>[
                        Expanded(
                          child: Text(
                            article.title,
                            style: HyfaeText.heading.copyWith(
                              color: HyfaeTokens.textPrimary,
                            ),
                          ),
                        ),
                        TextButton(
                          onPressed: _submitting
                              ? null
                              : () => _attachMine(article),
                          child: Text(l10n.improveAttach),
                        ),
                      ],
                    ),
                  ),
                ),
            ],
            const SizedBox(height: 8),
            OutlinedButton.icon(
              onPressed: _drafting ? null : _draftFromPost,
              icon: _drafting
                  ? const SizedBox(
                      width: 14,
                      height: 14,
                      child: CircularProgressIndicator(
                        strokeWidth: 2,
                        color: HyfaeColors.accent,
                      ),
                    )
                  : const Icon(Icons.note_add_outlined),
              label: Text(l10n.improveNewFromPost),
            ),
          ],
        ),
      ),
    );
  }
}
