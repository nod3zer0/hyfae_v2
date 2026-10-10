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
    final List<(CommunityNoteView, TextRange?)> anchored = <(CommunityNoteView, TextRange?)>[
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
              const Icon(Icons.rate_review_outlined,
                  size: 12, color: HyfaeTokens.accent),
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
              onOpenDetail: () => _openDetail(context, note),
            ),
        ],
      ),
    );
  }

  void _openDetail(BuildContext context, CommunityNoteView note) {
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
                const Icon(Icons.rate_review_outlined,
                    size: 16, color: HyfaeTokens.accent),
                SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Text(
                    note.authorPubkey.length > 8
                        ? note.authorPubkey.substring(0, 8)
                        : note.authorPubkey,
                    style: HyfaeText.label,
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
          ],
        ),
      ),
    );
  }
}

/// One author's note row: the note's excerpt (full text in the detail
/// sheet), a stale marker when the anchored quote no longer exists in
/// the post, and the tap that opens the detail.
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
    return InkWell(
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
                      style: HyfaeText.caption
                          .copyWith(color: HyfaeTokens.red),
                    ),
                ],
              ),
            ),
          ],
        ),
      ),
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
          end: i + a.prefix.length + a.quote.length);
    }
  }
  final int j = content.indexOf(a.quote);
  if (j >= 0) return TextRange(start: j, end: j + a.quote.length);
  return null;
}
