import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/engine/engine_helper.dart';
import '../../../shared/engine_provider.dart';
import '../../../shared/providers/post_labels_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../src/core/contracts/backend_endpoints.dart';
import '../revision_context_provider.dart';
import '../wiki_anchors.dart';
import '../wiki_providers.dart';

/// The label-and-context attach sheet (ui-rework ticket 09, Penpot's
/// label/context board): one sheet, two halves, both attached to the
/// revision the reader is viewing.
///
/// Context half: a kind:1111 comment rooted at the revision carrying
/// the 07 anchor triple (quote/prefix/suffix tags), so the note
/// re-anchors across later revisions by text alone. Pre-anchored when
/// the reader selected a span first; the anchor is shown and editable
/// only as text (the span is the selection they made).
///
/// Label half: a NIP-32 kind:1985 label via moderation.flag against
/// the revision id — whole-content level, exactly the report flow of
/// ticket 06 but pointed at an article revision instead of a post.
/// The backend's root lookup bridges to the wiki store (the same
/// resolveRoot bridge comment has), so the revision id is a valid
/// flag target. Distinct from the report sheet: that one frames a
/// violation, this one annotates content — same wire op, different
/// vocabulary emphasis and entry point.
class AttachContextSheet extends ConsumerStatefulWidget {
  const AttachContextSheet({
    super.key,
    required this.article,
    required this.revisionId,
    required this.authorNickname,
    this.preAnchor,
  });

  /// The article the revision belongs to — the revision-context
  /// provider is family-keyed by article, not revision.
  final WikiArticleRef article;

  /// The revision the note anchors into and the label flags — the
  /// immutable thing to point at (ADR 0016).
  final String revisionId;
  final String authorNickname;

  /// The 07 anchor triple, when the sheet opened from a text selection.
  /// Null for an un-anchored note (still a comment on the revision).
  final WikiAnchor? preAnchor;

  static Future<void> show(
    BuildContext context, {
    required WikiArticleRef article,
    required String revisionId,
    required String authorNickname,
    WikiAnchor? preAnchor,
  }) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (_) => AttachContextSheet(
        article: article,
        revisionId: revisionId,
        authorNickname: authorNickname,
        preAnchor: preAnchor,
      ),
    );
  }

  @override
  ConsumerState<AttachContextSheet> createState() => _AttachContextSheetState();
}

class _AttachContextSheetState extends ConsumerState<AttachContextSheet> {
  _ReasonOption? _selectedLabel;
  final TextEditingController _noteController = TextEditingController();
  final TextEditingController _customValueController = TextEditingController();
  bool _submitting = false;

  @override
  void dispose() {
    _noteController.dispose();
    _customValueController.dispose();
    super.dispose();
  }

