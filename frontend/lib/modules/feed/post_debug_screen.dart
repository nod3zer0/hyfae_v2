import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/theme/app_theme.dart';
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
    // v3 has no post.debug op; the raw-event view backs onto post.get.
    // The note's Raw field (the signed wire form, exactly as published)
    // is what this screen exists to show.
    final payload = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.postModule,
          operation: BackendEndpoints.postGet,
          payload: <String, Object?>{
            'postId': widget.postId,
            '_priority': 'interactive',
          },
        );
    return payload;
  }

  void _copyToClipboard(String text) {
    Clipboard.setData(ClipboardData(text: text));
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(AppLocalizations.of(context).debugCopiedToClipboard),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.debugRawEventTitle)),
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
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: <Widget>[
                  Text(
                    l10n.debugLoadError(snapshot.error.toString()),
                    style: const TextStyle(color: Colors.redAccent),
                    textAlign: TextAlign.center,
                  ),
                  const SizedBox(height: HyfaeTokens.space2),
                  TextButton(
                    onPressed: () {
                      setState(() {
                        _future = _load();
                      });
                    },
                    child: Text(l10n.commonRetry),
                  ),
                ],
              ),
            );
          }

          final payload = snapshot.data!;
          // post.get wraps the note as post.note inside PostWithEngagement.
          final outer =
              (payload['post'] as Map?)?.cast<String, Object?>() ?? {};
          final note = (outer['note'] as Map?)?.cast<String, Object?>() ?? {};

          // The note's Raw field is the signed wire form. Go marshals the
          // []byte as base64, so decode it back to JSON text first.
          final rawB64 = note['Raw']?.toString();
          dynamic rawEvent;
          if (rawB64 != null && rawB64.isNotEmpty) {
            String rawJson;
            try {
              rawJson = utf8.decode(const Base64Decoder().convert(rawB64));
            } on FormatException {
              // Already plain JSON text, not base64.
              rawJson = rawB64;
            }
            try {
              rawEvent = const JsonDecoder().convert(rawJson);
            } on FormatException {
              rawEvent = rawJson;
            }
          }
          final eventJson = rawEvent == null
              ? l10n.debugNoRawEventStored
              : const JsonEncoder.withIndent('  ').convert(rawEvent);
          final media =
              (note['Media'] as List?)?.whereType<Map>().toList() ?? const [];

          return ListView(
            padding: const EdgeInsets.all(16),
            children: [
              _SectionHeader(
                title: l10n.debugNostrEventSection,
                trailing: IconButton(
                  icon: const Icon(
                    Icons.copy,
                    size: 16,
                    color: HyfaeColors.textMuted,
                  ),
                  onPressed: () => _copyToClipboard(eventJson),
                ),
              ),
              _CodeBlock(text: eventJson),
              const SizedBox(height: 16),
              _SectionHeader(title: l10n.debugInfoSection),
              _DebugRow(
                label: l10n.debugKindLabel,
                value: note['Kind']?.toString() ?? '',
              ),
              _DebugRow(
                label: l10n.debugAuthorLabel,
                value:
                    ((note['Author'] as Map?)?['Node'] as Map?)?['Pubkey']
                        ?.toString() ??
                    '',
              ),
              _DebugRow(
                label: l10n.debugTagsLabel,
                value: (note['Tags'] as List?)?.join(', ') ?? '',
              ),
              if (media.isNotEmpty) ...[
                const SizedBox(height: 12),
                Text(
                  l10n.debugMediaSection,
                  style: const TextStyle(
                    color: HyfaeColors.textDim,
                    fontSize: 11,
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(height: 6),
                for (final m in media)
                  _MediaDebugCard(media: m.cast<String, Object?>()),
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
        style: const TextStyle(
          color: HyfaeColors.text,
          fontSize: 11,
          fontFamily: 'monospace',
          height: 1.4,
        ),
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
            child: Text(
              label,
              style: const TextStyle(
                color: HyfaeColors.textMuted,
                fontSize: 11,
              ),
            ),
          ),
          Expanded(
            child: SelectableText(
              value,
              style: const TextStyle(
                color: HyfaeColors.text,
                fontSize: 11,
                fontFamily: 'monospace',
              ),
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
    final AppLocalizations l10n = AppLocalizations.of(context);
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
          // sha256/cid/mime/url deliberately stay hardcoded: they mirror
          // the media record's own JSON field names, so a translated
          // label would no longer match the data beside it.
          _DebugRow(label: 'sha256', value: media['sha256']?.toString() ?? ''),
          _DebugRow(label: 'cid', value: media['cid']?.toString() ?? ''),
          _DebugRow(label: 'mime', value: media['mimeType']?.toString() ?? ''),
          _DebugRow(
            label: l10n.debugDimensionsLabel,
            value: '${media['width'] ?? '?'}x${media['height'] ?? '?'}',
          ),
          _DebugRow(label: 'url', value: media['url']?.toString() ?? '(none)'),
          _DebugRow(
            label: l10n.debugFallbackLabel,
            value: (media['fallbackUrls'] as List? ?? const []).isEmpty
                ? '(none)'
                : (media['fallbackUrls'] as List).join(', '),
          ),
        ],
      ),
    );
  }
}
