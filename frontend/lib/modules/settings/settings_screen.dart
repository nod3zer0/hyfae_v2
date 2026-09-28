import 'package:flutter/material.dart';

import '../../shared/theme/app_theme.dart';
import '../profile/profile_editor_screen.dart';
import 'node_status_screen.dart';
import 'storage_settings_screen.dart';
import 'swarm_settings_screen.dart';

class SettingsScreen extends StatelessWidget {
  const SettingsScreen({super.key});

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Settings')),
      body: ListView(
        children: <Widget>[
          _SettingsSection(
            title: 'Network',
            children: <Widget>[
              ListTile(
                leading: const Icon(Icons.hub_outlined, color: HyfaeColors.accent),
                title: const Text('Relays & Peers'),
                subtitle: const Text('Manage connected Yggdrasil nodes'),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      builder: (_) => const NodeStatusScreen(),
                    ),
                  );
                },
              ),
              ListTile(
                leading: const Icon(Icons.sync, color: HyfaeColors.accent),
                title: const Text('Data Sync'),
                subtitle: const Text('Configure background sync intervals'),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  ScaffoldMessenger.of(context).showSnackBar(
                    const SnackBar(content: Text('Data Sync settings coming soon')),
                  );
                },
              ),
              ListTile(
                leading: const Icon(Icons.hub, color: HyfaeColors.accent),
                title: const Text('P2P Swarm'),
                subtitle: const Text('Bitswap media sharing & community stats'),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      builder: (_) => const SwarmSettingsScreen(),
                    ),
                  );
                },
              ),
            ],
          ),
          _SettingsSection(
            title: 'Media',
            children: <Widget>[
              // (The old "Disable Blossom Fallback" toggle is gone: the v3
              // media plane's source walk — local store, P2P, HTTP
              // fallback, all sha256-verified — is fixed policy, not a
              // user preference. The real media settings live with the
              // swarm/cache screens below.)
              ListTile(
                leading: const Icon(Icons.perm_media_outlined,
                    color: HyfaeColors.accent),
                title: const Text('Cached Media'),
                subtitle: const Text(
                    'What this node stores and serves to peers'),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      builder: (_) => const SwarmSettingsScreen(),
                    ),
                  );
                },
              ),
              // Cache budgets (implicit-endorsement ticket 04): how many
              // notes to keep per followed author and per subscribed tag.
              ListTile(
                leading: const Icon(Icons.storage_outlined,
                    color: HyfaeColors.accent),
                title: const Text('Storage'),
                subtitle: const Text(
                    'Cache budgets for notes from followed authors and tags'),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      builder: (_) => const StorageSettingsScreen(),
                    ),
                  );
                },
              ),
            ],
          ),
          _SettingsSection(
            title: 'Identity',
            children: <Widget>[
              ListTile(
                leading: const Icon(Icons.vpn_key_outlined, color: HyfaeColors.accent),
                title: const Text('Keys & Security'),
                subtitle: const Text('Manage your cryptographic identity'),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  ScaffoldMessenger.of(context).showSnackBar(
                    const SnackBar(content: Text('Key management coming soon')),
                  );
                },
              ),
              ListTile(
                leading: const Icon(Icons.account_circle_outlined, color: HyfaeColors.accent),
                title: const Text('Profile Details'),
                subtitle: const Text('Update nickname and avatar'),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      builder: (_) => const ProfileEditorScreen(),
                    ),
                  );
                },
              ),
            ],
          ),
          _SettingsSection(
            title: 'Web of Trust (WoT)',
            children: <Widget>[
              ListTile(
                leading: const Icon(Icons.balance, color: HyfaeColors.accent),
                title: const Text('Trust Thresholds'),
                subtitle: const Text('Filter content by minimum network accuracy'),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  ScaffoldMessenger.of(context).showSnackBar(
                    const SnackBar(content: Text('Trust threshold settings coming soon')),
                  );
                },
              ),
              ListTile(
                leading: const Icon(Icons.people_outline, color: HyfaeColors.accent),
                title: const Text('Trusted Contacts'),
                subtitle: const Text('Manage your direct trust graph'),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  ScaffoldMessenger.of(context).showSnackBar(
                    const SnackBar(content: Text('Trusted contacts management coming soon')),
                  );
                },
              ),
            ],
          ),
          _SettingsSection(
            title: 'About',
            children: <Widget>[
              ListTile(
                leading: const Icon(Icons.info_outline, color: HyfaeColors.textDim),
                title: const Text('Hyfae version'),
                subtitle: const Text('v0.2.0-alpha'),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _SettingsSection extends StatelessWidget {
  const _SettingsSection({required this.title, required this.children});

  final String title;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 24, 16, 8),
          child: Text(
            title,
            style: const TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 12,
              fontWeight: FontWeight.w600,
              letterSpacing: 0.5,
            ),
          ),
        ),
        ...children,
        const Divider(height: 1),
      ],
    );
  }
}