  Future<void> _submitNote() async {
    // Captured before the await: the post-failure snackbar reads the
    // same frame's strings.
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String content = _noteController.text.trim();
    if (content.isEmpty || _submitting) return;
    setState(() => _submitting = true);
    try {
      final WikiAnchor? anchor = widget.preAnchor;
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.commentModule,
        operation: BackendEndpoints.commentCreate,
        payload: <String, Object?>{
          'rootId': widget.revisionId,
          'content': content,
          if (anchor != null) ...<String, Object?>{
            'quote': anchor.quote,
            'prefix': anchor.prefix,
            'suffix': anchor.suffix,
          },
        },
      );
      // The re-anchoring read: the sheet's note should appear on the
      // next render of the reading surface.
      ref.invalidate(revisionContextProvider(widget.article));
      if (mounted) {
        Navigator.of(context).pop();
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
              content: Text(l10n.wikiContextNoteAttached),
              duration: const Duration(seconds: 2)),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.wikiNoteNotAttached('$e')),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  Future<void> _submitLabel() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final _ReasonOption? selected = _selectedLabel;
    if (selected == null || _submitting) return;
    final String custom = _customValueController.text.trim();
    final String value = custom.isNotEmpty ? custom : selected.value;
    setState(() => _submitting = true);
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationFlag,
        payload: <String, Object?>{
          'postId': widget.revisionId,
          'namespace': selected.namespace,
          'value': value,
          'reason': '',
        },
      );
      ref.invalidate(postLabelsProvider(widget.revisionId));
      if (mounted) {
        Navigator.of(context).pop();
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
              content: Text(l10n.wikiLabelAttached),
              duration: const Duration(seconds: 2)),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.wikiLabelNotAttached('$e')),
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
    final double keyboard = MediaQuery.of(context).viewInsets.bottom;

    return Container(
      decoration: const BoxDecoration(
        color: HyfaeTokens.surface,
        borderRadius: BorderRadius.vertical(
          top: Radius.circular(HyfaeTokens.radiusLg),
        ),
      ),
      padding: EdgeInsets.only(
        top: HyfaeTokens.space4,
        left: HyfaeTokens.space4,
        right: HyfaeTokens.space4,
        bottom: keyboard + HyfaeTokens.space4,
      ),
      child: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
          Row(
            children: <Widget>[
              Expanded(
                child: Text(l10n.wikiAttachToRevision(widget.authorNickname),
                    style: HyfaeText.title),
              ),
              IconButton(
                onPressed: () => Navigator.of(context).pop(),
                icon: const Icon(
                  Icons.close,
                  size: 18,
                  color: HyfaeTokens.textSecondary,
                ),
              ),
            ],
          ),
          if (widget.preAnchor != null) ...<Widget>[
            Container(
              width: double.infinity,
              padding: const EdgeInsets.all(HyfaeTokens.space3),
              decoration: BoxDecoration(
                color: HyfaeTokens.amberDim,
                borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                border: Border.all(color: HyfaeTokens.amber),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Row(
                    children: <Widget>[
                      const Icon(Icons.format_quote,
                          size: 12, color: HyfaeTokens.amber),
                      SizedBox(width: HyfaeTokens.space1),
                      Text(l10n.wikiAnchoredToSpan,
                          style: HyfaeText.label
                              .copyWith(color: HyfaeTokens.amber)),
                    ],
                  ),
                  SizedBox(height: HyfaeTokens.space1),
                  Text(
                    '“${widget.preAnchor!.quote}”',
                    style: HyfaeText.bodySmall.copyWith(
                        fontStyle: FontStyle.italic,
                        color: HyfaeTokens.textSecondary),
                  ),
                ],
              ),
            ),
            SizedBox(height: HyfaeTokens.space3),
          ],
          Text(l10n.wikiContextNoteLabel, style: HyfaeText.label),
          SizedBox(height: HyfaeTokens.space2),
          TextField(
            controller: _noteController,
            style: HyfaeText.body,
            maxLines: 3,
            decoration: InputDecoration(
              hintText: l10n.wikiContextNoteHint,
              isDense: true,
            ),
          ),
          SizedBox(height: HyfaeTokens.space3),
          SizedBox(
            width: double.infinity,
            child: FilledButton.icon(
              onPressed: _submitting ? null : _submitNote,
              icon: _submitting
                  ? const SizedBox(
                      width: 14,
                      height: 14,
                      child: CircularProgressIndicator(
                        strokeWidth: 2,
                        color: HyfaeTokens.accent,
                      ),
                    )
                  : const Icon(Icons.comment_outlined, size: 16),
              label: Text(l10n.wikiAttachContextNote),
            ),
          ),
          SizedBox(height: HyfaeTokens.space4),
          Row(
            children: <Widget>[
              Expanded(child: Text(l10n.wikiLabelThisRevision, style: HyfaeText.label)),
            ],
          ),
          SizedBox(height: HyfaeTokens.space2),
          for (final (String group, List<_ReasonOption> options)
              in _labelVocabulary(l10n)) ...<Widget>[
            Padding(
              padding: const EdgeInsets.only(bottom: HyfaeTokens.space1),
              child: Text(group, style: HyfaeText.caption),
            ),
            Wrap(
              spacing: HyfaeTokens.space2,
              runSpacing: HyfaeTokens.space1,
              children: <Widget>[
                for (final _ReasonOption option in options)
                  ChoiceChip(
                    label: Text(option.label),
                    selected: _selectedLabel == option,
                    onSelected: (_) => setState(() {
                      _selectedLabel = option;
                      _customValueController.clear();
                    }),
                  ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space2),
          ],
          TextField(
            controller: _customValueController,
            style: HyfaeText.body,
            decoration: InputDecoration(
              hintText: l10n.wikiCustomValueHint,
              isDense: true,
            ),
          ),
          SizedBox(height: HyfaeTokens.space3),
          SizedBox(
            width: double.infinity,
            child: FilledButton.tonalIcon(
              onPressed: _selectedLabel == null || _submitting
                  ? null
                  : _submitLabel,
              icon: const Icon(Icons.label_outline, size: 16),
              label: Text(l10n.wikiAttachLabel),
            ),
          ),
          ],
        ),
      ),
    );
  }
}

/// One pickable label: (namespace, value) plus the human label. The
/// vocabulary here is the same starter set the report sheet carries
/// (tracker-reconciliation ticket 14 disposition) with the annotation
/// group first — this sheet annotates, the report sheet warns; the
/// wire shape is identical either way.
class _ReasonOption {
  const _ReasonOption(this.namespace, this.value, this.label);

  final String namespace;
  final String value;
  final String label;
}

/// The pickable label vocabulary, built at call time so the group headers
/// and option labels come from the active locale. The (namespace, value)
/// pairs are protocol data and stay fixed across locales.
List<(String, List<_ReasonOption>)> _labelVocabulary(AppLocalizations l10n) =>
    <(String, List<_ReasonOption>)>[
      (
        l10n.wikiLabelGroupNotes,
        <_ReasonOption>[
          _ReasonOption(
              'annotation', 'missing-source', l10n.wikiLabelMissingSource),
          _ReasonOption('annotation', 'outdated', l10n.wikiLabelOutdated),
          _ReasonOption(
              'annotation', 'needs-citation', l10n.wikiLabelNeedsCitation),
        ],
      ),
      (
        l10n.wikiLabelGroupWarnings,
        <_ReasonOption>[
          _ReasonOption(
              'ugc', 'misinformation', l10n.wikiLabelMisinformation),
        ],
      ),
      (
        l10n.wikiLabelGroupPositive,
        <_ReasonOption>[
          _ReasonOption(
              'appreciation', 'well-sourced', l10n.wikiLabelWellSourced),
          _ReasonOption('appreciation', 'good-faith', l10n.wikiLabelGoodFaith),
        ],
      ),
    ];
