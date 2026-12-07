import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/engine_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart';

/// The upload outbox (wasm-e2e ticket 02's store->respond reorder): the
/// put's mirror fan-out runs in the background, so the composer stops
/// waiting for it — and THIS screen is where the reader watches what is
/// in flight. One row per put: pending (uploading), uploaded (the
/// mirror took it), failed (retry from here), canceled (dropped; the
/// local blob is the reader's either way).
///
/// The design rule the screen shares with media_transport_screen: a
/// failed load must never blank the view into a false "nothing
/// uploading", and every action is the engine's own op (outbox.retry /
/// outbox.cancel) — no app-side state that could drift from the store.
class UploadOutboxScreen extends ConsumerStatefulWidget {
  const UploadOutboxScreen({super.key});

  @override
  ConsumerState<UploadOutboxScreen> createState() =>
      _UploadOutboxScreenState();
}

class _UploadOutboxScreenState extends ConsumerState<UploadOutboxScreen> {
  List<Map<String, dynamic>> _rows = const [];
  int _pending = 0;
  bool _loaded = false;
  String? _loadError;
  final Set<String> _busy = {}; // cids with an op in flight

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final evt = await ref.read(engineProvider).request(
            module: BackendEndpoints.mediaModule,
            operation: BackendEndpoints.mediaOutboxList,
            type: EngineOperationType.query,
            payload: {'limit': 50},
          );
      final rows = (evt.payload['rows'] as List?) ?? const [];
      _rows = rows.whereType<Map>().map((m) => m.cast<String, dynamic>()).toList();
      _pending = (evt.payload['pendingCount'] as num?)?.toInt() ?? 0;
      if (mounted) {
        setState(() {
          _loaded = true;
          _loadError = null;
        });
      }
    } catch (e) {
      debugPrint('outbox.list: $e');
      if (mounted) setState(() => _loadError = e.toString());
    }
  }

  Future<void> _op(String cid, String operation) async {
    setState(() => _busy.add(cid));
    try {
      await ref.read(engineProvider).request(
            module: BackendEndpoints.mediaModule,
            operation: operation,
            type: EngineOperationType.command,
            payload: {'cid': cid},
          );
      await _load();
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('$e')),
        );
      }
    } finally {
      if (mounted) setState(() => _busy.remove(cid));
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(
        title: Text(_pending > 0
            ? '${l10n.uploadOutboxTitle} ($_pending)'
            : l10n.uploadOutboxTitle),
      ),
      body: _loadError != null
          ? Center(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text('$_loadError',
                      style: const TextStyle(color: HyfaeColors.red),
                      textAlign: TextAlign.center),
                  const SizedBox(height: HyfaeTokens.space3),
                  FilledButton(
                    onPressed: _load,
                    child: Text(l10n.commonRetry),
                  ),
                ],
              ),
            )
          : !_loaded
              ? const Center(child: CircularProgressIndicator())
              : _rows.isEmpty
                  ? Center(
                      child: Text(l10n.uploadOutboxEmpty,
                          style: const TextStyle(color: HyfaeColors.textDim)),
                    )
                  : RefreshIndicator(
                      onRefresh: _load,
                      child: ListView.builder(
                        padding:
                            const EdgeInsets.all(HyfaeTokens.space3),
                        itemCount: _rows.length,
                        itemBuilder: (context, index) {
                          final row = _rows[index];
                          return _OutboxTile(
                            row: row,
                            busy: _busy.contains(row['cid']?.toString()),
                            onRetry: () => _op(row['cid'].toString(),
                                BackendEndpoints.mediaOutboxRetry),
                            onCancel: () => _op(row['cid'].toString(),
                                BackendEndpoints.mediaOutboxCancel),
                          );
                        },
                      ),
                    ),
    );
  }
}

class _OutboxTile extends StatelessWidget {
  const _OutboxTile({
    required this.row,
    required this.busy,
    required this.onRetry,
    required this.onCancel,
  });

  final Map<String, dynamic> row;
  final bool busy;
  final VoidCallback onRetry;
  final VoidCallback onCancel;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final cid = row['cid']?.toString() ?? '';
    final state = row['state']?.toString() ?? '';
    final url = row['url']?.toString() ?? '';
    final error = row['lastError']?.toString() ?? '';

    final (icon, color, label) = switch (state) {
      'pending' => (
          Icons.cloud_upload_outlined,
          HyfaeColors.accent,
          l10n.uploadOutboxStatePending
        ),
      'uploaded' => (
          Icons.cloud_done_outlined,
          HyfaeColors.accent,
          l10n.uploadOutboxStateUploaded
        ),
      'failed' => (
          Icons.cloud_off_outlined,
          HyfaeColors.red,
          l10n.uploadOutboxStateFailed
        ),
      'canceled' => (
          Icons.cancel_outlined,
          HyfaeColors.textDim,
          l10n.uploadOutboxStateCanceled
        ),
      _ => (Icons.help_outline, HyfaeColors.textDim, state),
    };

    return ListTile(
      leading: Icon(icon, color: color),
      title: Text(
        shortPubkey(row['sha256']?.toString() ?? cid),
        style: HyfaeText.bodySmall,
      ),
      subtitle: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(label,
              style: TextStyle(color: color, fontSize: 12)),
          if (error.isNotEmpty)
            Text(error,
                style: const TextStyle(
                    color: HyfaeColors.red, fontSize: 11),
                maxLines: 2,
                overflow: TextOverflow.ellipsis),
          if (url.isNotEmpty && state == 'uploaded')
            Text(url,
                style: const TextStyle(
                    color: HyfaeColors.textDim, fontSize: 11),
                maxLines: 1,
                overflow: TextOverflow.ellipsis),
        ],
      ),
      // Actions only where they mean something: retry on failed, cancel
      // on pending. Uploaded and canceled rows are history.
      trailing: state == 'failed' && !busy
          ? IconButton(
              icon: const Icon(Icons.refresh),
              tooltip: l10n.uploadOutboxRetry,
              onPressed: onRetry,
            )
          : state == 'pending' && !busy
              ? IconButton(
                  icon: const Icon(Icons.cancel_outlined),
                  tooltip: l10n.uploadOutboxCancel,
                  onPressed: onCancel,
                )
              : busy
                  ? const SizedBox(
                      width: 16,
                      height: 16,
                      child: CircularProgressIndicator(strokeWidth: 2))
                  : null,
    );
  }

}
