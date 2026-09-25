import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../shared/engine/engine_helper.dart';
import '../../../shared/engine_provider.dart';
import '../../../shared/providers/post_labels_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../src/core/contracts/backend_endpoints.dart';

/// The report sheet (ui-rework ticket 06, Penpot's "report -> (ataches
/// label)" board): report a post as a NIP-32 kind:1985 label via
/// moderation.flag. Report-only by decision — block/mute has no op
/// anywhere and is parked in the map for its own future decision.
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
  });

  final String postId;
  final String authorNickname;

  static Future<void> show(
    BuildContext context, {
    required String postId,
    required String authorNickname,
  }) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (_) => ModerationSheet(
        postId: postId,
        authorNickname: authorNickname,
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
/// round 3+5): shipped for interoperability, open to extension. Values
/// are grouped under their namespace severity.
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
  final TextEditingController _reasonController = TextEditingController();
  final TextEditingController _customValueController = TextEditingController();
  bool _submitting = false;

  @override
  void dispose() {
    _reasonController.dispose();
    _customValueController.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final _ReasonOption? selected = _selected;
    if (selected == null || _submitting) return;
    // Custom value under the selected namespace — open vocabulary, any
    // string is valid; the picked option's namespace carries over.
    final String custom = _customValueController.text.trim();
    final String value = custom.isNotEmpty ? custom : selected.value;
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
    );
  }
}
