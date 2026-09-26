import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../shared/theme/app_theme.dart';
import '../community_note_provider.dart';
import '../../wiki/wiki_anchors.dart';

/// The community-note composer (sketch-gaps ticket 01): opened from a
/// text selection on a post ("add context") or from the note detail,
/// pre-anchored when a span was selected. This is the one note per
/// person per post — submitting replaces any previous note the same
/// user left on the post (kind:30005 replaceable semantics), which the
/// sheet states in plain words so a re-note never reads as an
/// addition.
class CommunityNoteComposer extends ConsumerStatefulWidget {
  const CommunityNoteComposer({
    super.key,
    required this.postId,
    required this.postAuthorNickname,
    this.preAnchor,
    this.existingNote,
  });

  final String postId;

  /// The annotated post's author nickname, for the sheet's framing.
  final String postAuthorNickname;

  /// The selected span's anchor, when the sheet opened from a
  /// selection. Null for a whole-post note.
  final WikiAnchor? preAnchor;

  /// The user's existing note on this post, when known — seeds the
  /// field so an update is an edit, not a rewrite from scratch.
  final CommunityNoteView? existingNote;

  static Future<void> show(
    BuildContext context, {
    required String postId,
    required String postAuthorNickname,
    WikiAnchor? preAnchor,
    CommunityNoteView? existingNote,
  }) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (_) => CommunityNoteComposer(
        postId: postId,
        postAuthorNickname: postAuthorNickname,
        preAnchor: preAnchor,
        existingNote: existingNote,
      ),
    );
  }

  @override
  ConsumerState<CommunityNoteComposer> createState() =>
      _CommunityNoteComposerState();
}

class _CommunityNoteComposerState extends ConsumerState<CommunityNoteComposer> {
  late final TextEditingController _controller =
      TextEditingController(text: widget.existingNote?.content ?? '');
  bool _submitting = false;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final String content = _controller.text.trim();
    if (content.isEmpty || _submitting) return;
    setState(() => _submitting = true);
    try {
      await ref
          .read(communityNotesProvider(widget.postId).notifier)
          .create(content, widget.preAnchor);
      if (mounted) {
        Navigator.of(context).pop();
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(widget.existingNote == null
                ? 'Community note added'
                : 'Community note updated'),
            duration: const Duration(seconds: 2),
          ),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text('Note not saved: $e'),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final double keyboard = MediaQuery.of(context).viewInsets.bottom;

    return Container(
      decoration: const BoxDecoration(
        color: HyfaeTokens.surface,
        borderRadius: BorderRadius.vertical(
          top: Radius.circular(HyfaeTokens.radiusLg),
        ),
      ),
      padding: EdgeInsets.only(
        top: HyfaeTokens.space4,
        left: HyfaeTokens.space4,
        right: HyfaeTokens.space4,
        bottom: keyboard + HyfaeTokens.space4,
      ),
      child: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                const Icon(Icons.rate_review_outlined,
                    size: 18, color: HyfaeTokens.accent),
                SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Text(
                    widget.existingNote == null
                        ? 'Add a community note'
                        : 'Update your community note',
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
            SizedBox(height: HyfaeTokens.space1),
            Text(
              'One note per person: this replaces your current note on '
              '${widget.postAuthorNickname}\'s post.',
              style: HyfaeText.caption,
            ),
            if (widget.preAnchor != null) ...<Widget>[
              SizedBox(height: HyfaeTokens.space3),
              Container(
                width: double.infinity,
                padding: const EdgeInsets.all(HyfaeTokens.space3),
                decoration: BoxDecoration(
                  color: HyfaeTokens.amberDim,
                  borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                  border: Border.all(color: HyfaeTokens.amber),
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Row(
                      children: <Widget>[
                        const Icon(Icons.format_quote,
                            size: 12, color: HyfaeTokens.amber),
                        SizedBox(width: HyfaeTokens.space1),
                        Text('anchored to span',
                            style: HyfaeText.label
                                .copyWith(color: HyfaeTokens.amber)),
                      ],
                    ),
                    SizedBox(height: HyfaeTokens.space1),
                    Text(
                      '“${widget.preAnchor!.quote}”',
                      style: HyfaeText.bodySmall.copyWith(
                        fontStyle: FontStyle.italic,
                        color: HyfaeTokens.textSecondary,
                      ),
                    ),
                  ],
                ),
              ),
            ],
            SizedBox(height: HyfaeTokens.space3),
            TextField(
              controller: _controller,
              style: HyfaeText.body,
              maxLines: 4,
              autofocus: true,
              decoration: const InputDecoration(
                hintText: 'What context does this post need?',
                isDense: true,
              ),
            ),
            SizedBox(height: HyfaeTokens.space3),
            SizedBox(
              width: double.infinity,
              child: FilledButton.icon(
                onPressed: _submitting ? null : _submit,
                icon: _submitting
                    ? const SizedBox(
                        width: 14,
                        height: 14,
                        child: CircularProgressIndicator(
                          strokeWidth: 2,
                          color: HyfaeTokens.accent,
                        ),
                      )
                    : const Icon(Icons.rate_review_outlined, size: 16),
                label: Text(
                    widget.existingNote == null ? 'Add note' : 'Update note'),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
