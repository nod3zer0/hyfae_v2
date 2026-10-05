import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../shared/engine/engine_helper.dart';
import '../../../shared/engine_provider.dart';
import '../../../shared/providers/blocked_tags_provider.dart';
import '../../../shared/providers/pinned_tags_provider.dart';
import '../../../shared/providers/post_labels_provider.dart';
import '../../../shared/providers/tag_counts_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../src/core/contracts/backend_endpoints.dart';

/// The report sheet (ui-rework ticket 06, Penpot's "report -> (ataches
/// label)" board): report a post as a NIP-32 kind:1985 label via
/// moderation.flag, plus the tag-block section (wayfinder ticket 03)
/// — the sheet's documented missing half. A flag is a *social* verdict
/// (WoT-weighted, others see it); a tag block is a *personal* one
/// (local-only, nothing carrying the tag is ever stored on this
/// device). The two are deliberately separate verbs.
///
/// Namespace is the severity (ADR 0022 as amended): ugc = warning,
/// annotation = neutral note, appreciation = positive signal. Value is
/// open vocabulary under the namespace — the starter set below is the
/// interoperable core, and a custom value is always allowed (ADR 0010's
/// accept-and-normalise: an unknown value is valid, never an error).
class ModerationSheet extends ConsumerStatefulWidget {
  const ModerationSheet({
    super.key,
    required this.postId,
    required this.authorNickname,
    this.postTags = const <String>[],
  });

  final String postId;
  final String authorNickname;

  /// The post's current tags — the off-topic picker's choices (the
  /// value is sent as `off-topic/<tag>`).
  final List<String> postTags;

  static Future<void> show(
    BuildContext context, {
    required String postId,
    required String authorNickname,
    List<String> postTags = const <String>[],
  }) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (_) => ModerationSheet(
        postId: postId,
        authorNickname: authorNickname,
        postTags: postTags,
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
const List<(String, List<_ReasonOption>)> _starterVocabulary =
    <(String, List<_ReasonOption>)>[
  (
    'Warnings',
    <_ReasonOption>[
      _ReasonOption('ugc', 'spam', 'Spam'),
      _ReasonOption('ugc', 'harassment', 'Harassment'),
      _ReasonOption('ugc', 'misinformation', 'Misinformation'),
      _ReasonOption('ugc', 'illegal', 'Illegal content'),
    ],
  ),
  (
    'Notes',
    <_ReasonOption>[
      _ReasonOption('annotation', 'off-topic/<tag>', 'Off-topic (picks a tag)'),
      _ReasonOption('annotation', 'nsfw', 'NSFW (self-label allowed)'),
      _ReasonOption('annotation', 'missing-source', 'Missing source'),
      _ReasonOption('annotation', 'outdated', 'Outdated'),
      _ReasonOption('annotation', 'cw-violence', 'Content warning: violence'),
      _ReasonOption('annotation', 'cw-gore', 'Content warning: gore'),
      _ReasonOption('annotation', 'cw-sexual', 'Content warning: sexual'),
    ],
  ),
  (
    'Positive',
    <_ReasonOption>[
      _ReasonOption('appreciation', 'well-sourced', 'Well sourced'),
      _ReasonOption('appreciation', 'good-faith', 'Good faith'),
    ],
  ),
];

class _ModerationSheetState extends ConsumerState<ModerationSheet> {
  _ReasonOption? _selected;
  String? _offTopicTag;
  final TextEditingController _reasonController = TextEditingController();
  final TextEditingController _customValueController = TextEditingController();
  bool _submitting = false;
  bool _blocking = false;

  /// Blocks one of the post's tags: the backend purges held content
  /// (own posts excepted) and arms the ingest gate. On success the
  /// sheet closes — the post the user was looking at is usually one of
  /// the purged rows (when it is not their own), so staying open would
  /// render a ghost.
  Future<void> _blockTag(String tag) async {
    if (_blocking) return;
    setState(() => _blocking = true);
    final bool ok = await ref
        .read(blockedTagsProvider.notifier)
        .blockTag(tag);
    if (!mounted) return;
    if (ok) {
      // Blocking unpins (mutual exclusion, ticket 03).
      ref.read(pinnedTagsProvider.notifier).unpinTag(tag);
      ref.invalidate(tagCountsProvider);
      Navigator.of(context).pop();
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('#$tag blocked')),
      );
    } else {
      setState(() => _blocking = false);
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('Could not block the tag - try again'),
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

  /// Resolves the value this submission sends: the off-topic option
  /// with its picked tag substituted (`off-topic/<tag>`), else the
  /// custom value, else the option's own value.
  String get _resolvedValue {
    final _ReasonOption? selected = _selected;
    if (selected == null) return '';
    final String custom = _customValueController.text.trim();
    if (custom.isNotEmpty) return custom;
    if (selected.value == 'off-topic/<tag>') {
      return 'off-topic/${_offTopicTag ?? ''}';
    }
    return selected.value;
  }

  Future<void> _submit() async {
    final _ReasonOption? selected = _selected;
    if (selected == null || _submitting) return;
    // The off-topic option needs a picked tag — a bare off-topic/ with
    // an empty tag names no feed.
    if (selected.value == 'off-topic/<tag>' && (_offTopicTag == null || _offTopicTag!.isEmpty)) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Pick which tag the post is off-topic for')),
      );
      return;
    }
    final String value = _resolvedValue;
    setState(() => _submitting = true);
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationFlag,
        payload: <String, Object?>{
          'postId': widget.postId,
          'namespace': selected.namespace,
          'value': value,
          'reason': _reasonController.text.trim(),
        },
        // The off-topic self-label rule: the author flagging their own
        // post off-topic is rejected by the backend (the untag is their
        // own mechanism), so the sheet never sends it — but the local
        // copy explains the distinction for the values that do apply.
      );
      // The viewer's own label is trusted outright on the next read.
      ref.invalidate(postLabelsProvider(widget.postId));
      if (mounted) {
        Navigator.of(context).pop();
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Report submitted')),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text('Report not submitted: $e'),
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
                  'Report post',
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
            'Flag ${widget.authorNickname}\'s post. Flags are WoT-weighted: '
            'they filter or collapse content in your own feed only — '
            'nothing is removed for anyone else.',
            style: HyfaeText.caption,
          ),
          const SizedBox(height: HyfaeTokens.space3),

