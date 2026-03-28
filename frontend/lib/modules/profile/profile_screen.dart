import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../settings/settings_screen.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/identity/identity_provider.dart';
import '../../shared/engine_provider.dart';
import 'network_provider.dart';
import 'widgets/network_visualization_widget.dart';

class ProfileScreen extends ConsumerWidget {
  const ProfileScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<NetworkGraphData> graphAsync = ref.watch(networkGraphProvider);
    final identityState = ref.watch(identityProvider);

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

                // Pubkey card
                identityState.when(
                  data: (identity) {
                    final npub = identity?['nostrNpub'] as String? ?? '';
                    if (npub.isEmpty) return const SizedBox.shrink();
                    final short = '${npub.substring(0, 10)}...${npub.substring(npub.length - 6)}';
                    return Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
                      child: InkWell(
                        onTap: () {
                          Clipboard.setData(ClipboardData(text: npub));
                          ScaffoldMessenger.of(context).showSnackBar(
                            const SnackBar(
                              content: Text('Public key copied to clipboard'),
                              duration: Duration(seconds: 2),
                            ),
                          );
                        },
                        borderRadius: BorderRadius.circular(8),
                        child: Container(
                          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                          decoration: BoxDecoration(
                            color: HyfaeColors.card,
                            borderRadius: BorderRadius.circular(8),
                            border: Border.all(color: HyfaeColors.border, width: 0.5),
                          ),
                          child: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              const Icon(Icons.key_outlined, size: 14, color: HyfaeColors.textMuted),
                              const SizedBox(width: 6),
                              Text(
                                short,
                                style: const TextStyle(
                                  color: HyfaeColors.textDim,
                                  fontSize: 12,
                                  fontFamily: 'monospace',
                                ),
                              ),
                              const SizedBox(width: 6),
                              const Icon(Icons.copy_outlined, size: 12, color: HyfaeColors.accent),
                            ],
                          ),
                        ),
                      ),
                    );
                  },
                  loading: () => const SizedBox.shrink(),
                  error: (_, __) => const SizedBox.shrink(),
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
                            const SizedBox(width: 4),
                            IconButton(
                              icon: const Icon(Icons.link_off, color: Colors.redAccent, size: 18),
                              tooltip: 'Sever Link',
                              visualDensity: VisualDensity.compact,
                              padding: EdgeInsets.zero,
                              constraints: const BoxConstraints(),
                              onPressed: () async {
                                final identity = identityState.value;
                                if (identity == null) return;
                                
                                final engine = ref.read(engineProvider);
                                final req = EngineRequest(
                                  module: 'network',
                                  operation: 'remove_friend',
                                  requestId: DateTime.now().millisecondsSinceEpoch,
                                  type: EngineOperationType.command,
                                  payload: {
                                    'npub': friend.id,
                                    'activePriv': identity['nostrPriv'],
                                  },
                                );
                                
                                try {
                                  await engine.send(req);
                                  Future.delayed(const Duration(milliseconds: 300), () {
                                    ref.invalidate(networkGraphProvider);
                                  });
                                } catch (e) {
                                  if (context.mounted) {
                                    ScaffoldMessenger.of(context).showSnackBar(
                                      SnackBar(content: Text('Failed: $e', style: const TextStyle(color: HyfaeColors.red))),
                                    );
                                  }
                                }
                              },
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
      floatingActionButton: FloatingActionButton.extended(
        heroTag: 'profile_fab',
        onPressed: () => _showAddFriendModal(context, ref, identityState),
        backgroundColor: HyfaeColors.accent,
        foregroundColor: Colors.white,
        icon: const Icon(Icons.hub),
        label: const Text('Connect Node', style: TextStyle(fontWeight: FontWeight.bold)),
      ),
    );
  }

  void _showAddFriendModal(BuildContext context, WidgetRef ref, AsyncValue<Map<String, dynamic>?> identityState) {
    final TextEditingController npubController = TextEditingController();

    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (BuildContext ctx) {
        return Padding(
          padding: EdgeInsets.only(bottom: MediaQuery.of(ctx).viewInsets.bottom),
          child: Container(
            decoration: BoxDecoration(
              color: HyfaeColors.bg,
              borderRadius: const BorderRadius.vertical(top: Radius.circular(24)),
              border: Border.all(color: HyfaeColors.border, width: 0.5),
            ),
            padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 32),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const Text(
                  'Extend the Network',
                  style: TextStyle(color: HyfaeColors.text, fontSize: 22, fontWeight: FontWeight.bold),
                  textAlign: TextAlign.center,
                ),
                const SizedBox(height: 8),
                const Text(
                  'Connect with another node to grow your local Web of Trust. You need their public identifier (npub).',
                  style: TextStyle(color: HyfaeColors.textMuted, fontSize: 13),
                  textAlign: TextAlign.center,
                ),
                const SizedBox(height: 24),
                TextField(
                  controller: npubController,
                  style: const TextStyle(color: HyfaeColors.text),
                  decoration: InputDecoration(
                    labelText: 'Target Node Identifier (npub)',
                    labelStyle: const TextStyle(color: HyfaeColors.textDim),
                    prefixIcon: const Icon(Icons.qr_code_scanner, color: HyfaeColors.accentDim),
                    enabledBorder: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(12),
                      borderSide: const BorderSide(color: HyfaeColors.border),
                    ),
                    focusedBorder: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(12),
                      borderSide: const BorderSide(color: HyfaeColors.accent),
                    ),
                  ),
                ),
                const SizedBox(height: 24),
                ElevatedButton(
                  onPressed: () async {
                    final targetNpub = npubController.text.trim();
                    if (targetNpub.isEmpty) return;
                    
                    final identity = identityState.value;
                    if (identity == null) {
                      ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('No Local Identity found')));
                      return;
                    }

                    // Send payload via engine
                    final engine = ref.read(engineProvider);
                    final req = EngineRequest(
                      module: 'network',
                      operation: 'add_friend',
                      requestId: DateTime.now().millisecondsSinceEpoch,
                      type: EngineOperationType.command,
                      payload: {
                        'npub': targetNpub,
                        'activePriv': identity['nostrPriv'],
                      },
                    );

                    try {
                      await engine.send(req);
                      if (context.mounted) {
                        Navigator.pop(ctx);
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(content: Text('Trust link created. Broadcast queued.', style: const TextStyle(color: HyfaeColors.accent))),
                        );
                        // Refresh the graph
                        ref.invalidate(networkGraphProvider);
                      }
                    } catch (e) {
                      if (context.mounted) {
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(content: Text('Failed to extend network: $e', style: const TextStyle(color: HyfaeColors.red))),
                        );
                      }
                    }
                  },
                  style: ElevatedButton.styleFrom(
                    backgroundColor: HyfaeColors.accent,
                    foregroundColor: Colors.white,
                    padding: const EdgeInsets.symmetric(vertical: 16),
                    shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
                  ),
                  child: const Text('Initiate Trust Link', style: TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
                ),
              ],
            ),
          ),
        );
      },
    );
  }
}
