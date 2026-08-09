import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/providers/swarm_provider.dart';
import 'cached_media_screen.dart';
import 'swarm_stats_screen.dart';

class SwarmSettingsScreen extends ConsumerStatefulWidget {
  const SwarmSettingsScreen({super.key});

  @override
  ConsumerState<SwarmSettingsScreen> createState() =>
      _SwarmSettingsScreenState();
}

class _SwarmSettingsScreenState extends ConsumerState<SwarmSettingsScreen> {
  final TextEditingController _portController = TextEditingController();
  bool _toggling = false;

  @override
  void dispose() {
    _portController.dispose();
    super.dispose();
  }

  Future<void> _toggleSwarm(SwarmState state) async {
    setState(() => _toggling = true);
    try {
      if (state.running) {
        await ref.read(swarmProvider.notifier).stop();
        await ref.read(swarmProvider.notifier).setConfig({'enabled': 'false'});
      } else {
        final port = int.tryParse(_portController.text) ?? 4001;
        await ref
            .read(swarmProvider.notifier)
            .setConfig({'enabled': 'true', 'port': port.toString()});
        await ref.read(swarmProvider.notifier).start(port: port);
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text('Failed: $e'),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _toggling = false);
    }
  }

  Future<void> _startVolunteer() async {
    try {
      await ref.read(swarmProvider.notifier).startVolunteer();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Volunteer mode started')),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text('Failed: $e'),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final swarmAsync = ref.watch(swarmProvider);

    return Scaffold(
      appBar: AppBar(title: const Text('P2P Swarm')),
      body: swarmAsync.when(
        data: (state) {
          if (_portController.text.isEmpty) {
            _portController.text = state.port;
          }

          return ListView(
            padding: const EdgeInsets.all(16),
            children: [
              // Status card
              Container(
                padding: const EdgeInsets.all(14),
                decoration: BoxDecoration(
                  color: HyfaeColors.card,
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(
                    color: state.running
                        ? HyfaeColors.accent
                        : HyfaeColors.border,
                    width: state.running ? 1.0 : 0.5,
                  ),
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Icon(
                          state.running
                              ? Icons.cloud_done
                              : Icons.cloud_off_outlined,
                          color: state.running
                              ? HyfaeColors.accent
                              : HyfaeColors.textMuted,
                          size: 20,
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            state.running ? 'Swarm Active' : 'Swarm Inactive',
                            style: TextStyle(
                              color: state.running
                                  ? HyfaeColors.accent
                                  : HyfaeColors.textDim,
                              fontSize: 14,
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                        ),
                        if (_toggling)
                          const SizedBox(
                            width: 20,
                            height: 20,
                            child: CircularProgressIndicator(
                              strokeWidth: 2,
                              color: HyfaeColors.accent,
                            ),
                          )
                        else
                          Switch(
                            value: state.running,
                            activeTrackColor: HyfaeColors.accentDim,
                            thumbColor: WidgetStatePropertyAll(
                              state.running
                                  ? HyfaeColors.accent
                                  : HyfaeColors.textMuted,
                            ),
                            onChanged: (_) => _toggleSwarm(state),
                          ),
                      ],
                    ),
                    if (!state.p2pAvailable) ...[
                      const SizedBox(height: 8),
                      const Text(
                        'P2P is not available on this platform. Seeder discovery and community stats still work via Nostr.',
                        style: TextStyle(
                          color: HyfaeColors.textMuted,
                          fontSize: 11,
                        ),
                      ),
                    ],
                    if (state.running && state.peerId != null) ...[
                      const SizedBox(height: 10),
                      _InfoRow(
                        label: 'Peer ID',
                        value: state.peerId!.length > 20
                            ? '${state.peerId!.substring(0, 10)}...${state.peerId!.substring(state.peerId!.length - 8)}'
                            : state.peerId!,
                      ),
                      _InfoRow(
                        label: 'Connected Peers',
                        value: '${state.connectedPeers}',
                      ),
                      if (state.listenAddrs.isNotEmpty)
                        _InfoRow(
                          label: 'Listen Address',
                          value: state.listenAddrs.first,
                        ),
                    ],
                  ],
                ),
              ),

              const SizedBox(height: 16),

              // Configuration
              const _SectionHeader(title: 'Configuration'),
              const SizedBox(height: 8),
              Container(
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
                        const Expanded(
                          child: Text(
                            'Listen Port',
                            style: TextStyle(
                              color: HyfaeColors.text,
                              fontSize: 13,
                            ),
                          ),
                        ),
                        SizedBox(
                          width: 80,
                          child: TextField(
                            controller: _portController,
                            keyboardType: TextInputType.number,
                            enabled: !state.running,
                            style: const TextStyle(
                              color: HyfaeColors.text,
                              fontSize: 13,
                            ),
                            decoration: const InputDecoration(
                              isDense: true,
                              contentPadding: EdgeInsets.symmetric(
                                horizontal: 8,
                                vertical: 6,
                              ),
                              border: OutlineInputBorder(),
                            ),
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 8),
                    Row(
                      children: [
                        const Expanded(
                          child: Text(
                            'Node Role',
                            style: TextStyle(
                              color: HyfaeColors.text,
                              fontSize: 13,
                            ),
                          ),
                        ),
                        _RoleBadge(role: state.role),
                      ],
                    ),
                  ],
                ),
              ),

              if (state.running && state.p2pAvailable) ...[
                const SizedBox(height: 16),

                // Volunteer mode
                const _SectionHeader(title: 'Volunteer Mode'),
                const SizedBox(height: 8),
                Container(
                  padding: const EdgeInsets.all(12),
                  decoration: BoxDecoration(
                    color: HyfaeColors.card,
                    borderRadius: BorderRadius.circular(10),
                    border:
                        Border.all(color: HyfaeColors.border, width: 0.5),
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      const Text(
                        'Help mobile users upload media by volunteering your bandwidth. Your node will accept uploads and seed files to the swarm.',
                        style: TextStyle(
                          color: HyfaeColors.textDim,
                          fontSize: 11,
                        ),
                      ),
                      const SizedBox(height: 10),
                      SizedBox(
                        width: double.infinity,
                        child: OutlinedButton.icon(
                          onPressed: _startVolunteer,
                          icon: const Icon(Icons.volunteer_activism, size: 16),
                          label: const Text('Start Volunteering'),
                        ),
                      ),
                    ],
                  ),
                ),
              ],

              const SizedBox(height: 16),

              // Stats link
              ListTile(
                leading: const Icon(
                  Icons.leaderboard_outlined,
                  color: HyfaeColors.accent,
                ),
                title: const Text('P2P Stats & Leaderboard'),
                subtitle: const Text('View contribution metrics'),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      builder: (_) => const SwarmStatsScreen(),
                    ),
                  );
                },
              ),
              ListTile(
                leading: const Icon(
                  Icons.folder_special_outlined,
                  color: HyfaeColors.accent,
                ),
                title: const Text('Cached Media'),
                subtitle: const Text('See what\'s being cached & provided'),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      builder: (_) => const CachedMediaScreen(),
                    ),
                  );
                },
              ),
            ],
          );
        },
        loading: () => const Center(
          child: CircularProgressIndicator(color: HyfaeColors.accent),
        ),
        error: (err, st) => Center(
          child: Text(
            'Error: $err',
            style: const TextStyle(color: Colors.redAccent),
          ),
        ),
      ),
    );
  }
}

