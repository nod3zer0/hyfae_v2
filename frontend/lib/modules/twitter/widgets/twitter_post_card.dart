import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../shared/models/context_note.dart';
import '../../../shared/models/post.dart';
import '../../../shared/models/profile.dart';
import '../../../shared/models/wot_rating.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/widgets/add_context_sheet.dart';
import '../../../shared/widgets/aggregated_context_box.dart';
import '../../../shared/widgets/avatar_widget.dart';
import '../../../shared/widgets/trust_compass_sheet.dart';
import '../../../shared/widgets/wot_rating_hold_wrapper.dart';
import '../../../shared/widgets/wot_score_badge.dart';
import '../../../shared/widgets/accuracy_slider.dart';
import '../../profile/profile_screen.dart';
import '../../../src/core/contracts/backend_contracts.dart';
import '../../../shared/engine_provider.dart';

class TwitterPostCard extends ConsumerStatefulWidget {
  const TwitterPostCard({
    super.key,
    required this.post,
    required this.onAction,
    this.onOpen,
    this.aggregatedContext,
    this.onTapAuthor,
  });

  final Post post;
  final Future<void> Function(WotAction action, {WotRatingValue? rating}) onAction;
  final VoidCallback? onOpen;
  final void Function(Profile author)? onTapAuthor;

  /// Optional community context from the WoT network.
  /// Backend hook: pass the result of `GET /wot/context/:postId` here.
  final AggregatedContext? aggregatedContext;

  @override
  ConsumerState<TwitterPostCard> createState() => _TwitterPostCardState();
}

class _TwitterPostCardState extends ConsumerState<TwitterPostCard> {
  bool _isRating = false;
  double _currentRating = 3.0;

