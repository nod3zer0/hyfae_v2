import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/twitter/post_wiki_context_provider.dart';
import '../../modules/wiki/models/wiki_block.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/modules/active_modules_provider.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../theme/app_theme.dart';

/// The attachment check-vote row (fact-checks ticket 09, lifted out of
/// context_list_widget.dart for post-improve-flow ticket 03): one verdict
/// on whether this attached article is a valid check of the post. The
/// vote names the check's full coordinates - the article author (the
/// check's author), the attacher, and the d-tag (community.vote, kind
/// 8823, which federates, so every node's tally can count it).
///
/// [initialVote] seeds the recorded state from the row's own wire fact
/// (getContext's myVote, ticket 02): a cast vote renders its recorded
/// copy instead of the card row's old forgetful _voted, and a second
/// verdict is simply another vote - 8823 is latest-per-voter, so the
/// buttons stay armed rather than becoming a disabled mystery. A
/// successful vote also re-reads the context list, since the tally and
/// tier it changed are on the same wire row.
class AttachmentVoteRow extends ConsumerStatefulWidget {
  const AttachmentVoteRow({
    super.key,
    required this.postId,
    required this.block,
    this.initialVote,
  });

  final String postId;
  final WikiBlock block;

  /// The viewer's own verdict as the wire reported it, null when never
  /// cast on this attachment.
  final bool? initialVote;

  @override
  ConsumerState<AttachmentVoteRow> createState() => _AttachmentVoteRowState();
}

class _AttachmentVoteRowState extends ConsumerState<AttachmentVoteRow> {
  bool? _voted;
  bool _sending = false;

  @override
  void initState() {
    super.initState();
    _voted = widget.initialVote;
  }

  @override
  void didUpdateWidget(AttachmentVoteRow oldWidget) {
    super.didUpdateWidget(oldWidget);
    // A provider re-read (after this row's own vote, for one) replaces
    // the block; the wire fact wins over the optimistic local one.
    if (oldWidget.initialVote != widget.initialVote) {
      _voted = widget.initialVote;
    }
  }

  Future<void> _vote(bool agree) async {
    if (_sending) return;
    setState(() => _sending = true);
    final AppLocalizations l10n = AppLocalizations.of(context);
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.communityModule,
        operation: BackendEndpoints.communityVote,
        payload: <String, Object?>{
          'postId': widget.postId,
          'target': 'attachment',
          'checkAuthor': widget.block.author,
          'attacher': widget.block.attacher,
          'dTag': widget.block.dTag,
          'agree': agree,
        },
      );
    } on Exception catch (e) {
      // A failed vote leaves the row armed - the question stays
      // unanswered, the flag-prompt row's own rule.
      if (mounted) {
        setState(() => _sending = false);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.checkVoteFailed('$e')),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
      return;
    }
    if (mounted) {
      setState(() {
        _sending = false;
        _voted = agree;
      });
      // The vote changed this row's tally: re-read rather than waiting
      // for the next cold load.
      ref.invalidate(postWikiContextProvider(widget.postId));
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    if (!ref.watch(moduleVisibilityProvider).factChecksAvailable) {
      return const SizedBox.shrink();
    }
    return Padding(
      padding: const EdgeInsets.only(left: 4, bottom: 8),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          if (_voted != null)
            Padding(
              padding: const EdgeInsets.only(bottom: 2),
              child: Text(
                _voted!
                    ? l10n.checkVoteRecordedValid
                    : l10n.checkVoteRecordedInvalid,
                style: HyfaeText.caption.copyWith(color: HyfaeColors.textMuted),
              ),
            ),
          Row(
            children: <Widget>[
              Expanded(
                child: Text(
                  l10n.checkVoteQuestion,
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeColors.textMuted,
                  ),
                ),
              ),
              // No style on the labels: the TextButton theme owns their ink
              // and size (design-doctrine guard), and a raw `fontSize: 11`
              // here only re-declared the button's own scale while stepping
              // outside it.
              TextButton(
                onPressed: _sending ? null : () => _vote(true),
                child: Text(l10n.checkVoteValid),
              ),
              TextButton(
                onPressed: _sending ? null : () => _vote(false),
                child: Text(l10n.checkVoteInvalid),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
