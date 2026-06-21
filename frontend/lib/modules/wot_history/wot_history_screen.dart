import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../shared/engine_provider.dart';

class WoTHistoryScreen extends ConsumerStatefulWidget {
  const WoTHistoryScreen({super.key});

  @override
  ConsumerState<WoTHistoryScreen> createState() => _WoTHistoryScreenState();
}

class _WoTHistoryScreenState extends ConsumerState<WoTHistoryScreen> {
  List<dynamic> _evaluations = [];
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _fetchEvaluations();
  }

  Future<void> _fetchEvaluations() async {
    setState(() => _loading = true);

    try {
      final engine = ref.read(engineProvider);
      final subscription = engine.events.listen(_onEvent);

      await engine.send(EngineRequest(
        requestId: DateTime.now().millisecondsSinceEpoch,
        module: 'network',
        operation: 'trust.get_my_evaluations',
        type: EngineOperationType.query,
        payload: {},
      ));

      // Wait for response
      await Future.delayed(const Duration(seconds: 2));
      subscription.cancel();

      if (mounted && _loading) {
        setState(() => _loading = false);
      }
    } catch (e) {
      debugPrint('Failed to fetch evaluations: $e');
      setState(() => _loading = false);
    }
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'network') return;
    if (event.operation != 'trust.get_my_evaluations') return;

    if (event.type == 'result' && event.payload['items'] != null) {
      setState(() {
        _evaluations = event.payload['items'] as List<dynamic>;
        _loading = false;
      });
    }
  }

  String _formatTimestamp(int? timestamp) {
    if (timestamp == null) return '';
    final date = DateTime.fromMillisecondsSinceEpoch(timestamp * 1000);
    final now = DateTime.now();
    final diff = now.difference(date);

    if (diff.inDays > 0) {
      return '${diff.inDays}d ago';
    }
    if (diff.inHours > 0) {
      return '${diff.inHours}h ago';
    }
    if (diff.inMinutes > 0) {
      return '${diff.inMinutes}m ago';
    }
    return 'just now';
  }

  Color _getScoreColor(double score) {
    if (score >= 4.0) return HyfaeColors.accent;
    if (score >= 2.5) return HyfaeColors.amber;
    return HyfaeColors.red;
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('My Evaluations'),
      ),
      body: _loading
          ? const Center(
              child: CircularProgressIndicator(color: HyfaeColors.accent),
            )
          : _evaluations.isEmpty
              ? Center(
                  child: Column(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      Icon(
                        Icons.compass_calibration_outlined,
                        size: 64,
                        color: HyfaeColors.textMuted,
                      ),
                      const SizedBox(height: 16),
                      Text(
                        'No evaluations yet',
                        style: TextStyle(
                          color: HyfaeColors.textDim,
                          fontSize: 16,
                        ),
                      ),
                      const SizedBox(height: 8),
                      Text(
                        'Rate posts using the Trust Compass\nto see your evaluation history here.',
                        textAlign: TextAlign.center,
                        style: TextStyle(
                          color: HyfaeColors.textMuted,
                          fontSize: 12,
                        ),
                      ),
                    ],
                  ),
                )
              : ListView.builder(
                  padding: const EdgeInsets.all(12),
                  itemCount: _evaluations.length,
                  itemBuilder: (context, index) {
                    final eval = _evaluations[index] as Map<String, dynamic>;
                    final double score = ((eval['weight'] as num?)?.toDouble() ?? 0.5) * 5.0;
                    final String tag = eval['tag']?.toString() ?? 'general';
                    final String? note = eval['note']?.toString();
                    final String? postContent = eval['postContent']?.toString();
                    final String subjectPub = eval['subjectPub']?.toString() ?? '';
                    final int? evaluatedAt = eval['evaluatedAt'] as int?;

                    return Container(
                      margin: const EdgeInsets.only(bottom: 12),
                      padding: const EdgeInsets.all(16),
                      decoration: BoxDecoration(
                        color: HyfaeColors.card,
                        borderRadius: BorderRadius.circular(10),
                        border: Border.all(color: HyfaeColors.border, width: 0.5),
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Row(
                                      children: [
                                        Icon(
                                          Icons.star,
                                          size: 16,
                                          color: _getScoreColor(score),
                                        ),
                                        const SizedBox(width: 4),
                                        Text(
                                          '${score.toStringAsFixed(1)} / 5.0',
                                          style: const TextStyle(
                                            color: HyfaeColors.text,
                                            fontSize: 14,
                                            fontWeight: FontWeight.w600,
                                          ),
                                        ),
                                      ],
                                    ),
                                    const SizedBox(height: 4),
                                    Container(
                                      padding: const EdgeInsets.symmetric(
                                        horizontal: 8,
                                        vertical: 2,
                                      ),
                                      decoration: BoxDecoration(
                                        color: HyfaeColors.spore,
                                        borderRadius: BorderRadius.circular(4),
                                        border: Border.all(
                                          color: HyfaeColors.border,
                                          width: 0.5,
                                        ),
                                      ),
                                      child: Text(
                                        '#$tag',
                                        style: const TextStyle(
                                          color: HyfaeColors.accent,
                                          fontSize: 10,
                                          fontFamily: 'monospace',
                                        ),
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                              Text(
                                _formatTimestamp(evaluatedAt),
                                style: const TextStyle(
                                  color: HyfaeColors.textMuted,
                                  fontSize: 10,
                                ),
                              ),
                            ],
                          ),
                          if (postContent != null && postContent.isNotEmpty) ...[
                            const SizedBox(height: 12),
                            const Divider(color: HyfaeColors.border),
                            const SizedBox(height: 8),
                            Text(
                              postContent.length > 150
                                  ? '${postContent.substring(0, 150)}...'
                                  : postContent,
                              style: const TextStyle(
                                color: HyfaeColors.textDim,
                                fontSize: 12,
                              ),
                              maxLines: 3,
                              overflow: TextOverflow.ellipsis,
                            ),
                          ],
                          if (note != null && note.isNotEmpty) ...[
                            const SizedBox(height: 8),
                            Container(
                              padding: const EdgeInsets.all(8),
                              decoration: BoxDecoration(
                                color: HyfaeColors.spore,
                                borderRadius: BorderRadius.circular(6),
                                border: Border.all(
                                  color: HyfaeColors.border,
                                  width: 0.5,
                                ),
                              ),
                              child: Row(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  const Icon(
                                    Icons.note_outlined,
                                    size: 14,
                                    color: HyfaeColors.textMuted,
                                  ),
                                  const SizedBox(width: 6),
                                  Expanded(
                                    child: Text(
                                      note,
                                      style: const TextStyle(
                                        color: HyfaeColors.textDim,
                                        fontSize: 11,
                                      ),
                                    ),
                                  ),
                                ],
                              ),
                            ),
                          ],
                          const SizedBox(height: 8),
                          Row(
                            children: [
                              Icon(
                                Icons.person_outline,
                                size: 12,
                                color: HyfaeColors.textMuted,
                              ),
                              const SizedBox(width: 4),
                              Text(
                                '${subjectPub.substring(0, 8)}...',
                                style: const TextStyle(
                                  color: HyfaeColors.textMuted,
                                  fontSize: 10,
                                  fontFamily: 'monospace',
                                ),
                              ),
                            ],
                          ),
                        ],
                      ),
                    );
                  },
                ),
    );
  }
}
