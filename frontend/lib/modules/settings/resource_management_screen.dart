import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import 'data_saver_screen.dart';
import 'sharing_network_screen.dart';
import 'storage_settings_screen.dart';

/// One destination for the device's data, storage, relay, and sharing budgets.
/// Detailed routes remain available; these tabs compose their existing forms.
class ResourceManagementScreen extends StatelessWidget {
  const ResourceManagementScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return DefaultTabController(
      length: 3,
      child: Scaffold(
        appBar: AppBar(
          title: Text(l10n.resourceManagementTitle),
          bottom: TabBar(
            isScrollable: true,
            labelColor: HyfaeTokens.accent,
            unselectedLabelColor: HyfaeTokens.textSecondary,
            indicatorColor: HyfaeTokens.accent,
            tabs: <Widget>[
              Tab(text: l10n.dataSaverTitle),
              Tab(text: l10n.storageTitle),
              Tab(text: l10n.sharingTabNetwork),
            ],
          ),
        ),
        body: const TabBarView(
          children: <Widget>[
            DataSaverScreen(embedded: true),
            StorageSettingsScreen(embedded: true),
            SharingNetworkScreen(),
          ],
        ),
      ),
    );
  }
}
