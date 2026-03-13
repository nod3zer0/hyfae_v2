import 'package:flutter/material.dart';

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
      height: 96,
      child: ListView.separated(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
        itemBuilder: (BuildContext context, int index) {
          final StoryBarItem item = items[index];
          final Duration remaining = item.expiresAt.difference(DateTime.now());
          final double opacity = remaining.inMinutes <= 30 ? 0.5 : 1.0;

          return GestureDetector(
            onTap: () => onTapStory(item),
            child: Opacity(
              opacity: opacity,
              child: Column(
                children: <Widget>[
                  CircleAvatar(
                    radius: 26,
                    backgroundImage: item.avatarUrl != null
                        ? NetworkImage(item.avatarUrl!)
                        : null,
                    child: item.avatarUrl == null
                        ? const Icon(Icons.person)
                        : null,
                  ),
                  const SizedBox(height: 6),
                  SizedBox(
                    width: 64,
                    child: Text(
                      item.nickname,
                      maxLines: 1,
                      textAlign: TextAlign.center,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                ],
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
