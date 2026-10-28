import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../community_note_provider.dart';
import '../../wiki/wiki_anchors.dart';

/// The community-note read side on a post card (sketch-gaps ticket
/// 01). Two halves:
///
/// - The prose: the post's text with every anchored note's span
///   highlighted (mergeSpans + the wiki reading surface's own
///   `==...==` trick does not apply here — post text is plain, so the
///   spans are rendered directly as styled TextSpans). Tapping a
///   highlighted span reveals the notes anchored there.
/// - The note rows: one compact row per author below the prose,
///   tapping one opens the note's detail (full text, author, anchored
///   quote).
///
/// The whole-post (un-anchored) notes render as rows only, never
/// touching the prose.
class CommunityNoteCard extends ConsumerWidget {
  const CommunityNoteCard({
    super.key,
    required this.postId,
    required this.postContent,
    required this.postAuthorNickname,
  });

  final String postId;

  /// The post's plain text — community notes anchor against exactly
  /// what the card renders.
  final String postContent;

  final String postAuthorNickname;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final CommunityNotesState state = ref.watch(communityNotesProvider(postId));
    final AppLocalizations l10n = AppLocalizations.of(context);
    if (state.loading || state.notes.isEmpty) return const SizedBox.shrink();

    // Re-anchor every note's anchor against the post text (the wiki
    // reading surface's own ladder, shared through wiki_anchors).
    final List<(CommunityNoteView, TextRange?)> anchored =
        <(CommunityNoteView, TextRange?)>[
          for (final CommunityNoteView n in state.notes)
            (n, n.anchor == null ? null : _findAnchor(n.anchor!, postContent)),
        ];

    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeTokens.surface,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
        border: Border.all(color: HyfaeTokens.outline),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              const Icon(
                Icons.rate_review_outlined,
                size: 12,
                color: HyfaeTokens.accent,
              ),
              SizedBox(width: HyfaeTokens.space2),
              Text(
                l10n.communityNoteCount(state.notes.length),
                style: HyfaeText.label,
              ),
            ],
          ),
          SizedBox(height: HyfaeTokens.space2),
          for (final (CommunityNoteView note, TextRange? range) in anchored)
            _NoteRow(
              note: note,
              range: range,
              stale: note.anchor != null && range == null,
              onOpenDetail: () => _openDetail(context, ref, note),
            ),
        ],
      ),
    );
  }

  void _openDetail(
    BuildContext context,
    WidgetRef ref,
    CommunityNoteView note,
  ) {
    showModalBottomSheet<void>(
      context: context,
      backgroundColor: Colors.transparent,
      builder: (_) => Container(
        decoration: const BoxDecoration(
          color: HyfaeTokens.surface,
          borderRadius: BorderRadius.vertical(
            top: Radius.circular(HyfaeTokens.radiusLg),
          ),
        ),
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                const Icon(
                  Icons.rate_review_outlined,
                  size: 16,
                  color: HyfaeTokens.accent,
                ),
                SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Text(
                    note.authorPubkey.length > 8
                        ? note.authorPubkey.substring(0, 8)
                        : note.authorPubkey,
                    style: HyfaeText.label,
                  ),
                ),
                _TierChip(tier: note.tier),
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
            // The author's feedback (subjective-logic ticket 10):
            // only the backend's author-only field can fill this, so
            // the line is the author's alone — a small dissenting
            // contribution shown AS dissent, not averaged away.
            if (note.dissentersApproving.isNotEmpty) ...<Widget>[
              SizedBox(height: HyfaeTokens.space2),
              Row(
                children: <Widget>[
                  const Icon(
                    Icons.handshake_outlined,
                    size: 14,
                    color: HyfaeTokens.textSecondary,
                  ),
                  SizedBox(width: HyfaeTokens.space2),
                  Expanded(
                    child: Text(
                      AppLocalizations.of(context).checkDissentersApproving(
                        note.dissentersApproving.length,
                      ),
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textSecondary,
                      ),
                    ),
                  ),
                ],
              ),
            ],
            if (note.anchor != null) ...<Widget>[
              SizedBox(height: HyfaeTokens.space2),
              Container(
                width: double.infinity,
                padding: const EdgeInsets.all(HyfaeTokens.space3),
                decoration: BoxDecoration(
                  color: HyfaeTokens.amberDim,
                  borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                  border: Border.all(color: HyfaeTokens.amber),
                ),
                child: Text(
                  '“${note.anchor!.quote}”',
                  style: HyfaeText.bodySmall.copyWith(
                    fontStyle: FontStyle.italic,
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
              ),
            ],
            SizedBox(height: HyfaeTokens.space3),
            Text(note.content, style: HyfaeText.body),
            SizedBox(height: HyfaeTokens.space3),
            // The check vote (fact-checks ticket 06): one verdict on
            // whether this note is a valid check of the post. Voting
            // refreshes the provider, so the card's tiers re-render
            // under the open sheet.
            _NoteVoteSection(postId: postId, note: note),
          ],
        ),
      ),
    );
  }
}

