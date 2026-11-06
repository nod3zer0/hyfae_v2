import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart' show SelectedContent;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/wiki_version.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/identity/identity_provider.dart';
import '../../shared/utils/wiki_link_opener.dart';
import '../../shared/utils/wikilink_parser.dart';
import 'revision_context_provider.dart';
import 'wiki_anchors.dart';
import 'wiki_backlinks_panel.dart';
import 'wiki_diff_screen.dart';
import 'wiki_edit_screen.dart';
import 'wiki_graph_screen.dart';
import 'wiki_merge_requests_screen.dart';
import 'wiki_my_version_provider.dart';
import 'wiki_providers.dart';
import 'wiki_revision_screen.dart';
import 'wiki_tag_feed_screen.dart';
import 'widgets/anchored_notes_sheet.dart';
import 'widgets/attach_context_sheet.dart';
import 'widgets/wiki_alternate_versions_sheet.dart';
import 'widgets/wiki_highlighted_prose.dart';
import 'widgets/wiki_label_badges.dart';
import 'widgets/wiki_link_preview.dart';

/// The article reader (ui-rework ticket 04). An article is
/// (authorPubkey, dTag) — which revision to render is the reader's own
/// choice (latest by default, ADR 0016); there is no server-synthesized
/// "primary" anymore, so [selected] is whatever the reader last picked via
/// the alternate-versions sheet or the DAG inspector.
///
/// Per-reader current version (ADR 0026): this screen renders whatever
/// revision the reader's state resolves to — the automerge ordering and
/// my-version pinning machinery that *chooses* that revision is ticket
/// 08's, built on top of this surface.
class WikiArticleScreen extends ConsumerWidget {
  const WikiArticleScreen({super.key, required this.article});

  final WikiArticleRef article;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final WikiArticleState articleState = ref.watch(
      wikiArticleProvider(article),
    );
    final WikiRevision? selected = articleState.selected;

    // Anchored context notes, re-anchored against the rendered revision.
    final RevisionContextState contextState = ref.watch(
      revisionContextProvider(article),
    );
    final List<AnchoredNote> reAnchored = selected == null
        ? const <AnchoredNote>[]
        : reAnchorNotes(contextState.notes, selected.content);

