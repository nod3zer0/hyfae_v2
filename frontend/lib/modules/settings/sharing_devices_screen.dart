import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/sharing_models.dart';
import '../../shared/providers/sharing_provider.dart';
import '../../shared/theme/app_theme.dart';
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
        child: snapshot.devices.isEmpty
            ? ListView(
                physics: const AlwaysScrollableScrollPhysics(),
                padding: const EdgeInsets.all(HyfaeTokens.space4),
                children: <Widget>[
                  Text(l10n.sharingDevicesIntro, style: HyfaeText.bodySmall),
                  const SizedBox(height: HyfaeTokens.space5),
                  Text(l10n.sharingNoDevices, textAlign: TextAlign.center),
                ],
              )
            : ListView(
                physics: const AlwaysScrollableScrollPhysics(),
                padding: const EdgeInsets.all(HyfaeTokens.space4),
                children: <Widget>[
                  Text(
                    l10n.sharingRosterVersion(snapshot.rosterVersion),
                    style: HyfaeText.bodySmall,
                  ),
                  const SizedBox(height: HyfaeTokens.space3),
                  for (final device in snapshot.devices)
                    _DeviceCard(device: device),
                ],
              ),
      ),
    );
  }
}

class _DeviceCard extends StatelessWidget {
  const _DeviceCard({required this.device});
  final DeviceStatus device;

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
