import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/engine_provider.dart';
import '../../../shared/services/post_pin_service.dart';
import '../../../shared/models/post.dart';
import '../../../shared/providers/blocked_tags_provider.dart';
import '../../../shared/providers/pinned_tags_provider.dart';
import '../../../shared/providers/media_labels_provider.dart';
import '../../../shared/providers/person_labels_provider.dart';
import '../../../shared/providers/post_labels_provider.dart';
import '../../../shared/providers/saved_posts_provider.dart';
import '../../../shared/providers/tag_counts_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../src/core/contracts/backend_endpoints.dart';
import '../../moderation/connected_providers.dart';
import '../../moderation/curated_list_picker.dart';
import '../../moderation/label_definition_editor_sheet.dart';
import 'content_warning_picker.dart';
import 'moderation_evidence_picker.dart';

/// The report sheet (ui-rework ticket 06, Penpot's "report -> (ataches
/// label)" board): report a post as a NIP-32 kind:1985 label via
/// moderation.flag, plus the tag-block section (wayfinder ticket 03)
/// — the sheet's documented missing half. A flag is a *social* verdict
/// (WoT-weighted, others see it); a tag block is a *personal* one
/// (local-only, nothing carrying the tag is ever stored on this
/// device). The two are deliberately separate verbs.
///
/// Block-and-report ticket 02 added the person variant: passing
/// [subjectPubkey] instead of [postId] reports the person themselves
/// (moderation.flagPerson, the p-tag profile-label form) — same
/// namespaces, same open vocabulary, no tag-block section (there is
/// no post to untag) and no off-topic value (the value is about the
/// person, not one post's feed placement).
///
/// Namespace is the severity (ADR 0022 as amended): ugc = warning,
/// annotation = neutral note, appreciation = positive signal. Value is
/// open vocabulary under the namespace — the starter set below is the
/// interoperable core, and a custom value is always allowed (ADR 0010's
/// accept-and-normalise: an unknown value is valid, never an error).
class ModerationSheet extends ConsumerStatefulWidget {
  const ModerationSheet({
    super.key,
    this.postId,
    this.subjectPubkey,
    required this.authorNickname,
    this.postTags = const <String>[],
    this.postAuthorPubkey,
    this.media = const <MediaAttachment>[],
    this.preselectCw = false,
    this.proposalList,
  }) : assert(
         (postId == null) != (subjectPubkey == null),
         'exactly one target: postId (a post report) or subjectPubkey (a person report)',
       );

  /// The reported post's id (post mode). Null in person mode.
  final String? postId;

  /// The reported person's pubkey (person mode, block-and-report
  /// ticket 02). Null in post mode.
  final String? subjectPubkey;

  final String authorNickname;

  /// The post's current tags — the off-topic picker's choices (the
  /// value is sent as `off-topic/<tag>`). Always empty in person mode.
  final List<String> postTags;

  /// The independently selectable author target in post mode. Person mode uses
  /// [subjectPubkey] and has no post target, preserving its original flow.
  final String? postAuthorPubkey;
  final List<MediaAttachment> media;

  /// Opens the sheet with the CW picker preselected (the owner's
  /// "add content warning" entry point: a separate intent from
  /// reporting, one that skips the reason vocabulary and lands on the
  /// category chooser).
  final bool preselectCw;

  /// Optional curated list to receive a proposal referencing the newly
  /// published person report. The report remains valid without acceptance.
  final CuratedListRef? proposalList;

  static Future<void> show(
    BuildContext context, {
    String? postId,
    String? subjectPubkey,
    required String authorNickname,
    List<String> postTags = const <String>[],
    String? postAuthorPubkey,
    List<MediaAttachment> media = const <MediaAttachment>[],
    bool preselectCw = false,
    CuratedListRef? proposalList,
  }) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (_) => ModerationSheet(
        postId: postId,
        subjectPubkey: subjectPubkey,
        authorNickname: authorNickname,
        postTags: postTags,
        postAuthorPubkey: postAuthorPubkey,
        media: media,
        preselectCw: preselectCw,
        proposalList: proposalList,
      ),
    );
  }

  @override
  ConsumerState<ModerationSheet> createState() => _ModerationSheetState();
}

