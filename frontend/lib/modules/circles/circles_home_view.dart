import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../src/core/identity/identity_provider.dart';
import '../feed/compose_screen.dart';
import 'circle_activity_provider.dart';
import 'circle_models.dart';
import 'circle_providers.dart';
import 'shared_circle_feed_view.dart';
import 'local_group_lens_view.dart';
import 'widgets/circle_activity_card.dart';

/// Main-feed Circles slice: overview cards plus an in-place shared-circle
/// conversation or local-group public author lens.
class CirclesHomeView extends ConsumerWidget {
  const CirclesHomeView({super.key});

  void _open(WidgetRef ref, CircleActivitySummary summary) {
    ref
        .read(circleFocusProvider.notifier)
        .open(
          CircleFocus(kind: summary.kind, id: summary.id, name: summary.name),
        );
    ref
        .read(circleVisitProvider.notifier)
        .markVisited(summary.id, summary.totalCount);
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final activity = ref.watch(circleActivityProvider);
    final focus = ref.watch(circleFocusProvider);
    return activity.when(
      loading: () => const Padding(
        padding: EdgeInsets.all(HyfaeTokens.space5),
        child: Center(child: CircularProgressIndicator()),
      ),
      error: (error, _) => Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        child: CopyableErrorText(error.toString()),
      ),
      data: (summaries) {
        if (focus != null) {
          return _FocusDetail(
            focus: focus,
            summaries: summaries,
            onBack: () => ref.read(circleFocusProvider.notifier).showAll(),
          );
        }
        return Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (summaries.length > 1)
              SizedBox(
                height: 48,
                child: ListView(
                  scrollDirection: Axis.horizontal,
                  padding: const EdgeInsets.symmetric(
                    horizontal: HyfaeTokens.space3,
                  ),
                  children: [
                    Padding(
                      padding: const EdgeInsets.symmetric(
                        horizontal: HyfaeTokens.space1,
                      ),
                      child: ChoiceChip(
                        label: Text(l10n.circlesAll),
                        selected: true,
                        onSelected: (_) {},
                      ),
                    ),
                    for (final summary in summaries)
                      Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: HyfaeTokens.space1,
                        ),
                        child: ChoiceChip(
                          label: Text(summary.name),
                          selected: false,
                          onSelected: (_) => _open(ref, summary),
                        ),
                      ),
                  ],
                ),
              ),
            if (summaries.isEmpty)
              Padding(
                padding: const EdgeInsets.all(HyfaeTokens.space4),
                child: Text(l10n.circlesNoActivity, style: HyfaeText.body),
              )
            else
              for (final summary in summaries)
                CircleActivityCard(
                  summary: summary,
                  onOpen: () => _open(ref, summary),
                ),
          ],
        );
      },
    );
  }
}

class _FocusDetail extends ConsumerWidget {
  const _FocusDetail({
    required this.focus,
    required this.summaries,
    required this.onBack,
  });

  final CircleFocus focus;
  final List<CircleActivitySummary> summaries;
  final VoidCallback onBack;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final summary = summaries
        .where((row) => row.kind == focus.kind && row.id == focus.id)
        .firstOrNull;
    final circle = ref
        .watch(circlesProvider)
        .value
        ?.where((row) => row.circleId == focus.id)
        .firstOrNull;
    final self = ref.watch(identityProvider).value?['pubkey'] as String? ?? '';
    final canWrite = circle?.canWriteFor(self) ?? false;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: HyfaeTokens.space3,
            vertical: HyfaeTokens.space1,
          ),
          child: Wrap(
            spacing: HyfaeTokens.space2,
            runSpacing: HyfaeTokens.space1,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              TextButton.icon(
                onPressed: onBack,
                icon: const Icon(Icons.arrow_back, size: 18),
                label: Text(l10n.circlesBackToAll),
              ),
              ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 320),
                child: Text(
                  focus.name,
                  style: HyfaeText.title,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
              if (focus.kind == circleKindShared && canWrite)
                FilledButton.icon(
                  onPressed: () => Navigator.of(context).push<void>(
                    MaterialPageRoute(
                      builder: (_) => ComposeScreen(
                        initialCircleId: focus.id,
                        initialCircleName: focus.name,
                      ),
                    ),
                  ),
                  icon: const Icon(Icons.edit_outlined, size: 18),
                  label: Text(l10n.circlesPostToCircle),
                ),
            ],
          ),
        ),
        if (summary == null)
          Padding(
            padding: const EdgeInsets.all(HyfaeTokens.space4),
            child: Text(l10n.circlesNoActivity, style: HyfaeText.body),
          )
        else if (focus.kind == circleKindShared)
          _SharedFocus(circleId: focus.id)
        else
          _LocalFocus(groupId: focus.id),
      ],
    );
  }
}

class _SharedFocus extends ConsumerWidget {
  const _SharedFocus({required this.circleId});

  final String circleId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final circles = ref.watch(circlesProvider).value ?? const <CircleInfo>[];
    final circle = circles.where((row) => row.circleId == circleId).firstOrNull;
    if (circle == null) return const SizedBox.shrink();
    return SharedCircleFeedView(circle: circle);
  }
}

class _LocalFocus extends ConsumerWidget {
  const _LocalFocus({required this.groupId});

  final String groupId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final members = ref.watch(effectiveGroupMembersProvider(groupId));
    return members.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (error, _) => CopyableErrorText(error.toString()),
      data: (rows) {
        return LocalGroupLensView(members: rows, shrinkWrap: true);
      },
    );
  }
}