    return Scaffold(
      appBar: AppBar(
        title: Text(article.dTag, style: HyfaeText.title),
        actions: <Widget>[
          IconButton(
            tooltip: l10n.wikiAttachContextOrLabelTooltip,
            onPressed: selected == null
                ? null
                : () {
                    AttachContextSheet.show(
                      context,
                      article: article,
                      revisionId: selected.id,
                      authorNickname: selected.authorNickname,
                    );
                  },
            icon: const Icon(Icons.add_comment_outlined),
          ),
          IconButton(
            tooltip: l10n.wikiRevisionHistoryTooltip,
            onPressed: () {
              Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => WikiRevisionScreen(article: article),
                ),
              );
            },
            icon: const Icon(Icons.history_outlined),
          ),
          IconButton(
            tooltip: l10n.wikiLocalGraphTooltip,
            onPressed: () {
              Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => WikiGraphScreen(article: article),
                ),
              );
            },
            icon: const Icon(Icons.hub_outlined),
          ),
          IconButton(
            tooltip: l10n.wikiSaveToLibraryTooltip,
            onPressed: () async {
              final AppLocalizations l10n = AppLocalizations.of(context);
              try {
                await ref
                    .read(wikiLibraryProvider.notifier)
                    .save(article.authorPubkey, article.dTag);
                if (!context.mounted) return;
                ScaffoldMessenger.of(context).showSnackBar(
                  SnackBar(
                    content: Text(l10n.wikiSavedToLibrary),
                    duration: const Duration(seconds: 2),
                  ),
                );
              } on Exception catch (e) {
                if (!context.mounted) return;
                ScaffoldMessenger.of(context).showSnackBar(
                  SnackBar(
                    content: Text(l10n.wikiSaveFailed('$e')),
                    backgroundColor: HyfaeColors.red,
                  ),
                );
              }
            },
            icon: const Icon(Icons.bookmark_add_outlined),
          ),
          IconButton(
            tooltip: l10n.wikiMergeRequestsTooltip,
            onPressed: () {
              Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => WikiMergeRequestsScreen(article: article),
                ),
              );
            },
            icon: const Icon(Icons.call_merge),
          ),
          // The two node-local mute switches (fact-checks ticket 05):
          // revision-notification mute and hide-attachments.
          IconButton(
            tooltip: l10n.wikiMuteTooltip,
            onPressed: () => _showMuteSheet(context, article),
            icon: const Icon(Icons.volume_off_outlined),
          ),
          IconButton(
            tooltip: l10n.wikiEditArticleTooltip,
            onPressed: selected == null
                ? null
                : () {
                    // Editing someone else's article is a fork (this node
                    // publishes under its own pubkey); editing your own is a
                    // new revision of it. WikiEditScreen decides from the
                    // revision's author.
                    Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) => WikiEditScreen(
                          article: article,
                          initialTitle: selected.title,
                          initialContent: selected.content,
                          initialTags: selected.tags,
                        ),
                      ),
                    );
                  },
            icon: const Icon(Icons.edit_outlined),
          ),
        ],
      ),
      body: articleState.loading && selected == null
          ? const Center(
              child: CircularProgressIndicator(color: HyfaeColors.accent),
            )
          : articleState.error != null && selected == null
          ? Center(
              // A failed load is a door, not a dead end. The human
              // line leads; the raw engine error (a machine string
              // like "wiki.listRevisions returned no data (type:
              // ack) - is the real engine loaded?") drops to a
              // secondary caption - worth reading when reporting a
              // bug, not worth reading first; and Retry re-runs
              // the load instead of stranding the reader. The
              // screenshot pass photographed the old version: one
              // line of exception text centered in a void.
              child: Padding(
                padding: const EdgeInsets.all(HyfaeTokens.space5),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: <Widget>[
                    Text(
                      l10n.wikiArticleLoadFailed,
                      style: HyfaeText.body.copyWith(
                        color: HyfaeTokens.textPrimary,
                      ),
                      textAlign: TextAlign.center,
                    ),
                    const SizedBox(height: HyfaeTokens.space3),
                    Text(
                      '${articleState.error}',
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textSecondary,
                      ),
                      textAlign: TextAlign.center,
                    ),
                    const SizedBox(height: HyfaeTokens.space4),
                    OutlinedButton.icon(
                      onPressed: () => ref
                          .read(wikiArticleProvider(article).notifier)
                          .refresh(),
                      icon: const Icon(Icons.refresh, size: 16),
                      label: Text(l10n.commonRetry),
                    ),
                  ],
                ),
              ),
            )
          : SingleChildScrollView(
              padding: const EdgeInsets.all(HyfaeTokens.space4),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  // Header: title, version picker, author/revision meta.
                  Text(
                    selected?.title.isNotEmpty == true
                        ? selected!.title
                        : article.dTag,
                    style: HyfaeText.display,
                  ),
                  SizedBox(height: HyfaeTokens.space2),
                  if (selected != null)
                    Row(
                      children: <Widget>[
                        // This call site passed the WHOLE nickname as the
                        // "initials" — a 15-character string in a 20px circle
                        // paints straight out of it and over the text beside it.
                        // `name:` is the parameter that cannot be misused that
                        // way: it takes a name and draws one character.
                        AvatarWidget(radius: 10, name: selected.authorNickname),
                        SizedBox(width: HyfaeTokens.space2),
                        Expanded(
                          child: Text(
                            '${selected.authorPubkey} · '
                            '${l10n.wikiAuthorCount(articleState.authorCount)} · '
                            '${l10n.wikiRevisionCount(articleState.revisions.length)}',
                            style: HyfaeText.caption,
                            overflow: TextOverflow.ellipsis,
                          ),
                        ),
                      ],
                    ),
                  SizedBox(height: HyfaeTokens.space3),

                  // Topic tags on this revision (t-tags on the kind 8818
                  // event): what the article is about, per its author.
                  // Tapping opens the local tag feed — articles this
                  // node holds under the same tag.
                  if (selected != null && selected.tags.isNotEmpty) ...<Widget>[
                    Wrap(
                      spacing: 6,
                      runSpacing: 4,
                      children: <Widget>[
                        for (final String tag in selected.tags)
                          ActionChip(
                            label: Text(
                              '#$tag',
                              style: const TextStyle(fontSize: 11),
                            ),
                            visualDensity: VisualDensity.compact,
                            onPressed: () => Navigator.of(context).push(
                              MaterialPageRoute<void>(
                                builder: (_) => WikiTagFeedScreen(tag: tag),
                              ),
                            ),
                          ),
                      ],
                    ),
                    SizedBox(height: HyfaeTokens.space3),
                  ],

                  // Stats row + version picker + rating entry.
                  _ArticleStatsRow(article: article, selected: selected),
                  SizedBox(height: HyfaeTokens.space2),

                  // The changed-since-last-read badge (fact-checks
                  // ticket 09): the resolved revision differs from
                  // the one this reader last read — resolveCurrent
                  // computed it, only a read erases it. Tapping
                  // opens the diff against what was last read;
                  // when that revision is no longer held locally
                  // the badge stays informative but inert (there
                  // is no honest "from" content to diff against).
                  if (selected != null && articleState.changedSinceRead)
                    _ChangedSinceReadBadge(
                      article: article,
                      selected: selected,
                      lastRead: articleState.lastReadRevision,
                    ),
                  SizedBox(height: HyfaeTokens.space4),

                  if (selected == null)
                    Padding(
                      padding: const EdgeInsets.symmetric(vertical: 20),
                      child: Center(
                        child: Text(
                          articleState.error == null
                              ? l10n.wikiNoRevisionsYet
                              : l10n.wikiTryAgainReachable,
                          style: const TextStyle(color: HyfaeColors.textMuted),
                        ),
                      ),
                    )
                  else ...<Widget>[
                    // Labels on this revision (trusted side only —
                    // ADR 0022: a stranger's label has no effect on
                    // what this viewer sees).
                    WikiLabelBadges(revisionId: selected.id),
                    SizedBox(height: HyfaeTokens.space3),
                    // The reading surface: prose with disputed spans
                    // highlighted, stale notes parked below. Selectable
                    // so a span can be picked for the attach sheet
                    // (ticket 09's selection flow).
                    _SelectableProse(
                      article: article,
                      revision: selected,
                      reAnchored: reAnchored,
                    ),
                    SizedBox(height: HyfaeTokens.space4),
                    WikiBacklinksPanel(article: article),
                  ],
                ],
              ),
            ),
    );
  }
}