/// One pickable reason: (namespace, value) plus the human label.
class _ReasonOption {
  const _ReasonOption(this.namespace, this.value, this.label);

  final String namespace;
  final String value;
  final String label;
}

/// The starter vocabulary (tracker-reconciliation ticket 14 disposition,
/// round 3+5; wayfinder ticket 02 added the off-topic and nsfw values):
/// shipped for interoperability, open to extension. Values are grouped
/// under their namespace severity. The off-topic value is sent as
/// `off-topic/<tag>` — the strongest effect, detaching the post from that
/// tag's feed for readers whose trust applies the label. The sheet
/// substitutes the `<tag>` placeholder with the picked tag.
///
/// The human labels are localized, so the vocabulary is built per-build
/// from [AppLocalizations] rather than living in a const list. The
/// (namespace, value) pairs are protocol identifiers and stay fixed.
List<(String, List<_ReasonOption>)> _starterVocabulary(AppLocalizations l10n) {
  return <(String, List<_ReasonOption>)>[
    (
      l10n.moderationGroupWarnings,
      <_ReasonOption>[
        _ReasonOption('ugc', 'spam', l10n.moderationReasonSpam),
        _ReasonOption('ugc', 'harassment', l10n.moderationReasonHarassment),
        _ReasonOption(
          'ugc',
          'misinformation',
          l10n.moderationReasonMisinformation,
        ),
        _ReasonOption('ugc', 'illegal', l10n.moderationReasonIllegal),
      ],
    ),
    (
      l10n.moderationGroupNotes,
      <_ReasonOption>[
        _ReasonOption(
          'annotation',
          'off-topic/<tag>',
          l10n.moderationReasonOffTopic,
        ),
        _ReasonOption('annotation', 'nsfw', l10n.moderationReasonNsfw),
        // Shared base flag (moderation-ux ticket 17): the base
        // vocabulary shipped for interoperability, custom values
        // always open. `ai-generated` marks AI-generated content —
        // informational, badge-only by default (effectFor's default
        // branch), media-allowed so AI imagery is flaggable.
        _ReasonOption(
          'annotation',
          'ai-generated',
          l10n.moderationReasonAiGenerated,
        ),
        // missing-source / outdated removed from the REPORT starter list
        // (moderation-ux ticket 02): they are rating-axis vocabulary (the
        // compass / wiki well-sourced axis), not report reasons, and their
        // presence made the flow read like a rating form. Still valid on
        // the wire and reachable via the wiki/check surfaces.
        // CW labels are chosen by ContentWarningPicker below. Keeping
        // these in generic reasons would let two paths disagree on
        // normalization and customization.
      ],
    ),
    // The appreciation group (well-sourced / good-faith) is removed from
    // the REPORT starter list (moderation-ux ticket 02): both are
    // rating-axis vocabulary (the wiki's well-sourced axis), not report
    // reasons. They stay valid on the wire, reachable through the
    // wiki/check surfaces where they carry real semantics.
  ];
}

class _ModerationSheetState extends ConsumerState<ModerationSheet> {
  _ReasonOption? _selected;

  /// Independent from the optional prose reason. Unlike generic flags,
  /// a CW must be one fully-normalized wire category at submission.
  // Multiple content warnings per post (the owner's report): the
  // categories are a SET — the submit fans out one cw-* flag per picked
  // category, so a post can carry "cw-gore" and "cw-flashing" together
  // instead of the last pick overwriting the first. The blur gate reads
  // per-label anyway (moderationEffectFor keys on the value), so more
  // labels is strictly more information.
  final Set<String> _cwCategories = <String>{};
  String? _offTopicTag;
  final TextEditingController _reasonController = TextEditingController();
  final TextEditingController _customValueController = TextEditingController();
  bool _submitting = false;
  bool _blocking = false;

