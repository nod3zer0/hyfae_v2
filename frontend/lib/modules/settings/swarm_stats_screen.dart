import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/providers/swarm_provider.dart';

class SwarmStatsScreen extends ConsumerWidget {
  const SwarmStatsScreen({super.key});

  String _formatBytes(int bytes) {
    if (bytes < 1024) return '$bytes B';
    if (bytes < 1024 * 1024) return '${(bytes / 1024).toStringAsFixed(1)} KB';
    if (bytes < 1024 * 1024 * 1024) {
      return '${(bytes / (1024 * 1024)).toStringAsFixed(1)} MB';
    }
    return '${(bytes / (1024 * 1024 * 1024)).toStringAsFixed(2)} GB';
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final localAsync = ref.watch(swarmLocalStatsProvider);
    final communityAsync = ref.watch(swarmCommunityProvider);

    return Scaffold(
      appBar: AppBar(
        title: const Text('P2P Stats'),
        actions: [
          IconButton(
            icon: const Icon(Icons.refresh, size: 20),
            onPressed: () {
              ref.invalidate(swarmLocalStatsProvider);
              ref.invalidate(swarmCommunityProvider);
            },
          ),
        ],
      ),
      body: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          // Local stats
          const Text(
            'Your Node',
            style: TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 12,
              fontWeight: FontWeight.bold,
              letterSpacing: 0.5,
            ),
          ),
          const SizedBox(height: 8),
          localAsync.when(
            data: (stats) => Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: HyfaeColors.card,
                borderRadius: BorderRadius.circular(10),
                border: Border.all(color: HyfaeColors.border, width: 0.5),
              ),
              child: Column(
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: _StatTile(
                          icon: Icons.upload,
                          label: 'Sent',
                          value: _formatBytes(stats.bytesSent),
                          sub: '${stats.blocksSent} blocks',
                        ),
                      ),
                      Expanded(
                        child: _StatTile(
                          icon: Icons.download,
                          label: 'Received',
                          value: _formatBytes(stats.bytesReceived),
                          sub: '${stats.blocksReceived} blocks',
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 10),
                  Row(
                    children: [
                      Expanded(
                        child: _StatTile(
                          icon: Icons.storage,
                          label: 'Local Blocks',
                          value: '${stats.localBlocks}',
                          sub: 'seeding',
                        ),
                      ),
                      Expanded(
                        child: _StatTile(
                          icon: Icons.people,
                          label: 'Peers',
                          value: '${stats.peerCount}',
                          sub: 'exchanged with',
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),
            loading: () => const Center(
              child: Padding(
                padding: EdgeInsets.all(20),
                child: CircularProgressIndicator(
                  color: HyfaeColors.accent,
                  strokeWidth: 2,
                ),
              ),
            ),
            error: (err, _) => Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: HyfaeColors.card,
                borderRadius: BorderRadius.circular(10),
                border: Border.all(color: HyfaeColors.border, width: 0.5),
              ),
              child: const Text(
                'Stats not available (swarm may not be running)',
                style: TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
              ),
            ),
          ),

          const SizedBox(height: 24),

          // Community leaderboard
          const Text(
            'Community Leaderboard',
            style: TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 12,
              fontWeight: FontWeight.bold,
              letterSpacing: 0.5,
            ),
          ),
          const SizedBox(height: 8),
          communityAsync.when(
            data: (members) {
              if (members.isEmpty) {
                return Container(
                  padding: const EdgeInsets.all(16),
                  decoration: BoxDecoration(
                    color: HyfaeColors.card,
                    borderRadius: BorderRadius.circular(10),
                    border:
                        Border.all(color: HyfaeColors.border, width: 0.5),
                  ),
                  child: const Text(
                    'No peer attestations received yet. As nodes exchange data and attest for each other, contributors will appear here.',
                    style:
                        TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
                  ),
                );
              }

              return Container(
                decoration: BoxDecoration(
                  color: HyfaeColors.card,
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(color: HyfaeColors.border, width: 0.5),
                ),
                child: Column(
                  children: [
                    for (int i = 0; i < members.length; i++) ...[
                      if (i > 0) const Divider(height: 1),
                      _LeaderboardRow(
                        rank: i + 1,
                        member: members[i],
                        formatBytes: _formatBytes,
                      ),
                    ],
                  ],
                ),
              );
            },
            loading: () => const Center(
              child: Padding(
                padding: EdgeInsets.all(20),
                child: CircularProgressIndicator(
                  color: HyfaeColors.accent,
                  strokeWidth: 2,
                ),
              ),
            ),
            error: (err, _) => Text(
              'Error: $err',
              style: const TextStyle(color: Colors.redAccent, fontSize: 12),
            ),
          ),
        ],
      ),
    );
  }
}

class _StatTile extends StatelessWidget {
  const _StatTile({
    required this.icon,
    required this.label,
    required this.value,
    required this.sub,
  });

  final IconData icon;
  final String label;
  final String value;
  final String sub;

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        Icon(icon, color: HyfaeColors.accent, size: 18),
        const SizedBox(height: 4),
        Text(
          value,
          style: const TextStyle(
            color: HyfaeColors.text,
            fontSize: 16,
            fontWeight: FontWeight.bold,
          ),
        ),
        Text(
          label,
          style: const TextStyle(color: HyfaeColors.textDim, fontSize: 11),
        ),
        Text(
          sub,
          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
        ),
      ],
    );
  }
}

class _LeaderboardRow extends StatelessWidget {
  const _LeaderboardRow({
    required this.rank,
    required this.member,
    required this.formatBytes,
  });

  final int rank;
  final CommunityMember member;
  final String Function(int) formatBytes;

  @override
  Widget build(BuildContext context) {
    final pubShort = member.nostrPub.length > 16
        ? '${member.nostrPub.substring(0, 8)}...${member.nostrPub.substring(member.nostrPub.length - 6)}'
        : member.nostrPub;

    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      child: Row(
        children: [
          SizedBox(
            width: 24,
            child: Text(
              '#$rank',
              style: TextStyle(
                color: rank <= 3 ? HyfaeColors.accent : HyfaeColors.textMuted,
                fontSize: 12,
                fontWeight: rank <= 3 ? FontWeight.bold : FontWeight.normal,
              ),
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  pubShort,
                  style: const TextStyle(
                    color: HyfaeColors.text,
                    fontSize: 12,
                    fontFamily: 'monospace',
                  ),
                ),
                Text(
                  '${formatBytes(member.bytesServed)} served  |  ${member.blocksServed} blocks  |  ${member.attesters} attesters',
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
    );
  }
}