class _SectionHeader extends StatelessWidget {
  const _SectionHeader({required this.title});
  final String title;

  @override
  Widget build(BuildContext context) {
    return Text(
      title,
      style: const TextStyle(
        color: HyfaeColors.textDim,
        fontSize: 12,
        fontWeight: FontWeight.w600,
        letterSpacing: 0.5,
      ),
    );
  }
}

class _InfoRow extends StatelessWidget {
  const _InfoRow({required this.label, required this.value});
  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(top: 4),
      child: Row(
        children: [
          Text(
            '$label: ',
            style: const TextStyle(
              color: HyfaeColors.textMuted,
              fontSize: 11,
            ),
          ),
          Expanded(
            child: Text(
              value,
              style: const TextStyle(
                color: HyfaeColors.text,
                fontSize: 11,
                fontFamily: 'monospace',
              ),
              overflow: TextOverflow.ellipsis,
            ),
          ),
        ],
      ),
    );
  }
}

class _RoleBadge extends StatelessWidget {
  const _RoleBadge({required this.role});
  final String role;

  @override
  Widget build(BuildContext context) {
    final (label, color) = switch (role) {
      'server' => ('SERVER', Colors.blue),
      'desktop' => ('DESKTOP', HyfaeColors.accent),
      _ => ('MOBILE', HyfaeColors.amber),
    };

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.15),
        borderRadius: BorderRadius.circular(4),
        border: Border.all(color: color.withValues(alpha: 0.4), width: 0.5),
      ),
      child: Text(
        label,
        style: TextStyle(
          color: color,
          fontSize: 10,
          fontWeight: FontWeight.bold,
        ),
      ),
    );
  }
}
