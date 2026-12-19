import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../src/app/account_form_copy.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../shared/widgets/qr_image_safe.dart';

/// The encrypted-backup QR for enrolling another device: the same NIP-49
/// `ncryptsec` the file export hands out, rendered as a QR for a second
/// device to scan from the account gate's import form.
///
/// The password is chosen HERE, at export time, exactly as KeysSecurityScreen's
/// file export chooses one (ADR 0040: the backup password is not the sealing
/// passphrase). The QR carries only the sealed blob — the password never rides
/// the payload, or the encryption would be theater; the other device's reader
/// types it from the same paper/screen the code is shown on.
class DeviceQrScreen extends ConsumerStatefulWidget {
  const DeviceQrScreen({super.key});

  @override
  ConsumerState<DeviceQrScreen> createState() => _DeviceQrScreenState();
}

class _DeviceQrScreenState extends ConsumerState<DeviceQrScreen> {
  final TextEditingController _password = TextEditingController();
  bool _exporting = false;
  String? _ncryptsec;
  String? _reason;
  Object? _error;

  @override
  void dispose() {
    _password.dispose();
    super.dispose();
  }

  Future<void> _export() async {
    if (_password.text.isEmpty) return;
    setState(() {
      _exporting = true;
      _ncryptsec = null;
      _reason = null;
      _error = null;
    });
    try {
      final evt = await ref
          .read(engineProvider)
          .request(
            module: BackendEndpoints.identityModule,
            operation: BackendEndpoints.identityExportEncrypted,
            type: EngineOperationType.query,
            payload: <String, Object?>{
              // The backup's own password, not the account's sealing passphrase —
              // the same contract KeysSecurityScreen's file export rides.
              'password': _password.text,
            },
          );
      if (evt.type == 'error') {
        if (!mounted) return;
        setState(() {
          _error = evt.payload['message'] ?? evt.payload['reason'] ?? evt;
        });
        return;
      }
      final ncryptsec = (evt.payload['ncryptsec'] ?? '').toString();
      if (!mounted) return;
      setState(() {
        if (ncryptsec.isEmpty) {
          // A refusal in the payload (weak passphrase, corrupt key), not a
          // transport error — same reading as the file export.
          final Object? reason = evt.payload['reason'];
          _reason = reason == null
              ? null
              : accountFormCopy(
                  AppLocalizations.of(context),
                  reason.toString(),
                  forBackup: true,
                );
        } else {
          _ncryptsec = ncryptsec;
        }
      });
    } catch (e) {
      if (mounted) setState(() => _error = e);
    } finally {
      if (mounted) setState(() => _exporting = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final String? ncryptsec = _ncryptsec;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.deviceQrTitle)),
      body: ListView(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        children: [
          if (ncryptsec == null) ...[
            Text(l10n.deviceQrPasswordBody, style: HyfaeText.body),
            const SizedBox(height: HyfaeTokens.space3),
            TextField(
              controller: _password,
              obscureText: true,
              autocorrect: false,
              enableSuggestions: false,
              enabled: !_exporting,
              onSubmitted: (_) => _export(),
              decoration: InputDecoration(
                labelText: l10n.accountGateBackupPasswordLabel,
                helperText: l10n.deviceQrPasswordHelper,
                border: const OutlineInputBorder(),
              ),
              style: HyfaeText.body.copyWith(color: HyfaeTokens.textPrimary),
            ),
            const SizedBox(height: HyfaeTokens.space3),
            if (_reason != null) ...[
              Text(
                _reason!,
                style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.red),
              ),
              const SizedBox(height: HyfaeTokens.space3),
            ],
            if (_error != null) ...[
              Text(
                '$_error',
                style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.red),
              ),
              const SizedBox(height: HyfaeTokens.space3),
            ],
            FilledButton(
              onPressed: _exporting ? null : _export,
              child: Text(
                _exporting ? l10n.accountGateWorking : l10n.deviceQrShowAction,
              ),
            ),
          ] else ...[
            Center(child: QrImageSafe(data: ncryptsec, size: 320)),
            const SizedBox(height: HyfaeTokens.space3),
            Text(l10n.deviceQrInstructionsTitle, style: HyfaeText.heading),
            const SizedBox(height: HyfaeTokens.space2),
            Text(l10n.deviceQrInstructionsBody, style: HyfaeText.body),
            const SizedBox(height: HyfaeTokens.space2),
            Text(l10n.deviceQrWarning, style: HyfaeText.bodySmall),
            const SizedBox(height: HyfaeTokens.space3),
            OutlinedButton(
              onPressed: () => setState(() {
                _ncryptsec = null;
                _password.clear();
              }),
              child: Text(l10n.deviceQrHideAction),
            ),
          ],
        ],
      ),
    );
  }
}