/// One author's note row: the note's excerpt (full text in the detail
/// sheet), a stale marker when the anchored quote no longer exists in
/// the post, the viewer's tier chip, and the tap that opens the detail.
/// A hidden-tier note renders dimmed — the reader's own graph does not
/// support it, but the row stays reachable (the vote in the detail
/// sheet is exactly how that verdict changes).
class _NoteRow extends StatelessWidget {
  const _NoteRow({
    required this.note,
    required this.range,
    required this.stale,
    required this.onOpenDetail,
  });

  final CommunityNoteView note;
  final TextRange? range;
  final bool stale;
  final VoidCallback onOpenDetail;

  @override
  Widget build(BuildContext context) {
    final bool hidden = note.tier == 'hidden';
    return Opacity(
      opacity: hidden ? 0.55 : 1.0,
      child: InkWell(
        onTap: onOpenDetail,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: HyfaeTokens.space1),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Icon(
                stale ? Icons.link_off : Icons.format_quote,
                size: 12,
                color: stale ? HyfaeTokens.red : HyfaeTokens.textSecondary,
              ),
              SizedBox(width: HyfaeTokens.space2),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(
                      note.content,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: HyfaeText.bodySmall,
                    ),
                    if (stale)
                      Text(
                        AppLocalizations.of(context).communityStaleAnchor,
                        style: HyfaeText.caption.copyWith(
                          color: HyfaeTokens.red,
                        ),
                      ),
                  ],
                ),
              ),
              if (note.tier.isNotEmpty) ...<Widget>[
                SizedBox(width: HyfaeTokens.space2),
                _TierChip(tier: note.tier),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

/// The tier chip (fact-checks ticket 09): this viewer's own verdict on
/// the check, colored by how much their graph supports it. Empty tiers
/// never render — an unrated check shows no verdict, not a lying one.
class _TierChip extends StatelessWidget {
  const _TierChip({required this.tier});

  final String tier;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final (String label, Color color) = switch (tier) {
      'prominent' => (l10n.checkTierProminent, HyfaeTokens.accent),
      'plain' => (l10n.checkTierPlain, HyfaeTokens.textSecondary),
      _ => (l10n.checkTierHidden, HyfaeColors.textMuted),
    };
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space2,
        vertical: 1,
      ),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusFull),
        border: Border.all(color: color.withValues(alpha: 0.4), width: 0.5),
      ),
      child: Text(label, style: HyfaeText.caption.copyWith(color: color)),
    );
  }
}

/// The note-vote row in the detail sheet (fact-checks ticket 06): the
/// viewer's agree/disagree verdict on the note as a check of the post.
/// After the vote lands the row shows the recorded state — the
/// provider refresh re-renders the card's tiers underneath.
class _NoteVoteSection extends ConsumerStatefulWidget {
  const _NoteVoteSection({required this.postId, required this.note});

  final String postId;
  final CommunityNoteView note;

  @override
  ConsumerState<_NoteVoteSection> createState() => _NoteVoteSectionState();
}

class _NoteVoteSectionState extends ConsumerState<_NoteVoteSection> {
  bool? _voted;
  bool _sending = false;

  Future<void> _vote(bool agree) async {
    if (_sending || _voted != null) return;
    setState(() => _sending = true);
    final AppLocalizations l10n = AppLocalizations.of(context);
    try {
      await ref
          .read(communityNotesProvider(widget.postId).notifier)
          .vote(widget.note, agree);
    } on Exception catch (e) {
      // A failed vote leaves the row armed — the question stays
      // unanswered, the flag-prompt row's own rule.
      if (mounted) {
        setState(() => _sending = false);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.checkVoteFailed('$e')),
            backgroundColor: HyfaeTokens.red,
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
      return Text(
        _voted! ? l10n.checkVoteRecordedValid : l10n.checkVoteRecordedInvalid,
        style: HyfaeText.caption.copyWith(color: HyfaeTokens.textSecondary),
      );
    }
    return Row(
      children: <Widget>[
        Expanded(child: Text(l10n.checkVoteQuestion, style: HyfaeText.caption)),
        TextButton(
          onPressed: _sending ? null : () => _vote(true),
          child: Text(l10n.checkVoteValid),
        ),
        TextButton(
          onPressed: _sending ? null : () => _vote(false),
          child: Text(l10n.checkVoteInvalid),
        ),
      ],
    );
  }
}

/// The exact-tolerant anchor search — wiki_anchors' own private
/// ladder, mirrored here because post text is plain (no markdown
/// marker runs to tolerate), so only the two ladders apply: full
/// context window first, then the quote alone.
TextRange? _findAnchor(WikiAnchor a, String content) {
  if (a.prefix.isNotEmpty || a.suffix.isNotEmpty) {
    final String window = '${a.prefix}${a.quote}${a.suffix}';
    final int i = content.indexOf(window);
    if (i >= 0) {
      return TextRange(
        start: i + a.prefix.length,
        end: i + a.prefix.length + a.quote.length,
      );
    }
  }
  final int j = content.indexOf(a.quote);
  if (j >= 0) return TextRange(start: j, end: j + a.quote.length);
  return null;
}