/// Stats row (the sketch's agreedment/forks/saved-by strip) + the
/// subjective-view version picker + this node's endorse/debunk verdict on
/// the rendered revision.
///
/// The rating entry is NOT the post compass: rating.rate roots at notes
/// only, and a wiki revision is not a note. The wiki domain's own verdict
/// op is wiki.endorse (endorse/debunk, kind 8820) — already registered,
/// wired here through the article state's verdict path.
class _ArticleStatsRow extends ConsumerWidget {
  const _ArticleStatsRow({required this.article, required this.selected});

  final WikiArticleRef article;
  final WikiRevision? selected;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // Live endorse/debunk counts for the rendered revision come from the
    // DAG provider (wiki.dag already carries EndorsementCounts per node)
    // — the gap ticket 04 recorded when it hardcoded these to 0. Falls
    // back to 0/0 while the DAG loads or the revision isn't in it yet.
    final WikiDagState dag = ref.watch(wikiDagProvider(article));
    final WikiArticleState articleState = ref.watch(
      wikiArticleProvider(article),
    );
    final String? basisCaption = selected == null
        ? null
        : basisCaptionFor(l10n, articleState.resolveBasis);
    final WikiDagNode? node = selected == null
        ? null
        : dag.nodes
              .where((WikiDagNode n) => n.eventId == selected!.id)
              .firstOrNull;
    final int endorseCount = node?.endorseCount ?? 0;
    final int debunkCount = node?.debunkCount ?? 0;

    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space3,
        vertical: HyfaeTokens.space2,
      ),
      decoration: BoxDecoration(
        color: HyfaeTokens.surface,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeTokens.outline),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              // Version picker: the reader's own current-view choice.
              GestureDetector(
                onTap: selected == null
                    ? null
                    : () async {
                        await ref
                            .read(wikiVersionsProvider.notifier)
                            .fetchVersions(article);
                        if (!context.mounted) return;
                        final WikiVersionSelection? selection =
                            await WikiAlternateVersionsSheet.show(context);
                        if (selection == null || !context.mounted) return;
                        await _handleVersionSelection(
                          context,
                          ref,
                          selection,
                          selected,
                        );
                      },
                child: Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: HyfaeTokens.space2,
                    vertical: HyfaeTokens.space1,
                  ),
                  decoration: BoxDecoration(
                    color: HyfaeTokens.accentGlow,
                    borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                    border: Border.all(color: HyfaeTokens.outlineActive),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: <Widget>[
                      const Icon(
                        Icons.visibility_outlined,
                        size: 12,
                        color: HyfaeTokens.accent,
                      ),
                      SizedBox(width: HyfaeTokens.space1),
                      Text(l10n.wikiSubjectiveView, style: HyfaeText.label),
                    ],
                  ),
                ),
              ),
              const Spacer(),
              _VerdictButtons(article: article, revisionId: selected?.id),
            ],
          ),
          SizedBox(height: HyfaeTokens.space2),
          Text(
            selected == null
                ? l10n.wikiNoRevisionSelected
                : l10n.wikiEndorsedBy(
                    endorseCount,
                    debunkCount,
                    _shortId(selected!.id),
                  ),
            style: HyfaeText.caption,
          ),
          // Why the rendered revision is the reader's current (ADR
          // 0034, fact-checks ticket 09): the resolve basis, shown only
          // when the resolution itself chose the view — a pinned
          // choice is the reader's own statement, not the graph's.
          if (basisCaption != null)
            articleState.resolveBasis == 'contested'
                ? _ContestedBasisBadge(
                    selected: selected!,
                    contestedWith: articleState.contestedWith,
                  )
                : Text(basisCaption, style: HyfaeText.caption),
        ],
      ),
    );
  }

  /// The resolve-basis caption, or null when the selection was pinned,
  /// unresolved, or the basis unrecognized — never a fabricated
  /// reason.
  String? basisCaptionFor(AppLocalizations l10n, String basis) {
    switch (basis) {
      case 'trusted-endorsement':
        return l10n.wikiResolveBasisTrusted;
      case 'global-endorsement':
        return l10n.wikiResolveBasisGlobal;
      case 'contested':
        return l10n.wikiResolveBasisContested;
      case 'newest':
        return l10n.wikiResolveBasisNewest;
      default:
        return null;
    }
  }

  String _shortId(String id) => id.length > 8 ? id.substring(0, 8) : id;

  Future<void> _handleVersionSelection(
    BuildContext context,
    WidgetRef ref,
    WikiVersionSelection selection,
    WikiRevision? selected,
  ) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final WikiVersion version = selection.version;
    switch (selection.action) {
      case WikiVersionAction.use:
        try {
          await ref
              .read(wikiVersionsProvider.notifier)
              .acceptVersion(version.eventId, 5);
        } on Exception catch (e) {
          if (context.mounted) {
            ScaffoldMessenger.of(context).showSnackBar(
              SnackBar(
                content: Text(l10n.wikiSwitchVersionFailed('$e')),
                backgroundColor: HyfaeColors.red,
              ),
            );
          }
          return;
        }
        // Pin locally (ADR 0026 per-reader current version) so the
        // choice survives restarts, alongside the trust write above.
        await ref
            .read(wikiMyVersionProvider.notifier)
            .pin(article, version.eventId);
        await ref
            .read(wikiArticleProvider(article).notifier)
            .selectRevision(version.eventId);
        if (context.mounted) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(
              content: Text(l10n.wikiNowShowingVersion(version.authorNickname)),
              duration: const Duration(seconds: 2),
            ),
          );
        }
        return;
      case WikiVersionAction.fork:
        Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => WikiEditScreen(
              article: article,
              forkOfRevision: WikiRevision(
                id: version.eventId,
                dTag: version.dTag,
                title: version.title,
                content: version.content,
                authorPubkey: version.authorPub,
                createdAt: version.createdAt,
              ),
              initialTitle: version.title,
              initialContent: version.content,
              initialTags: version.tags,
            ),
          ),
        );
        return;
      case WikiVersionAction.compare:
        final String? resolved = await Navigator.of(context).push<String>(
          MaterialPageRoute<String>(
            builder: (_) => WikiDiffScreen(
              primaryLabel: l10n.wikiYourCurrentVersion,
              primaryContent: selected?.content ?? '',
              alternateLabel: version.authorNickname,
              alternateContent: version.content,
            ),
          ),
        );
        if (resolved == null || !context.mounted) return;
        Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => WikiEditScreen(
              article: article,
              forkOfRevision: WikiRevision(
                id: version.eventId,
                dTag: version.dTag,
                title: version.title,
                content: version.content,
                authorPubkey: version.authorPub,
                createdAt: version.createdAt,
              ),
              initialTitle: version.title,
              initialContent: resolved,
              initialTags: version.tags,
            ),
          ),
        );
        return;
    }
  }
}

