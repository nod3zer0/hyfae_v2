import 'package:flutter/material.dart';
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/app/account_form_copy.dart';
import '../../shared/theme/app_theme.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// Keys & Security: the account key's three actions — reveal the
/// recovery phrase (with the informed-consent warning), export the
/// encrypted NIP-49 backup, and change the sealing passphrase. All
/// three ride the identity module's own ops (reveal, exportEncrypted,
/// changePassword); nothing here invents a flow the engine doesn't
/// already answer.
class KeysSecurityScreen extends ConsumerStatefulWidget {
  const KeysSecurityScreen({super.key});

  @override
  ConsumerState<KeysSecurityScreen> createState() => _KeysSecurityScreenState();
}

class _KeysSecurityScreenState extends ConsumerState<KeysSecurityScreen> {
  bool _revealing = false;
  String? _phrase;
  bool _phraseVisible = false;
  bool _exporting = false;
  String? _exportPath;
  String? _exportReason;
  final TextEditingController _exportPass = TextEditingController();
  final TextEditingController _oldPass = TextEditingController();
  final TextEditingController _newPass = TextEditingController();
  final TextEditingController _newPass2 = TextEditingController();
  bool _changing = false;
  String? _changeError;

  Future<Map<String, Object?>> _op(String op, Map<String, Object?> payload) async {
    final evt = await EngineHelper.sendRequest(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.identityModule,
      operation: op,
      type: EngineOperationType.query,
      payload: payload,
    );
    return evt.payload;
  }

