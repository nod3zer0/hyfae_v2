import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/providers/relay_provider.dart';
import '../../shared/models/negotiation_status.dart';

class NodeStatusScreen extends ConsumerWidget {
  const NodeStatusScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final negotiations = ref.watch(relayNegotiationsProvider);
    
    return Scaffold(
      appBar: AppBar(title: const Text('Node Status')),
      body: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          _RendezvousPanel(),
          const SizedBox(height: 24),
          const Text(
            'Active Negotiations',
            style: TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 12,
              fontWeight: FontWeight.bold,
              letterSpacing: 0.5,
            ),
          ),
          const SizedBox(height: 12),
          if (negotiations.isEmpty)
            const Center(
              child: Padding(
                padding: EdgeInsets.all(20),
                child: Text('No active relay negotiations', style: TextStyle(color: HyfaeColors.textMuted)),
              ),
            )
          else
            ...negotiations.map((n) => _NegotiationTile(negotiation: n)),
        ],
      ),
    );
  }
}

class _RendezvousPanel extends ConsumerStatefulWidget {
  @override
  ConsumerState<_RendezvousPanel> createState() => _RendezvousPanelState();
}

class _RendezvousPanelState extends ConsumerState<_RendezvousPanel> with SingleTickerProviderStateMixin {
  late AnimationController _pulseController;

  @override
  void initState() {
    super.initState();
    _pulseController = AnimationController(
      vsync: this,
      duration: const Duration(seconds: 2),
    )..repeat(reverse: true);
  }

  @override
  void dispose() {
    _pulseController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              const Text(
                'Relay Negotiation',
                style: TextStyle(color: HyfaeColors.text, fontSize: 16, fontWeight: FontWeight.bold),
              ),
              const Spacer(),
              FadeTransition(
                opacity: _pulseController,
                child: Container(
                  width: 8,
                  height: 8,
                  decoration: const BoxDecoration(
                    color: HyfaeColors.accent,
                    shape: BoxShape.circle,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 16),
          _StatusRow(label: 'Relay Address', value: 'hyfae-relay-v2.onion'),
          _StatusRow(label: 'Connection', value: 'Authenticating...', isPending: true),
          _StatusRow(label: 'Sync Status', value: 'Bootstrap'),
          const SizedBox(height: 20),
          SizedBox(
            width: double.infinity,
            child: FilledButton.tonal(
              onPressed: () => ref.read(relayNegotiationsProvider.notifier).triggerBootstrap(),
              child: const Text('Bootstrap Relay'),
            ),
          ),
        ],
      ),
    );
  }
}

class _StatusRow extends StatelessWidget {
  const _StatusRow({required this.label, required this.value, this.isPending = false});

  final String label;
  final String value;
  final bool isPending;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          Text(label, style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 12)),
          Text(
            value,
            style: TextStyle(
              color: isPending ? HyfaeColors.amber : HyfaeColors.textDim,
              fontSize: 12,
              fontWeight: FontWeight.w500,
            ),
          ),
        ],
      ),
    );
  }
}

class _NegotiationTile extends StatelessWidget {
  const _NegotiationTile({required this.negotiation});

  final NegotiationStatus negotiation;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Row(
        children: [
          const Icon(Icons.sync_alt, size: 16, color: HyfaeColors.accent),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  negotiation.friendNickname,
                  style: const TextStyle(color: HyfaeColors.text, fontSize: 14, fontWeight: FontWeight.bold),
                ),
                Text(
                  '${negotiation.proposedRelays.length} relays proposed',
                  style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
                ),
              ],
            ),
          ),
          Text(
            negotiation.status.name.toUpperCase(),
            style: const TextStyle(color: HyfaeColors.accent, fontSize: 10, fontWeight: FontWeight.bold),
          ),
        ],
      ),
    );
  }
}
