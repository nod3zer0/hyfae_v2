import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/utils/npub.dart';
import '../../../shared/widgets/copyable_error_text.dart';
import '../../../shared/widgets/relative_timestamp.dart';
import '../wiki_collaboration_provider.dart';
import '../wiki_providers.dart';

/// Explicit approval actions for the immutable revision currently on screen.
/// Doing nothing performs no write; Improve is navigation, never a verdict.
class WikiRevisionEndorsementActions extends ConsumerStatefulWidget {
  const WikiRevisionEndorsementActions({
    super.key,
    required this.revision,
    required this.onImprove,
  });

  final WikiRevision revision;
  final VoidCallback onImprove;

  @override
  ConsumerState<WikiRevisionEndorsementActions> createState() =>
      _WikiRevisionEndorsementActionsState();
}

class _WikiRevisionEndorsementActionsState
    extends ConsumerState<WikiRevisionEndorsementActions> {
  WikiRevision get revision => widget.revision;

  Future<void> _endorseWhole() async {
    final String revisionId = revision.id;
    final AppLocalizations l10n = AppLocalizations.of(context);
    try {
      await ref
          .read(wikiViewerEndorsementProvider(revisionId).notifier)
          .endorse();
      if (!mounted || revision.id != revisionId) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(l10n.wikiRevisionEndorsed)),
      );
    } catch (error) {
      if (!mounted || revision.id != revisionId) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: CopyableErrorText(l10n.wikiVerdictFailed('$error'))),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final WikiViewerEndorsementState state = ref.watch(
      wikiViewerEndorsementProvider(revision.id),
    );
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(l10n.wikiExactRevisionApproval, style: HyfaeText.heading),
            const SizedBox(height: HyfaeTokens.space1),
            SelectableText(revision.id, style: HyfaeText.caption),
            const SizedBox(height: HyfaeTokens.space3),
            Wrap(
              spacing: HyfaeTokens.space2,
              runSpacing: HyfaeTokens.space2,
              children: <Widget>[
                FilledButton.icon(
                  onPressed: state.submitting
                      ? null
                      : _endorseWhole,
                  icon: state.submitting
                      ? const SizedBox.square(
                          dimension: 16,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(Icons.verified_outlined),
                  label: Text(l10n.wikiEndorseWholeRevision),
                ),
                OutlinedButton.icon(
                  onPressed: state.submitting ? null : widget.onImprove,
                  icon: const Icon(Icons.edit_outlined),
                  label: Text(l10n.wikiImproveRevision),
                ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space3),
            _OwnVerdict(state: state, revisionId: revision.id),
          ],
        ),
      ),
    );
  }
}

class _OwnVerdict extends ConsumerWidget {
  const _OwnVerdict({required this.state, required this.revisionId});

  final WikiViewerEndorsementState state;
  final String revisionId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    if (state.loading) {
      return Row(
        children: <Widget>[
          const SizedBox.square(
            dimension: 16,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
          const SizedBox(width: HyfaeTokens.space2),
          Expanded(
            child: Text(l10n.wikiOwnVerdictLoading, style: HyfaeText.caption),
          ),
        ],
      );
    }
    if (state.error != null) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          CopyableErrorText(l10n.wikiOwnVerdictLoadFailed(state.error!)),
          TextButton.icon(
            onPressed: () => ref.invalidate(
              wikiViewerEndorsementProvider(revisionId),
            ),
            icon: const Icon(Icons.refresh),
            label: Text(l10n.commonRetry),
          ),
        ],
      );
    }
    final WikiViewerEndorsement? endorsement = state.endorsement;
    if (endorsement == null) {
      return Text(l10n.wikiOwnVerdictNone, style: HyfaeText.caption);
    }
    final String verdict = endorsement.verdict == 'debunk'
        ? l10n.wikiVerdictDebunk
        : l10n.wikiVerdictEndorse;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(
          endorsement.isWholeRevision
              ? l10n.wikiOwnWholeVerdict(verdict)
              : l10n.wikiOwnRangeVerdict(
                  verdict,
                  endorsement.startLine,
                  endorsement.endLine,
                ),
          style: HyfaeText.bodySmall,
        ),
        const SizedBox(height: HyfaeTokens.space1),
        Row(
          children: <Widget>[
            Expanded(
              child: Text(
                shortPubkey(endorsement.labelerPubkey),
                style: HyfaeText.caption,
              ),
            ),
            RelativeTimestamp(
              when: endorsement.createdAt,
              style: HyfaeText.caption,
            ),
          ],
        ),
        if (endorsement.reason.isNotEmpty)
          SelectableText(endorsement.reason, style: HyfaeText.bodySmall),
      ],
    );
  }
}

/// Confirms and submits a selected passage. The confirmation names both the
/// immutable revision and the exact one-based line interval, and includes the
/// selected text rather than treating the gesture as a whole-version election.
Future<void> showWikiPassageEndorsement(
  BuildContext context,
  WidgetRef ref, {
  required WikiRevision revision,
  required String selectedText,
  required int startLine,
  required int endLine,
}) async {
  final AppLocalizations l10n = AppLocalizations.of(context);
  final bool confirmed = await showDialog<bool>(
        context: context,
        builder: (BuildContext dialogContext) => AlertDialog(
          title: Text(l10n.wikiEndorseSelectedPassage),
          content: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(
                  l10n.wikiEndorseLineScope(startLine, endLine),
                  style: HyfaeText.body,
                ),
                const SizedBox(height: HyfaeTokens.space2),
                SelectableText(revision.id, style: HyfaeText.caption),
                const SizedBox(height: HyfaeTokens.space3),
                Container(
                  width: double.infinity,
                  padding: const EdgeInsets.all(HyfaeTokens.space3),
                  decoration: BoxDecoration(
                    color: HyfaeTokens.surfaceHigh,
                    border: Border.all(color: HyfaeTokens.outline),
                    borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                  ),
                  child: SelectableText(selectedText, style: HyfaeText.body),
                ),
              ],
            ),
          ),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(dialogContext).pop(false),
              child: Text(l10n.commonCancel),
            ),
            FilledButton(
              onPressed: () => Navigator.of(dialogContext).pop(true),
              child: Text(l10n.wikiConfirmPassageEndorsement),
            ),
          ],
        ),
      ) ??
      false;
  if (!confirmed || !context.mounted) return;

  try {
    await ref
        .read(wikiViewerEndorsementProvider(revision.id).notifier)
        .endorse(startLine: startLine, endLine: endLine);
    if (!context.mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(l10n.wikiPassageEndorsed)),
    );
  } catch (error) {
    if (!context.mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: CopyableErrorText(l10n.wikiVerdictFailed('$error'))),
    );
  }
}