/// The selectable reading surface (ticket 09's selection flow): the
/// highlighted prose wrapped in a SelectionArea whose context menu
/// carries an "attach context" button alongside copy. A SelectionArea
/// reports only the selected string, not offsets — the anchor's span
/// is recovered by matching the selection back into the revision's
/// markdown ([findSelectionRange]), tolerant of the markup runs the
/// renderer strips (`==` wrappers, emphasis) but honest about the rest:
/// a selection that cannot be matched anchors nothing rather than
/// creating a note that parks stale on arrival.
///
/// Tapping a highlighted span (no selection active) opens the notes
/// anchored there instead.
class _SelectableProse extends ConsumerStatefulWidget {
  const _SelectableProse({
    required this.article,
    required this.revision,
    required this.reAnchored,
  });

  final WikiArticleRef article;
  final WikiRevision revision;
  final List<AnchoredNote> reAnchored;

  @override
  ConsumerState<_SelectableProse> createState() => _SelectableProseState();
}

class _SelectableProseState extends ConsumerState<_SelectableProse> {
  String? _selection;

  void _openAttachSheet([WikiAnchor? preAnchor]) {
    AttachContextSheet.show(
      context,
      article: widget.article,
      revisionId: widget.revision.id,
      authorNickname: widget.revision.authorNickname,
      preAnchor: preAnchor,
    );
  }

  /// The "attach context" toolbar button: resolve the selection into a
  /// markdown span and open the sheet pre-anchored. An unmatchable
  /// selection still opens the sheet, un-anchored — attaching context
  /// to the revision is better than failing the reader's intent, and
  /// the note simply rides as a root-level comment.
  void _handleAttach(SelectableRegionState region) {
    final String? selection = _selection;
    region.clearSelection();
    if (selection == null || selection.trim().isEmpty) {
      _openAttachSheet();
      return;
    }
    final TextRange? range = findSelectionRange(
      selection,
      widget.revision.content,
    );
    if (range == null) {
      _openAttachSheet();
      return;
    }
    _openAttachSheet(
      buildAnchor(widget.revision.content, range.start, range.end),
    );
  }

