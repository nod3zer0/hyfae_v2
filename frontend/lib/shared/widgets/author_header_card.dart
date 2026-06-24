import 'package:flutter/material.dart';
import '../models/profile.dart';
import '../theme/app_theme.dart';
import '../utils/datetime_utils.dart';
import 'wot_score_badge.dart';

/// Reusable author header card displaying profile info, avatar, and WoT score
///
/// Used across post cards, threads, and profiles for consistent author display
class AuthorHeaderCard extends StatelessWidget {
  final Profile author;
  final DateTime? timestamp;
  final bool showWotScore;
  final VoidCallback? onTap;
  final VoidCallback? onTrustTap;

  const AuthorHeaderCard({
    super.key,
    required this.author,
    this.timestamp,
    this.showWotScore = true,
    this.onTap,
    this.onTrustTap,
  });

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onTap,
      child: Row(
        children: [
          CircleAvatar(
            radius: 16,
            backgroundColor: HyfaeColors.spore,
            backgroundImage: author.avatarUrl != null
                ? NetworkImage(author.avatarUrl!)
                : null,
            child: author.avatarUrl == null
                ? Text(
                    (author.nickname?.isNotEmpty ?? false)
                        ? author.nickname![0].toUpperCase()
                        : '?',
                    style: const TextStyle(
                      fontSize: 14,
                      color: HyfaeColors.textDim,
                    ),
                  )
                : null,
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  author.nickname ?? 'anon',
                  style: const TextStyle(
                    fontSize: 13,
                    fontWeight: FontWeight.w500,
                    color: HyfaeColors.text,
                  ),
                ),
                if (timestamp != null)
                  Text(
                    DateTimeUtils.timeAgo(timestamp!),
                    style: const TextStyle(
                      fontSize: 11,
                      color: HyfaeColors.textMuted,
                    ),
                  ),
              ],
            ),
          ),
          if (showWotScore)
            GestureDetector(
              onTap: onTrustTap,
              child: WotScoreBadge(score: author.wotScore ?? 0.0),
            ),
        ],
      ),
    );
  }
}
