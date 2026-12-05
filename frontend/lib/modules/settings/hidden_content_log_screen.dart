import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../feed/post_screen.dart';
import '../../shared/widgets/relative_timestamp.dart';
import 'hidden_content_log_provider.dart';
import '../../shared/providers/author_profiles_provider.dart';
import '../../shared/providers/post_labels_provider.dart';
import '../../shared/providers/standing_roles_provider.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/wot_score_badge.dart';

enum HiddenContentLogSection {
  mutedAuthors,
  blockedTags,
  appliedVerdicts,
  suppressions,
}

/// The inspectable half of personal moderation: every standing verdict, its
/// local evidence, and its existing undo. Rows never expose hidden post
/// content; blocked-tag counts are tombstone evidence, not global reach.
class HiddenContentLogScreen extends ConsumerStatefulWidget {
  const HiddenContentLogScreen({super.key, this.initialSection});

  final HiddenContentLogSection? initialSection;

  @override
  ConsumerState<HiddenContentLogScreen> createState() =>
      _HiddenContentLogScreenState();
}

class _HiddenContentLogScreenState
    extends ConsumerState<HiddenContentLogScreen> {
  final GlobalKey _mutedKey = GlobalKey();
  final GlobalKey _tagsKey = GlobalKey();
  final GlobalKey _appliedKey = GlobalKey();
  final GlobalKey _suppressionsKey = GlobalKey();

  void _revealInitialSection() {
    final BuildContext? target = switch (widget.initialSection) {
      HiddenContentLogSection.mutedAuthors => _mutedKey.currentContext,
      HiddenContentLogSection.blockedTags => _tagsKey.currentContext,
      HiddenContentLogSection.appliedVerdicts => _appliedKey.currentContext,
      HiddenContentLogSection.suppressions => _suppressionsKey.currentContext,
      null => null,
    };
    if (target != null && target.mounted) {
      Scrollable.ensureVisible(
        target,
        duration: const Duration(milliseconds: 200),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<HiddenContentLog> log = ref.watch(
      hiddenContentLogProvider,
    );
    ref.listen<AsyncValue<HiddenContentLog>>(hiddenContentLogProvider, (
      AsyncValue<HiddenContentLog>? previous,
      AsyncValue<HiddenContentLog> next,
    ) {
      if (next.hasValue && !next.isLoading) {
        WidgetsBinding.instance.addPostFrameCallback(
          (_) => _revealInitialSection(),
        );
      }
    });
    return Scaffold(
      appBar: AppBar(title: Text(l10n.hiddenContentLogTitle)),
      body: log.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (Object error, StackTrace stackTrace) => Center(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              Text('$error', textAlign: TextAlign.center),
              TextButton(
                onPressed: () =>
                    ref.read(hiddenContentLogProvider.notifier).refresh(),
                child: Text(l10n.commonRetry),
              ),
            ],
          ),
        ),
        data: (HiddenContentLog value) => RefreshIndicator(
          onRefresh: () =>
              ref.read(hiddenContentLogProvider.notifier).refresh(),
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.all(HyfaeTokens.space4),
            children: <Widget>[
              Text(
                l10n.hiddenContentLogIntro,
                style: HyfaeText.bodySmall.copyWith(
                  color: HyfaeTokens.textSecondary,
                ),
              ),
              const SizedBox(height: HyfaeTokens.space4),
              // The applied verdicts lead (the owner's "hidden posts are
              // at the bottom but we should show it at the top"): the
              // section answering "why am I not seeing this" is the one
              // a reader opens the log FOR, and its rows are the ones
              // with per-row actions.
              _SectionHeader(
                key: _appliedKey,
                title: l10n.hiddenContentAppliedTitle,
              ),
              if (value.applied.isEmpty)
                _EmptySection(message: l10n.hiddenContentNoApplied)
              else
                for (final HiddenAppliedVerdict row in value.applied)
                  _AppliedVerdictRow(row: row),
              const SizedBox(height: HyfaeTokens.space4),
              _SectionHeader(
                key: _mutedKey,
                title: l10n.hiddenContentMutedAuthors,
              ),
              if (value.mutedAuthors.isEmpty)
                _EmptySection(message: l10n.hiddenContentNoMutedAuthors)
              else
                for (final HiddenMutedAuthor row in value.mutedAuthors)
                  _MutedAuthorRow(row: row),
              const SizedBox(height: HyfaeTokens.space4),
              _SectionHeader(
                key: _tagsKey,
                title: l10n.hiddenContentBlockedTags,
              ),
              if (value.blockedTags.isEmpty)
                _EmptySection(message: l10n.hiddenContentNoBlockedTags)
              else
                for (final HiddenBlockedTag row in value.blockedTags)
                  _BlockedTagRow(row: row),
              const SizedBox(height: HyfaeTokens.space4),
              // Ticket 12: the viewer's own standing show-anyway
              // overrides, with their undo.
              _SectionHeader(
                key: _suppressionsKey,
                title: l10n.hiddenContentSuppressedTitle,
              ),
              if (value.suppressions.isEmpty)
                _EmptySection(message: l10n.hiddenContentNoSuppressions)
              else
                for (final HiddenSuppression row in value.suppressions)
                  _SuppressionRow(row: row),
            ],
          ),
        ),
      ),
    );
  }
}

