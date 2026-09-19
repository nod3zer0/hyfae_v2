import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/compass_grid.dart';
import '../../shared/widgets/compass_toggle_button.dart';
import '../../shared/widgets/tag_chip.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../trust/trust_service.dart';
import 'twitter_feed_provider.dart';
import 'widgets/tag_repair_sheet.dart';
import 'widgets/twitter_post_card.dart';

/// How far (in nesting levels) reply indentation grows visually before it's capped —
/// deep threads stay readable instead of marching off-screen. Purely cosmetic; the
/// underlying tree can be deeper (see backend's maxReplyTreeDepth).
const int _maxVisualIndentLevels = 6;
const double _indentPerLevel = 14.0;

class TwitterPostScreen extends ConsumerStatefulWidget {
  const TwitterPostScreen({super.key, required this.postId, this.autoFocusReply = false});

  final String postId;
  final bool autoFocusReply;

  @override
  ConsumerState<TwitterPostScreen> createState() => _TwitterPostScreenState();
}

class _TwitterPostScreenState extends ConsumerState<TwitterPostScreen> {
  final TextEditingController _replyController = TextEditingController();
  final FocusNode _replyFocusNode = FocusNode();
  bool _submitting = false;
  Post? _rootPost;
  List<Post> _replies = [];
  List<dynamic> _tagRepairs = [];
  bool _loading = true;
  bool _showIntent = false;
  double _intentX = 0.0;
  double _intentY = 0.0;

  Object? _error;

  // Which post/reply a send targets — defaults to the thread root, retargeted by
  // tapping "Thread" on any reply's card (see _setReplyTarget).
  late String _replyTargetId = widget.postId;
  String? _replyTargetLabel;

