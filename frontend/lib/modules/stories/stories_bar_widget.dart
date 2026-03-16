import 'package:flutter/material.dart';

import '../../shared/theme/app_theme.dart';

class StoriesBarWidget extends StatelessWidget {
  const StoriesBarWidget({
    super.key,
    required this.items,
    required this.onTapStory,
  });

  final List<StoryBarItem> items;
  final ValueChanged<StoryBarItem> onTapStory;

  @override
  Widget build(BuildContext context) {
    if (items.isEmpty) {
      return const SizedBox.shrink();
    }

    return SizedBox(
      height: 58,
      child: ListView.separated(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
        itemBuilder: (BuildContext context, int index) {
          final StoryBarItem item = items[index];
          final Duration remaining = item.expiresAt.difference(DateTime.now());
          final bool expiringSoon = remaining.inMinutes <= 30;
          final bool hasPassed = remaining.isNegative;

          // Derive initials from the nickname.
          final String initials = item.nickname.length >= 2
              ? item.nickname.substring(0, 2).toUpperCase()
              : item.nickname.toUpperCase();

          // Determine ring color: expired = muted, expiring soon = amber, fresh = accent
          final Color ringColor = hasPassed
              ? HyfaeColors.textMuted
              : expiringSoon
                  ? HyfaeColors.amber
                  : HyfaeColors.accent;

          return GestureDetector(
            onTap: () => onTapStory(item),
            child: Container(
              width: 42,
              height: 42,
              decoration: BoxDecoration(
                shape: BoxShape.circle,
                color: HyfaeColors.spore,
                border: Border.all(
                  color: ringColor,
                  width: 1.5,
                ),
              ),
              child: Center(
                child: item.avatarUrl != null
                    ? ClipOval(
                        child: Image.network(
                          item.avatarUrl!,
                          width: 38,
                          height: 38,
                          fit: BoxFit.cover,
                          errorBuilder: (_, __, ___) => Text(
                            initials,
                            style: TextStyle(
                              color: ringColor,
                              fontSize: 11,
                              fontWeight: FontWeight.w500,
                            ),
                          ),
                        ),
                      )
                    : Text(
                        initials,
                        style: TextStyle(
                          color: ringColor,
                          fontSize: 11,
                          fontWeight: FontWeight.w500,
                        ),
                      ),
              ),
            ),
          );
        },
        separatorBuilder: (_, __) => const SizedBox(width: 8),
        itemCount: items.length,
      ),
    );
  }
}

class StoryBarItem {
  const StoryBarItem({
    required this.id,
    required this.nickname,
    this.avatarUrl,
    required this.expiresAt,
    this.wotScore = 0,
  });

  final String id;
  final String nickname;
  final String? avatarUrl;
  final DateTime expiresAt;
  final double wotScore;
}
