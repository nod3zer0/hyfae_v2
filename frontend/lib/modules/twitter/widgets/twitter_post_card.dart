import 'package:flutter/material.dart';

import '../../../shared/models/context_note.dart';
import '../../../shared/models/post.dart';
import '../../../shared/models/wot_rating.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/widgets/add_context_sheet.dart';
import '../../../shared/widgets/aggregated_context_box.dart';
import '../../../shared/widgets/avatar_widget.dart';
import '../../../shared/widgets/trust_compass_sheet.dart';
import '../../../shared/widgets/wot_rating_hold_wrapper.dart';
import '../../../shared/widgets/wot_score_badge.dart';
import '../../../shared/widgets/accuracy_slider.dart';

class TwitterPostCard extends StatefulWidget {
  const TwitterPostCard({
    super.key,
    required this.post,
    required this.onAction,
    this.onOpen,
    this.aggregatedContext,
  });

  final Post post;
  final Future<void> Function(WotAction action, {WotRatingValue? rating}) onAction;
  final VoidCallback? onOpen;

  /// Optional community context from the WoT network.
  /// Backend hook: pass the result of `GET /wot/context/:postId` here.
  final AggregatedContext? aggregatedContext;

  @override
  State<TwitterPostCard> createState() => _TwitterPostCardState();
}

class _TwitterPostCardState extends State<TwitterPostCard> {
  bool _isRating = false;
  double _currentRating = 3.0;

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

    return GestureDetector(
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
                AvatarWidget(
                  url: widget.post.author.avatarUrl,
                  radius: 14,
                  initials: initials,
                ),
                const SizedBox(width: 8),
                Expanded(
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
                      // TODO: wire TrustCompassResult to backend POST /wot/evaluate
                      widget.onAction(WotAction.like);
                    },
                    child: _ActionButton(
                      icon: Icons.verified_outlined,
                      label: '${widget.post.likeCount}',
                      onTap: () async {
                        // Task 2: open the Trust Compass before liking, no context field.
                        // ignore: unused_local_variable
                        final result = await TrustCompassSheet.show(
                          context,
                          targetId: widget.post.id,
                          targetNickname:
                              widget.post.author.nickname ?? 'anon',
                          showContextField: false,
                        );
                        // TODO: wire result to your backend:
                        //   if (result != null) { ... }
                        if (context.mounted) {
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
                      // TODO: wire TrustCompassResult to backend POST /wot/evaluate
                      widget.onAction(WotAction.repost);
                    },
                    child: _ActionButton(
                      icon: Icons.repeat,
                      label: '${widget.post.repostCount}',
                      onTap: () async {
                        // Task 2: open the Trust Compass before reposting.
                        // ignore: unused_local_variable
                        final result = await TrustCompassSheet.show(
                          context,
                          targetId: widget.post.id,
                          targetNickname:
                              widget.post.author.nickname ?? 'anon',
                        );
                        // TODO: wire result to your backend:
                        //   if (result != null) { ... }
                        if (context.mounted) {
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