  @override
  void initState() {
    super.initState();
    // The "add content warning" entry point (the owner's separate
    // intent from reporting): the sheet opens on the CW picker with no
    // reason option selected, so the submit button reads as "attach
    // this warning" rather than "report".
    if (widget.preselectCw) {
      _reportPost = widget.postId != null;
      _reportAuthor = false;
      _reportMedia = false;
      // A pending CW selection is what keeps the submit enabled; the
      // picker itself renders because the reason vocabulary stays
      // collapsed behind it.
    }
  }

  // Post mode permits any combination of the three targets. Starting with the
  // post selected preserves the old one-reason/one-post flow; media attachments
  // beyond the first still require an explicit per-item selection.
  bool _reportAuthor = false;
  bool _reportPost = true;
  bool _reportMedia = false;
  // The evidence picker's selection (pins-and-saves ticket 03): the
  // author's held posts/comments the person flag concerns. The fan-out
  // pins each one and fires a post flag per item beside the person
  // flag.
  final Set<String> _evidenceSelection = <String>{};
  final Set<String> _selectedMediaHashes = <String>{};
  late final Set<CuratedListRef> _proposalLists = <CuratedListRef>{
    if (widget.proposalList != null) widget.proposalList!,
  };

  List<MediaAttachment> get _addressableMedia => widget.media
      .where((item) => (item.sha256 ?? '').isNotEmpty)
      .toList(growable: false);

  bool _reasonAllowed(_ReasonOption option) {
    if (widget.subjectPubkey != null) return true;
    if (_reportMedia &&
        option.value != 'spam' &&
        option.value != 'nsfw' &&
        option.value != 'ai-generated' &&
        !option.value.startsWith('cw-')) {
      return false;
    }
    if (_reportAuthor) {
      return !option.value.startsWith('off-topic') &&
          option.value != 'nsfw' &&
          option.value != 'ai-generated' &&
          !option.value.startsWith('cw-');
    }
    return true;
  }

  void _setTarget(String target, bool selected) {
    setState(() {
      switch (target) {
        case 'author':
          _reportAuthor = selected;
        case 'post':
          _reportPost = selected;
        case 'media':
          _reportMedia = selected;
          if (selected) _customValueController.clear();
      }
      if (_selected != null && !_reasonAllowed(_selected!)) {
        _selected = null;
        _customValueController.clear();
      }
      if (_reportAuthor) _cwCategories.clear();
    });
  }

