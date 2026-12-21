import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/sharing_models.dart';
import '../../shared/providers/sharing_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/copy_text.dart';
import 'sharing_format.dart';

class SharingDevicesScreen extends ConsumerWidget {
  const SharingDevicesScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final status = ref.watch(sharingStatusProvider);
    return status.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (error, _) => Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Text(l10n.sharingError(error.toString())),
            const SizedBox(height: HyfaeTokens.space3),
            FilledButton(
              onPressed: () =>
                  ref.read(sharingStatusProvider.notifier).refresh(),
              child: Text(l10n.sharingRetry),
            ),
          ],
        ),
      ),
      data: (snapshot) => RefreshIndicator(
        onRefresh: () => ref.read(sharingStatusProvider.notifier).refresh(),
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          children: <Widget>[
            Text(l10n.sharingDevicesIntro, style: HyfaeText.bodySmall),
            const SizedBox(height: HyfaeTokens.space3),
            FilledButton.icon(
              icon: const Icon(Icons.add),
              label: Text(l10n.sharingAddDevice),
              onPressed: () => _enroll(context, ref, snapshot),
            ),
            const SizedBox(height: HyfaeTokens.space4),
            if (snapshot.devices.isEmpty)
              Padding(
                padding: const EdgeInsets.all(HyfaeTokens.space5),
                child: Text(l10n.sharingNoDevices, textAlign: TextAlign.center),
              )
            else ...<Widget>[
              Text(
                l10n.sharingRosterVersion(snapshot.rosterVersion),
                style: HyfaeText.bodySmall,
              ),
              const SizedBox(height: HyfaeTokens.space3),
              for (final device in snapshot.devices)
                _DeviceCard(
                  device: device,
                  onRevoke: device.revoked
                      ? null
                      : () => _revoke(context, ref, device),
                ),
            ],
          ],
        ),
      ),
    );
  }

  Future<void> _enroll(
    BuildContext context,
    WidgetRef ref,
    AvailabilitySnapshot snapshot,
  ) async {
    final roster = await showDialog<Map<String, Object?>>(
      context: context,
      barrierDismissible: false,
      builder: (_) => _DeviceEnrollmentDialog(
        familyID: snapshot.familyId,
        nextVersion: snapshot.rosterVersion + 1,
      ),
    );
    if (roster == null || !context.mounted) return;
    ref.invalidate(sharingStatusProvider);
    await _showRosterHandoff(context, roster);
  }

  Future<void> _revoke(
    BuildContext context,
    WidgetRef ref,
    DeviceStatus device,
  ) async {
    final l10n = AppLocalizations.of(context);
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(l10n.sharingRevokeDevice),
        content: Text(l10n.sharingRevokeConfirmation(device.deviceId)),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: Text(l10n.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: Text(l10n.sharingRevokeDevice),
          ),
        ],
      ),
    );
    if (confirmed != true || !context.mounted) return;
    try {
      final roster = await ref
          .read(sharingServiceProvider)
          .revokeDevice(device.pubkey);
      if (!context.mounted) return;
      ref.invalidate(sharingStatusProvider);
      await _showRosterHandoff(context, roster);
    } catch (error) {
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(l10n.sharingDeviceActionFailed('$error'))),
        );
      }
    }
  }
}

class _DeviceEnrollmentDialog extends ConsumerStatefulWidget {
  const _DeviceEnrollmentDialog({
    required this.familyID,
    required this.nextVersion,
  });

  final String familyID;
  final int nextVersion;

  @override
  ConsumerState<_DeviceEnrollmentDialog> createState() =>
      _DeviceEnrollmentDialogState();
}

