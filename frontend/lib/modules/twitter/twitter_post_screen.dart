import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/compass_grid.dart';
import '../../shared/widgets/tag_chip.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/engine_provider.dart';
import 'twitter_feed_provider.dart';
import 'widgets/tag_repair_sheet.dart';

class TwitterPostScreen extends ConsumerStatefulWidget {
  const TwitterPostScreen({super.key, required this.postId});

  final String postId;

  @override
  ConsumerState<TwitterPostScreen> createState() => _TwitterPostScreenState();
}

class _TwitterPostScreenState extends ConsumerState<TwitterPostScreen> {
  final TextEditingController _replyController = TextEditingController();
  bool _submitting = false;
  Map<String, dynamic>? _postDetails;
  List<dynamic> _replies = [];
  List<dynamic> _tagRepairs = [];
  bool _loading = true;
  int? _pendingRequestId;
  bool _showIntent = false;
  double _intentX = 0.0;
  double _intentY = 0.0;

  void _onEvent(EngineEvent event) {
    if (event.module != 'twitter') return;

    final baseId = _pendingRequestId ?? 0;
    if (event.requestId == baseId || event.requestId == baseId + 1 || event.requestId == baseId + 2) {
      if (event.operation == BackendEndpoints.twitterPostGet && event.type == 'result') {
        setState(() => _postDetails = event.payload);
      } else if (event.operation == BackendEndpoints.twitterPostGetReplies && event.type == 'result') {
        if (event.payload['items'] != null) {
          setState(() => _replies = event.payload['items'] as List<dynamic>);
        }
        setState(() => _loading = false);
        _pendingRequestId = null;
      } else if (event.operation == BackendEndpoints.twitterPostGetTagRepairs && event.type == 'result') {
        if (event.payload['items'] != null) {
          setState(() => _tagRepairs = event.payload['items'] as List<dynamic>);
        }
      }
    }
  }

  @override
  void initState() {
    super.initState();
    _fetchPostAndReplies();
  }

  Future<void> _fetchPostAndReplies() async {
    setState(() => _loading = true);
    final requestId = DateTime.now().millisecondsSinceEpoch;
    _pendingRequestId = requestId;

    try {
      final engine = ref.read(engineProvider);

      final subscription = engine.events.listen(_onEvent);

      await engine.send(EngineRequest(
        requestId: requestId,
        module: 'twitter',
        operation: BackendEndpoints.twitterPostGet,
        type: EngineOperationType.query,
        payload: {'postId': widget.postId},
      ));

      await engine.send(EngineRequest(
        requestId: requestId + 1,
        module: 'twitter',
        operation: BackendEndpoints.twitterPostGetReplies,
        type: EngineOperationType.query,
        payload: {'postId': widget.postId},
      ));

      await engine.send(EngineRequest(
        requestId: requestId + 2,
        module: 'twitter',
        operation: BackendEndpoints.twitterPostGetTagRepairs,
        type: EngineOperationType.query,
        payload: {'postId': widget.postId},
      ));

      await Future.delayed(const Duration(seconds: 3));
      subscription.cancel();

      if (mounted && _loading) {
        setState(() => _loading = false);
      }
    } catch (e) {
      debugPrint('Failed to fetch post/replies: $e');
      setState(() => _loading = false);
    }
  }

