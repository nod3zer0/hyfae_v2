import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../settings/settings_screen.dart';
import 'network_provider.dart';
import 'widgets/network_visualization_widget.dart';

class ProfileScreen extends ConsumerWidget {
  const ProfileScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<NetworkGraphData> graphAsync = ref.watch(networkGraphProvider);

    return Scaffold(
      appBar: AppBar(
        title: const Text('profile'),
        actions: <Widget>[
          IconButton(
            icon: const Icon(Icons.settings_outlined),
            onPressed: () {
              Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => const SettingsScreen(),
                ),
              );
            },
          ),
        ],
      ),
      body: graphAsync.when(
        loading: () => const Center(
          child: CircularProgressIndicator(color: HyfaeColors.accent),
        ),
        error: (error, stack) => Center(
          child: Text(
            'Failed to load network: $error',
            style: const TextStyle(color: HyfaeColors.red),
          ),
        ),
        data: (NetworkGraphData data) {
          final List<NetworkNode> friends = data.nodes.where((n) => n.kind == 'friend').toList();

          return SingleChildScrollView(
            child: Column(
              children: <Widget>[
                // User Header
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 24.0),
                  child: Column(
                    children: [
                      Container(
                        width: 72,
                        height: 72,
                        decoration: BoxDecoration(
                          shape: BoxShape.circle,
                          color: HyfaeColors.spore,
                          border: Border.all(color: HyfaeColors.accent, width: 2),
                        ),
                        child: const Icon(
                          Icons.person,
                          size: 36,
                          color: HyfaeColors.accent,
                        ),
                      ),
                      const SizedBox(height: 12),
                      const Text(
                        'you', // Matches the local node name
                        style: TextStyle(
                          color: HyfaeColors.text,
                          fontSize: 18,
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                      const SizedBox(height: 4),
                      const Text(
                        'local node',
                        style: TextStyle(color: HyfaeColors.textMuted, fontSize: 13),
                      ),
                    ],
                  ),
                ),
                
                // Network Visualization section
                const Padding(
                  padding: EdgeInsets.symmetric(horizontal: 16.0, vertical: 8.0),
                  child: Align(
                    alignment: Alignment.centerLeft,
                    child: Text(
                      'Network Map',
                      style: TextStyle(
                        color: HyfaeColors.textDim,
                        fontSize: 13,
                        fontWeight: FontWeight.w600,
                        letterSpacing: 0.5,
                      ),
                    ),
                  ),
                ),
                
                Container(
                  height: 320,
                  width: double.infinity,
                  margin: const EdgeInsets.symmetric(horizontal: 16),
                  clipBehavior: Clip.antiAlias,
                  decoration: BoxDecoration(
                    borderRadius: BorderRadius.circular(12),
                    border: Border.all(color: HyfaeColors.border, width: 0.5),
                  ),
                  child: NetworkVisualizationWidget(
                    initialNodes: data.nodes,
                    initialEdges: data.edges,
                  ),
                ),
                
                const SizedBox(height: 24),
                
                // Friendlist section
                const Padding(
                  padding: EdgeInsets.symmetric(horizontal: 16.0, vertical: 8.0),
                  child: Align(
                    alignment: Alignment.centerLeft,
                    child: Text(
                      'Friends',
                      style: TextStyle(
                        color: HyfaeColors.textDim,
                        fontSize: 13,
                        fontWeight: FontWeight.w600,
                        letterSpacing: 0.5,
                      ),
                    ),
                  ),
                ),
                
                if (friends.isEmpty)
                  const Padding(
                    padding: EdgeInsets.all(32.0),
                    child: Center(
                      child: Text(
                        'No direct connections yet.',
                        style: TextStyle(color: HyfaeColors.textMuted),
                      ),
                    ),
                  )
                else
                  ListView.builder(
                    shrinkWrap: true,
                    physics: const NeverScrollableScrollPhysics(),
                    padding: const EdgeInsets.symmetric(horizontal: 16),
                    itemCount: friends.length,
                    itemBuilder: (context, index) {
                      final friend = friends[index];
                      final String initial = friend.label.substring(0, 1).toUpperCase();
                      final bool trusted = friend.trusted;
                      
                      return Container(
                        margin: const EdgeInsets.only(bottom: 8),
                        padding: const EdgeInsets.all(12),
                        decoration: BoxDecoration(
                          color: HyfaeColors.card,
                          borderRadius: BorderRadius.circular(10),
                          border: Border.all(color: HyfaeColors.border, width: 0.5),
                        ),
                        child: Row(
                          children: <Widget>[
                            AvatarWidget(radius: 20, initials: initial),
                            const SizedBox(width: 12),
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: <Widget>[
                                  Text(
                                    friend.label,
                                    style: const TextStyle(
                                      color: HyfaeColors.text,
                                      fontSize: 14,
                                      fontWeight: FontWeight.w500,
                                    ),
                                  ),
                                  const SizedBox(height: 3),
                                  Text(
                                    friend.sub,
                                    style: const TextStyle(
                                      color: HyfaeColors.textMuted,
                                      fontSize: 11,
                                    ),
                                  ),
                                ],
                              ),
                            ),
                            Container(
                              padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                              decoration: BoxDecoration(
                                color: trusted ? HyfaeColors.accentGlow : HyfaeColors.spore,
                                borderRadius: BorderRadius.circular(4),
                                border: Border.all(
                                  color: trusted ? HyfaeColors.accentDim : HyfaeColors.border,
                                  width: 0.5,
                                ),
                              ),
                              child: Text(
                                trusted ? 'trusted' : 'verifying',
                                style: TextStyle(
                                  color: trusted ? HyfaeColors.accent : HyfaeColors.textDim,
                                  fontSize: 9,
                                  fontWeight: FontWeight.w500,
                                ),
                              ),
                            ),
                          ],
                        ),
                      );
                    },
                  ),
                const SizedBox(height: 32),
              ],
            ),
          );
        },
      ),
    );
  }
}
