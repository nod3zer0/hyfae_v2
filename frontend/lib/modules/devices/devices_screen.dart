import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/identity/identity_provider.dart';
import '../../shared/widgets/relative_timestamp.dart';
import '../circles/circles_screen.dart';
import 'account_devices_provider.dart';
import '../settings/keys_security_screen.dart';
import 'sync_conflicts_screen.dart';
import 'device_qr_screen.dart';

final _deviceIdProvider = FutureProvider.autoDispose<String>((ref) async {
  final event = await ref
      .read(engineProvider)
      .request(
        module: BackendEndpoints.syncModule,
        operation: BackendEndpoints.syncDevice,
        type: EngineOperationType.query,
      );
  return event.payload['deviceId']?.toString() ?? '';
});

class DevicesScreen extends ConsumerWidget {
  const DevicesScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final device = ref.watch(_deviceIdProvider);
    final accountDevices = ref.watch(accountDevicesProvider);
    final npub = ref.watch(identityProvider).value?['npub'] as String? ?? '';
    return Scaffold(
      appBar: AppBar(title: Text(l10n.devicesTitle)),
      body: ListView(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        children: [
          _Section(
            icon: Icons.devices_other,
            title: l10n.devicesSameAccountTitle,
            children: [
              Text(l10n.devicesSameAccountBody, style: HyfaeText.body),
              const SizedBox(height: HyfaeTokens.space2),
              Text(l10n.devicesNoRemoteSigner, style: HyfaeText.bodySmall),
              if (npub.isNotEmpty) ...[
                const SizedBox(height: HyfaeTokens.space3),
                Text(l10n.accountNpubLabel, style: HyfaeText.caption),
                SelectableText(npub, style: HyfaeText.bodySmall),
              ],
            ],
          ),
          const SizedBox(height: HyfaeTokens.space3),
          _Section(
            icon: Icons.sync,
            title: l10n.devicesSyncTitle,
            children: [
              Text(l10n.devicesSyncBody, style: HyfaeText.body),
              const SizedBox(height: HyfaeTokens.space3),
              Text(l10n.devicesThisDevice, style: HyfaeText.caption),
              device.when(
                loading: () =>
                    Text(l10n.devicesLoading, style: HyfaeText.bodySmall),
                error: (_, _) =>
                    Text(l10n.devicesLoadFailed, style: HyfaeText.bodySmall),
                data: (id) => id.isEmpty
                    ? Text(l10n.devicesLoadFailed, style: HyfaeText.bodySmall)
                    : Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(l10n.devicesIdLabel, style: HyfaeText.caption),
                          SelectableText(id, style: HyfaeText.bodySmall),
                        ],
                      ),
              ),
            ],
          ),
          const SizedBox(height: HyfaeTokens.space4),
          _Section(
            icon: Icons.devices_other,
            title: l10n.devicesAccountDevicesTitle,
            children: [
              Text(l10n.devicesDiscoveryBody, style: HyfaeText.bodySmall),
              const SizedBox(height: HyfaeTokens.space3),
              accountDevices.when(
                loading: () =>
                    Text(l10n.devicesLoading, style: HyfaeText.bodySmall),
                error: (_, _) =>
                    Text(l10n.devicesLoadFailed, style: HyfaeText.bodySmall),
                data: (devices) => Column(
                  children: [
                    for (final status in devices)
                      _AccountDeviceTile(status: status),
                    if (devices.any((status) => status.conflicts > 0))
                      OutlinedButton.icon(
                        onPressed: () => Navigator.of(context).push(
                          MaterialPageRoute<void>(
                            settings: const RouteSettings(
                              name: 'sync-conflicts',
                            ),
                            builder: (_) => const SyncConflictsScreen(),
                          ),
                        ),
                        icon: const Icon(Icons.difference_outlined),
                        label: Text(l10n.devicesReviewConflicts),
                      ),
                  ],
                ),
              ),
            ],
          ),
          const SizedBox(height: HyfaeTokens.space4),
          Wrap(
            spacing: HyfaeTokens.space2,
            runSpacing: HyfaeTokens.space2,
            children: [
              FilledButton.icon(
                onPressed: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => const DeviceQrScreen(),
                  ),
                ),
                icon: const Icon(Icons.qr_code_2),
                label: Text(l10n.devicesShowQrAction),
              ),
              FilledButton.icon(
                onPressed: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => const KeysSecurityScreen(),
                  ),
                ),
                icon: const Icon(Icons.key_outlined),
                label: Text(l10n.devicesKeyTransferAction),
              ),
              OutlinedButton.icon(
                onPressed: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => const CirclesScreen(),
                  ),
                ),
                icon: const Icon(Icons.group_outlined),
                label: Text(l10n.devicesCirclesAction),
              ),
            ],
          ),
          const SizedBox(height: HyfaeTokens.space4),
          _Section(
            icon: Icons.warning_amber_rounded,
            title: l10n.devicesLossTitle,
            children: [
              Text(l10n.devicesInteractiveLossBody, style: HyfaeText.body),
              const SizedBox(height: HyfaeTokens.space3),
              Text(l10n.devicesHeadlessLossBody, style: HyfaeText.body),
            ],
          ),
        ],
      ),
    );
  }
}

