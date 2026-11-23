import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../twitter/twitter_post_screen.dart';
import '../../shared/widgets/relative_timestamp.dart';
import 'hidden_content_log_provider.dart';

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
              // Ticket 12: the applied verdicts currently acting on this
              // viewer — the applied hide's "why am I not seeing this"
              // answer — and the viewer's own show-anyaway overrides.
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
    required this.action,
    required this.onUndo,
  });

  final String title;
  final String reason;
  final int decidedAt;
  final String action;
  final Future<void> Function() onUndo;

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
          TextButton(
            onPressed: () async {
              final ScaffoldMessengerState messenger = ScaffoldMessenger.of(
                context,
              );
              final AppLocalizations l10n = AppLocalizations.of(context);
              try {
                await onUndo();
              } catch (_) {
                if (!context.mounted) return;
                messenger.showSnackBar(
                  SnackBar(
                    content: CopyableErrorText(l10n.hiddenContentUndoFailed),
                  ),
                );
              }
            },
            child: Text(action),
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
    return _VerdictCard(
      title: l10n.hiddenContentAppliedRow(row.value, row.flagCount),
      reason: l10n.hiddenContentAppliedReason,
      decidedAt: 0,
      action: l10n.postHiddenShowAnyway,
      // "Show anyway" shows the post: the suppression that lifts the
      // verdict from this post lands first, then the screen opens it
      // directly - the reader asked to see THIS post, not to be sent
      // back to the feed to find it (the log's one action that named a
      // post and then made the reader hunt for it).
      onUndo: () async {
        await ref.read(hiddenContentLogProvider.notifier).suppress(row);
        if (context.mounted) {
          await Navigator.of(context).push(
            MaterialPageRoute<void>(
              builder: (_) => TwitterPostScreen(postId: row.postId),
            ),
          );
        }
      },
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
