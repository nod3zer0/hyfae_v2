import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/trust_compass_result.dart';
import '../../shared/widgets/wot_rating_hold_wrapper.dart';
import '../../shared/widgets/trust_compass_sheet.dart';
import 'twitter_feed_provider.dart';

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
  bool _loading = true;
  int? _pendingRequestId;

  void _onEvent(EngineEvent event) {
    if (event.module != 'twitter') return;

    // Accept both requestId and requestId + 1 (replies use +1)
    if (event.requestId == _pendingRequestId || event.requestId == (_pendingRequestId ?? 0) + 1) {
      if (event.operation == BackendEndpoints.twitterPostGet && event.type == 'result') {
        setState(() => _postDetails = event.payload);
      } else if (event.operation == BackendEndpoints.twitterPostGetReplies && event.type == 'result') {
        if (event.payload['items'] != null) {
          setState(() => _replies = event.payload['items'] as List<dynamic>);
        }
        setState(() => _loading = false);
        _pendingRequestId = null;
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

      // Listen for events
      final subscription = engine.events.listen(_onEvent);

      // Fetch post details
      await engine.send(EngineRequest(
        requestId: requestId,
        module: 'twitter',
        operation: BackendEndpoints.twitterPostGet,
        type: EngineOperationType.query,
        payload: {'postId': widget.postId},
      ));

      // Fetch replies (use requestId + 1 to differentiate)
      await engine.send(EngineRequest(
        requestId: requestId + 1,
        module: 'twitter',
        operation: BackendEndpoints.twitterPostGetReplies,
        type: EngineOperationType.query,
        payload: {'postId': widget.postId},
      ));

      // Wait a bit for responses, then timeout
      await Future.delayed(const Duration(seconds: 3));
      subscription.cancel();

      // If still loading after timeout, stop loading anyway
      if (mounted && _loading) {
        setState(() => _loading = false);
      }
    } catch (e) {
      debugPrint('Failed to fetch post/replies: $e');
      setState(() => _loading = false);
    }
  }

  @override
  void dispose() {
    _replyController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final TwitterFeedController controller = ref.read(twitterFeedProvider.notifier);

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
          Padding(
            padding: const EdgeInsets.all(12.0),
            child: Row(
              children: <Widget>[
                Expanded(
                  child: TextField(
                    controller: _replyController,
                    decoration: const InputDecoration(
                      hintText: 'Post your reply',
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                Consumer(
                  builder: (context, ref, _) => WotRatingHoldWrapper(
                    onRatingSelected: (result) async {
                      if (_replyController.text.trim().isEmpty) return;
                      setState(() => _submitting = true);
                      try {
                        // Extract tags from the post being replied to
                        final List<String> tags = (_postDetails?['tags'] as List?)
                            ?.whereType<String>()
                            .toList() ?? ['general'];

                        // Send trust evaluation for all tags in the post
                        for (final tag in tags) {
                          await ref.read(engineProvider).send(EngineRequest(
                            requestId: DateTime.now().millisecondsSinceEpoch,
                            module: 'network',
                            operation: 'trust.evaluate',
                            type: EngineOperationType.command,
                            payload: {
                              'subjectPub': _postDetails?['author']?['pubkey']?.toString() ?? widget.postId,
                              'tag': tag,
                              'weight': (result.y + 1.0) / 2.0,
                              'source': 'compass',
                              if (result.contextNote != null && result.contextNote!.isNotEmpty)
                                'note': result.contextNote,
                            },
                          ));
                        }

                        await controller.sendAction(
                          postId: widget.postId,
                          operation: BackendEndpoints.twitterPostReply,
                          content: _replyController.text,
                        );
                        if (context.mounted) {
                          _replyController.clear();
                          FocusScope.of(context).unfocus();
                          await _fetchPostAndReplies(); // Refresh replies
                          ScaffoldMessenger.of(context).showSnackBar(
                            const SnackBar(content: Text('Reply sent')),
                          );
                        }
                      } catch (e) {
                        if (context.mounted) {
                          ScaffoldMessenger.of(context).showSnackBar(
                            SnackBar(content: Text('Failed: $e')),
                          );
                        }
                      } finally {
                        if (context.mounted) {
                          setState(() => _submitting = false);
                        }
                      }
                    },
                    child: FilledButton(
                      onPressed: _submitting
                          ? null
                          : () async {
                              if (_replyController.text.trim().isEmpty) return;

                              final TrustCompassResult? result =
                                  await TrustCompassSheet.show(
                                    context,
                                    targetId: widget.postId,
                                    targetNickname: 'Thread',
                                    showContextField: true,
                                  );

                              if (!context.mounted || result == null) {
                                return;
                              }

                              setState(() => _submitting = true);

                              try {
                                // Extract tags from the post being replied to
                                final List<String> tags = (_postDetails?['tags'] as List?)
                                    ?.whereType<String>()
                                    .toList() ?? ['general'];

                                // Send trust evaluation for all tags in the post
                                for (final tag in tags) {
                                  await ref.read(engineProvider).send(EngineRequest(
                                    requestId: DateTime.now().millisecondsSinceEpoch,
                                    module: 'network',
                                    operation: 'trust.evaluate',
                                    type: EngineOperationType.command,
                                    payload: {
                                      'subjectPub': _postDetails?['author']?['pubkey']?.toString() ?? widget.postId,
                                      'tag': tag,
                                      'weight': (result.y + 1.0) / 2.0,
                                      'source': 'compass',
                                      if (result.contextNote != null && result.contextNote!.isNotEmpty)
                                        'note': result.contextNote,
                                    },
                                  ));
                                }

                                await controller.sendAction(
                                  postId: widget.postId,
                                  operation: BackendEndpoints.twitterPostReply,
                                  content: _replyController.text,
                                );
                                if (context.mounted) {
                                  _replyController.clear();
                                  FocusScope.of(context).unfocus();
                                  await _fetchPostAndReplies(); // Refresh replies
                                  ScaffoldMessenger.of(context).showSnackBar(
                                    const SnackBar(content: Text('Reply sent')),
                                  );
                                }
                              } catch (e) {
                                if (context.mounted) {
                                  ScaffoldMessenger.of(context).showSnackBar(
                                    SnackBar(content: Text('Failed: $e')),
                                  );
                                }
                              } finally {
                                if (context.mounted) {
                                  setState(() => _submitting = false);
                                }
                              }
                            },
                      child: _submitting
                          ? const SizedBox(width: 14, height: 14, child: CircularProgressIndicator(strokeWidth: 2, color: HyfaeColors.accent))
                          : const Text('Reply'),
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
