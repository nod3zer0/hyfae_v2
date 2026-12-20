import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import 'circle_models.dart';
import 'circle_activity_provider.dart';
import 'circle_providers.dart';

/// Policy-aware destination picker for forwarding a post to another circle
/// or making it public. Public sharing always requires a second confirmation.
class CircleShareSheet extends ConsumerStatefulWidget {
  const CircleShareSheet({
    super.key,
    this.sourceCircleId = '',
    required this.postId,
    this.outboundSharing = 'circles',
  });

  final String sourceCircleId;
  final String postId;
  final String outboundSharing;

  static Future<CircleShareResult?> show(
    BuildContext context, {
    String sourceCircleId = '',
    required String postId,
    String outboundSharing = 'circles',
  }) {
    return showModalBottomSheet<CircleShareResult>(
      context: context,
      isScrollControlled: true,
      builder: (_) => CircleShareSheet(
        sourceCircleId: sourceCircleId,
        postId: postId,
        outboundSharing: outboundSharing,
      ),
    );
  }

  @override
  ConsumerState<CircleShareSheet> createState() => _CircleShareSheetState();
}

class _CircleShareSheetState extends ConsumerState<CircleShareSheet> {
  bool _sharing = false;
  String? _error;

  Future<void> _share(String destinationCircleId) async {
    if (_sharing) return;
    setState(() {
      _sharing = true;
      _error = null;
    });
    try {
      final result = await ref
          .read(circleServiceProvider)
          .share(
            sourceCircleId: widget.sourceCircleId,
            postId: widget.postId,
            destinationCircleId: destinationCircleId,
          );
      if (destinationCircleId.isNotEmpty) {
        ref.invalidate(circleFeedProvider(destinationCircleId));
      }
      ref.invalidate(circleActivityBaseProvider);
      if (mounted) Navigator.of(context).pop(result);
    } catch (error) {
      if (mounted) setState(() => _error = error.toString());
    } finally {
      if (mounted) setState(() => _sharing = false);
    }
  }

  Future<bool> _confirmPublic() async {
    final l10n = AppLocalizations.of(context);
    return await showDialog<bool>(
          context: context,
          builder: (dialogContext) => AlertDialog(
            title: Text(l10n.circlesShareConfirmPublicTitle),
            content: Text(l10n.circlesShareConfirmPublicBody),
            actions: [
              TextButton(
                onPressed: () => Navigator.of(dialogContext).pop(false),
                child: Text(l10n.commonCancel),
              ),
              FilledButton(
                onPressed: () => Navigator.of(dialogContext).pop(true),
                child: Text(l10n.circlesShareToPublic),
              ),
            ],
          ),
        ) ??
        false;
  }

  Future<void> _sharePublic() async {
    if (await _confirmPublic()) await _share('');
  }

  Future<void> _shareDestination(CircleInfo circle) async {
    if (circle.isPublic && !await _confirmPublic()) return;
    await _share(circle.circleId);
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final circles = ref.watch(circlesProvider).value ?? const <CircleInfo>[];
    final publicAllowed = widget.outboundSharing == 'public';
    final destinations = circles
        .where((circle) => circle.circleId != widget.sourceCircleId)
        .where((circle) => !circle.isPublic || publicAllowed)
        .toList(growable: false);
    final circlesAllowed = widget.outboundSharing != 'disabled';
    return SafeArea(
      child: ListView(
        shrinkWrap: true,
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        children: [
          Text(l10n.circlesShareToCircle, style: HyfaeText.title),
          const SizedBox(height: HyfaeTokens.space3),
          if (!circlesAllowed)
            Text(l10n.circlesShareNoPermission, style: HyfaeText.body)
          else ...[
            for (final circle in destinations)
              ListTile(
                contentPadding: EdgeInsets.zero,
                leading: Icon(
                  circle.isPublic ? Icons.public : Icons.lock_outline,
                ),
                title: Text(circle.name),
                subtitle: Text(
                  circle.isPublic
                      ? l10n.circlesVisibilityPublic
                      : l10n.circlesShareDestination,
                ),
                onTap: _sharing ? null : () => _shareDestination(circle),
              ),
            if (destinations.isEmpty)
              Text(l10n.circlesNoActivity, style: HyfaeText.body),
            if (publicAllowed)
              FilledButton.icon(
                onPressed: _sharing ? null : _sharePublic,
                icon: const Icon(Icons.public),
                label: Text(l10n.circlesShareToPublic),
              ),
          ],
          if (_sharing)
            const Padding(
              padding: EdgeInsets.all(HyfaeTokens.space3),
              child: Center(child: CircularProgressIndicator()),
            ),
          if (_error != null)
            Padding(
              padding: const EdgeInsets.only(top: HyfaeTokens.space3),
              child: Text(
                _error!,
                style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.red),
              ),
            ),
        ],
      ),
    );
  }
}