  /// The "suggest a fix" toolbar button: open the editor on this
  /// revision with the selected passage pre-selected, so the author
  /// lands on the exact span to retype. A fork of someone else's
  /// article (the editor's "also propose to author" checkbox then
  /// chains the merge request into their inbox); a plain new revision
  /// of the local user's own. The selection is a focus convenience
  /// only — nothing is derived from it, and an unmatchable selection
  /// still opens the editor (the honest degrade, same policy as
  /// _handleAttach).
  Future<void> _handleSuggestFix(SelectableRegionState region) async {
    final String? selection = _selection;
    region.clearSelection();
    TextRange? range;
    if (selection != null && selection.trim().isNotEmpty) {
      range = findSelectionRange(selection, widget.revision.content);
    }
    final WikiRevision rev = widget.revision;
    // Own article → a new revision of it; someone else's → a fork under
    // this node's pubkey. Resolved here, at navigation time — the editor
    // stays dumb about authorship.
    String? ownPubkey;
    try {
      final Map<String, dynamic> identity = await ref.read(
        identityProvider.future,
      );
      ownPubkey = identity['pubkey'] as String?;
    } on Exception {
      ownPubkey = null;
    }
    if (!mounted) return;
    final bool isOwn = ownPubkey != null && ownPubkey == rev.authorPubkey;
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => WikiEditScreen(
          article: widget.article,
          forkOfRevision: isOwn ? null : rev,
          initialTitle: rev.title,
          initialContent: rev.content,
          initialTags: rev.tags,
          initialSelection: range,
        ),
      ),
    );
  }

  /// A wikilink was tapped. Two href forms come out of
  /// preprocessWikilinks: `wiki://id/<hex>` names one revision of one
  /// article — resolve it locally (wiki.get) and open that article at
  /// its latest revision; a revision this node doesn't hold falls back
  /// to the same place a bare slug link goes, the by-d-tag search
  /// screen, which is the multiverse's disambiguation flow. A bare
  /// `wiki://<slug>` link goes there directly — it never named an
  /// author.
  Future<void> _handleWikilinkTap(String href) async {
    final String? targetId = wikiLinkTargetId(href);
    if (targetId == null) {
      final String dTag = wikiLinkArticleId(href) ?? href;
      if (!mounted) return;
      Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => WikiDTagSearchScreen(dTag: dTag),
        ),
      );
      return;
    }
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiGet,
        payload: <String, Object?>{'revisionId': targetId},
      );
      final Map<String, Object?>? rev = (payload['revision'] as Map?)
          ?.cast<String, Object?>();
      if (rev != null) {
        final WikiRevision revision = WikiRevision.fromWire(rev);
        if (revision.authorPubkey.isNotEmpty && revision.dTag.isNotEmpty) {
          if (!mounted) return;
          Navigator.of(context).push(
            MaterialPageRoute<void>(
              builder: (_) => WikiArticleScreen(
                article: WikiArticleRef.fromRevision(revision),
              ),
            ),
          );
          return;
        }
      }
    } on Exception {
      // Not held locally (or the lookup failed) — the search-screen
      // fallback below is the same destination a bare slug link gets.
    }
    if (!mounted) return;
    // No revision content to derive a title from; the id itself is the
    // only hint. by-d-tag with a hex id finds nothing local — an empty
    // result screen, the honest answer for a link this node can't
    // resolve yet (the reader can widen their network and retry).
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => WikiDTagSearchScreen(dTag: targetId),
      ),
    );
  }

  /// Resolves a wiki:// href to a preview of its target article, local
  /// queries only (ticket 04: "no hover-induced fetching"). Id links
  /// read the revision straight out of wiki.get's response; slug links
  /// take the newest locally-held revision of that d-tag via wiki.byDTag
  /// — the same first hit the search screen would show. Unresolvable
  /// targets return null: no card, the reader just taps as before.
  Future<WikilinkPreviewData?> _resolveWikilinkPreview(
    WidgetRef ref,
    String href,
  ) async {
    final String? targetId = wikiLinkTargetId(href);
    if (targetId != null) {
      try {
        final Map<String, Object?> payload = await EngineHelper.sendQuery(
          engine: ref.read(engineProvider),
          module: BackendEndpoints.wikiModule,
          operation: BackendEndpoints.wikiGet,
          payload: <String, Object?>{'revisionId': targetId},
        );
        final Map<String, Object?>? rev = (payload['revision'] as Map?)
            ?.cast<String, Object?>();
        if (rev == null) return null;
        return WikilinkPreviewData.fromRevision(WikiRevision.fromWire(rev));
      } on Exception {
        return null;
      }
    }
    final String dTag = wikiLinkArticleId(href) ?? href;
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiByDTag,
        payload: <String, Object?>{'dTag': dTag},
      );
      final Object? raw = payload['revisions'];
      if (raw is! List || raw.isEmpty) return null;
      final Map<String, Object?> first = (raw.first as Map)
          .cast<String, Object?>();
      return WikilinkPreviewData.fromRevision(WikiRevision.fromWire(first));
    } on Exception {
      return null;
    }
  }

  /// Merges the re-anchored spans into the revision's markdown as
  /// `==...==` markers the prose widget's DisputedSpanSyntax picks up,
  /// then rewrites `[[...]]` wikilinks into real markdown links — the
  /// reading path's counterpart of the editor preview's preprocessing.
  /// Without it a published article renders the literal `[[Title]]`
  /// brackets (the span merge and the wikilink rewrite touch disjoint
  /// syntaxes, so the order is safe either way).
  String _markedContent(WikiRevision rev, List<AnchoredNote> notes) {
    final List<TextRange> spans = notes
        .where((AnchoredNote n) => n.range != null)
        .map((AnchoredNote n) => n.range!)
        .toList();
    String content = rev.content;
    if (spans.isNotEmpty) {
      final List<HighlightedSpan> runs = mergeSpans(spans, rev.content);
      final StringBuffer buf = StringBuffer();
      for (final HighlightedSpan run in runs) {
        buf.write(run.highlighted ? '==${run.text}==' : run.text);
      }
      content = buf.toString();
    }
    return preprocessWikilinks(content);
  }

  @override
  Widget build(BuildContext context) {
    return SelectionArea(
      onSelectionChanged: (SelectedContent? content) {
        // The callback fires with the toolbar's own copy action too —
        // plainText is null once the selection collapses.
        final String? text = content?.plainText;
        _selection = (text == null || text.isEmpty) ? null : text;
      },
      contextMenuBuilder:
          (BuildContext context, SelectableRegionState selectableRegionState) {
            final bool canAttach =
                _selection != null && _selection!.trim().isNotEmpty;
            return AdaptiveTextSelectionToolbar.buttonItems(
              anchors: selectableRegionState.contextMenuAnchors,
              buttonItems: <ContextMenuButtonItem>[
                ...selectableRegionState.contextMenuButtonItems,
                ContextMenuButtonItem(
                  label: AppLocalizations.of(
                    context,
                  ).wikiSelectionMenuAttachContext,
                  onPressed: canAttach
                      ? () {
                          ContextMenuController.removeAny();
                          _handleAttach(selectableRegionState);
                        }
                      : null,
                ),
                ContextMenuButtonItem(
                  label: AppLocalizations.of(
                    context,
                  ).wikiSelectionMenuSuggestFix,
                  onPressed: canAttach
                      ? () {
                          ContextMenuController.removeAny();
                          _handleSuggestFix(selectableRegionState);
                        }
                      : null,
                ),
              ],
            );
          },
      child: WikiHighlightedProse(
        content: _markedContent(widget.revision, widget.reAnchored),
        staleNotes: widget.reAnchored.where((n) => n.isStale).toList(),
        anchoredNotes: widget.reAnchored,
        onWikilinkTap: _handleWikilinkTap,
        onExternalLinkTap: (String href) {
          // http(s) only — isLaunchableExternalHref's gate; anything
          // else stays inert rather than routing arbitrary schemes to
          // the platform.
          final Uri? uri = Uri.tryParse(href);
          if (uri != null) {
            unawaited(openExternalLink(uri));
          }
        },
        resolveWikilinkPreview: (String href) =>
            _resolveWikilinkPreview(ref, href),
        onSpanTap: (List<AnchoredNote> notes) {
          if (notes.isEmpty) return;
          AnchoredNotesSheet.show(context, notes: notes);
        },
      ),
    );
  }
}

