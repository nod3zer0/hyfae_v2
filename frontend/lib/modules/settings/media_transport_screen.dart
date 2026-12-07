import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/engine_provider.dart';
import '../../shared/theme/app_theme.dart';

import '../../shared/utils/url_check.dart';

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
  // The engine's transport.get answered "off": the mirror is
  // deliberately disabled, which the field cannot say. Shown as its own
  // line; saving an empty field restores the default.
  bool _deliberatelyOff = false;
  // The failed-load state: the form stays hidden (blank fields must never
  // reach _save) until a retry lands the stored config. Retrying re-runs
  // _load rather than showing blanks as truth.
  String? _loadError;
  // The shape + reachability state per field: an invalid line refuses the
  // save; a ping's answer (latency or the error) shows under the field.
  String? _blossomInvalid;
  String? _turnInvalid;
  PingResult? _blossomPing;
  Map<String, PingResult> _turnPings = const <String, PingResult>{};
  bool _checking = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final evt = await ref.read(engineProvider).request(
        module: BackendEndpoints.mediaModule,
        operation: BackendEndpoints.mediaTransportGet,
        type: EngineOperationType.query,
      );
      final cfg = evt.payload;
      final String blossom = (cfg['blossomServer'] ?? '').toString();
      final turn = (cfg['turnUrls'] as List?) ?? const [];
      // The engine answers the RESOLVED config: a stored override, the
      // "off" sentinel, or the module's built-in defaults when nothing
      // is stored. The fields show exactly what is in effect — the
      // stored-only answer this replaced rendered blanks that silently
      // meant cdn.hzrd149.com, invisible to the reader. "off" is the
      // one state a plain field cannot express, so it gets its own
      // line and the field goes empty; saving an empty field restores
      // the default, never silence.
      _deliberatelyOff = blossom == 'off';
      _blossom.text = _deliberatelyOff ? '' : blossom;
      _turn.text = turn.join('\n');
      if (mounted) setState(() => _loaded = true);
    } catch (e) {
      // A failed load must not blank the fields and then let a save write
      // those blanks over the stored config — the settings screen's
      // overwrite-on-failed-load data loss. The form stays hidden until
      // the real values are in hand; the reader retries instead.
      debugPrint('transport.get: $e');
      if (mounted) setState(() => _loadError = e.toString());
    }
  }

  Future<void> _save() async {
    // The shape gate first: a typo committed here fails silently later —
    // the media pipeline's retries would hide it for days.
    final String? badBlossom = _blossom.text.trim().isEmpty
        ? null
        : UrlCheck.firstInvalid(_blossom.text, UrlCheck.blossom);
    final List<String> turnLines = UrlCheck.splitLines(_turn.text);
    final String? badTurn = UrlCheck.firstInvalid(_turn.text, UrlCheck.turn);
    if (badBlossom != null || badTurn != null) {
      setState(() {
        _blossomInvalid = badBlossom;
        _turnInvalid = badTurn;
      });
      return;
    }
    setState(() {
      _blossomInvalid = null;
      _turnInvalid = null;
      _saving = true;
    });
    final blossom = _blossom.text.trim();
    final turn = turnLines
        .toList();
    try {
      await ref.read(engineProvider).request(
        module: BackendEndpoints.mediaModule,
        operation: BackendEndpoints.mediaTransportSet,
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

  Future<void> _pingBlossom() async {
    setState(() => _checking = true);
    final String target = _blossom.text.trim();
    final PingResult r = await UrlCheck.ping(target);
    if (mounted) {
      setState(() {
        _blossomPing = r;
        _checking = false;
      });
    }
  }

  Future<void> _pingTurn() async {
    setState(() => _checking = true);
    final Map<String, PingResult> results = <String, PingResult>{};
    for (final String line in UrlCheck.splitLines(_turn.text)) {
      results[line] = await UrlCheck.ping(line);
    }
    if (mounted) {
      setState(() {
        _turnPings = results;
        _checking = false;
      });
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
      body: _loadError != null
          ? Center(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(
                    '$_loadError',
                    style: const TextStyle(color: HyfaeColors.red),
                    textAlign: TextAlign.center,
                  ),
                  const SizedBox(height: HyfaeTokens.space3),
                  FilledButton(
                    // A retry re-reads the stored config before the form is
                    // allowed to exist — a save from blank fields is the
                    // overwrite this screen must never do.
                    onPressed: () =>
                        setState(() {
                          _loadError = null;
                          _load();
                        }),
                    child: Text(l10n.commonRetry),
                  ),
                ],
              ),
            )
          : !_loaded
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
                Row(
                  children: <Widget>[
                    Expanded(
                      child: TextField(
                        controller: _blossom,
                        decoration: InputDecoration(
                          hintText: l10n.mediaTransportBlossomHint,
                          isDense: true,
                          errorText: _blossomInvalid == null
                              ? null
                              : l10n.urlShapeInvalid(_blossomInvalid!),
                        ),
                      ),
                    ),
                    IconButton(
                      icon: _checking
                          ? const SizedBox(
                              width: 16,
                              height: 16,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : const Icon(Icons.network_check),
                      tooltip: l10n.urlPingTooltip,
                      onPressed: _checking ? null : _pingBlossom,
                    ),
                  ],
                ),
                const SizedBox(height: HyfaeTokens.space2),
                if (_blossomPing != null)
                  Text(
                    _blossomPing!.reachable
                        ? l10n.urlReachable(_blossomPing!.ms)
                        : l10n.urlUnreachable('${_blossomPing!.error}'),
                    style: TextStyle(
                      color: _blossomPing!.reachable
                          ? HyfaeColors.accent
                          : HyfaeColors.red,
                      fontSize: 12,
                    ),
                  ),
                if (_deliberatelyOff)
                  Text(
                    l10n.mediaTransportBlossomOff,
                    style: const TextStyle(
                      color: HyfaeColors.red,
                      fontSize: 12,
                    ),
                  ),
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
                Row(
                  children: <Widget>[
                    Expanded(
                      child: TextField(
                        controller: _turn,
                        maxLines: 4,
                        decoration: InputDecoration(
                          hintText: l10n.mediaTransportTurnHint,
                          isDense: true,
                          errorText: _turnInvalid == null
                              ? null
                              : l10n.urlShapeInvalid(_turnInvalid!),
                        ),
                      ),
                    ),
                    IconButton(
                      icon: _checking
                          ? const SizedBox(
                              width: 16,
                              height: 16,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : const Icon(Icons.network_check),
                      tooltip: l10n.urlPingTooltip,
                      onPressed: _checking ? null : _pingTurn,
                    ),
                  ],
                ),
                const SizedBox(height: HyfaeTokens.space2),
                for (final MapEntry<String, PingResult> line
                    in _turnPings.entries)
                  Text(
                    line.value.reachable
                        ? '${line.key} — ${l10n.urlReachable(line.value.ms)}'
                        : '${line.key} — ${l10n.urlUnreachable('${line.value.error}')}',
                    style: TextStyle(
                      color: line.value.reachable
                          ? HyfaeColors.accent
                          : HyfaeColors.red,
                      fontSize: 12,
                    ),
                  ),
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
