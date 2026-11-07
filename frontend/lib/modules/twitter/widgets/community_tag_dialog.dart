import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/engine/engine_helper.dart';
import '../../../shared/engine_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../src/core/contracts/backend_endpoints.dart';

class CommunityTagDialog extends ConsumerStatefulWidget {
  const CommunityTagDialog({super.key, required this.postId});

  final String postId;

  static Future<bool> show(
    BuildContext context, {
    required String postId,
  }) async {
    return await showDialog<bool>(
          context: context,
          builder: (_) => CommunityTagDialog(postId: postId),
        ) ??
        false;
  }

  @override
  ConsumerState<CommunityTagDialog> createState() => _CommunityTagDialogState();
}

class _CommunityTagDialogState extends ConsumerState<CommunityTagDialog> {
  final TextEditingController _controller = TextEditingController();
  bool _submitting = false;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final tag = _controller.text.trim().toLowerCase();
    if (tag.isEmpty || _submitting) return;
    final l10n = AppLocalizations.of(context);
    setState(() => _submitting = true);
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationTagPost,
        payload: <String, Object?>{'postId': widget.postId, 'tag': tag},
      );
      if (mounted) Navigator.of(context).pop(true);
    } catch (error) {
      if (mounted) {
        setState(() => _submitting = false);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.communityTagFailed(error.toString())),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return AlertDialog(
      backgroundColor: HyfaeColors.card,
      title: Text(
        l10n.communityTagTitle,
        style: const TextStyle(color: HyfaeColors.text, fontSize: 16),
      ),
      content: TextField(
        controller: _controller,
        autofocus: true,
        enabled: !_submitting,
        onChanged: (_) => setState(() {}),
        onSubmitted: (_) => _submit(),
        style: const TextStyle(color: HyfaeColors.text, fontSize: 13),
        decoration: InputDecoration(
          hintText: l10n.communityTagHint,
          hintStyle: const TextStyle(
            color: HyfaeColors.textMuted,
            fontSize: 13,
          ),
        ),
      ),
      actions: <Widget>[
        TextButton(
          onPressed: _submitting
              ? null
              : () => Navigator.of(context).pop(false),
          child: Text(l10n.commonCancel),
        ),
        FilledButton(
          onPressed: _controller.text.trim().isEmpty || _submitting
              ? null
              : _submit,
          child: Text(l10n.communityTagSubmit),
        ),
      ],
    );
  }
}