  @override
  void initState() {
    super.initState();
    _fetchPostAndReplies();
    if (widget.autoFocusReply) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _replyFocusNode.requestFocus();
      });
    }
  }

  /// `twitter` has no v3 module — every query below errors out of
  /// [EngineHelper.sendQuery] and lands in `_error` instead of the old
  /// 3 s timeout pretending "no replies". Vocabulary remap is ticket 26.
  Future<void> _fetchPostAndReplies() async {
    setState(() {
      _loading = true;
      _error = null;
    });

    try {
      final engine = ref.read(engineProvider);

      final results = await Future.wait<dynamic>([
        EngineHelper.sendQuery(
          engine: engine,
          module: 'twitter',
          operation: BackendEndpoints.twitterPostGet,
          payload: {'postId': widget.postId},
        ),
        EngineHelper.sendQuery(
          engine: engine,
          module: 'twitter',
          operation: BackendEndpoints.twitterPostGetReplies,
          payload: {'postId': widget.postId},
        ),
        EngineHelper.sendQuery(
          engine: engine,
          module: 'twitter',
          operation: BackendEndpoints.twitterPostGetTagRepairs,
          payload: {'postId': widget.postId},
        ),
      ]);

      if (!mounted) return;
      final postPayload = results[0] as Map<String, dynamic>;
      final repliesPayload = results[1] as Map<String, dynamic>;
      final repairsPayload = results[2] as Map<String, dynamic>;

      setState(() {
        _rootPost = PostSerializer.fromJson(postPayload);
        if (repliesPayload['items'] != null) {
          _replies = PostSerializer.fromJsonList(repliesPayload['items'] as List);
        }
        if (repairsPayload['items'] != null) {
          _tagRepairs = repairsPayload['items'] as List<dynamic>;
        }
        _loading = false;
      });
    } catch (e) {
      if (mounted) {
        setState(() {
          _error = e;
          _loading = false;
        });
      }
    }
  }

  Post? _findById(String id) {
    if (id == _rootPost?.id) return _rootPost;
    for (final reply in _replies) {
      if (reply.id == id) return reply;
    }
    return null;
  }

  void _setReplyTarget(Post target) {
    setState(() {
      _replyTargetId = target.id;
      _replyTargetLabel = target.id == widget.postId ? null : (target.author.nickname ?? 'anon');
    });
    FocusScope.of(context).requestFocus(_replyFocusNode);
  }

  void _clearReplyTarget() {
    setState(() {
      _replyTargetId = widget.postId;
      _replyTargetLabel = null;
    });
  }

  Map<String, List<Post>> _childrenOf(List<Post> replies) {
    final map = <String, List<Post>>{};
    for (final r in replies) {
      map.putIfAbsent(r.parentId ?? '', () => []).add(r);
    }
    return map;
  }

  List<Widget> _buildReplyTree(String parentId, Map<String, List<Post>> childrenOf, int depth) {
    final children = childrenOf[parentId] ?? const [];
    return [
      for (final reply in children) ...[
        Padding(
          padding: EdgeInsets.only(
            left: (depth * _indentPerLevel).clamp(0, _maxVisualIndentLevels * _indentPerLevel),
          ),
          child: TwitterPostCard(
            post: reply.copyWith(replyCount: childrenOf[reply.id]?.length ?? 0),
            onOpen: () {},
            onStartThread: () => _setReplyTarget(reply),
          ),
        ),
        ..._buildReplyTree(reply.id, childrenOf, depth + 1),
      ],
    ];
  }

  Future<void> _sendReply() async {
    if (_replyController.text.trim().isEmpty) return;

    setState(() => _submitting = true);
    try {
      final controller = ref.read(twitterFeedProvider.notifier);
      await controller.sendAction(
        postId: _replyTargetId,
        operation: BackendEndpoints.twitterPostReply,
        content: _replyController.text,
        intentX: _showIntent ? _intentX : null,
        intentY: _showIntent ? _intentY : null,
      );
      // Replying with the compass set is also an evaluation of the post being
      // replied to, not just tone-tagging the reply — same signal the rating
      // panel sends elsewhere, so the algorithm hears it either way.
      if (_showIntent) {
        final Post? target = _findById(_replyTargetId);
        if (target != null && target.author.pubkey.isNotEmpty) {
          await TrustService.evaluateTrust(
            engine: ref.read(engineProvider),
            subjectPub: target.author.pubkey,
            tags: target.tags.isNotEmpty ? target.tags : ['general'],
            weight: (_intentY + 1) / 2,
            agreement: _intentX,
          );
        }
      }
      if (mounted) {
        _replyController.clear();
        setState(() {
          _showIntent = false;
          _intentX = 0.0;
          _intentY = 0.0;
        });
        _clearReplyTarget();
        FocusScope.of(context).unfocus();
        final messenger = ScaffoldMessenger.of(context);
        await _fetchPostAndReplies();
        if (mounted) {
          messenger.showSnackBar(
            const SnackBar(content: Text('Reply sent')),
          );
        }
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Failed: $e')),
        );
      }
    } finally {
      if (mounted) {
        setState(() => _submitting = false);
      }
    }
  }

  @override
  void dispose() {
    _replyController.dispose();
    _replyFocusNode.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final Map<String, List<Post>> childrenOf = _childrenOf(_replies);

    return Scaffold(
      appBar: AppBar(title: const Text('Thread')),
      resizeToAvoidBottomInset: true,
      body: Column(
        children: <Widget>[
          if (_error != null)
            Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                children: <Widget>[
                  const Icon(Icons.error_outline,
                      size: 40, color: HyfaeColors.red),
                  const SizedBox(height: 8),
                  Text('$_error',
                      textAlign: TextAlign.center,
                      style: const TextStyle(
                          color: HyfaeColors.textDim, fontSize: 13)),
                  const SizedBox(height: 12),
                  TextButton.icon(
                    onPressed: _fetchPostAndReplies,
                    icon: const Icon(Icons.refresh,
                        size: 18, color: HyfaeColors.accent),
                    label: const Text('Retry',
                        style: TextStyle(color: HyfaeColors.accent)),
                  ),
                ],
              ),
            )
          else if (_loading && _rootPost == null)
            const Padding(
              padding: EdgeInsets.all(24),
              child: Center(child: CircularProgressIndicator(color: HyfaeColors.accent)),
            )
          else if (_rootPost != null) ...[
            TwitterPostCard(
              post: _rootPost!.copyWith(replyCount: childrenOf[widget.postId]?.length ?? 0),
              onOpen: () {},
              onStartThread: () => _setReplyTarget(_rootPost!),
            ),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  if (_tagRepairs.isNotEmpty) ...[
                    const SizedBox(height: 4),
                    const Text(
                      'Tag Repair Suggestions',
                      style: TextStyle(
                        color: HyfaeColors.textMuted,
                        fontSize: 11,
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                    const SizedBox(height: 4),
                    ..._tagRepairs.map((repair) {
                      final r = repair as Map<String, dynamic>;
                      final suggestedTags = (r['suggestedTags'] as List?)
                              ?.map((t) => t.toString())
                              .toList() ??
                          [];
                      final reason = r['reason']?.toString() ?? '';
                      final author = r['authorNickname']?.toString() ??
                          (r['authorPub']?.toString().substring(0, 8) ?? 'anon');
                      return Container(
                        margin: const EdgeInsets.only(bottom: 4),
                        padding: const EdgeInsets.all(8),
                        decoration: BoxDecoration(
                          color: HyfaeColors.card,
                          borderRadius: BorderRadius.circular(6),
                          border: Border.all(color: HyfaeColors.border, width: 0.5),
                        ),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Row(
                              children: [
                                const Icon(Icons.label_outline, size: 12, color: HyfaeColors.accent),
                                const SizedBox(width: 4),
                                Text(author, style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10)),
                                const Text(' suggests: ', style: TextStyle(color: HyfaeColors.textMuted, fontSize: 10)),
                              ],
                            ),
                            const SizedBox(height: 4),
                            Wrap(
                              spacing: 4,
                              runSpacing: 2,
                              children: suggestedTags.map((t) => TagChip(tag: t)).toList(),
                            ),
                            if (reason.isNotEmpty) ...[
                              const SizedBox(height: 4),
                              Text(reason, style: const TextStyle(color: HyfaeColors.textDim, fontSize: 11)),
                            ],
                          ],
                        ),
                      );
                    }),
                  ],
                  const SizedBox(height: 4),
                  GestureDetector(
                    onTap: () => TagRepairSheet.show(
                      context,
                      postId: widget.postId,
                      currentTags: _rootPost!.tags,
                    ),
                    child: const Text(
                      'Suggest tag repair',
                      style: TextStyle(color: HyfaeColors.accent, fontSize: 11),
                    ),
                  ),
                  const SizedBox(height: 4),
                ],
              ),
            ),
            const Divider(height: 1),
          ],
          Expanded(
            child: _loading
                ? const Center(child: CircularProgressIndicator(color: HyfaeColors.accent))
                : _replies.isEmpty
                    ? const Center(
                        child: Text(
                          'No replies yet. Be the first!',
                          style: TextStyle(color: HyfaeColors.textDim),
                        ),
                      )
                    : ListView(
                        padding: const EdgeInsets.symmetric(vertical: 4),
                        children: _buildReplyTree(widget.postId, childrenOf, 1),
                      ),
          ),

          // Intent compass (collapsible, above reply bar)
          if (_showIntent) ...[
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
              decoration: const BoxDecoration(
                border: Border(
                  top: BorderSide(color: HyfaeColors.border, width: 0.5),
                ),
              ),
              child: Column(
                children: [
                  Row(
                    mainAxisAlignment: MainAxisAlignment.spaceBetween,
                    children: [
                      const Text(
                        'Rate this post',
                        style: TextStyle(fontSize: 10, color: HyfaeColors.textMuted),
                      ),
                      GestureDetector(
                        onTap: () => setState(() => _showIntent = false),
                        child: const Icon(Icons.close, size: 16, color: HyfaeColors.textMuted),
                      ),
                    ],
                  ),
                  const SizedBox(height: 4),
                  CompassGrid(
                    x: _intentX,
                    y: _intentY,
                    size: 160,
                    onPositionChanged: (x, y) => setState(() {
                      _intentX = x;
                      _intentY = y;
                    }),
                  ),
                ],
              ),
            ),
          ],

          // "Replying to @x" indicator, only when targeting a nested reply
          if (_replyTargetLabel != null)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 4),
              child: Row(
                children: <Widget>[
                  Expanded(
                    child: Text(
                      'Replying to @$_replyTargetLabel',
                      style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 11),
                    ),
                  ),
                  GestureDetector(
                    onTap: _clearReplyTarget,
                    child: const Icon(Icons.close, size: 14, color: HyfaeColors.textMuted),
                  ),
                ],
              ),
            ),

          // Reply bar
          Padding(
            padding: const EdgeInsets.all(12.0),
            child: Row(
              children: <Widget>[
                CompassToggleButton(
                  active: _showIntent,
                  iconOnly: true,
                  iconSize: 20,
                  onTap: () => setState(() => _showIntent = !_showIntent),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: TextField(
                    controller: _replyController,
                    focusNode: _replyFocusNode,
                    decoration: const InputDecoration(
                      hintText: 'Post your reply',
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                FilledButton(
                  onPressed: _submitting ? null : _sendReply,
                  child: _submitting
                      ? const SizedBox(width: 14, height: 14, child: CircularProgressIndicator(strokeWidth: 2, color: HyfaeColors.accent))
                      : const Text('Reply'),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