          for (final (String group, List<_ReasonOption> options)
              in _starterVocabulary) ...<Widget>[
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
          if (_selected?.value == 'off-topic/<tag>') ...<Widget>[
            const SizedBox(height: HyfaeTokens.space2),
            Text('Off-topic for which tag?', style: HyfaeText.label),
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
                        () => _offTopicTag = _offTopicTag == tag ? null : tag),
                  ),
              ],
            ),
          ],

          // Custom value: the vocabulary is open, not a closed enum.
          TextField(
            controller: _customValueController,
            style: HyfaeText.body,
            decoration: const InputDecoration(
              hintText: 'Custom value (optional, open vocabulary)',
              isDense: true,
            ),
          ),
          const SizedBox(height: HyfaeTokens.space3),

          TextField(
            controller: _reasonController,
            style: HyfaeText.body,
            maxLines: 2,
            decoration: const InputDecoration(
              hintText: 'Reason (optional)',
              isDense: true,
            ),
          ),
          const SizedBox(height: HyfaeTokens.space4),

          // The block section (wayfinder ticket 03): the sheet's
          // documented missing half. Blocking a tag purges its held
          // content (own posts excepted) and gates every future ingest
          // — the strongest personal action available here, one per
          // tag, reversible from the tag browser.
          if (widget.postTags.isNotEmpty) ...<Widget>[
            Text('Block a tag', style: HyfaeText.label),
            const SizedBox(height: HyfaeTokens.space1),
            Text(
              'Never store anything carrying a blocked tag on this '
              'device. Your own posts survive it.',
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
              onPressed: _selected == null || _submitting ? null : _submit,
              icon: _submitting
                  ? const SizedBox(
                      width: 14,
                      height: 14,
                      child: CircularProgressIndicator(
                        strokeWidth: 2,
                        color: HyfaeTokens.accent,
                      ),
                    )
                  : const Icon(Icons.flag_outlined, size: 16),
              label: const Text('Submit report'),
            ),
          ),
        ],
      ),
      ),
    );
  }
}