/// The endorse/debunk verdict buttons — the wiki domain's rating entry
/// (rating.rate roots at notes only; wiki.endorse is the revision-rooted
/// verdict, ticket 19 group B). Compass behavior untouched: this is not
/// the two-axis post compass.
class _VerdictButtons extends ConsumerWidget {
  const _VerdictButtons({required this.article, required this.revisionId});

  final WikiArticleRef article;
  final String? revisionId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (revisionId == null) return const SizedBox.shrink();
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        _VerdictButton(
          label: l10n.wikiVerdictEndorse,
          color: HyfaeTokens.accent,
          dim: HyfaeTokens.accentGlow,
          icon: Icons.thumb_up_outlined,
          onPressed: () => _submit(context, ref, 'endorse'),
        ),
        SizedBox(width: HyfaeTokens.space2),
        _VerdictButton(
          label: l10n.wikiVerdictDebunk,
          color: HyfaeTokens.red,
          dim: HyfaeTokens.redDim,
          icon: Icons.thumb_down_outlined,
          onPressed: () => _submit(context, ref, 'debunk'),
        ),
      ],
    );
  }

  Future<void> _submit(
    BuildContext context,
    WidgetRef ref,
    String verdict,
  ) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiEndorse,
        payload: <String, Object?>{
          'revisionId': revisionId,
          'verdict': verdict,
          'reason': '',
        },
      );
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(
              verdict == 'endorse'
                  ? l10n.wikiRevisionEndorsed
                  : l10n.wikiRevisionDebunked,
            ),
            duration: const Duration(seconds: 2),
          ),
        );
      }
    } on Exception catch (e) {
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.wikiVerdictFailed('$e')),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    }
  }
}