class _SectionHeader extends StatelessWidget {
  const _SectionHeader({super.key, required this.title});

  final String title;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      child: Text(title, style: HyfaeText.title),
    );
  }
}

class _EmptySection extends StatelessWidget {
  const _EmptySection({required this.message});

  final String message;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: HyfaeTokens.space2),
      child: Text(
        message,
        style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.textSecondary),
      ),
    );
  }
}

class _VerdictCard extends StatelessWidget {
  const _VerdictCard({
    required this.title,
    required this.reason,
    required this.decidedAt,
    this.action,
    this.onUndo,
    this.actions,
  });

  final String title;
  final String reason;
  final int decidedAt;
  final String? action;
  final Future<void> Function()? onUndo;

  /// The multi-action form (the applied verdict row's
  /// view/restore/details). When present it replaces the single
  /// [action] button entirely — the two forms never mix.
  final List<Widget>? actions;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeColors.border),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(title, style: HyfaeText.body),
                const SizedBox(height: HyfaeTokens.space1),
                Text(
                  reason,
                  style: HyfaeText.bodySmall.copyWith(
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
                if (decidedAt > 0)
                  RelativeTimestamp(
                    when: DateTime.fromMillisecondsSinceEpoch(decidedAt * 1000),
                    style: HyfaeText.caption.copyWith(
                      color: HyfaeTokens.textSecondary,
                    ),
                  ),
              ],
            ),
          ),
          if (actions != null)
            // Three actions cannot share the title's row at the
            // doctrine's narrowest width (the row overflowed 119px);
            // they stack under the text.
            Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: actions!,
            )
          else
            TextButton(
              onPressed: () async {
                final ScaffoldMessengerState messenger = ScaffoldMessenger.of(
                  context,
                );
                final AppLocalizations l10n = AppLocalizations.of(context);
                try {
                  await onUndo!();
                } catch (_) {
                  if (!context.mounted) return;
                  messenger.showSnackBar(
                    SnackBar(
                      content: CopyableErrorText(l10n.hiddenContentUndoFailed),
                    ),
                  );
                }
              },
              child: Text(action!),
            ),
        ],
      ),
    );
  }
}

class _MutedAuthorRow extends ConsumerWidget {
  const _MutedAuthorRow({required this.row});

  final HiddenMutedAuthor row;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return _VerdictCard(
      title: shortPubkey(row.pubkey),
      reason: l10n.hiddenContentMutedAuthorReason,
      decidedAt: row.mutedAt,
      action: l10n.profileUnmute,
      onUndo: () => ref.read(hiddenContentLogProvider.notifier).unmute(row),
    );
  }
}

class _BlockedTagRow extends ConsumerWidget {
  const _BlockedTagRow({required this.row});

