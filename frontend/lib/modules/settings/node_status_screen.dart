import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/providers/relay_list_provider.dart';

class NodeStatusScreen extends ConsumerWidget {
  const NodeStatusScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    
    return Scaffold(
      appBar: AppBar(title: const Text('Node Status')),
      body: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          const Text(
            'Connected Relays',
            style: TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 12,
              fontWeight: FontWeight.bold,
              letterSpacing: 0.5,
            ),
          ),
          const SizedBox(height: 12),
          _ActiveRelayList(),
          const SizedBox(height: 24),
        ],
      ),
    );
  }
}

class _ActiveRelayList extends ConsumerStatefulWidget {
  @override
  ConsumerState<_ActiveRelayList> createState() => _ActiveRelayListState();
}

class _ActiveRelayListState extends ConsumerState<_ActiveRelayList> {
  final TextEditingController _controller = TextEditingController();

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  void _addRelay() {
    final url = _controller.text.trim();
    if (url.isNotEmpty) {
      ref.read(relayListProvider.notifier).addRelay(url);
      _controller.clear();
    }
  }

  @override
  Widget build(BuildContext context) {
    final relaysAsync = ref.watch(relayListProvider);
    
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Column(
        children: [
          relaysAsync.when(
            data: (relays) {
              if (relays.isEmpty) {
                return const Padding(
                  padding: EdgeInsets.symmetric(vertical: 8),
                  child: Text("No connected relays found natively.", style: TextStyle(color: HyfaeColors.textMuted, fontSize: 12)),
                );
              }
              return Column(
                children: relays.map((r) => ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  title: Text(r.url, style: const TextStyle(color: HyfaeColors.text, fontSize: 14)),
                  subtitle: Text(r.isCustom ? "Custom Relay" : "Bootstrapped Relay", style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 11)),
                  trailing: IconButton(
                    icon: const Icon(Icons.delete_outline, color: Colors.redAccent, size: 18),
                    onPressed: () => ref.read(relayListProvider.notifier).removeRelay(r.url),
                  ),
                )).toList(),
              );
            },
            loading: () => const Center(child: CircularProgressIndicator(color: HyfaeColors.accent)),
            error: (err, st) => Text('Error: $err', style: const TextStyle(color: Colors.redAccent)),
          ),
          const Divider(color: HyfaeColors.border),
          Row(
            children: [
               Expanded(
                 child: TextField(
                   controller: _controller,
                   decoration: const InputDecoration(
                     hintText: 'wss://relay.example.com',
                     isDense: true,
                     border: InputBorder.none,
                     hintStyle: TextStyle(fontSize: 13, color: HyfaeColors.textMuted),
                   ),
                   style: const TextStyle(color: HyfaeColors.text, fontSize: 13),
                   onSubmitted: (_) => _addRelay(),
                 ),
               ),
               IconButton(
                 icon: const Icon(Icons.add_circle_outline, color: HyfaeColors.accent),
                 onPressed: _addRelay,
               )
            ]
          ),
        ]
      )
    );
  }
}