  void _sendTrustEvaluation({
    required String authorPub,
    required double x,
    required double y,
    String? note,
  }) async {
    // Convert Y axis (constructive/destructive) to trust weight 0-1
    final double trustWeight = (y + 1.0) / 2.0;

    // Use all tags from the post, or 'general' if none
    final List<String> tagsToEvaluate = widget.post.tags.isNotEmpty
        ? widget.post.tags
        : ['general'];

    try {
      // Send evaluation for EACH tag in the post
      for (final tag in tagsToEvaluate) {
        await ref.read(engineProvider).send(EngineRequest(
          requestId: DateTime.now().millisecondsSinceEpoch,
          module: 'network',
          operation: 'trust.evaluate',
          type: EngineOperationType.command,
          payload: {
            'subjectPub': authorPub,
            'tag': tag,
            'weight': trustWeight,
            'source': 'compass',
            if (note != null && note.isNotEmpty) 'note': note,
          },
        ));
      }

      if (mounted) {
        final String tagsList = tagsToEvaluate.map((t) => '#$t').join(' ');
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text('Trust evaluation sent for $tagsList'),
            duration: const Duration(seconds: 1),
          ),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text('Failed to send evaluation: $e'),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final String initials = (widget.post.author.nickname ?? 'AN').length >= 2
        ? (widget.post.author.nickname ?? 'AN').substring(0, 2).toUpperCase()
        : (widget.post.author.nickname ?? 'AN').toUpperCase();

    // Demo: synthesise a sample AggregatedContext for every 3rd post so the
    // widget is visible without a live backend.
    // Backend hook: remove this and instead pass real data from your provider.
    final AggregatedContext? effectiveContext =
        widget.aggregatedContext ??
        (widget.post.id.hashCode % 3 == 0
            ? AggregatedContext(
                dominantLabel: 'Destructive',
                count: 4,
                notes: const [
                  ContextNote(
                    authorId: 'demo_auditor',
                    authorName: 'network_auditor',
                    text: 'This claim is missing crucial context about the background of the event.',
                    trustScore: 0.85,
                  ),
                  ContextNote(
                    authorId: 'demo_user2',
                    authorName: 'fact_checker',
                    text: 'The original source contradicts this headline.',
                    trustScore: 0.72,
                  ),
                  ContextNote(
                    authorId: 'demo_user3',
                    authorName: 'skeptic42',
                    text: 'See linked correction below.',
                    trustScore: 0.5,
                  ),
                ],
              )
            : null);

    return InkWell(
      onTap: () {
        if (_isRating) {
          setState(() => _isRating = false);
        } else {
          widget.onOpen?.call();
        }
      },
      onLongPress: () {
        setState(() {
          _isRating = true;
          _currentRating = widget.post.wotScore?.clamp(1.0, 5.0) ?? 3.0;
        });
      },
      child: Container(
        margin: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
        padding: const EdgeInsets.all(10),
        decoration: BoxDecoration(
          color: HyfaeColors.card,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(
            color: _isRating ? HyfaeColors.accent : HyfaeColors.border, 
            width: _isRating ? 1.0 : 0.5
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            // Header: avatar, name+time, WoT badge
            Row(
              children: <Widget>[
                InkWell(
                  onTap: () {
                    if (widget.onTapAuthor != null) {
                      widget.onTapAuthor!(widget.post.author);
                    }
                  },
                  child: AvatarWidget(
                    url: widget.post.author.avatarUrl,
                    radius: 14,
                    initials: initials,
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: InkWell(
                    onTap: () {
                      if (widget.onTapAuthor != null) {
                        widget.onTapAuthor!(widget.post.author);
                      } else {
                        _showAuthorTrustSheet();
                      }
                    },
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        Text(
                          widget.post.author.nickname ?? 'anon',
                          style: const TextStyle(
                            color: HyfaeColors.text,
                            fontSize: 12,
                            fontWeight: FontWeight.w500,
                            height: 1.2,
                          ),
                        ),
                        Text(
                          _timeAgo(widget.post.timestamp),
                          style: const TextStyle(
                            color: HyfaeColors.textMuted,
                            fontSize: 10,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
                if (widget.post.wotScore != null && !_isRating)
                  WotScoreBadge(score: widget.post.wotScore!),
              ],
            ),
            const SizedBox(height: 7),

            // Post text
            Text(
              widget.post.content,
              style: const TextStyle(
                color: HyfaeColors.text,
                fontSize: 12,
                height: 1.5,
              ),
            ),

            // Optional image
            if (widget.post.imageUrl != null) ...<Widget>[
              const SizedBox(height: 8),
              ClipRRect(
                borderRadius: BorderRadius.circular(8),
                child: Image.network(
                  widget.post.imageUrl!,
                  fit: BoxFit.cover,
                  errorBuilder: (_, __, ___) => const SizedBox.shrink(),
                ),
              ),
            ],

            // Boosted label
            if (widget.post.isBoostedByNetwork) ...<Widget>[
              const SizedBox(height: 6),
              const Text(
                '↑ ranked by your network',
                style: TextStyle(color: HyfaeColors.accent, fontSize: 10),
              ),
            ],

            // Tags
            if (widget.post.tags.isNotEmpty) ...<Widget>[
              const SizedBox(height: 6),
              Wrap(
                spacing: 4,
                runSpacing: 4,
                children: widget.post.tags.map((tag) {
                  return Container(
                    padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                    decoration: BoxDecoration(
                      color: HyfaeColors.spore,
                      borderRadius: BorderRadius.circular(4),
                      border: Border.all(color: HyfaeColors.border, width: 0.5),
                    ),
                    child: Text(
                      '#$tag',
                      style: const TextStyle(
                        color: HyfaeColors.accent,
                        fontSize: 9,
                        fontFamily: 'monospace',
                      ),
                    ),
                  );
                }).toList(),
              ),
            ],

            // Inline Accuracy Slider
            if (_isRating) ...<Widget>[
              const SizedBox(height: 12),
              AccuracySlider(
                initialValue: _currentRating,
                onChanged: (val) {
                  setState(() => _currentRating = val);
                },
                onSubmit: () {
                  setState(() => _isRating = false);
                  // In a real app we'd map this precise slider value back to the WotRatingValue enum
                  // or expand WotRatingValue to handle doubles. For now, we simulate success.
                  ScaffoldMessenger.of(context).showSnackBar(
                    SnackBar(content: Text('Rated post ${_currentRating.toStringAsFixed(1)} stars.')),
                  );
                },
              ),
            ],

            // Aggregated WoT context from the user's network.
            if (!_isRating && effectiveContext != null)
              AggregatedContextBox(
                aggregatedContext: effectiveContext,
                onHelpful: () {
                  // TODO: POST /wot/context/<topNote.authorId>/helpful
                },
              ),

            // Actions row
            const SizedBox(height: 4),
            Container(
              padding: const EdgeInsets.only(top: 4),
              decoration: const BoxDecoration(
                border: Border(
                  top: BorderSide(color: HyfaeColors.border, width: 0.5),
                ),
              ),
              child: Row(
                children: <Widget>[
                  WotRatingHoldWrapper(
                    onRatingSelected: (result) {
                      // Send Trust Compass result to backend
                      _sendTrustEvaluation(
                        authorPub: widget.post.author.pubkey,
                        x: result.x,
                        y: result.y,
                        note: result.contextNote,
                      );
                      widget.onAction(WotAction.like);
                    },
                    child: _ActionButton(
                      icon: Icons.verified_outlined,
                      label: '${widget.post.likeCount}',
                      onTap: () async {
                        final result = await TrustCompassSheet.show(
                          context,
                          targetId: widget.post.id,
                          targetNickname: widget.post.author.nickname ?? 'anon',
                          showContextField: false,
                        );
                        if (result != null && context.mounted) {
                          // Send Trust Compass result to backend
                          _sendTrustEvaluation(
                            authorPub: widget.post.author.pubkey,
                            x: result.x,
                            y: result.y,
                            note: result.contextNote,
                          );
                          await widget.onAction(WotAction.like);
                        }
                      },
                    ),
                  ),
                  const SizedBox(width: 12),
                  _ActionButton(
                    icon: Icons.chat_bubble_outline,
                    label: '${widget.post.replyCount}',
                    onTap: () => widget.onOpen?.call(),
                  ),
                  const SizedBox(width: 12),
                  WotRatingHoldWrapper(
                    onRatingSelected: (result) {
                      _sendTrustEvaluation(
                        authorPub: widget.post.author.pubkey,
                        x: result.x,
                        y: result.y,
                        note: result.contextNote,
                      );
                      widget.onAction(WotAction.repost);
                    },
                    child: _ActionButton(
                      icon: Icons.repeat,
                      label: '${widget.post.repostCount}',
                      onTap: () async {
                        final result = await TrustCompassSheet.show(
                          context,
                          targetId: widget.post.id,
                          targetNickname: widget.post.author.nickname ?? 'anon',
                          showContextField: true,
                        );
                        if (result != null && context.mounted) {
                          _sendTrustEvaluation(
                            authorPub: widget.post.author.pubkey,
                            x: result.x,
                            y: result.y,
                            note: result.contextNote,
                          );
                          await widget.onAction(WotAction.repost);
                        }
                      },
                    ),
                  ),
                  const SizedBox(width: 12),
                  _ActionButton(
                    icon: Icons.add_comment_outlined,
                    label: 'Add Context',
                    onTap: () => AddContextSheet.show(
                      context,
                      targetId: widget.post.id,
                      targetNickname: widget.post.author.nickname ?? 'anon',
                      targetContent: widget.post.content,
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  String _timeAgo(DateTime timestamp) {
    final Duration difference = DateTime.now().difference(timestamp);
    if (difference.inMinutes < 1) {
      return 'now';
    }
    if (difference.inHours < 1) {
      return '${difference.inMinutes} min ago';
    }
    if (difference.inDays < 1) {
      return '${difference.inHours} hr ago';
    }
    return '${difference.inDays}d ago';
  }

  void _showAuthorTrustSheet() {
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      builder: (context) => Consumer(
        builder: (context, ref, _) => _AuthorTrustSheet(
          author: widget.post.author,
          postContent: widget.post.content,
        ),
      ),
    );
  }
}

class _ActionButton extends StatelessWidget {
  const _ActionButton({
    required this.icon,
    required this.label,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: onTap,
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Icon(icon, size: 12, color: HyfaeColors.textDim),
          const SizedBox(width: 4),
          Text(
            label,
            style: const TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 10,
            ),
          ),
        ],
      ),
    );
  }
}

/// Bottom sheet showing trust information about an author.
class _AuthorTrustSheet extends ConsumerWidget {
  const _AuthorTrustSheet({
    required this.author,
    required this.postContent,
  });

  final Profile author;
  final String postContent;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            // Header
            Row(
              children: [
                CircleAvatar(
                  radius: 24,
                  backgroundColor: HyfaeColors.accentGlow,
                  child: Text(
                    (author.nickname ?? 'A').substring(0, 1).toUpperCase(),
                    style: const TextStyle(color: HyfaeColors.accent),
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        author.nickname ?? 'Anonymous',
                        style: const TextStyle(
                          fontSize: 16,
                          fontWeight: FontWeight.bold,
                          color: HyfaeColors.text,
                        ),
                      ),
                      Text(
                        author.pubkey.length > 20
                            ? '${author.pubkey.substring(0, 10)}...${author.pubkey.substring(author.pubkey.length - 8)}'
                            : author.pubkey,
                        style: const TextStyle(
                          fontSize: 10,
                          color: HyfaeColors.textMuted,
                          fontFamily: 'monospace',
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 16),

            // Overall WoT Score
            const Text(
              'Overall Trust Score',
              style: TextStyle(
                fontSize: 12,
                fontWeight: FontWeight.w600,
                color: HyfaeColors.textDim,
              ),
            ),
            const SizedBox(height: 8),
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: HyfaeColors.spore,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: HyfaeColors.border, width: 0.5),
              ),
              child: Row(
                children: [
                  const Icon(Icons.star, color: HyfaeColors.accent, size: 24),
                  const SizedBox(width: 8),
                  Text(
                    author.wotScore != null
                        ? '${author.wotScore!.toStringAsFixed(1)} / 5.0'
                        : 'No trust data yet',
                    style: const TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.bold,
                      color: HyfaeColors.text,
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(height: 16),

            // Trust by Topic (placeholder for future implementation)
            const Text(
              'Trust by Topic',
              style: TextStyle(
                fontSize: 12,
                fontWeight: FontWeight.w600,
                color: HyfaeColors.textDim,
              ),
            ),
            const SizedBox(height: 8),
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: HyfaeColors.card,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: HyfaeColors.border, width: 0.5),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  _TopicTrustRow(
                    topic: 'tech',
                    score: 4.2,
                    authorPubkey: author.pubkey,
                    postContent: postContent,
                  ),
                  const SizedBox(height: 8),
                  _TopicTrustRow(
                    topic: 'science',
                    score: 3.8,
                    authorPubkey: author.pubkey,
                    postContent: postContent,
                  ),
                  const SizedBox(height: 8),
                  _TopicTrustRow(
                    topic: 'politics',
                    score: 2.1,
                    authorPubkey: author.pubkey,
                    postContent: postContent,
                  ),
                ],
              ),
            ),
            const SizedBox(height: 8),

            const Text(
              'Tap a topic to adjust your trust in this author on that topic.',
              style: TextStyle(
                fontSize: 10,
                color: HyfaeColors.textMuted,
                fontStyle: FontStyle.italic,
              ),
            ),
            const SizedBox(height: 16),

            // Action buttons
            Row(
              children: [
                Expanded(
                  child: OutlinedButton.icon(
                    onPressed: () async {
                      Navigator.pop(context);

                      // Extract primary tag from post content
                      final RegExp tagRegex = RegExp(r'#(\w+)');
                      final match = tagRegex.firstMatch(postContent);
                      final String tag = match != null ? match.group(1)!.toLowerCase() : 'general';

                      final result = await TrustCompassSheet.show(
                        context,
                        targetId: author.pubkey,
                        targetNickname: author.nickname ?? 'anon',
                        showContextField: true,
                      );

                      if (result != null && context.mounted) {
                        final double trustWeight = (result.y + 1.0) / 2.0;

                        try {
                          await ref.read(engineProvider).send(EngineRequest(
                            requestId: DateTime.now().millisecondsSinceEpoch,
                            module: 'network',
                            operation: 'trust.evaluate',
                            type: EngineOperationType.command,
                            payload: {
                              'subjectPub': author.pubkey,
                              'tag': tag,
                              'weight': trustWeight,
                              'source': 'compass',
                              if (result.contextNote != null && result.contextNote!.isNotEmpty)
                                'note': result.contextNote,
                            },
                          ));

                          if (context.mounted) {
                            ScaffoldMessenger.of(context).showSnackBar(
                              SnackBar(
                                content: Text('Trust updated for #${tag == 'general' ? 'general' : tag}'),
                                duration: const Duration(seconds: 1),
                              ),
                            );
                          }
                        } catch (e) {
                          if (context.mounted) {
                            ScaffoldMessenger.of(context).showSnackBar(
                              SnackBar(
                                content: Text('Failed: $e'),
                                backgroundColor: HyfaeColors.red,
                              ),
                            );
                          }
                        }
                      }
                    },
                    icon: const Icon(Icons.compass_calibration, size: 18),
                    label: const Text('Rate'),
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: FilledButton.icon(
                    onPressed: () {
                      Navigator.pop(context);
                      Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => ProfileScreen(authorPubkey: author.pubkey),
                        ),
                      );
                    },
                    icon: const Icon(Icons.person_outline, size: 18),
                    label: const Text('View Profile'),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _TopicTrustRow extends ConsumerWidget {
  const _TopicTrustRow({
    required this.topic,
    required this.score,
    required this.authorPubkey,
    required this.postContent,
  });

  final String topic;
  final double score;
  final String authorPubkey;
  final String postContent;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return InkWell(
      onTap: () async {
        final result = await TrustCompassSheet.show(
          context,
          targetId: authorPubkey,
          targetNickname: '#$topic',
          showContextField: true,
        );

        if (result != null && context.mounted) {
          final double trustWeight = (result.y + 1.0) / 2.0;

          try {
            await ref.read(engineProvider).send(EngineRequest(
              requestId: DateTime.now().millisecondsSinceEpoch,
              module: 'network',
              operation: 'trust.evaluate',
              type: EngineOperationType.command,
              payload: {
                'subjectPub': authorPubkey,
                'tag': topic,
                'weight': trustWeight,
                'source': 'compass',
                if (result.contextNote != null && result.contextNote!.isNotEmpty)
                  'note': result.contextNote,
              },
            ));

            if (context.mounted) {
              ScaffoldMessenger.of(context).showSnackBar(
                SnackBar(
                  content: Text('Trust updated for #$topic'),
                  duration: const Duration(seconds: 1),
                ),
              );
            }
          } catch (e) {
            if (context.mounted) {
              ScaffoldMessenger.of(context).showSnackBar(
                SnackBar(
                  content: Text('Failed: $e'),
                  backgroundColor: HyfaeColors.red,
                ),
              );
            }
          }
        }
      },
      child: Container(
        padding: const EdgeInsets.symmetric(vertical: 4),
        decoration: BoxDecoration(
          border: Border(
            bottom: BorderSide(color: HyfaeColors.border, width: 0.5),
          ),
        ),
        child: Row(
          mainAxisAlignment: MainAxisAlignment.spaceBetween,
          children: [
            Text(
              '#$topic',
              style: const TextStyle(
                fontSize: 12,
                color: HyfaeColors.text,
              ),
            ),
            Row(
              children: [
                Text(
                  score.toStringAsFixed(1),
                  style: const TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w600,
                    color: HyfaeColors.accent,
                  ),
                ),
                const SizedBox(width: 4),
                const Icon(Icons.star, color: HyfaeColors.accent, size: 16),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
