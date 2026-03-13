import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import 'reddit_feed_screen.dart';
import 'reddit_providers.dart';

class RedditHomeScreen extends ConsumerWidget {
  const RedditHomeScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final List<String> communities = ref.watch(redditCommunitiesProvider);
    final List<String> visibleCommunities = communities.isEmpty
        ? const <String>['mycology', 'p2p', 'science', 'local']
        : communities;

    return Scaffold(
      appBar: AppBar(
        title: const Text('boards'),
        actions: <Widget>[
          Padding(
            padding: const EdgeInsets.only(right: 12),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: <Widget>[
                _relayDot(HyfaeColors.accent),
                const SizedBox(width: 6),
                _relayDot(HyfaeColors.accent),
              ],
            ),
          ),
        ],
      ),
      body: Column(
        children: <Widget>[
          // Tag filter chips
          const Padding(
            padding: EdgeInsets.fromLTRB(16, 16, 16, 4),
            child: Align(
              alignment: Alignment.centerLeft,
              child: Text(
                'Trending tags',
                style: TextStyle(
                  color: HyfaeColors.textDim,
                  fontSize: 11,
                  fontWeight: FontWeight.w600,
                  letterSpacing: 0.5,
                ),
              ),
            ),
          ),
          SizedBox(
            height: 44,
            child: ListView.separated(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
              itemCount: visibleCommunities.length,
              separatorBuilder: (_, __) => const SizedBox(width: 6),
              itemBuilder: (BuildContext context, int index) {
                final String community = visibleCommunities[index];
                return GestureDetector(
                  onTap: () {
                    Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) =>
                            RedditFeedScreen(community: community),
                      ),
                    );
                  },
                  child: Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 9,
                      vertical: 3,
                    ),
                    decoration: BoxDecoration(
                      color: index == 0 ? HyfaeColors.accentGlow : HyfaeColors.spore,
                      borderRadius: BorderRadius.circular(12),
                      border: Border.all(
                        color: index == 0
                            ? HyfaeColors.accentDim
                            : HyfaeColors.border,
                        width: 0.5,
                      ),
                    ),
                    child: Center(
                      child: Text(
                        community,
                        style: TextStyle(
                          color: index == 0
                              ? HyfaeColors.accent
                              : HyfaeColors.textDim,
                          fontSize: 10,
                        ),
                      ),
                    ),
                  ),
                );
              },
            ),
          ),

          // Placeholder community list (drill into feeds)
          const Padding(
            padding: EdgeInsets.fromLTRB(16, 16, 16, 8),
            child: Align(
              alignment: Alignment.centerLeft,
              child: Text(
                'Your communities',
                style: TextStyle(
                  color: HyfaeColors.textDim,
                  fontSize: 11,
                  fontWeight: FontWeight.w600,
                  letterSpacing: 0.5,
                ),
              ),
            ),
          ),
          Expanded(
            child: ListView.builder(
              padding: const EdgeInsets.symmetric(horizontal: 10),
              itemCount: visibleCommunities.length,
              itemBuilder: (BuildContext context, int index) {
                final String community = visibleCommunities[index];
                return _CommunityPreviewTile(
                  community: community,
                  onTap: () {
                    Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) =>
                            RedditFeedScreen(community: community),
                      ),
                    );
                  },
                );
              },
            ),
          ),
        ],
      ),
    );
  }

  static Widget _relayDot(Color color) {
    return Container(
      width: 6,
      height: 6,
      decoration: BoxDecoration(shape: BoxShape.circle, color: color),
    );
  }
}

class _CommunityPreviewTile extends StatelessWidget {
  const _CommunityPreviewTile({
    required this.community,
    required this.onTap,
  });

  final String community;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: onTap,
      child: Container(
        margin: const EdgeInsets.only(bottom: 8),
        padding: const EdgeInsets.all(10),
        decoration: BoxDecoration(
          color: HyfaeColors.card,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: HyfaeColors.border, width: 0.5),
        ),
        child: Row(
          children: <Widget>[
            Icon(Icons.forum_outlined        , size: 18, color: HyfaeColors.accent),
            const SizedBox(width: 8),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    'n/$community',
                    style: const TextStyle(
                      color: HyfaeColors.accent,
                      fontSize: 11,
                    ),
                  ),
                  const SizedBox(height: 2),
                  Text(
                    'Tap to browse posts',
                    style: const TextStyle(
                      color: HyfaeColors.textMuted,
                      fontSize: 10,
                    ),
                  ),
                ],
              ),
            ),
            const Icon(Icons.chevron_right, size: 16, color: HyfaeColors.textMuted),
          ],
        ),
      ),
    );
  }
}