  final HiddenBlockedTag row;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return _VerdictCard(
      title: '#${row.tag}',
      reason: l10n.hiddenContentBlockedTagReason(row.tombstones),
      decidedAt: row.blockedAt,
      action: l10n.hiddenContentUnblockTag,
      onUndo: () => ref.read(hiddenContentLogProvider.notifier).unblock(row),
    );
  }
}

class _AppliedVerdictRow extends ConsumerWidget {
  const _AppliedVerdictRow({required this.row});

  final HiddenAppliedVerdict row;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // The owner's restructure: one row, three actions. VIEW opens the
    // post (the suppression that lifts the verdict lands first, then
    // the screen opens it directly — the reader asked to see THIS
    // post, not to be sent back to the feed to hunt for it; the
    // old "Show anyway then it vanishes" report). RESTORE re-arms the
    // verdict (undo the standing show-anyway, in the direction the
    // suppression row's undo used to carry). DETAILS opens the sheet
    // with the why and the direct flagger actions.
    return _VerdictCard(
      title: l10n.hiddenContentAppliedRow(row.value, row.flagCount),
      reason: l10n.hiddenContentAppliedReason,
      decidedAt: 0,
      actions: <Widget>[
        TextButton.icon(
          onPressed: () async {
            final ScaffoldMessengerState messenger = ScaffoldMessenger.of(
              context,
            );
            try {
              await ref.read(
                hiddenContentLogProvider.notifier,
              ).suppress(row);
              if (!context.mounted) return;
              await Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => PostScreen(postId: row.postId),
                ),
              );
            } catch (_) {
              if (!context.mounted) return;
              messenger.showSnackBar(
                SnackBar(content: CopyableErrorText(
                  l10n.hiddenContentUndoFailed,
                )),
              );
            }
          },
          icon: const Icon(
            Icons.visibility_outlined,
            size: 14,
            color: HyfaeColors.accent,
          ),
          label: Text(l10n.postHiddenShowAnyway),
        ),
        TextButton(
          onPressed: () async {
            final ScaffoldMessengerState messenger = ScaffoldMessenger.of(
              context,
            );
            try {
              // Re-arm: clearing the viewer's own suppression restores
              // the verdict's acting state for this post (the same
              // write the suppression row's undo carries — from the
              // applied row it is "restore", not "show anyway").
              await ref.read(
                hiddenContentLogProvider.notifier,
              ).unsetSuppression(HiddenSuppression(
                postId: row.postId,
                namespace: row.namespace,
                value: row.value,
                suppressedAt: 0,
                undoAction: '',
              ));
            } catch (_) {
              if (!context.mounted) return;
              messenger.showSnackBar(
                SnackBar(content: CopyableErrorText(
                  l10n.hiddenContentUndoFailed,
                )),
              );
            }
          },
          child: Text(l10n.hiddenContentRestoreVerdict),
        ),
        TextButton(
          onPressed: () => showModalBottomSheet<void>(
            context: context,
            isScrollControlled: true,
            useSafeArea: true,
            backgroundColor: HyfaeTokens.surface,
            builder: (_) => _VerdictDetailsSheet(verdict: row),
          ),
          child: Text(l10n.hiddenContentDetails),
        ),
      ],
    );
  }
}

/// The verdict's details sheet: the why (the value's acting effect and
/// the carriers behind the tally, resolved through the post's own
/// labels read), and the direct standing actions on those carriers —
/// exclude (their labels count for nothing here) or vouch (their voice
/// counts for me). The sheet reads its own labels read; the log row
/// carries only the summary.
class _VerdictDetailsSheet extends ConsumerWidget {
  const _VerdictDetailsSheet({required this.verdict});