class _VerdictButton extends StatelessWidget {
  const _VerdictButton({
    required this.label,
    required this.color,
    required this.dim,
    required this.icon,
    required this.onPressed,
  });

  final String label;
  final Color color;
  final Color dim;
  final IconData icon;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onPressed,
      borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
      child: Container(
        padding: const EdgeInsets.symmetric(
          horizontal: HyfaeTokens.space2,
          vertical: HyfaeTokens.space1,
        ),
        decoration: BoxDecoration(
          color: dim,
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Icon(icon, size: 14, color: color),
            SizedBox(width: HyfaeTokens.space1),
            Text(label, style: HyfaeText.label.copyWith(color: color)),
          ],
        ),
      ),
    );
  }
}

/// A contested resolution is evidence about two revisions, not an error or a
/// fabricated winner. The rival arrives complete in resolveCurrent, so the
/// comparison needs no second lookup. With no rival, the caption remains
/// visible but deliberately inert.
class _ContestedBasisBadge extends StatelessWidget {
  const _ContestedBasisBadge({
    required this.selected,
    required this.contestedWith,
  });

  final WikiRevision selected;
  final WikiRevision? contestedWith;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool canDiff =
        contestedWith != null && contestedWith!.id != selected.id;
    return Padding(
      padding: const EdgeInsets.only(top: HyfaeTokens.space2),
      child: InkWell(
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
        onTap: canDiff
            ? () => Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => WikiDiffScreen(
                    primaryLabel: l10n.wikiCurrentLabel(
                      selected.authorNickname,
                    ),
                    primaryContent: selected.content,
                    alternateLabel: contestedWith!.authorNickname,
                    alternateContent: contestedWith!.content,
                  ),
                ),
              )
            : null,
        child: Container(
          width: double.infinity,
          padding: const EdgeInsets.symmetric(
            horizontal: HyfaeTokens.space3,
            vertical: HyfaeTokens.space2,
          ),
          decoration: BoxDecoration(
            color: HyfaeTokens.amberDim,
            borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
            border: Border.all(color: HyfaeTokens.amber, width: 0.5),
          ),
          child: Row(
            children: <Widget>[
              const Icon(
                Icons.compare_arrows_outlined,
                size: 14,
                color: HyfaeTokens.amber,
              ),
              SizedBox(width: HyfaeTokens.space2),
              Expanded(
                child: Text(
                  l10n.wikiResolveBasisContested,
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
              ),
              if (canDiff)
                Text(
                  l10n.wikiCompareRevisionsTitle,
                  style: HyfaeText.caption.copyWith(color: HyfaeTokens.accent),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

/// The changed-since-last-read badge (fact-checks ticket 09): an amber
/// row between the stats and the prose. Tapping opens the diff
/// against the revision the reader last read; a last-read revision no
/// longer held locally renders the badge inert — an honest "it
/// changed" with no fabricated "from".
class _ChangedSinceReadBadge extends StatelessWidget {
  const _ChangedSinceReadBadge({
    required this.article,
    required this.selected,
    required this.lastRead,
  });

  final WikiArticleRef article;
  final WikiRevision selected;
  final WikiRevision? lastRead;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool canDiff = lastRead != null && lastRead!.id != selected.id;
    return Padding(
      padding: const EdgeInsets.only(top: 2),
      child: InkWell(
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
        onTap: canDiff
            ? () => Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => WikiDiffScreen(
                    primaryLabel: l10n.wikiLastReadLabel,
                    primaryContent: lastRead!.content,
                    alternateLabel: l10n.wikiCurrentLabel(
                      selected.authorNickname,
                    ),
                    alternateContent: selected.content,
                  ),
                ),
              )
            : null,
        child: Container(
          width: double.infinity,
          padding: const EdgeInsets.symmetric(
            horizontal: HyfaeTokens.space3,
            vertical: HyfaeTokens.space2,
          ),
          decoration: BoxDecoration(
            color: HyfaeTokens.amberDim,
            borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
            border: Border.all(color: HyfaeTokens.amber, width: 0.5),
          ),
          child: Row(
            children: <Widget>[
              const Icon(Icons.update, size: 14, color: HyfaeTokens.amber),
              SizedBox(width: HyfaeTokens.space2),
              Expanded(
                child: Text(
                  l10n.wikiChangedSinceRead,
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
              ),
              if (canDiff)
                Text(
                  l10n.wikiChangedSinceReadAction,
                  style: HyfaeText.caption.copyWith(color: HyfaeTokens.accent),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Opens the article's two node-local mute switches (fact-checks
/// ticket 05) in a sheet — see [_WikiMuteSheet].
Future<void> _showMuteSheet(BuildContext context, WikiArticleRef article) {
  return showModalBottomSheet<void>(
    context: context,
    backgroundColor: HyfaeColors.card,
    builder: (_) => _WikiMuteSheet(article: article),
  );
}

/// The article's mute switches (fact-checks ticket 05, ADR 0034):
/// muting revision notifications (no wiki.revised rows for this
/// article) and hiding its attachments on posts are two independent
/// node-local toggles — either, neither, or both. A failed write
/// reverts the switch (the optimistic provider's rollback) and says
/// so.
class _WikiMuteSheet extends ConsumerWidget {
  const _WikiMuteSheet({required this.article});

  final WikiArticleRef article;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final WikiMuteState mute = ref.watch(wikiMuteProvider(article));
    return SafeArea(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.all(HyfaeTokens.space4),
            child: Text(l10n.wikiMuteTitle, style: HyfaeText.title),
          ),
          SwitchListTile(
            value: mute.muteRevisions,
            title: Text(
              l10n.wikiMuteRevisions,
              style: HyfaeText.body.copyWith(color: HyfaeColors.text),
            ),
            onChanged: mute.loading
                ? null
                : (bool value) => _set(context, ref, muteRevisions: value),
          ),
          SwitchListTile(
            value: mute.hideAttachments,
            title: Text(
              l10n.wikiMuteHideAttachments,
              style: HyfaeText.body.copyWith(color: HyfaeColors.text),
            ),
            onChanged: mute.loading
                ? null
                : (bool value) => _set(context, ref, hideAttachments: value),
          ),
        ],
      ),
    );
  }

  /// Toggles one switch, re-sending the other's current value —
  /// wiki.mute replaces the whole row.
  Future<void> _set(
    BuildContext context,
    WidgetRef ref, {
    bool? muteRevisions,
    bool? hideAttachments,
  }) async {
    final WikiMuteController controller = ref.read(
      wikiMuteProvider(article).notifier,
    );
    final WikiMuteState current = ref.read(wikiMuteProvider(article));
    try {
      await controller.set(
        muteRevisions: muteRevisions ?? current.muteRevisions,
        hideAttachments: hideAttachments ?? current.hideAttachments,
      );
    } on Exception catch (e) {
      if (context.mounted) {
        final AppLocalizations l10n = AppLocalizations.of(context);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.wikiMuteFailed('$e')),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    }
  }
}

/// A wikilink knows only the target article's d-tag, not its author — this
/// screen searches for that d-tag (wiki.search on the d-tag text) and lets
/// the reader pick whose article to open, rather than silently guessing.
class WikiDTagSearchScreen extends ConsumerWidget {
  const WikiDTagSearchScreen({super.key, required this.dTag});

  final String dTag;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<List<WikiArticleSummary>> results = ref.watch(
      wikiDTagSearchProvider(dTag),
    );
    return Scaffold(
      appBar: AppBar(title: Text(dTag)),
      body: results.when(
        loading: () => const Center(
          child: CircularProgressIndicator(color: HyfaeColors.accent),
        ),
        error: (Object e, StackTrace _) => Center(
          child: Text(
            l10n.wikiTagSearchFailed('$e'),
            style: const TextStyle(color: HyfaeColors.textMuted),
            textAlign: TextAlign.center,
          ),
        ),
        data: (List<WikiArticleSummary> articles) => articles.isEmpty
            ? Center(
                child: Text(
                  l10n.wikiNoLocalArticleForTag(dTag),
                  style: const TextStyle(color: HyfaeColors.textMuted),
                  textAlign: TextAlign.center,
                ),
              )
            : ListView.builder(
                padding: const EdgeInsets.all(10),
                itemCount: articles.length,
                itemBuilder: (BuildContext context, int index) {
                  final WikiArticleSummary a = articles[index];
                  return ListTile(
                    title: Text(
                      a.revision.title.isEmpty ? a.dTag : a.revision.title,
                    ),
                    subtitle: Text(
                      l10n.wikiByAuthor(
                        a.authorPubkey.length > 12
                            ? '${a.authorPubkey.substring(0, 12)}…'
                            : a.authorPubkey,
                      ),
                      style: const TextStyle(fontSize: 11),
                    ),
                    onTap: () => Navigator.of(context).pushReplacement(
                      MaterialPageRoute<void>(
                        builder: (_) => WikiArticleScreen(
                          article: WikiArticleRef.fromSummary(a),
                        ),
                      ),
                    ),
                  );
                },
              ),
      ),
    );
  }
}
