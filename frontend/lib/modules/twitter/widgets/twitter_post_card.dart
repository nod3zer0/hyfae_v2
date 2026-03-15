import 'package:flutter/material.dart';

import '../../../shared/models/post.dart';
import '../../../shared/models/wot_rating.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/widgets/add_context_sheet.dart';
import '../../../shared/widgets/avatar_widget.dart';
import '../../../shared/widgets/wot_rating_hold_wrapper.dart';
import '../../../shared/widgets/wot_score_badge.dart';

class TwitterPostCard extends StatelessWidget {
  const TwitterPostCard({
    super.key,
    required this.post,
    required this.onAction,
    this.onOpen,
  });

  final Post post;
  final Future<void> Function(WotAction action, {WotRatingValue? rating}) onAction;
  final VoidCallback? onOpen;

  @override
  Widget build(BuildContext context) {
    final String initials = (post.author.nickname ?? 'AN').length >= 2
        ? (post.author.nickname ?? 'AN').substring(0, 2).toUpperCase()
        : (post.author.nickname ?? 'AN').toUpperCase();

    return GestureDetector(
      onTap: onOpen,
      child: Container(
        margin: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          // Header: avatar, name+time, WoT badge
          Row(
            children: <Widget>[
              AvatarWidget(
                url: post.author.avatarUrl,
                radius: 14,
                initials: initials,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(
                      post.author.nickname ?? 'anon',
                      style: const TextStyle(
                        color: HyfaeColors.text,
                        fontSize: 12,
                        fontWeight: FontWeight.w500,
                        height: 1.2,
                      ),
                    ),
                    Text(
                      _timeAgo(post.timestamp),
                      style: const TextStyle(
                        color: HyfaeColors.textMuted,
                        fontSize: 10,
                      ),
                    ),
                  ],
                ),
              ),
              if (post.wotScore != null)
                WotScoreBadge(score: post.wotScore!),
            ],
          ),
          const SizedBox(height: 7),

          // Post text
          Text(
            post.content,
            style: const TextStyle(
              color: HyfaeColors.text,
              fontSize: 12,
              height: 1.5,
            ),
          ),

          // Optional image
          if (post.imageUrl != null) ...<Widget>[
            const SizedBox(height: 8),
            ClipRRect(
              borderRadius: BorderRadius.circular(8),
              child: Image.network(
                post.imageUrl!,
                fit: BoxFit.cover,
                errorBuilder: (_, __, ___) => const SizedBox.shrink(),
              ),
            ),
          ],

          // Boosted label
          if (post.isBoostedByNetwork) ...<Widget>[
            const SizedBox(height: 6),
            const Text(
              '↑ ranked by your network',
              style: TextStyle(color: HyfaeColors.accent, fontSize: 10),
            ),
          ],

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
                  onRatingSelected: (rating) => onAction(WotAction.like, rating: rating),
                  child: _ActionButton(
                    icon: Icons.verified_outlined,
                    label: '${post.likeCount}',
                    onTap: () => onAction(WotAction.like),
                  ),
                ),
                const SizedBox(width: 12),
                _ActionButton(
                  icon: Icons.chat_bubble_outline,
                  label: '${post.replyCount}',
                  onTap: () => onOpen?.call(),
                ),
                const SizedBox(width: 12),
                WotRatingHoldWrapper(
                  onRatingSelected: (rating) => onAction(WotAction.repost, rating: rating),
                  child: _ActionButton(
                    icon: Icons.repeat,
                    label: '${post.repostCount}',
                    onTap: () => onAction(WotAction.repost),
                  ),
                ),
                const SizedBox(width: 12),
                _ActionButton(
                  icon: Icons.add_comment_outlined,
                  label: 'Add Context',
                  onTap: () => AddContextSheet.show(
                    context,
                    targetId: post.id,
                    targetNickname: post.author.nickname ?? 'anon',
                    targetContent: post.content,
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