class _DeviceEnrollmentDialogState
    extends ConsumerState<_DeviceEnrollmentDialog> {
  final _deviceID = TextEditingController(text: 'home-server');
  final _proof = TextEditingController();
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _deviceID.dispose();
    _proof.dispose();
    super.dispose();
  }

  Future<void> _enroll() async {
    final l10n = AppLocalizations.of(context);
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final roster = await ref
          .read(sharingServiceProvider)
          .enrollDevice(_proof.text.trim());
      if (mounted) Navigator.of(context).pop(roster);
    } catch (error) {
      if (mounted) {
        setState(() => _error = l10n.sharingDeviceActionFailed('$error'));
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final command =
        'hyfaed --headless -enrollment-proof -config hyfaed.json '
        '-family ${widget.familyID} -device-id ${_deviceID.text} '
        '-roster-version ${widget.nextVersion}';
    return AlertDialog(
      title: Text(l10n.sharingAddDevice),
      content: SizedBox(
        width: 640,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Text(l10n.sharingDevicePairingIntro, style: HyfaeText.bodySmall),
              const SizedBox(height: HyfaeTokens.space3),
              TextField(
                controller: _deviceID,
                enabled: !_busy,
                onChanged: (_) => setState(() {}),
                decoration: InputDecoration(labelText: l10n.sharingDeviceId),
              ),
              const SizedBox(height: HyfaeTokens.space3),
              Text(l10n.sharingDeviceProofCommand, style: HyfaeText.label),
              const SizedBox(height: HyfaeTokens.space1),
              SelectableText(command, style: HyfaeText.bodySmall),
              const SizedBox(height: HyfaeTokens.space3),
              TextField(
                controller: _proof,
                enabled: !_busy,
                minLines: 4,
                maxLines: 8,
                decoration: InputDecoration(
                  labelText: l10n.sharingDeviceProofPaste,
                  border: const OutlineInputBorder(),
                ),
              ),
              if (_error != null) ...<Widget>[
                const SizedBox(height: HyfaeTokens.space2),
                Text(
                  _error!,
                  style: HyfaeText.bodySmall.copyWith(color: HyfaeColors.red),
                ),
              ],
            ],
          ),
        ),
      ),
      actions: <Widget>[
        TextButton(
          onPressed: _busy ? null : () => Navigator.of(context).pop(),
          child: Text(l10n.commonCancel),
        ),
        FilledButton.icon(
          onPressed: _busy ? null : _enroll,
          icon: const Icon(Icons.verified_user_outlined),
          label: Text(l10n.sharingEnrollDevice),
        ),
      ],
    );
  }
}

Future<void> _showRosterHandoff(
  BuildContext context,
  Map<String, Object?> roster,
) async {
  final l10n = AppLocalizations.of(context);
  final encoded = const JsonEncoder.withIndent('  ').convert(roster);
  await showDialog<void>(
    context: context,
    builder: (context) => AlertDialog(
      title: Text(l10n.sharingRosterHandoff),
      content: SizedBox(
        width: 640,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Text(l10n.sharingRosterInstructions, style: HyfaeText.bodySmall),
              const SizedBox(height: HyfaeTokens.space3),
              Container(
                constraints: const BoxConstraints(maxHeight: 320),
                padding: const EdgeInsets.all(HyfaeTokens.space3),
                color: HyfaeColors.surface,
                child: SingleChildScrollView(
                  child: SelectableText(
                    encoded,
                    style: HyfaeText.bodySmall.copyWith(
                      fontFamily: 'monospace',
                    ),
                  ),
                ),
              ),
              const SizedBox(height: HyfaeTokens.space3),
              OutlinedButton.icon(
                icon: const Icon(Icons.copy),
                label: Text(l10n.sharingRosterCopy),
                onPressed: () async {
                  final copied = await copyText(encoded);
                  if (context.mounted) {
                    ScaffoldMessenger.of(context).showSnackBar(
                      SnackBar(
                        content: Text(
                          copied
                              ? l10n.sharingRosterCopied
                              : l10n.sharingRosterCopyFailed,
                        ),
                      ),
                    );
                  }
                },
              ),
            ],
          ),
        ),
      ),
      actions: <Widget>[
        FilledButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(l10n.commonClose),
        ),
      ],
    ),
  );
}

class _DeviceCard extends StatelessWidget {
  const _DeviceCard({required this.device, this.onRevoke});

  final DeviceStatus device;
  final VoidCallback? onRevoke;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Card(
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space3),
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Icon(
                  device.revoked ? Icons.link_off : Icons.computer,
                  color: device.revoked
                      ? HyfaeTokens.amber
                      : HyfaeTokens.accent,
                ),
                const SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Text(device.deviceId, style: HyfaeText.heading),
                ),
                if (device.revoked)
                  Text(l10n.sharingDeviceRevoked, style: HyfaeText.label),
              ],
            ),
            Text(_shortDeviceKey(device.pubkey), style: HyfaeText.bodySmall),
            Text(
              l10n.sharingRosterVersion(device.rosterVersion),
              style: HyfaeText.caption,
            ),
            if (device.capabilities.isNotEmpty)
              Text(
                l10n.sharingDeviceCapabilities(device.capabilities.join(', ')),
                style: HyfaeText.bodySmall,
              ),
            Text(
              l10n.sharingDevicePresence(sharingTime(l10n, device.presenceAt)),
              style: HyfaeText.bodySmall,
            ),
            Text(
              l10n.sharingDeviceLastSuccess(
                sharingTime(l10n, device.lastSuccessAt),
              ),
              style: HyfaeText.bodySmall,
            ),
            if (onRevoke != null) ...<Widget>[
              const SizedBox(height: HyfaeTokens.space2),
              OutlinedButton.icon(
                onPressed: onRevoke,
                icon: const Icon(Icons.link_off),
                label: Text(l10n.sharingRevokeDevice),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

String _shortDeviceKey(String value) {
  if (value.length <= 20) return value;
  return '${value.substring(0, 10)}…${value.substring(value.length - 8)}';
}
