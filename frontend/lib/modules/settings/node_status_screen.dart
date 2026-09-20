import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/providers/relay_list_provider.dart';
import '../../shared/providers/coverage_provider.dart';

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
          const Text(
            'Relay Intelligence',
            style: TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 12,
              fontWeight: FontWeight.bold,
              letterSpacing: 0.5,
            ),
          ),
          const SizedBox(height: 12),
          _CoverageSection(),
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

  /// Runs a relay mutation, surfacing any rejection.
  ///
  /// The provider methods now await the engine's reply and throw on error, so
  /// a fire-and-forget call would leave the rejection as an unhandled async
  /// exception. Previously they never failed at all — the request was fired
  /// unawaited, so a backend that rejected it produced no error, no log and no
  /// visible change.
  Future<void> _mutate(
    String action,
    Future<void> Function(RelayListNotifier notifier) op,
  ) async {
    try {
      await op(ref.read(relayListProvider.notifier));
    } on Object catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Could not $action: $e')),
      );
    }
  }

  Future<void> _addRelay() async {
    final url = _controller.text.trim();
    if (url.isEmpty) return;

    // Cleared only on success, so a typo can be corrected in place.
    await _mutate('add relay', (n) async {
      await n.addRelay(url);
      if (mounted) _controller.clear();
    });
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
                children: relays.map((r) {
                  final enabled = !r.disabled;
                  return ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  title: Row(
                    children: [
                      Expanded(
                        child: Text(
                          r.url,
                          style: TextStyle(
                            color: enabled ? HyfaeColors.text : HyfaeColors.textMuted,
                            fontSize: 14,
                            decoration: r.disabled ? TextDecoration.lineThrough : null,
                          ),
                        ),
                      ),
                      _RelayTypeBadge(relayType: r.relayType),
                      const SizedBox(width: 4),
                      _ProvenanceBadge(source: r.source),
                    ],
                  ),
                  subtitle: Text(
                    r.source == 'pinned'
                        ? (r.disabled ? 'Pinned - disabled' : 'Pinned relay')
                        : r.source == 'fallback'
                            ? (r.disabled ? 'Bootstrap fallback - disabled' : 'Bootstrap fallback relay')
                            : (r.disabled ? 'Discovered - disabled' : 'Discovered relay'),
                    style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 11),
                  ),
                  trailing: PopupMenuButton<String>(
                    icon: const Icon(Icons.more_vert, color: HyfaeColors.textMuted, size: 18),
                    color: HyfaeColors.card,
                    onSelected: (value) {
                      switch (value) {
                        case 'delete':
                          _mutate('remove relay', (n) => n.removeRelay(r.url));
                        case 'toggle':
                          _mutate(
                            r.disabled ? 'enable relay' : 'disable relay',
                            (n) => n.setRelayEnabled(r.url, !r.disabled),
                          );
                        default:
                          _mutate('set relay type', (n) => n.setRelayType(r.url, value));
                      }
                    },
                    itemBuilder: (context) => [
                      PopupMenuItem(
                        value: 'toggle',
                        child: Text(
                          r.disabled ? 'Enable' : 'Disable',
                          style: const TextStyle(color: HyfaeColors.text, fontSize: 13),
                        ),
                      ),
                      const PopupMenuItem(value: 'general', child: Text('General', style: TextStyle(color: HyfaeColors.text, fontSize: 13))),
                      const PopupMenuItem(value: 'inbox', child: Text('Inbox (read)', style: TextStyle(color: HyfaeColors.text, fontSize: 13))),
                      const PopupMenuItem(value: 'outbox', child: Text('Outbox (write)', style: TextStyle(color: HyfaeColors.text, fontSize: 13))),
                      const PopupMenuDivider(),
                      const PopupMenuItem(value: 'delete', child: Text('Remove', style: TextStyle(color: Colors.redAccent, fontSize: 13))),
                    ],
                  ),
                );}).toList(),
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

class _CoverageSection extends ConsumerWidget {
  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final coverageAsync = ref.watch(coverageProvider);

    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: coverageAsync.when(
        data: (coverage) {
          if (coverage.totalFollows == 0) {
            return const Text(
              'Follow people to see relay coverage.',
              style: TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
            );
          }
          final pct = (coverage.coverageRatio * 100).toStringAsFixed(0);
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Text(
                      'Reachable: ${coverage.reachableFollows}/${coverage.totalFollows} follows ($pct%)',
                      style: const TextStyle(color: HyfaeColors.text, fontSize: 14),
                    ),
                  ),
                  TextButton(
                    onPressed: () => ref.invalidate(coverageProvider),
                    child: const Text('Refresh', style: TextStyle(fontSize: 12)),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              ClipRRect(
                borderRadius: BorderRadius.circular(4),
                child: LinearProgressIndicator(
                  value: coverage.coverageRatio,
                  backgroundColor: HyfaeColors.border,
                  valueColor: AlwaysStoppedAnimation<Color>(
                    coverage.coverageRatio > 0.8 ? Colors.green : coverage.coverageRatio > 0.5 ? Colors.orange : Colors.red,
                  ),
                  minHeight: 6,
                ),
              ),
              if (coverage.perRelay.isNotEmpty) ...[
                const SizedBox(height: 12),
                ...coverage.perRelay.map((r) => Padding(
                  padding: const EdgeInsets.only(bottom: 4),
                  child: Row(
                    children: [
                      Expanded(
                        child: Text(
                          r.relayUrl,
                          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 11),
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                      Text(
                        '${r.coveredCount} covers (${r.uniqueCount} unique)',
                        style: const TextStyle(color: HyfaeColors.textDim, fontSize: 11),
                      ),
                    ],
                  ),
                )),
              ],
            ],
          );
        },
        loading: () => const Center(child: CircularProgressIndicator(color: HyfaeColors.accent)),
        error: (err, st) => Row(
          children: [
            Expanded(
              child: Text(
                'Coverage unavailable: $err',
                style: const TextStyle(color: Colors.redAccent, fontSize: 12),
              ),
            ),
            TextButton(
              onPressed: () => ref.invalidate(coverageProvider),
              child: const Text('Retry', style: TextStyle(fontSize: 12)),
            ),
          ],
        ),
      ),
    );
  }
}

class _ProvenanceBadge extends StatelessWidget {
  const _ProvenanceBadge({required this.source});
  final String source;

  @override
  Widget build(BuildContext context) {
    final (label, color) = switch (source) {
      'pinned' => ('PIN', HyfaeColors.accent),
      'fallback' => ('SEED', HyfaeColors.amber),
      _ => ('DSC', Colors.blueGrey),
    };

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.15),
        borderRadius: BorderRadius.circular(4),
        border: Border.all(color: color.withValues(alpha: 0.4), width: 0.5),
      ),
      child: Text(label, style: TextStyle(color: color, fontSize: 10, fontWeight: FontWeight.bold)),
    );
  }
}

class _RelayTypeBadge extends StatelessWidget {
  const _RelayTypeBadge({required this.relayType});
  final String relayType;

  @override
  Widget build(BuildContext context) {
    final (label, color) = switch (relayType) {
      'inbox' => ('IN', Colors.green),
      'outbox' => ('OUT', Colors.orange),
      'topic' => ('TOPIC', Colors.blue),
      _ => ('GEN', HyfaeColors.textMuted),
    };

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.15),
        borderRadius: BorderRadius.circular(4),
        border: Border.all(color: color.withValues(alpha: 0.4), width: 0.5),
      ),
      child: Text(label, style: TextStyle(color: color, fontSize: 10, fontWeight: FontWeight.bold)),
    );
  }
}
