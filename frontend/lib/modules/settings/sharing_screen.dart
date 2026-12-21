import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/data_saver_provider.dart';
import '../../shared/providers/retention_provider.dart';
import '../../shared/providers/sharing_provider.dart';
import '../../shared/theme/app_theme.dart';
import 'sharing_devices_screen.dart';
import 'sharing_network_screen.dart';
import 'sharing_overview_screen.dart';
import 'sharing_storage_screen.dart';

class SharingScreen extends ConsumerWidget {
  const SharingScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    return DefaultTabController(
      length: 4,
      child: Scaffold(
        appBar: AppBar(
          title: Text(l10n.sharingTitle),
          actions: <Widget>[
            IconButton(
              tooltip: l10n.sharingRefresh,
              icon: const Icon(Icons.refresh),
              onPressed: () {
                ref.invalidate(sharingStatusProvider);
                ref.invalidate(sharingPolicyProvider);
                ref.invalidate(retentionProvider);
                ref.invalidate(dataSaverProvider);
              },
            ),
          ],
          bottom: TabBar(
            isScrollable: true,
            labelColor: HyfaeTokens.accent,
            unselectedLabelColor: HyfaeTokens.textSecondary,
            indicatorColor: HyfaeTokens.accent,
            tabs: <Widget>[
              Tab(text: l10n.sharingTabOverview),
              Tab(text: l10n.sharingTabStorage),
              Tab(text: l10n.sharingTabNetwork),
              Tab(text: l10n.sharingTabDevices),
            ],
          ),
        ),
        body: const TabBarView(
          children: <Widget>[
            SharingOverviewScreen(),
            SharingStorageScreen(),
            SharingNetworkScreen(),
            SharingDevicesScreen(),
          ],
        ),
      ),
    );
  }
}
