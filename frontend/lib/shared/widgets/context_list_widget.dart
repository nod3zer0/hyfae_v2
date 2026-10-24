import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/wiki/models/wiki_block.dart';
import '../../modules/wiki/widgets/wiki_paragraph_block.dart';
import '../theme/app_theme.dart';
import 'compass_rating_sheet.dart';
import '../engine_provider.dart';
import '../engine/engine_helper.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// Renders a list of attached federated wiki blocks below a post.
///
/// With [postId] (fact-checks ticket 09), each block also carries the
/// check-vote affordance: agree/disagree on the attached article as a
/// check of this post (community.vote, kind 8823) — the vote federates,
/// so every node's tally can count it.
class ContextListWidget extends StatelessWidget {
  const ContextListWidget({super.key, required this.blocks, this.postId});

  final List<WikiBlock> blocks;
  final String? postId;

  @override
  Widget build(BuildContext context) {
    if (blocks.isEmpty) return const SizedBox.shrink();

    // Defensive: each block is keyed by id below, so duplicates (e.g. stale data from
    // before post_wiki_context's uniqueness fix) would crash with a duplicate-key
    // error rather than just rendering the same context twice.
    final uniqueBlocks = <String, WikiBlock>{
      for (final b in blocks) b.id: b,
    }.values;

    // Sort by WoT score (highest first)
    final sortedBlocks = List<WikiBlock>.from(uniqueBlocks)
      ..sort((a, b) => b.wotScore.compareTo(a.wotScore));

    return Padding(
      padding: const EdgeInsets.only(top: 8.0),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.only(left: 4, bottom: 6),
            child: Text(
              AppLocalizations.of(context).attachedContextTitle,
              style: const TextStyle(
                color: HyfaeColors.textDim,
                fontSize: 10,
                fontWeight: FontWeight.bold,
              ),
            ),
          ),
          ...sortedBlocks.map(
            (block) => Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                WikiParagraphBlock(
                  key: ValueKey(block.id),
                  block: block,
                  onTap: () {
                    CompassRatingSheet.show(
                      context,
                      targetId: block.id,
                      targetNickname: block.author,
                      targetContent: block.content,
                    );
                  },
                ),
                if (postId != null &&
                    (block.dTag?.isNotEmpty ?? false) &&
                    (block.attacher?.isNotEmpty ?? false) &&
                    block.author.isNotEmpty)
                  _AttachmentVoteRow(
                    key: ValueKey('${block.id}-vote'),
                    postId: postId!,
                    block: block,
                  ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// The attachment check-vote row (fact-checks ticket 09): one verdict
/// on whether this attached article is a valid check of the post. The
/// vote names the check's full coordinates — the article author (the
/// check's author), the attacher, and the d-tag — and after it lands
/// the row shows the recorded state rather than re-offering the same
/// vote (a second tap would just re-send the same kind:8823).
class _AttachmentVoteRow extends ConsumerStatefulWidget {
  const _AttachmentVoteRow({
    super.key,
    required this.postId,
    required this.block,
  });

  final String postId;
  final WikiBlock block;

  @override
  ConsumerState<_AttachmentVoteRow> createState() => _AttachmentVoteRowState();
}

class _AttachmentVoteRowState extends ConsumerState<_AttachmentVoteRow> {
  bool? _voted;
  bool _sending = false;

  Future<void> _vote(bool agree) async {
    if (_sending || _voted != null) return;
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
      // A failed vote leaves the row armed — the question stays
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
    if (mounted) setState(() => _voted = agree);
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    if (_voted != null) {
      return Padding(
        padding: const EdgeInsets.only(left: 4, bottom: 8),
        child: Text(
          _voted! ? l10n.checkVoteRecordedValid : l10n.checkVoteRecordedInvalid,
          style: HyfaeText.caption.copyWith(color: HyfaeColors.textMuted),
        ),
      );
    }
    return Padding(
      padding: const EdgeInsets.only(left: 4, bottom: 8),
      child: Row(
        children: <Widget>[
          Expanded(
            child: Text(
              l10n.checkVoteQuestion,
              style: HyfaeText.caption.copyWith(color: HyfaeColors.textMuted),
            ),
          ),
          // No style on the labels: the TextButton theme owns their ink and
          // size (design-doctrine guard), and a raw `fontSize: 11` here only
          // re-declared the button's own scale while stepping outside it.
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
    );
  }
}
