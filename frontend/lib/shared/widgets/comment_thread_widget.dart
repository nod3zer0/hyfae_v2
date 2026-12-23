import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../providers/authored_delivery_provider.dart';
import '../providers/comment_thread_provider.dart';
import '../theme/app_theme.dart';
import 'authored_delivery_chip.dart';
import 'copyable_error_text.dart';
import 'relative_timestamp.dart';

/// A reusable "discuss this" thread: flat list of top-level comments (each optionally
/// showing a one-level-deep list of replies) plus a composer. Built once as a shared
/// primitive - not specific to wiki merge requests, even though that's its first call
/// site - so any future "discuss this event" need reuses it rather than growing a
/// fourth bespoke comment UI alongside the three duplicate rating UIs this app already
/// had before the compass consolidation.
class CommentThreadWidget extends ConsumerStatefulWidget {
  const CommentThreadWidget({super.key, required this.root});

  final CommentRoot root;

  @override
  ConsumerState<CommentThreadWidget> createState() =>
      _CommentThreadWidgetState();
}

class _CommentThreadWidgetState extends ConsumerState<CommentThreadWidget> {
  final TextEditingController _controller = TextEditingController();
  String? _replyingToEventId;
  bool _posting = false;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final String text = _controller.text.trim();
    if (text.isEmpty) return;
    setState(() => _posting = true);
    try {
      unawaited(
        ref
            .read(commentThreadProvider(widget.root).notifier)
            .post(text, parentEventId: _replyingToEventId),
      );
      _controller.clear();
      setState(() => _replyingToEventId = null);
    } catch (e) {
      // A failed post must not look delivered: the composer keeps the
      // text (not cleared) and the error surfaces in a snackbar — the
      // no-silent-failure rule the DM composer already follows. Without
      // this, a thread whose root the backend cannot resolve (e.g. a
      // root type the comment bridge does not know) did nothing at all.
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: CopyableErrorText(
              AppLocalizations.of(context).commentPostFailed(e.toString()),
            ),
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _posting = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<ThreadComment> comments = ref.watch(
      commentThreadProvider(widget.root),
    );

    // Top-level comments are ones whose parent is the root itself; anything else is a
    // reply, grouped one level deep under its parent (no arbitrary reply-to-reply
    // nesting in the UI yet, even though the backend tag shape already supports it).
    final List<ThreadComment> topLevel = comments
        .where((ThreadComment c) => c.parentEventId == widget.root.eventId)
        .toList();
    final Map<String, List<ThreadComment>> repliesByParent =
        <String, List<ThreadComment>>{};
    for (final ThreadComment c in comments) {
      if (c.parentEventId != widget.root.eventId) {
        repliesByParent
            .putIfAbsent(c.parentEventId, () => <ThreadComment>[])
            .add(c);
      }
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(
          l10n.discussionCount(comments.length),
          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
        ),
        const SizedBox(height: 8),
        if (topLevel.isEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 8),
            child: Text(
              l10n.discussionEmpty,
              style: const TextStyle(
                color: HyfaeColors.textMuted,
                fontSize: 12,
              ),
            ),
          )
        else
          ...topLevel.map(
            (ThreadComment c) => _CommentTile(
              comment: c,
              replies: repliesByParent[c.eventId] ?? const <ThreadComment>[],
              onReply: () => setState(() => _replyingToEventId = c.eventId),
            ),
          ),
        const SizedBox(height: 8),
        if (_replyingToEventId != null)
          Padding(
            padding: const EdgeInsets.only(bottom: 6),
            child: Row(
              children: <Widget>[
                Text(
                  l10n.replyingToComment,
                  style: const TextStyle(
                    color: HyfaeColors.textMuted,
                    fontSize: 10,
                  ),
                ),
                const SizedBox(width: 6),
                GestureDetector(
                  onTap: () => setState(() => _replyingToEventId = null),
                  child: const Icon(
                    Icons.close,
                    size: 12,
                    color: HyfaeColors.textMuted,
                  ),
                ),
              ],
            ),
          ),
        Row(
          crossAxisAlignment: CrossAxisAlignment.end,
          children: <Widget>[
            Expanded(
              child: TextField(
                controller: _controller,
                minLines: 1,
                maxLines: 4,
                style: const TextStyle(color: HyfaeColors.text, fontSize: 13),
                decoration: InputDecoration(
                  hintText: l10n.commentComposerHint,
                  isDense: true,
                  border: const OutlineInputBorder(),
                ),
              ),
            ),
            const SizedBox(width: 8),
            IconButton(
              onPressed: _posting ? null : _submit,
              icon: _posting
                  ? const SizedBox(
                      width: 16,
                      height: 16,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.send, color: HyfaeColors.accent),
            ),
          ],
        ),
      ],
    );
  }
}

class _CommentTile extends StatelessWidget {
  const _CommentTile({
    required this.comment,
    required this.replies,
    required this.onReply,
  });

  final ThreadComment comment;
  final List<ThreadComment> replies;
  final VoidCallback onReply;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          _CommentHeader(comment: comment, onReply: onReply),
          const SizedBox(height: 4),
          Text(
            comment.content,
            style: const TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 12,
              height: 1.4,
            ),
          ),
          for (final ThreadComment reply in replies)
            Padding(
              padding: const EdgeInsets.only(top: 8, left: 12),
              child: Container(
                padding: const EdgeInsets.only(left: 8),
                decoration: const BoxDecoration(
                  border: Border(
                    left: BorderSide(color: HyfaeColors.border, width: 1.5),
                  ),
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    _CommentHeader(comment: reply, onReply: null),
                    const SizedBox(height: 4),
                    Text(
                      reply.content,
                      style: const TextStyle(
                        color: HyfaeColors.textDim,
                        fontSize: 12,
                        height: 1.4,
                      ),
                    ),
                  ],
                ),
              ),
            ),
        ],
      ),
    );
  }
}

class _CommentHeader extends ConsumerWidget {
  const _CommentHeader({required this.comment, required this.onReply});

  final ThreadComment comment;
  final VoidCallback? onReply;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final delivery = authoredActionForPost(
      ref.watch(authoredDeliveryProvider),
      comment.eventId,
    );
    return Row(
      children: <Widget>[
        Text(
          comment.authorNickname,
          style: const TextStyle(
            color: HyfaeColors.text,
            fontSize: 11,
            fontWeight: FontWeight.w600,
          ),
        ),
        const SizedBox(width: 6),
        // The timestamp is the one string on this row that no ARB key can
        // cover: `timeago` owns its phrase tables and defaults to English, so
        // it has to be handed the active language explicitly or a Czech UI
        // shows "5 minutes ago" (ticket 01, item 7 — the class of bug the ARB
        // pass cannot see). RelativeTimestamp reads the locale itself, so a
        // call site cannot forget it; the labels around it are still
        // hardcoded, and ticket 02 sweeps those.
        RelativeTimestamp(
          when: comment.createdAt,
          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
        ),
        const Spacer(),
        if (delivery != null)
          AuthoredDeliveryChip(action: delivery)
        else if (onReply != null)
          GestureDetector(
            onTap: onReply,
            child: Text(
              AppLocalizations.of(context).commentReplyAction,
              style: const TextStyle(color: HyfaeColors.accent, fontSize: 10),
            ),
          ),
      ],
    );
  }
}