  Future<void> _sendReply() async {
    if (_replyController.text.trim().isEmpty) return;

    setState(() => _submitting = true);
    try {
      final controller = ref.read(twitterFeedProvider.notifier);
      await controller.sendAction(
        postId: widget.postId,
        operation: BackendEndpoints.twitterPostReply,
        content: _replyController.text,
        intentX: _showIntent ? _intentX : null,
        intentY: _showIntent ? _intentY : null,
      );
      if (mounted) {
        _replyController.clear();
        setState(() {
          _showIntent = false;
          _intentX = 0.0;
          _intentY = 0.0;
        });
        FocusScope.of(context).unfocus();
        await _fetchPostAndReplies();
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Reply sent')),
        );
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
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Thread')),
      resizeToAvoidBottomInset: true,
      body: Column(
        children: <Widget>[
          // Original post
          Container(
            padding: const EdgeInsets.all(12),
            decoration: const BoxDecoration(
              border: Border(
                bottom: BorderSide(color: HyfaeColors.border, width: 0.5),
              ),
            ),
            child: _loading
                ? const Center(child: CircularProgressIndicator(color: HyfaeColors.accent))
                : Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Row(
                        children: [
                          CircleAvatar(
                            radius: 14,
                            backgroundColor: HyfaeColors.accentGlow,
                            child: Text(
                              ((_postDetails?['author']?['nickname']?.toString().isNotEmpty ?? false)
                                  ? _postDetails!['author']['nickname'].toString()[0].toUpperCase()
                                  : 'Y'),
                              style: const TextStyle(fontSize: 12, color: HyfaeColors.accent),
                            ),
                          ),
                          const SizedBox(width: 8),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: <Widget>[
                                Text(
                                  _postDetails?['author']?['nickname']?.toString() ?? 'unknown',
                                  style: const TextStyle(
                                    color: HyfaeColors.text,
                                    fontSize: 13,
                                    fontWeight: FontWeight.w500,
                                  ),
                                ),
                                Text(
                                  (_postDetails?['author']?['pubkey']?.toString() ?? widget.postId).padRight(12, ' ').substring(0, 12),
                                  style: const TextStyle(
                                    color: HyfaeColors.textMuted,
                                    fontSize: 9,
                                    fontFamily: 'monospace',
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 12),
                      Text(
                        _postDetails?['content']?.toString() ?? 'Post content not available',
                        style: const TextStyle(
                          color: HyfaeColors.textDim,
                          fontSize: 13,
                          height: 1.5,
                        ),
                      ),
                      if (_postDetails?['wotScore'] != null) ...[
                        const SizedBox(height: 8),
                        Row(
                          children: [
                            const Icon(Icons.star, size: 12, color: HyfaeColors.accent),
                            const SizedBox(width: 4),
                            Text(
                              '${(_postDetails!['wotScore'] as num).toStringAsFixed(1)} / 5.0 WoT',
                              style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
                            ),
                          ],
                        ),
                      ],
                      // Tags
                      if (_postDetails?['tags'] != null && (_postDetails!['tags'] as List).isNotEmpty) ...[
                        const SizedBox(height: 8),
                        Wrap(
                          spacing: 4,
                          runSpacing: 4,
                          children: (_postDetails!['tags'] as List)
                              .map((t) => TagChip(tag: t.toString()))
                              .toList(),
                        ),
                      ],
                      // Tag repair suggestions
                      if (_tagRepairs.isNotEmpty) ...[
                        const SizedBox(height: 12),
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
                              .toList() ?? [];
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
                                  children: suggestedTags
                                      .map((t) => TagChip(tag: t))
                                      .toList(),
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
                      // Tag repair action
                      const SizedBox(height: 8),
                      GestureDetector(
                        onTap: () => TagRepairSheet.show(
                          context,
                          postId: widget.postId,
                          currentTags: (_postDetails?['tags'] as List?)
                              ?.map((t) => t.toString())
                              .toList() ?? [],
                        ),
                        child: const Text(
                          'Suggest tag repair',
                          style: TextStyle(color: HyfaeColors.accent, fontSize: 11),
                        ),
                      ),
                    ],
                  ),
          ),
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
                    : ListView.builder(
                        padding: const EdgeInsets.symmetric(horizontal: 12),
                        itemCount: _replies.length,
                        itemBuilder: (context, index) {
                          final reply = _replies[index] as Map<String, dynamic>;
                          final author = reply['author'] as Map<String, dynamic>;
                          return Container(
                            margin: const EdgeInsets.only(bottom: 12),
                            padding: const EdgeInsets.all(12),
                            decoration: BoxDecoration(
                              color: HyfaeColors.card,
                              borderRadius: BorderRadius.circular(8),
                              border: Border.all(color: HyfaeColors.border, width: 0.5),
                            ),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: <Widget>[
                                Row(
                                  children: <Widget>[
                                    CircleAvatar(
                                      radius: 14,
                                      backgroundColor: HyfaeColors.accentGlow,
                                      child: Text(
                                        ((author['nickname']?.toString().isNotEmpty ?? false)
                                            ? author['nickname'].toString()[0].toUpperCase()
                                            : 'A'),
                                        style: const TextStyle(fontSize: 12, color: HyfaeColors.accent),
                                      ),
                                    ),
                                    const SizedBox(width: 8),
                                    Expanded(
                                      child: Column(
                                        crossAxisAlignment: CrossAxisAlignment.start,
                                        children: <Widget>[
                                          Text(
                                            author['nickname']?.toString() ??
                                              (author['pubkey']?.toString().isNotEmpty ?? false
                                                  ? author['pubkey'].toString().substring(0, 8)
                                                  : 'anon'),
                                            style: const TextStyle(
                                              color: HyfaeColors.text,
                                              fontSize: 13,
                                              fontWeight: FontWeight.w500,
                                            ),
                                          ),
                                          Text(
                                            reply['timestamp']?.toString() ?? '',
                                            style: const TextStyle(
                                              color: HyfaeColors.textMuted,
                                              fontSize: 10,
                                            ),
                                          ),
                                        ],
                                      ),
                                    ),
                                  ],
                                ),
                                const SizedBox(height: 8),
                                Text(
                                  reply['content']?.toString() ?? '',
                                  style: const TextStyle(
                                    color: HyfaeColors.textDim,
                                    fontSize: 13,
                                    height: 1.4,
                                  ),
                                ),
                              ],
                            ),
                          );
                        },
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
                        'Reply intent',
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

          // Reply bar
          Padding(
            padding: const EdgeInsets.all(12.0),
            child: Row(
              children: <Widget>[
                // Intent toggle button
                GestureDetector(
                  onTap: () => setState(() => _showIntent = !_showIntent),
                  child: Icon(
                    _showIntent ? Icons.compass_calibration : Icons.compass_calibration_outlined,
                    size: 20,
                    color: _showIntent ? HyfaeColors.accent : HyfaeColors.textMuted,
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: TextField(
                    controller: _replyController,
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
