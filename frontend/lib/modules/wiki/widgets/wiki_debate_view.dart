import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/utils/npub.dart';
import '../../../shared/widgets/copyable_error_text.dart';
import '../../../shared/widgets/relative_timestamp.dart';
import '../wiki_collaboration_provider.dart';

/// A complete ordinary comment tree for one immutable wiki revision.
class WikiDebateView extends ConsumerStatefulWidget {
  const WikiDebateView({super.key, required this.revisionId});

  final String revisionId;

  @override
  ConsumerState<WikiDebateView> createState() => _WikiDebateViewState();
}

class _WikiDebateViewState extends ConsumerState<WikiDebateView> {
  final TextEditingController _composer = TextEditingController();
  final FocusNode _composerFocus = FocusNode();
  final ScrollController _scrollController = ScrollController();
  String? _replyingToId;
  bool _posting = false;

  @override
  void didUpdateWidget(covariant WikiDebateView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.revisionId != widget.revisionId) {
      _composer.clear();
      _replyingToId = null;
      _posting = false;
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted && _scrollController.hasClients) {
          _scrollController.jumpTo(0);
        }
      });
    }
  }

  @override
  void dispose() {
    _composer.dispose();
    _composerFocus.dispose();
    _scrollController.dispose();
    super.dispose();
  }

  void _replyTo(String commentId) {
    setState(() => _replyingToId = commentId);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) _composerFocus.requestFocus();
    });
  }

  Future<void> _submit() async {
    final String content = _composer.text.trim();
    if (content.isEmpty || _posting) return;
    final String revisionId = widget.revisionId;
    final String? parentId = _replyingToId;
    final AppLocalizations l10n = AppLocalizations.of(context);
    setState(() => _posting = true);
    try {
      await ref
          .read(wikiDebateProvider(revisionId).notifier)
          .post(content, parentId: parentId);
      if (!mounted || widget.revisionId != revisionId) return;
      _composer.clear();
      setState(() => _replyingToId = null);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(l10n.wikiCommentPosted)),
      );
    } catch (error) {
      if (!mounted || widget.revisionId != revisionId) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: CopyableErrorText(l10n.wikiCommentPostFailed('$error'))),
      );
    } finally {
      if (mounted && widget.revisionId == revisionId) {
        setState(() => _posting = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final WikiDebateState state = ref.watch(
      wikiDebateProvider(widget.revisionId),
    );
    final List<_DebateEntry> entries = _debateEntries(
      state.comments,
      widget.revisionId,
    );

    return Column(
      children: <Widget>[
        Expanded(
          child: state.loading && state.comments.isEmpty
              ? const Center(child: CircularProgressIndicator())
              : Scrollbar(
                  controller: _scrollController,
                  child: ListView(
                    controller: _scrollController,
                    physics: const AlwaysScrollableScrollPhysics(),
                    padding: const EdgeInsets.all(HyfaeTokens.space4),
                    children: <Widget>[
                      Text(l10n.wikiDebateForRevision(widget.revisionId),
                          style: HyfaeText.bodySmall),
                      const SizedBox(height: HyfaeTokens.space2),
                      Text(l10n.discussionCount(state.comments.length),
                          style: HyfaeText.caption),
                      if (state.error != null) ...<Widget>[
                        const SizedBox(height: HyfaeTokens.space3),
                        CopyableErrorText(
                          l10n.wikiDebateLoadFailed(state.error!),
                        ),
                        Align(
                          alignment: Alignment.centerLeft,
                          child: TextButton.icon(
                            onPressed: () => ref.invalidate(
                              wikiDebateProvider(widget.revisionId),
                            ),
                            icon: const Icon(Icons.refresh),
                            label: Text(l10n.commonRetry),
                          ),
                        ),
                      ],
                      if (state.comments.isEmpty && state.error == null) ...<Widget>[
                        const SizedBox(height: HyfaeTokens.space6),
                        Center(
                          child: Padding(
                            padding: const EdgeInsets.all(HyfaeTokens.space4),
                            child: Text(
                              l10n.wikiDebateEmpty,
                              style: HyfaeText.body,
                              textAlign: TextAlign.center,
                            ),
                          ),
                        ),
                      ] else
                        ...entries.map(
                          (_DebateEntry entry) => _DebateCommentTile(
                            entry: entry,
                            onReply: () => _replyTo(entry.comment.id),
                          ),
                        ),
                    ],
                  ),
                ),
        ),
        Material(
          color: HyfaeTokens.surface,
          child: SafeArea(
            top: false,
            child: Padding(
              padding: const EdgeInsets.all(HyfaeTokens.space3),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  if (_replyingToId != null)
                    Padding(
                      padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
                      child: Row(
                        children: <Widget>[
                          Expanded(
                            child: Text(
                              l10n.wikiReplyingTo(_replyingToId!),
                              style: HyfaeText.caption,
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                          IconButton(
                            tooltip: l10n.wikiCancelReply,
                            onPressed: _posting
                                ? null
                                : () => setState(() => _replyingToId = null),
                            icon: const Icon(Icons.close),
                          ),
                        ],
                      ),
                    ),
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.end,
                    children: <Widget>[
                      Expanded(
                        child: TextField(
                          controller: _composer,
                          focusNode: _composerFocus,
                          enabled: !_posting,
                          minLines: 1,
                          maxLines: 5,
                          style: HyfaeText.body,
                          decoration: InputDecoration(
                            hintText: _replyingToId == null
                                ? l10n.wikiDebateComposerHint
                                : l10n.wikiReplyComposerHint,
                            border: const OutlineInputBorder(),
                          ),
                        ),
                      ),
                      const SizedBox(width: HyfaeTokens.space2),
                      IconButton.filled(
                        tooltip: l10n.commentReplyAction,
                        onPressed: _posting ? null : _submit,
                        icon: _posting
                            ? const SizedBox.square(
                                dimension: 18,
                                child: CircularProgressIndicator(strokeWidth: 2),
                              )
                            : const Icon(Icons.send),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
        ),
      ],
    );
  }
}

class _DebateEntry {
  const _DebateEntry(this.comment, this.depth);

  final WikiDebateComment comment;
  final int depth;
}

List<_DebateEntry> _debateEntries(
  List<WikiDebateComment> comments,
  String revisionId,
) {
  final Map<String, WikiDebateComment> byId = <String, WikiDebateComment>{
    for (final WikiDebateComment comment in comments)
      if (comment.id.isNotEmpty) comment.id: comment,
  };
  final Map<String, List<WikiDebateComment>> children =
      <String, List<WikiDebateComment>>{};
  final List<WikiDebateComment> roots = <WikiDebateComment>[];
  for (final WikiDebateComment comment in comments) {
    if (comment.id.isEmpty ||
        comment.parentId == revisionId ||
        !byId.containsKey(comment.parentId)) {
      roots.add(comment);
    } else {
      children
          .putIfAbsent(comment.parentId, () => <WikiDebateComment>[])
          .add(comment);
    }
  }

  final List<_DebateEntry> result = <_DebateEntry>[];
  final Set<WikiDebateComment> visited = <WikiDebateComment>{};
  void visit(WikiDebateComment comment, int depth) {
    if (!visited.add(comment)) return;
    result.add(_DebateEntry(comment, depth));
    for (final WikiDebateComment reply
        in children[comment.id] ?? const <WikiDebateComment>[]) {
      visit(reply, depth + 1);
    }
  }

  for (final WikiDebateComment root in roots) {
    visit(root, 0);
  }
  // A malformed/cyclic parent chain must not make a delivered comment vanish.
  for (final WikiDebateComment comment in comments) {
    visit(comment, 0);
  }
  return result;
}

class _DebateCommentTile extends StatelessWidget {
  const _DebateCommentTile({required this.entry, required this.onReply});

  final _DebateEntry entry;
  final VoidCallback onReply;

  @override
  Widget build(BuildContext context) {
    final WikiDebateComment comment = entry.comment;
    final String author = comment.authorNickname.isNotEmpty
        ? comment.authorNickname
        : comment.authorPubkey.isEmpty
            ? AppLocalizations.of(context).wikiUnknownAuthor
            : shortPubkey(comment.authorPubkey);
    return Padding(
      padding: EdgeInsets.only(
        top: HyfaeTokens.space2,
        left: entry.depth * HyfaeTokens.space4,
      ),
      child: Card(
        child: Padding(
          padding: const EdgeInsets.all(HyfaeTokens.space3),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(
                children: <Widget>[
                  Expanded(
                    child: Text(
                      author,
                      style: HyfaeText.label,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                  RelativeTimestamp(
                    when: comment.createdAt,
                    style: HyfaeText.caption,
                  ),
                ],
              ),
              const SizedBox(height: HyfaeTokens.space2),
              SelectableText(comment.content, style: HyfaeText.body),
              Align(
                alignment: Alignment.centerRight,
                child: TextButton(
                  // Empty wire IDs cannot be valid reply targets; the comment
                  // remains visible rather than creating a bogus parentId.
                  onPressed: comment.id.isEmpty ? null : onReply,
                  child: Text(AppLocalizations.of(context).commentReplyAction),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
