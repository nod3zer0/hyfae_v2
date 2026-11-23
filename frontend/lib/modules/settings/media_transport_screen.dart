import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../shared/engine_provider.dart';
import '../../shared/theme/app_theme.dart';

/// The media transport settings: the BUD-02 mirror (Blossom) attachments
/// upload to, and the TURN relays cross-network media pairs fall back to.
/// Both ride the engine's persisted transport config (media.transport.get
/// /set); the mirror applies on the next put, TURN on the next boot —
/// the leg's ICE list is built at engine boot.
class MediaTransportScreen extends ConsumerStatefulWidget {
  const MediaTransportScreen({super.key});

  @override
  ConsumerState<MediaTransportScreen> createState() =>
      _MediaTransportScreenState();
}

class _MediaTransportScreenState extends ConsumerState<MediaTransportScreen> {
  final TextEditingController _blossom = TextEditingController();
  final TextEditingController _turn = TextEditingController();
  bool _loaded = false;
  bool _saving = false;
  String? _saved;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final evt = await EngineHelper.sendRequest(
        engine: ref.read(engineProvider),
        module: 'media',
        operation: 'transport.get',
        type: EngineOperationType.query,
      );
      final cfg = evt.payload;
      _blossom.text = (cfg['blossomServer'] ?? '').toString();
      final turn = (cfg['turnUrls'] as List?) ?? const [];
      _turn.text = turn.join('\n');
    } catch (e) {
      debugPrint('transport.get: $e');
    }
    if (mounted) setState(() => _loaded = true);
  }

  Future<void> _save() async {
    setState(() => _saving = true);
    final blossom = _blossom.text.trim();
    final turn = _turn.text
        .split('\n')
        .map((l) => l.trim())
        .where((l) => l.isNotEmpty)
        .toList();
    try {
      await EngineHelper.sendRequest(
        engine: ref.read(engineProvider),
        module: 'media',
        operation: 'transport.set',
        type: EngineOperationType.command,
        payload: {'blossomServer': blossom, 'turnUrls': turn},
      );
      if (mounted) {
        setState(() {
          _saved = DateTime.now().toIso8601String().substring(11, 19);
          _saving = false;
        });
      }
    } catch (e) {
      if (mounted) {
        setState(() => _saving = false);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('$e')),
        );
      }
    }
  }

  @override
  void dispose() {
    _blossom.dispose();
    _turn.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.mediaTransportTitle)),
      body: !_loaded
          ? const Center(child: CircularProgressIndicator())
          : ListView(
              padding: const EdgeInsets.all(HyfaeTokens.space4),
              children: [
                Text(
                  l10n.mediaTransportBlossomTitle,
                  style: const TextStyle(
                    color: HyfaeColors.textDim,
                    fontSize: 12,
                    fontWeight: FontWeight.w600,
                    letterSpacing: 0.5,
                  ),
                ),
                const SizedBox(height: HyfaeTokens.space2),
                TextField(
                  controller: _blossom,
                  decoration: InputDecoration(
                    hintText: l10n.mediaTransportBlossomHint,
                    isDense: true,
                  ),
                ),
                const SizedBox(height: HyfaeTokens.space2),
                Text(
                  l10n.mediaTransportBlossomHint,
                  style: const TextStyle(color: HyfaeColors.textDim, fontSize: 12),
                ),
                const SizedBox(height: HyfaeTokens.space6),
                Text(
                  l10n.mediaTransportTurnTitle,
                  style: const TextStyle(
                    color: HyfaeColors.textDim,
                    fontSize: 12,
                    fontWeight: FontWeight.w600,
                    letterSpacing: 0.5,
                  ),
                ),
                const SizedBox(height: HyfaeTokens.space2),
                TextField(
                  controller: _turn,
                  maxLines: 4,
                  decoration: InputDecoration(
                    hintText: l10n.mediaTransportTurnHint,
                    isDense: true,
                  ),
                ),
                const SizedBox(height: HyfaeTokens.space2),
                Text(
                  l10n.mediaTransportTurnHint,
                  style: const TextStyle(color: HyfaeColors.textDim, fontSize: 12),
                ),
                const SizedBox(height: HyfaeTokens.space6),
                FilledButton(
                  onPressed: _saving ? null : _save,
                  child: Text(_saving
                      ? l10n.mediaTransportSaving
                      : l10n.mediaTransportSave),
                ),
                if (_saved != null)
                  Padding(
                    padding: const EdgeInsets.only(top: HyfaeTokens.space2),
                    child: Text(
                      '${l10n.mediaTransportSaved} $_saved (TURN: ${l10n.mediaTransportTurnNextBoot})',
                      style: const TextStyle(
                        color: HyfaeColors.textDim,
                        fontSize: 12,
                      ),
                    ),
                  ),
              ],
            ),
    );
  }
}
