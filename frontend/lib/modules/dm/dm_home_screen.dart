import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/empty_state_placeholder.dart';
import '../profile/network_provider.dart';
import '../profile/profile_screen.dart';
import 'dm_chat_screen.dart';
import 'dm_provider.dart';

class DmHomeScreen extends ConsumerWidget {
  const DmHomeScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final dmsAsync = ref.watch(dmListProvider);
    final graphAsync = ref.watch(networkGraphProvider);

    return Scaffold(
      appBar: AppBar(
        title: const Text('chat'),
      ),
      body: dmsAsync.when(
        data: (dms) {
          return graphAsync.when(
            data: (graphData) {
              final friends = graphData.nodes.where((n) => n.kind == 'friend').toList();
              
              if (dms.isEmpty && friends.isEmpty) {
                return const EmptyStatePlaceholder(
                  message: 'No active network connections or messages.',
                  icon: Icons.chat_bubble_outline,
                );
              }

              // Build merged list of peers mapping active DM channels AND generic Friends
              final Set<String> allPeers = {};
              final List<Map<String, dynamic>> consolidated = [];

              for (final dm in dms) {
                allPeers.add(dm.peerPub);
                consolidated.add({ 'peer': dm.peerPub, 'isDm': true, 'name': dm.peerPub.length > 15 ? '${dm.peerPub.substring(0, 12)}...' : dm.peerPub });
              }

              for (final friend in friends) {
                if (!allPeers.contains(friend.id)) {
                   consolidated.add({ 'peer': friend.id, 'isDm': false, 'name': friend.label });
                   allPeers.add(friend.id);
                }
              }

              return ListView.builder(
                itemCount: consolidated.length,
                itemBuilder: (context, index) {
                  final data = consolidated[index];
                  final String peer = data['peer'];
                  final String name = data['name'];
                  final bool isDm = data['isDm'];
                  final String initial = name.isNotEmpty ? name.substring(0, 1).toUpperCase() : 'A';
                  
                  return ListTile(
                    contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
                    leading: AvatarWidget(
                      radius: 20,
                      initials: initial,
                    ),
                    title: Text(
                      name,
                      style: const TextStyle(
                        color: HyfaeColors.text,
                        fontWeight: FontWeight.w600,
                        fontSize: 14,
                      ),
                    ),
                    subtitle: Text(
                      isDm ? 'Recent Direct Message activity...' : 'Tap to initiate standard DM connection...',
                      style: TextStyle(color: isDm ? HyfaeColors.textDim : HyfaeColors.textMuted, fontSize: 12),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                    trailing: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        if (!isDm)
                          IconButton(
                            icon: const Icon(Icons.chat_bubble_outline, size: 16, color: HyfaeColors.accent),
                            onPressed: () {
                              Navigator.of(context).push(
                                MaterialPageRoute<void>(
                                  builder: (_) => DmChatScreen(
                                    peer: peer,
                                    initial: initial,
                                  ),
                                ),
                              );
                            },
                          ),
                        const Icon(Icons.arrow_forward_ios, size: 14, color: HyfaeColors.textDim),
                      ],
                    ),
                    onTap: () {
                      // Navigate to profile for friends, DM chat for active conversations
                      Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => isDm
                            ? DmChatScreen(peer: peer, initial: initial)
                            : ProfileScreen(authorPubkey: peer),
                        ),
                      );
                    },
                  );
                },
              );
            },
            loading: () => const Center(child: CircularProgressIndicator(color: HyfaeColors.accent)),
            error: (e, st) => Center(
              child: Text(
                'Error resolving friends: $e',
                style: const TextStyle(color: HyfaeColors.red),
              ),
            ),
          );
        },
        loading: () => const Center(child: CircularProgressIndicator(color: HyfaeColors.accent)),
        error: (e, st) => Center(
          child: Text(
            'Error connecting to engine: $e',
            style: const TextStyle(color: HyfaeColors.red),
          ),
        ),
      ),
      floatingActionButton: FloatingActionButton(
        heroTag: 'dm_fab',
        onPressed: () {
          ScaffoldMessenger.of(context).showSnackBar(
            const SnackBar(content: Text('Search network contacts...')),
          );
        },
        child: const Icon(Icons.add_comment),
      ),
    );
  }
}
