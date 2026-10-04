import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../shared/providers/post_labels_provider.dart';
import '../../../shared/theme/app_theme.dart';

/// Applied labels on one wiki revision (ui-rework ticket 09, then
/// wayfinder ticket 02): the same moderation.postLabels read the post
/// card badge uses, pointed at the revision id the reader is viewing,
/// reading the applied tier. Severity-colored and passive — ADR 0022's
/// rule that a label never hides content holds here exactly as it does
/// on the feed.
class WikiLabelBadges extends ConsumerWidget {
  const WikiLabelBadges({super.key, required this.revisionId});

  final String revisionId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<PostLabelsView> labels =
        ref.watch(postLabelsProvider(revisionId));
    return labels.maybeWhen(
      data: (PostLabelsView view) {
        if (view.applied.isEmpty) return const SizedBox.shrink();
        return Wrap(
          spacing: HyfaeTokens.space2,
          runSpacing: HyfaeTokens.space1,
          children: <Widget>[
            for (final AppliedLabelView label in view.applied)
              _WikiLabelBadge(label: label),
          ],
        );
      },
      orElse: () => const SizedBox.shrink(),
    );
  }
}

class _WikiLabelBadge extends StatelessWidget {
  const _WikiLabelBadge({required this.label});

  final AppliedLabelView label;

  bool get _warning => label.namespace == 'ugc';
  bool get _positive => label.namespace == 'appreciation';

  @override
  Widget build(BuildContext context) {
    final bool warning = _warning;
    final bool positive = _positive;
    return Container(
      padding: const EdgeInsets.symmetric(
          horizontal: HyfaeTokens.space2, vertical: HyfaeTokens.space1),
      decoration: BoxDecoration(
        color: warning
            ? HyfaeTokens.redDim
            : positive
                ? HyfaeTokens.accentGlow
                : HyfaeTokens.surfaceHigh,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
        border: Border.all(
          color: warning
              ? HyfaeTokens.red
              : positive
                  ? HyfaeTokens.outlineActive
                  : HyfaeTokens.outline,
        ),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Icon(
            warning
                ? Icons.warning_amber_outlined
                : positive
                    ? Icons.verified_outlined
                    : Icons.label_outline,
            size: 12,
            color: warning
                ? HyfaeTokens.red
                : positive
                    ? HyfaeTokens.accent
                    : HyfaeTokens.textSecondary,
          ),
          SizedBox(width: HyfaeTokens.space1),
          Text(
            label.value,
            style: HyfaeText.label.copyWith(
              color: warning
                  ? HyfaeTokens.red
                  : positive
                      ? HyfaeTokens.accent
                      : HyfaeTokens.textSecondary,
            ),
          ),
        ],
      ),
    );
  }
}