class _AccountDeviceTile extends StatelessWidget {
  const _AccountDeviceTile({required this.status});

  final AccountDeviceStatus status;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final state = switch (status.state) {
      'this-device' => l10n.devicesThisDevice,
      'recent-sync' => l10n.devicesRecentSync,
      'stale-sync' => l10n.devicesStaleSync,
      'attention' => l10n.devicesSyncAttention,
      _ => l10n.devicesRegistered,
    };
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space3),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(
            status.current ? Icons.phone_iphone : Icons.devices_other,
            color: status.state == 'attention'
                ? HyfaeTokens.amber
                : HyfaeTokens.accent,
          ),
          const SizedBox(width: HyfaeTokens.space3),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  status.current
                      ? l10n.devicesThisDevice
                      : _shortDeviceId(status.deviceId),
                  style: HyfaeText.body,
                ),
                if (!status.current) Text(state, style: HyfaeText.bodySmall),
                if (status.lastSeenAt > 0)
                  Row(
                    children: [
                      Text(l10n.devicesLastSync, style: HyfaeText.caption),
                      const SizedBox(width: HyfaeTokens.space1),
                      Expanded(
                        child: RelativeTimestamp(
                          when: DateTime.fromMillisecondsSinceEpoch(
                            status.lastSeenAt * 1000,
                          ),
                          compact: true,
                          style: HyfaeText.caption,
                        ),
                      ),
                    ],
                  )
                else
                  Text(l10n.devicesNoSyncYet, style: HyfaeText.caption),
                if (status.lastStream.isNotEmpty)
                  Text(
                    l10n.devicesLastRecord(
                      status.lastStream,
                      status.lastRevision,
                    ),
                    style: HyfaeText.caption,
                  ),
                if (status.conflicts > 0)
                  Text(
                    l10n.devicesConflictCount(status.conflicts),
                    style: HyfaeText.caption.copyWith(color: HyfaeTokens.amber),
                  ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

String _shortDeviceId(String id) {
  if (id.length <= 18) return id;
  return '${id.substring(0, 8)}…${id.substring(id.length - 6)}';
}

class _Section extends StatelessWidget {
  const _Section({
    required this.icon,
    required this.title,
    required this.children,
  });

  final IconData icon;
  final String title;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(HyfaeTokens.space4),
      decoration: BoxDecoration(
        color: HyfaeTokens.surfaceHigh,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(icon, color: HyfaeTokens.accent, size: 20),
              const SizedBox(width: HyfaeTokens.space2),
              Expanded(child: Text(title, style: HyfaeText.heading)),
            ],
          ),
          const SizedBox(height: HyfaeTokens.space3),
          ...children,
        ],
      ),
    );
  }
}