  /// Blocks one of the post's tags: the backend purges held content
  /// (own posts excepted) and arms the ingest gate. On success the
  /// sheet closes — the post the user was looking at is usually one of
  /// the purged rows (when it is not their own), so staying open would
  /// render a ghost.
  Future<void> _blockTag(String tag) async {
    if (_blocking) return;
    final AppLocalizations l10n = AppLocalizations.of(context);
    setState(() => _blocking = true);
    final bool ok = await ref.read(blockedTagsProvider.notifier).blockTag(tag);
    if (!mounted) return;
    if (ok) {
      // Blocking unpins (mutual exclusion, ticket 03).
      ref.read(pinnedTagsProvider.notifier).unpinTag(tag);
      ref.invalidate(tagCountsProvider);
      Navigator.of(context).pop();
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(l10n.blockTagBlocked(tag))));
    } else {
      setState(() => _blocking = false);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(l10n.blockTagFailed),
          backgroundColor: HyfaeColors.red,
        ),
      );
    }
  }

  @override
  void dispose() {
    _reasonController.dispose();
    _customValueController.dispose();
    super.dispose();
  }

  /// Resolves the values this submission sends: one per picked CW
  /// category (multi-CW — each becomes its own cw-* flag), or the
  /// single non-CW value (the off-topic option with its picked tag
  /// substituted, the custom value, or the option's own value). The
  /// CW path and the reason path stay mutually exclusive, exactly as
  /// with one category — the picker clears the reason option when a
  /// category is picked, and vice versa.
  List<String> get _resolvedValues {
    if (_cwCategories.isNotEmpty) {
      return _cwCategories.map((String c) => 'cw-$c').toList(growable: false);
    }
    final _ReasonOption? selected = _selected;
    if (selected == null) return const <String>[];
    final String custom = _customValueController.text.trim();
    if (custom.isNotEmpty) return <String>[custom];
    if (selected.value == 'off-topic/<tag>') {
      return <String>['off-topic/${_offTopicTag ?? ''}'];
    }
    return <String>[selected.value];
  }

  Future<void> _submit() async {
    final _ReasonOption? selected = _selected;
    if (_cwCategories.isEmpty && (_resolvedValues.isEmpty || _submitting)) {
      return;
    }
    if (_cwCategories.isNotEmpty && _submitting) return;
    final AppLocalizations l10n = AppLocalizations.of(context);
    // The off-topic option needs a picked tag — a bare off-topic/ with
    // an empty tag names no feed.
    if (selected?.value == 'off-topic/<tag>' &&
        (_offTopicTag == null || _offTopicTag!.isEmpty)) {
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(l10n.moderationPickOffTopicTag)));
      return;
    }
    final bool personReport = widget.subjectPubkey != null;
    // The required reason (pins-and-saves ticket 03): a person flag's
    // prose IS the evidence trail's voice - submit stays blocked until
    // it exists. Post and media flags keep the optional reason.
    final bool personTarget = personReport || _reportAuthor;
    if (personTarget && _reasonController.text.trim().isEmpty) {
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(l10n.moderationReasonRequired)));
      return;
    }
    final List<MediaAttachment> addressable = _addressableMedia;
    final List<String> mediaHashes = !personReport && _reportMedia
        ? (addressable.length == 1
              ? <String>[addressable.single.sha256!]
              : _selectedMediaHashes.toList(growable: false))
        : const <String>[];
    if (!personReport && !_reportAuthor && !_reportPost && !_reportMedia) {
      return;
    }
    if (_reportMedia && !personReport && mediaHashes.isEmpty) {
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(l10n.moderationPickMedia)));
      return;
    }
    final List<String> values = _resolvedValues;
    String? personReportEventId;
    bool reportCompleted = false;
    setState(() => _submitting = true);
    try {
      // Pin-then-act (implicit-endorsement ticket 08): a discovery-ring
      // sample can be trimmed between the card and this submit, and
      // moderation.flag's rootExists check has no transient fallback —
      // the "post does not exist" report. One fetchById stores the
      // note if it slipped; a post already held answers instantly.
      if (!personReport && _reportPost) {
        await ensurePostHeld(ref.read(engineProvider), widget.postId!);
      }
      final requests = <({String operation, Map<String, Object?> payload})>[];
      if (personReport) {
        requests.add((
          operation: BackendEndpoints.moderationFlagPerson,
          payload: <String, Object?>{'pubkey': widget.subjectPubkey},
        ));
        // The evidence fan-out (pins-and-saves ticket 03): one post
        // flag per selected item - the same value, the same reason
        // prose, the existing multi-target shape - plus the pin that
        // keeps the item servable to peers who want-list it. The cap
        // is the picker's own (10 evidence items; the person flag is
        // outside it).
        for (final noteId in _evidenceSelection) {
          requests.add((
            operation: BackendEndpoints.moderationFlag,
            payload: <String, Object?>{'postId': noteId},
          ));
        }
      } else {
        if (_reportAuthor) {
          requests.add((
            operation: BackendEndpoints.moderationFlagPerson,
            payload: <String, Object?>{'pubkey': widget.postAuthorPubkey},
          ));
        }
        if (_reportPost) {
          requests.add((
            operation: BackendEndpoints.moderationFlag,
            payload: <String, Object?>{'postId': widget.postId},
          ));
        }
        for (final hash in mediaHashes) {
          requests.add((
            operation: BackendEndpoints.moderationFlagMedia,
            payload: <String, Object?>{'sha256': hash},
          ));
        }
      }
      // Multi-CW fan-out: one flag per (target, value) pair — a post
      // with gore AND flashing picked carries both cw-gore and
      // cw-flashing. The evidence pins below key on `values.first`,
      // the retraction lookup's key (a person flag always has exactly
      // one value; a CW post's pin backs the first warning).
      for (final request in requests) {
        for (final String value in values) {
          final response = await connectedModerationCommand(
            ref,
            operation: request.operation,
            payload: <String, Object?>{
              ...request.payload,
              'namespace': selected?.namespace ?? 'annotation',
              'value': value,
              'reason': _reasonController.text.trim(),
            },
          );
          if (personReport &&
              request.operation == BackendEndpoints.moderationFlagPerson) {
            personReportEventId = ((response['label'] as Map?)?['eventId'])
                ?.toString();
          }
        }
      }
      // The evidence pins (pins-and-saves ticket 03): one per selected
      // item, written after the flags so a failed flag aborts before
      // custody is claimed. Each pin records the flag value it backs -
      // the retraction lookup's key.
      if (personReport || _reportAuthor) {
        final evidenceAuthor = personReport
            ? widget.subjectPubkey!
            : widget.postAuthorPubkey!;
        for (final noteId in _evidenceSelection) {
          await pinEvidence(
            ref.read(engineProvider),
            noteId: noteId,
            value: values.first,
          );
        }
        if (_evidenceSelection.isNotEmpty) {
          ref.invalidate(personContentProvider(evidenceAuthor));
        }
      }
      reportCompleted = true;
      if (personReportEventId != null && _proposalLists.isNotEmpty) {
        await proposeReportToLists(
          ref,
          reportEventId: personReportEventId,
          lists: _proposalLists,
          reason: _reasonController.text.trim(),
        );
      }
      if (personReport) {
        ref.invalidate(networkContextProvider(widget.subjectPubkey!));
        if (personReportEventId != null) {
          ref.invalidate(reportDetailProvider(personReportEventId));
        }
      }
      // The viewer's own labels are trusted outright on their next reads.
      if (personReport || _reportAuthor) {
        ref.invalidate(
          personFlagsProvider(
            personReport ? widget.subjectPubkey! : widget.postAuthorPubkey!,
          ),
        );
      }
      if (!personReport && _reportPost) {
        // The store drop re-batches the card tier (the sweep's ticket 11).
        ref.read(postLabelsStoreProvider.notifier).drop(widget.postId!);
      }
      for (final hash in mediaHashes) {
        ref.invalidate(mediaFlagsProvider(hash));
      }
      if (mounted) {
        Navigator.of(context).pop();
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(l10n.moderationReportSubmitted)));
      }
    } catch (e) {
      if (mounted) {
        if (reportCompleted) {
          Navigator.of(context).pop();
        }
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(
              reportCompleted
                  ? l10n.moderationReportProposalFailed(e.toString())
                  : l10n.moderationReportFailed(e.toString()),
            ),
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
    final bool personReport = widget.subjectPubkey != null;
    List<(String, List<_ReasonOption>)> vocabulary = _starterVocabulary(l10n);
    if (personReport) {
      // The person vocabulary drops off-topic (a value about one
      // post's feed placement, meaningless about a person) and the
      // content-warning family (nsfw, cw-*: those describe content the
      // person might post, not the person — a warning about a person
      // is ugc's spam/harassment/...). Everything else carries over.
      vocabulary = vocabulary
          .map(
            ((String, List<_ReasonOption>) group) => (
              group.$1,
              group.$2
                  .where(
                    (_ReasonOption o) =>
                        !o.value.startsWith('off-topic') &&
                        o.value != 'nsfw' &&
                        !o.value.startsWith('cw-'),
                  )
                  .toList(),
            ),
          )
          .where(((String, List<_ReasonOption>) group) => group.$2.isNotEmpty)
          .toList();
    } else {
      // One submit sends the same namespace/value to every checked target, so
      // offer only the intersection those targets can honestly carry.
      vocabulary = vocabulary
          .map(
            (group) => (
              group.$1,
              group.$2.where(_reasonAllowed).toList(growable: false),
            ),
          )
          .where((group) => group.$2.isNotEmpty)
          .toList(growable: false);
    }
    final double keyboard = MediaQuery.of(context).viewInsets.bottom;
    // The "add content warning" entry's own layout (owner report: the
    // menu should not contain the report flags and options): the sheet
    // opens FROM a post's options with the intent already known — the
    // target is that post, the vocabulary is the CW picker — so the
    // report form's target checkboxes, reason groups, custom-value
    // field, and block-a-tag section all stay out of the frame. The
    // ordinary Report entry keeps the full form.
    final bool cwMode = widget.preselectCw && !personReport;

    // No self-painted surface: the sheet's color and top radius come
    // from the theme's bottomSheetTheme (surface, radius 14). Painting
    // them here too made this whole subtree a DecoratedBox with a
    // background under Material ListTiles — the assertion every widget
    // test that opens this sheet trips ('ListTile background color or
    // ink splashes may be invisible') and, visually, a second fill over
    // the theme's own.
    return Container(
      padding: EdgeInsets.only(
        top: HyfaeTokens.space4,
        left: HyfaeTokens.space4,
        right: HyfaeTokens.space4,
        bottom: keyboard + HyfaeTokens.space4,
      ),
      child: SingleChildScrollView(
        // Scrollable: the off-topic picker and the block-tag section
        // both grow with the post's tag count, and a post carrying
        // many tags pushed the sheet past the screen (the user's
        // report: overflow on the report sheet).
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Expanded(
                  child: Text(
                    cwMode
                        ? l10n.moderationCwTitle
                        : personReport
                        ? l10n.moderationReportPerson
                        : l10n.moderationReportPost,
                    style: HyfaeText.title,
                  ),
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
            Text(
              cwMode
                  ? l10n.moderationCwIntro
                  : personReport
                  ? l10n.moderationFlagPersonIntro(widget.authorNickname)
                  : l10n.moderationFlagIntro(widget.authorNickname),
              style: HyfaeText.caption,
            ),
            const SizedBox(height: HyfaeTokens.space3),

            if (!personReport && !cwMode) ...<Widget>[
              CheckboxListTile(
                value: _reportAuthor,
                onChanged: widget.postAuthorPubkey == null
                    ? null
                    : (value) => _setTarget('author', value ?? false),
                title: Text(l10n.moderationTargetAuthor, style: HyfaeText.body),
                dense: true,
                contentPadding: EdgeInsets.zero,
                controlAffinity: ListTileControlAffinity.leading,
              ),
              CheckboxListTile(
                value: _reportPost,
                onChanged: (value) => _setTarget('post', value ?? false),
                title: Text(l10n.moderationTargetPost, style: HyfaeText.body),
                dense: true,
                contentPadding: EdgeInsets.zero,
                controlAffinity: ListTileControlAffinity.leading,
              ),
              CheckboxListTile(
                value: _reportMedia,
                onChanged: _addressableMedia.isEmpty
                    ? null
                    : (value) => _setTarget('media', value ?? false),
                title: Text(l10n.moderationTargetMedia, style: HyfaeText.body),
                dense: true,
                contentPadding: EdgeInsets.zero,
                controlAffinity: ListTileControlAffinity.leading,
              ),
              if (_reportMedia && _addressableMedia.length > 1)
                for (var index = 0; index < _addressableMedia.length; index++)
                  Builder(
                    builder: (context) {
                      final item = _addressableMedia[index];
                      final hash = item.sha256!;
                      return CheckboxListTile(
                        value: _selectedMediaHashes.contains(hash),
                        onChanged: (selected) => setState(() {
                          if (selected ?? false) {
                            _selectedMediaHashes.add(hash);
                          } else {
                            _selectedMediaHashes.remove(hash);
                          }
                        }),
                        title: Text(
                          l10n.moderationAttachmentLabel(index + 1),
                          style: HyfaeText.body,
                        ),
                        secondary: SizedBox(
                          width: 48,
                          height: 48,
                          child: item.url == null
                              ? const Icon(Icons.attachment)
                              : Image.network(
                                  item.url!,
                                  fit: BoxFit.cover,
                                  // CORS-blocked hosts fail the byte fetch;
                                  // the <img> element fallback still renders.
                                  webHtmlElementStrategy:
                                      WebHtmlElementStrategy.fallback,
                                  errorBuilder: (_, _, _) =>
                                      const Icon(Icons.attachment),
                                ),
                        ),
                        contentPadding: EdgeInsets.zero,
                        controlAffinity: ListTileControlAffinity.leading,
                      );
                    },
                  ),
              const SizedBox(height: HyfaeTokens.space2),
            ],

            // The evidence affordance (pins-and-saves ticket 03): when
            // a person is the target, "select what it concerns" opens
            // the picker over their held posts and comments. Evidence
            // is optional - the flag fires alone when the picker
            // returns empty or never opens.
            if (personReport || _reportAuthor)
              Padding(
                padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
                child: ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(
                    Icons.fact_check_outlined,
                    color: HyfaeColors.textMuted,
                  ),
                  title: Text(
                    _evidenceSelection.isEmpty
                        ? l10n.evidencePickerAffordance
                        : l10n.evidencePickerSelected(
                            _evidenceSelection.length,
                          ),
                    style: HyfaeText.body,
                  ),
                  trailing: const Icon(Icons.chevron_right),
                  onTap: () async {
                    final author = personReport
                        ? widget.subjectPubkey!
                        : widget.postAuthorPubkey!;
                    final selected = await EvidencePickerSheet.show(
                      context,
                      author,
                    );
                    if (!mounted) return;
                    setState(() {
                      _evidenceSelection
                        ..clear()
                        ..addAll(selected);
                    });
                  },
                ),
              ),

            if (!personReport && !_reportAuthor) ...<Widget>[
              ContentWarningPicker(
                selected: _cwCategories,
                onSelected: (String category) => setState(() {
                  _cwCategories.add(category);
                  _selected = null;
                  _customValueController.clear();
                }),
                onDeselected: (String category) => setState(() {
                  _cwCategories.remove(category);
                }),
              ),
              const SizedBox(height: HyfaeTokens.space2),
            ],
            for (final (String group, List<_ReasonOption> options)
                in cwMode
                    ? const <(String, List<_ReasonOption>)>[]
                    : vocabulary) ...<Widget>[
              Padding(
                padding: const EdgeInsets.only(bottom: HyfaeTokens.space1),
                child: Text(group, style: HyfaeText.label),
              ),
              Wrap(
                spacing: HyfaeTokens.space2,
                runSpacing: HyfaeTokens.space1,
                children: <Widget>[
                  for (final _ReasonOption option in options)
                    ChoiceChip(
                      label: Text(option.label),
                      selected: _selected == option,
                      onSelected: (_) => setState(() {
                        _selected = option;
                        _cwCategories.clear();
                        _customValueController.clear();
                      }),
                    ),
                ],
              ),
              const SizedBox(height: HyfaeTokens.space2),
            ],

            // The off-topic tag picker: which feed the post doesn't belong
            // in. Rendered only for the off-topic option, seeded with the
            // post's own tags (an off-topic flag is about one of them).
            // Off-topic is post-only by construction (filtered out of
            // the person vocabulary above), so the picker needs no
            // person-mode guard.
            if (_selected?.value == 'off-topic/<tag>') ...<Widget>[
              const SizedBox(height: HyfaeTokens.space2),
              Text(l10n.moderationOffTopicForWhichTag, style: HyfaeText.label),
              const SizedBox(height: HyfaeTokens.space1),
              Wrap(
                spacing: HyfaeTokens.space1,
                runSpacing: HyfaeTokens.space1,
                children: <Widget>[
                  for (final String tag in widget.postTags)
                    ChoiceChip(
                      label: Text('#$tag'),
                      selected: _offTopicTag == tag,
                      onSelected: (_) => setState(
                        () => _offTopicTag = _offTopicTag == tag ? null : tag,
                      ),
                    ),
                ],
              ),
            ],

            // Custom value: the vocabulary is open, not a closed enum.
            // Hidden in CW mode: the category IS the value (the picker's
            // own + control covers custom categories), and the bare text
            // field made the CW frame read like a report form.
            if ((personReport || !_reportMedia) && !cwMode) ...<Widget>[
              Row(
                children: <Widget>[
                  Expanded(
                    child: TextField(
                      controller: _customValueController,
                      style: HyfaeText.body,
                      decoration: InputDecoration(
                        hintText: l10n.moderationCustomValueHint,
                        isDense: true,
                      ),
                    ),
                  ),
                  IconButton(
                    tooltip: l10n.labelDefinitionTitle,
                    onPressed: () async {
                      final definition = await LabelDefinitionEditorSheet.show(
                        context,
                        initialValue: _customValueController.text.trim(),
                      );
                      if (definition == null || !mounted) return;
                      setState(() {
                        _selected = null;
                        _customValueController.text = definition.value;
                      });
                    },
                    icon: const Icon(Icons.tune),
                  ),
                ],
              ),
              if (personReport)
                ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Icons.playlist_add),
                  title: Text(
                    _proposalLists.isEmpty
                        ? l10n.moderationProposeLists
                        : l10n.moderationProposeListsSelected(
                            _proposalLists.length,
                          ),
                    style: HyfaeText.body,
                  ),
                  subtitle: Text(l10n.moderationProposeListsExplainer),
                  trailing: const Icon(Icons.chevron_right),
                  onTap: () async {
                    final selectedLists = await showCuratedListPicker(
                      context,
                      selected: _proposalLists,
                    );
                    if (!mounted) return;
                    setState(() {
                      _proposalLists
                        ..clear()
                        ..addAll(selectedLists);
                    });
                  },
                ),
            ],
            const SizedBox(height: HyfaeTokens.space3),

            TextField(
              controller: _reasonController,
              style: HyfaeText.body,
              maxLines: 2,
              decoration: InputDecoration(
                hintText: l10n.moderationReasonHint,
                isDense: true,
              ),
            ),
            const SizedBox(height: HyfaeTokens.space4),

            // The block section (wayfinder ticket 03): the sheet's
            // documented missing half. Blocking a tag purges its held
            // content (own posts excepted) and gates every future ingest
            // — the strongest personal action available here, one per
            // tag, reversible from the tag browser.
            // Tag blocks are post-context actions (a tag the post
            // carries); person mode has none. Hidden in CW mode too: the
            // entry's intent is a warning, not a verdict, and the block
            // chips made the frame read as a report form.
            if (!personReport &&
                !cwMode &&
                widget.postTags.isNotEmpty) ...<Widget>[
              Text(l10n.moderationBlockTagSection, style: HyfaeText.label),
              const SizedBox(height: HyfaeTokens.space1),
              Text(
                l10n.moderationBlockTagExplanation,
                style: HyfaeText.caption,
              ),
              const SizedBox(height: HyfaeTokens.space2),
              Wrap(
                spacing: HyfaeTokens.space2,
                runSpacing: HyfaeTokens.space1,
                children: <Widget>[
                  for (final String tag in widget.postTags)
                    ActionChip(
                      label: Text('#$tag'),
                      onPressed: _blocking ? null : () => _blockTag(tag),
                    ),
                ],
              ),
              const SizedBox(height: HyfaeTokens.space3),
            ],

            SizedBox(
              width: double.infinity,
              child: FilledButton.icon(
                onPressed:
                    (_resolvedValues.isEmpty && _cwCategories.isEmpty) ||
                        _submitting ||
                        (!personReport &&
                            !_reportAuthor &&
                            !_reportPost &&
                            !_reportMedia)
                    ? null
                    : _submit,
                icon: _submitting
                    ? const SizedBox(
                        width: 14,
                        height: 14,
                        child: CircularProgressIndicator(
                          strokeWidth: 2,
                          color: HyfaeTokens.accent,
                        ),
                      )
                    : Icon(
                        cwMode
                            ? Icons.warning_amber_outlined
                            : Icons.flag_outlined,
                        size: 16,
                      ),
                label: Text(
                  cwMode
                      ? l10n.moderationCwSubmit
                      : l10n.moderationSubmitReport,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