  final HiddenAppliedVerdict verdict;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AuthorProfiles profiles = ref.watch(authorProfilesProvider);
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Expanded(
                  child: Text(
                    l10n.hiddenContentDetailsTitle(verdict.value),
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
            const SizedBox(height: HyfaeTokens.space2),
            Text(l10n.hiddenContentAppliedReason, style: HyfaeText.bodySmall),
            const SizedBox(height: HyfaeTokens.space3),
            Text(l10n.hiddenContentDetailsCarriers, style: HyfaeText.label),
            const SizedBox(height: HyfaeTokens.space1),
            ref.watch(postLabelsProvider(verdict.postId)).maybeWhen(
                  data: (PostLabelsView view) {
                    final List<PostLabelView> carriers =
                        view.carriersFor(AppliedLabelView(
                      namespace: verdict.namespace,
                      value: verdict.value,
                      tally: verdict.tally,
                      flagCount: verdict.flagCount,
                      selfLabel: false,
                    ));
                    if (carriers.isEmpty) {
                      return Text(
                        l10n.hiddenContentDetailsNoCarriers,
                        style: HyfaeText.bodySmall,
                      );
                    }
                    return Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        for (final PostLabelView carrier in carriers)
                          _CarrierActionRow(
                            pubkey: carrier.labelerPubkey,
                            name: profiles
                                    .of(carrier.labelerPubkey)
                                    .name ??
                                carrier.labelerPubkey,
                            trust: carrier.flaggerTrust,
                            reason: carrier.reason,
                          ),
                      ],
                    );
                  },
                  orElse: () => const Padding(
                    padding: EdgeInsets.symmetric(
                      vertical: HyfaeTokens.space2,
                    ),
                    child: SizedBox(
                      height: 20,
                      width: 20,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    ),
                  ),
                ),
          ],
        ),
      ),
    );
  }
}

/// One carrier's row in the details sheet: the name (the author
/// profile cache resolves; the pubkey when no kind-0 is held), their
/// trust, and the two standing actions.
class _CarrierActionRow extends ConsumerWidget {
  const _CarrierActionRow({
    required this.pubkey,
    required this.name,
    required this.trust,
    required this.reason,
  });

  final String pubkey;
  final String name;
  final double trust;
  final String reason;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final StandingRoles roles = ref.watch(standingRolesProvider);
    final bool excluded = roles.excluded.contains(pubkey);
    final bool vouched = roles.vouched.contains(pubkey);
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      child: Row(
        children: <Widget>[
          AvatarWidget(radius: 16, name: name, url: null),
          const SizedBox(width: HyfaeTokens.space2),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(name, style: HyfaeText.label),
                if (reason.isNotEmpty)
                  Text(
                    reason,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: HyfaeText.caption.copyWith(
                      color: HyfaeTokens.textSecondary,
                    ),
                  ),
              ],
            ),
          ),
          WotScoreBadge(score: trust),
          // The direct standing actions (the owner's ask: "direct
          // options to exclude the people vouching for this or vouch
          // for them").
          IconButton(
            tooltip: l10n.standingRoleExcluded,
            icon: Icon(
              excluded ? Icons.block : Icons.block_outlined,
              size: 18,
              color: excluded ? HyfaeColors.red : HyfaeTokens.textSecondary,
            ),
            onPressed: () => ref
                .read(standingRolesProvider.notifier)
                .setExcluded(pubkey, !excluded),
          ),
          IconButton(
            tooltip: l10n.standingRoleVouched,
            icon: Icon(
              vouched ? Icons.verified : Icons.verified_outlined,
              size: 18,
              color: vouched ? HyfaeColors.accent : HyfaeTokens.textSecondary,
            ),
            onPressed: () => ref
                .read(standingRolesProvider.notifier)
                .setVouch(pubkey, !vouched),
          ),
        ],
      ),
    );
  }
}

class _SuppressionRow extends ConsumerWidget {
  const _SuppressionRow({required this.row});

  final HiddenSuppression row;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return _VerdictCard(
      title: l10n.hiddenContentSuppressedRow(row.value),
      reason: l10n.hiddenContentSuppressedReason,
      decidedAt: row.suppressedAt,
      action: l10n.hiddenContentRestoreVerdict,
      onUndo: () =>
          ref.read(hiddenContentLogProvider.notifier).unsetSuppression(row),
    );
  }
}
