import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// Shows the reconstructed raw Nostr event behind a post plus resolution
/// debug info (WoT score, reply/quote targets, per-attachment CID/sha256/
/// resolved URL) — for diagnosing exactly the kind of "why didn't this
/// media/tag/route resolve as expected" question that's come up repeatedly
/// while building the P2P swarm features.
class PostDebugScreen extends ConsumerStatefulWidget {
  const PostDebugScreen({super.key, required this.postId});

  final String postId;

  @override
  ConsumerState<PostDebugScreen> createState() => _PostDebugScreenState();
}

class _PostDebugScreenState extends ConsumerState<PostDebugScreen> {
  late Future<Map<String, Object?>> _future;

  @override
  void initState() {
    super.initState();
    _future = _load();
  }

  Future<Map<String, Object?>> _load() async {
    final engine = ref.read(engineProvider);
    final event = await EngineHelper.sendRequest(
      engine: engine,
      module: 'twitter',
      operation: BackendEndpoints.twitterPostDebug,
      type: EngineOperationType.query,
      payload: {'postId': widget.postId},
    );
    if (event.type == 'error') {
      throw Exception(event.payload['message']?.toString() ?? 'post.debug failed');
    }
    return event.payload;
  }

  void _copyToClipboard(String text) {
    Clipboard.setData(ClipboardData(text: text));
    ScaffoldMessenger.of(context).showSnackBar(
      const SnackBar(content: Text('Copied to clipboard')),
    );
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Raw Event')),
      body: FutureBuilder<Map<String, Object?>>(
        future: _future,
        builder: (context, snapshot) {
          if (snapshot.connectionState != ConnectionState.done) {
            return const Center(
              child: CircularProgressIndicator(color: HyfaeColors.accent),
            );
          }
          if (snapshot.hasError) {
            return Center(
              child: Text(
                'Error: ${snapshot.error}',
                style: const TextStyle(color: Colors.redAccent),
              ),
            );
          }

          final payload = snapshot.data!;
          final rawEvent = payload['event'];
          final debug = (payload['debug'] as Map?)?.cast<String, Object?>() ?? {};
          final eventJson = const JsonEncoder.withIndent('  ').convert(rawEvent);
          final media = (debug['media'] as List?)?.whereType<Map>().toList() ?? const [];

          return ListView(
            padding: const EdgeInsets.all(16),
            children: [
              _SectionHeader(
                title: 'Nostr Event',
                trailing: IconButton(
                  icon: const Icon(Icons.copy, size: 16, color: HyfaeColors.textMuted),
                  onPressed: () => _copyToClipboard(eventJson),
                ),
              ),
              _CodeBlock(text: eventJson),
              if (debug['note'] != null) ...[
                const SizedBox(height: 6),
                Text(
                  debug['note'].toString(),
                  style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10, fontStyle: FontStyle.italic),
                ),
              ],
              const SizedBox(height: 16),
              const _SectionHeader(title: 'Debug Info'),
              _DebugRow(label: 'WoT score', value: '${debug['wotScore'] ?? ''}'),
              if ((debug['replyTo'] as String?)?.isNotEmpty ?? false)
                _DebugRow(label: 'Reply to', value: debug['replyTo'].toString()),
              if ((debug['quotedEvent'] as String?)?.isNotEmpty ?? false)
                _DebugRow(label: 'Quoted event', value: debug['quotedEvent'].toString()),
              _DebugRow(
                label: 'Author p2p',
                value: (debug['authorMultiaddr'] as String?)?.isNotEmpty ?? false
                    ? debug['authorMultiaddr'].toString()
                    : '(none known)',
              ),
              if (media.isNotEmpty) ...[
                const SizedBox(height: 12),
                const Text(
                  'Media',
                  style: TextStyle(color: HyfaeColors.textDim, fontSize: 11, fontWeight: FontWeight.w600),
                ),
                const SizedBox(height: 6),
                for (final m in media) _MediaDebugCard(media: m.cast<String, Object?>()),
              ],
            ],
          );
        },
      ),
    );
  }
}

class _SectionHeader extends StatelessWidget {
  const _SectionHeader({required this.title, this.trailing});

  final String title;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: Row(
        children: [
          Expanded(
            child: Text(
              title,
              style: const TextStyle(
                color: HyfaeColors.textDim,
                fontSize: 12,
                fontWeight: FontWeight.w600,
                letterSpacing: 0.5,
              ),
            ),
          ),
          if (trailing != null) trailing!,
        ],
      ),
    );
  }
}

class _CodeBlock extends StatelessWidget {
  const _CodeBlock({required this.text});

  final String text;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: SelectableText(
        text,
        style: const TextStyle(color: HyfaeColors.text, fontSize: 11, fontFamily: 'monospace', height: 1.4),
      ),
    );
  }
}

class _DebugRow extends StatelessWidget {
  const _DebugRow({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 4),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 90,
            child: Text(label, style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 11)),
          ),
          Expanded(
            child: SelectableText(
              value,
              style: const TextStyle(color: HyfaeColors.text, fontSize: 11, fontFamily: 'monospace'),
            ),
          ),
        ],
      ),
    );
  }
}

class _MediaDebugCard extends StatelessWidget {
  const _MediaDebugCard({required this.media});

  final Map<String, Object?> media;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _DebugRow(label: 'sha256', value: media['sha256']?.toString() ?? ''),
          _DebugRow(label: 'cid', value: media['cid']?.toString() ?? ''),
          _DebugRow(label: 'mime', value: media['mimeType']?.toString() ?? ''),
          _DebugRow(label: 'size', value: '${media['fileSize'] ?? 0} bytes'),
          _DebugRow(label: 'url', value: media['url']?.toString() ?? '(none)'),
          _DebugRow(label: 'resolved', value: media['resolvedUrl']?.toString() ?? '(unresolved)'),
        ],
      ),
    );
  }
}