  Future<void> _reveal() async {
    final l10n = AppLocalizations.of(context);
    final consent = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(l10n.keysSecurityRevealConsentTitle),
        content: Text(l10n.keysSecurityRevealConsentBody),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: Text(l10n.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: Text(l10n.keysSecurityRevealConsentConfirm),
          ),
        ],
      ),
    );
    if (consent != true) return;
    setState(() => _revealing = true);
    try {
      final payload = await _op(BackendEndpoints.identityReveal, {});
      setState(() {
        _phrase = payload['mnemonic'].toString();
        _phraseVisible = true;
      });
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('$e')),
        );
      }
    } finally {
      if (mounted) setState(() => _revealing = false);
    }
  }

  Future<void> _export() async {
    setState(() {
      _exporting = true;
      _exportReason = null;
    });
    try {
      final payload = await _op(BackendEndpoints.identityExportEncrypted, <String, Object?>{
        // The backup's own password, chosen at export (NOT the account's
        // sealing passphrase — ADR 0037 re-seats sealing on change, so an
        // export under it would go quietly stale; the engine's contract).
        'password': _exportPass.text,
      });
      final ncryptsec = (payload['ncryptsec'] ?? '').toString();
      if (ncryptsec.isEmpty) {
        // A refusal in the payload (weak-passphrase / corrupt-key), not a
        // transport error — render the same sentence the account gate
        // owns instead of a bare exception.
        final Object? reason = payload['reason'];
        if (mounted) {
          setState(() {
            _exportReason = reason == null
                ? null
                : accountFormCopy(
                    AppLocalizations.of(context),
                    reason.toString(),
                    forBackup: true,
                  );
          });
        }
        return;
      }
      final dir = await Directory.systemTemp.createTemp('hyfae-backup');
      final f = File('${dir.path}/hyfae-backup.ncryptsec');
      await f.writeAsString(ncryptsec);
      if (mounted) {
        setState(() => _exportPath = f.path);
      }
      await Clipboard.setData(ClipboardData(text: ncryptsec));
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('$e')),
        );
      }
    } finally {
      if (mounted) setState(() => _exporting = false);
    }
  }

  Future<void> _changePassword() async {
    final l10n = AppLocalizations.of(context);
    if (_newPass.text != _newPass2.text) {
      setState(() => _changeError = l10n.keysSecurityPasswordsDiffer);
      return;
    }
    setState(() {
      _changing = true;
      _changeError = null;
    });
    try {
      await _op(BackendEndpoints.identityChangePassword, {
        'old': _oldPass.text,
        'new': _newPass.text,
      });
      if (mounted) {
        setState(() {
          _oldPass.clear();
          _newPass.clear();
          _newPass2.clear();
        });
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(l10n.keysSecurityPasswordChanged)),
        );
      }
    } catch (e) {
      if (mounted) setState(() => _changeError = '$e');
    } finally {
      if (mounted) setState(() => _changing = false);
    }
  }

  @override
  void dispose() {
    _oldPass.dispose();
    _newPass.dispose();
    _newPass2.dispose();
    _exportPass.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.settingsKeysSecurityTitle)),
      body: ListView(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        children: <Widget>[
          Text(
            l10n.keysSecurityRevealTitle,
            style: HyfaeText.bodySmall.copyWith(
              color: HyfaeColors.textDim,
              fontWeight: FontWeight.w600,
              letterSpacing: 0.5,
            ),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          if (_phrase != null) ...<Widget>[
            Container(
              padding: const EdgeInsets.all(HyfaeTokens.space3),
              decoration: BoxDecoration(
                border: Border.all(color: HyfaeColors.borderActive),
                borderRadius: BorderRadius.circular(8),
              ),
              child: SelectableText(
                _phraseVisible
                    ? _phrase!.split(' ').join(' ')
                    : List.filled(_phrase!.split(' ').length, '•').join(' '),
                style: HyfaeText.body.copyWith(fontFamily: 'monospace'),
              ),
            ),
            Row(
              children: <Widget>[
                IconButton(
                  icon: Icon(_phraseVisible
                      ? Icons.visibility_off
                      : Icons.visibility),
                  onPressed: () =>
                      setState(() => _phraseVisible = !_phraseVisible),
                ),
                IconButton(
                  icon: const Icon(Icons.copy),
                  onPressed: () => Clipboard.setData(
                    ClipboardData(text: _phrase ?? ''),
                  ),
                ),
              ],
            ),
          ] else
            ListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(l10n.keysSecurityRevealAction),
              subtitle: Text(l10n.keysSecurityRevealWarn),
              trailing: _revealing
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.chevron_right),
              onTap: _revealing ? null : _reveal,
            ),
          const SizedBox(height: HyfaeTokens.space6),
          Text(
            l10n.keysSecurityExportTitle,
            style: HyfaeText.bodySmall.copyWith(
              color: HyfaeColors.textDim,
              fontWeight: FontWeight.w600,
              letterSpacing: 0.5,
            ),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          TextField(
            controller: _exportPass,
            obscureText: true,
            decoration: InputDecoration(
              labelText: l10n.keysSecurityBackupPassword,
              helperText: l10n.keysSecurityBackupPasswordHint,
              errorText: _exportReason,
              isDense: true,
            ),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          ListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(l10n.keysSecurityExportAction),
            subtitle: _exportPath != null
                ? Text('${l10n.keysSecurityExportDone}: $_exportPath')
                : Text(l10n.keysSecurityExportWarn),
            trailing: _exporting
                ? const SizedBox(
                    width: 18,
                    height: 18,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Icon(Icons.chevron_right),
            onTap: _exporting ? null : _export,
          ),
          const SizedBox(height: HyfaeTokens.space6),
          Text(
            l10n.keysSecurityPasswordTitle,
            style: HyfaeText.bodySmall.copyWith(
              color: HyfaeColors.textDim,
              fontWeight: FontWeight.w600,
              letterSpacing: 0.5,
            ),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          TextField(
            controller: _oldPass,
            obscureText: true,
            decoration: InputDecoration(
              labelText: l10n.keysSecurityOldPassword,
              isDense: true,
            ),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          TextField(
            controller: _newPass,
            obscureText: true,
            decoration: InputDecoration(
              labelText: l10n.keysSecurityNewPassword,
              isDense: true,
            ),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          TextField(
            controller: _newPass2,
            obscureText: true,
            decoration: InputDecoration(
              labelText: l10n.keysSecurityNewPassword2,
              isDense: true,
            ),
          ),
          if (_changeError != null)
            Padding(
              padding: const EdgeInsets.only(top: HyfaeTokens.space2),
              child: Text(
                _changeError!,
                style: HyfaeText.bodySmall.copyWith(color: HyfaeColors.red),
              ),
            ),
          const SizedBox(height: HyfaeTokens.space2),
          FilledButton(
            onPressed: _changing ? null : _changePassword,
            child: Text(_changing
                ? l10n.keysSecurityChanging
                : l10n.keysSecurityChangeAction),
          ),
        ],
      ),
    );
  }
}
