import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/engine_provider.dart';
import '../../../shared/providers/post_labels_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/utils/npub.dart' as npub;
import '../../moderation/label_response_sheet.dart';

/// Applied/prompt flag review. Every selected verdict comes from the latest
/// moderation.postLabels read; reopening never reconstructs it from a toggle.
class ModerationVoteSheet extends ConsumerStatefulWidget {
  const ModerationVoteSheet({
    super.key,
    required this.postId,
    required this.label,
  });

  final String postId;
  final AppliedLabelView label;

  static Future<void> show(
    BuildContext context, {
    required String postId,
    required AppliedLabelView label,
  }) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      backgroundColor: HyfaeTokens.surface,
      builder: (_) => ModerationVoteSheet(postId: postId, label: label),
    );
  }

  @override
  ConsumerState<ModerationVoteSheet> createState() =>
      _ModerationVoteSheetState();
}

class _ModerationVoteSheetState extends ConsumerState<ModerationVoteSheet> {
  String? _sendingLabeler;

  /// The viewer's own persisted label: VoteEligible is false exactly
  /// for it (the backend's self rule), so the sheet offers the retraction
  /// instead of a vote (moderation ticket 13).
  bool _ownRow(PostLabelView row) => !row.voteEligible;

  Future<void> _retract(PostLabelView row) async {
    if (_sendingLabeler != null) return;
    setState(() => _sendingLabeler = row.labelerPubkey);
    try {
      await retractModerationFlag(
        ref.read(engineProvider),
        postId: widget.postId,
        namespace: row.namespace,
        value: row.value,
      );
    } catch (error) {
      if (!mounted) return;
      setState(() => _sendingLabeler = null);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            AppLocalizations.of(context).postFlagVoteFailed('$error'),
          ),
        ),
      );
      return;
    }
    try {
      // The sheet re-reads the full per-post response and writes the
      // result through to the card tier's store (the sweep's ticket
      // 11): the card re-renders off the same fresh verdict without
      // re-batching.
      ref.invalidate(postLabelsProvider(widget.postId));
      final fresh = await ref.read(postLabelsProvider(widget.postId).future);
      ref.read(postLabelsStoreProvider.notifier).put(widget.postId, fresh);
    } catch (_) {
      // AsyncError rendered below owns the retry path.
    }
    if (mounted) setState(() => _sendingLabeler = null);
  }

  Future<void> _vote(PostLabelView row, bool agree) async {
    if (_sendingLabeler != null || row.viewerVote == agree) return;
    setState(() => _sendingLabeler = row.labelerPubkey);
    try {
      await castModerationVote(
        ref.read(engineProvider),
        postId: widget.postId,
        labeler: row.labelerPubkey,
        namespace: row.namespace,
        value: row.value,
        agree: agree,
      );
    } catch (error) {
      if (!mounted) return;
      setState(() => _sendingLabeler = null);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            AppLocalizations.of(context).postFlagVoteFailed('$error'),
          ),
        ),
      );
      return;
    }

    // Await the delivered-state projection before enabling another reversal.
    // A refresh failure stays an ordinary provider error with Retry; the vote
    // itself already succeeded and must not be reported as rejected.
    try {
      // The sheet re-reads the full per-post response and writes the
      // result through to the card tier's store (the sweep's ticket
      // 11): the card re-renders off the same fresh verdict without
      // re-batching.
      ref.invalidate(postLabelsProvider(widget.postId));
      final fresh = await ref.read(postLabelsProvider(widget.postId).future);
      ref.read(postLabelsStoreProvider.notifier).put(widget.postId, fresh);
    } catch (_) {
      // AsyncError rendered below owns the retry path.
    }
    if (mounted) setState(() => _sendingLabeler = null);
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<PostLabelsView> labels = ref.watch(
      postLabelsProvider(widget.postId),
    );
    return SafeArea(
      child: Padding(
        padding: EdgeInsets.only(
          left: HyfaeTokens.space4,
          right: HyfaeTokens.space4,
          bottom: MediaQuery.viewInsetsOf(context).bottom + HyfaeTokens.space4,
        ),
        child: labels.when(
          loading: () => const SizedBox(
            height: 160,
            child: Center(child: CircularProgressIndicator()),
          ),
          error: (Object error, StackTrace _) => Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Text(
                l10n.postFlagLoadFailed('$error'),
                style: HyfaeText.body.copyWith(color: HyfaeTokens.textPrimary),
              ),
              Align(
                alignment: Alignment.centerLeft,
                child: TextButton(
                  onPressed: () {
                    ref.invalidate(postLabelsProvider(widget.postId));
                    ref
                        .read(postLabelsStoreProvider.notifier)
                        .drop(widget.postId);
                  },
                  child: Text(l10n.commonRetry),
                ),
              ),
            ],
          ),
          data: (PostLabelsView view) {
            final AppliedLabelView? currentTally = view.currentTallyFor(
              widget.label,
            );
            final List<PostLabelView> carriers = view
                .carriersFor(widget.label)
                .where((PostLabelView row) => row.voteEligible || _ownRow(row))
                .toList(growable: false);
            return SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Row(
                    children: <Widget>[
                      Expanded(
                        child: Text(
                          l10n.postFlagReviewTitle(widget.label.value),
                          style: HyfaeText.title,
                        ),
                      ),
                      IconButton(
                        tooltip: l10n.commonClose,
                        onPressed: () => Navigator.of(context).pop(),
                        icon: const Icon(Icons.close),
                      ),
                    ],
                  ),
                  Text(
                    l10n.postFlagReviewExplainer,
                    style: HyfaeText.caption.copyWith(
                      color: HyfaeTokens.textSecondary,
                    ),
                  ),
                  TextButton.icon(
                    onPressed: () => LabelResponseSheet.show(
                      context,
                      value: widget.label.value,
                      target: 'post',
                      postId: widget.postId,
                    ),
                    icon: const Icon(Icons.tune),
                    label: Text(l10n.labelChangeResponse),
                  ),
                  if (carriers.isNotEmpty) ...<Widget>[
                    const SizedBox(height: HyfaeTokens.space1),
                    Text(
                      l10n.postFlagReviewCounts(
                        carriers.fold<int>(
                          0,
                          (int sum, PostLabelView row) => sum + row.agreeCount,
                        ),
                        carriers.fold<int>(
                          0,
                          (int sum, PostLabelView row) =>
                              sum + row.disagreeCount,
                        ),
                      ),
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textSecondary,
                      ),
                    ),
                    const SizedBox(height: HyfaeTokens.space1),
                    Text(
                      l10n.postFlagStopInfluence,
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textSecondary,
                      ),
                    ),
                  ],
                  if (currentTally != null) ...<Widget>[
                    const SizedBox(height: HyfaeTokens.space2),
                    Text(
                      l10n.postFlagReviewTally(
                        currentTally.tally.toStringAsFixed(2),
                      ),
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textSecondary,
                      ),
                    ),
                  ],
                  const SizedBox(height: HyfaeTokens.space3),
                  if (carriers.isEmpty)
                    Text(
                      l10n.postFlagNoEligibleCarrier,
                      style: HyfaeText.body.copyWith(
                        color: HyfaeTokens.textSecondary,
                      ),
                    )
                  else
                    for (final PostLabelView row in carriers)
                      Card(
                        margin: const EdgeInsets.only(
                          bottom: HyfaeTokens.space2,
                        ),
                        child: Padding(
                          padding: const EdgeInsets.all(HyfaeTokens.space3),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: <Widget>[
                              Text(
                                npub.shortPubkey(row.labelerPubkey),
                                style: HyfaeText.body.copyWith(
                                  color: HyfaeTokens.textPrimary,
                                ),
                              ),
                              if (_ownRow(row)) ...<Widget>[
                                const SizedBox(height: HyfaeTokens.space2),
                                Text(
                                  AppLocalizations.of(
                                    context,
                                  ).moderationOwnFlagHint,
                                  style: HyfaeText.caption.copyWith(
                                    color: HyfaeTokens.textSecondary,
                                  ),
                                ),
                              ],
                              if (row.reason.isNotEmpty) ...<Widget>[
                                const SizedBox(height: HyfaeTokens.space1),
                                Text(
                                  row.reason,
                                  style: HyfaeText.caption.copyWith(
                                    color: HyfaeTokens.textSecondary,
                                  ),
                                ),
                              ],
                              const SizedBox(height: HyfaeTokens.space2),
                              if (_ownRow(row))
                                TextButton(
                                  onPressed: _sendingLabeler == null
                                      ? () => _retract(row)
                                      : null,
                                  child: Text(
                                    AppLocalizations.of(
                                      context,
                                    ).moderationRetractFlag,
                                  ),
                                )
                              else
                                SegmentedButton<bool>(
                                  segments: <ButtonSegment<bool>>[
                                    ButtonSegment<bool>(
                                      value: true,
                                      label: Text(l10n.postFlagAgree),
                                    ),
                                    ButtonSegment<bool>(
                                      value: false,
                                      label: Text(l10n.postFlagDisagree),
                                    ),
                                  ],
                                  emptySelectionAllowed: true,
                                  selected: row.viewerVote == null
                                      ? <bool>{}
                                      : <bool>{row.viewerVote!},
                                  onSelectionChanged: _sendingLabeler == null
                                      ? (Set<bool> selection) =>
                                            _vote(row, selection.single)
                                      : null,
                                ),
                            ],
                          ),
                        ),
                      ),
                ],
              ),
            );
          },
        ),
      ),
    );
  }
}
