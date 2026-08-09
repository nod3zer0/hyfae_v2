import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/providers/media_provider.dart';
import '../../shared/theme/app_theme.dart';
import 'node_status_screen.dart';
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
              Consumer(
                builder: (context, ref, _) {
                  final mediaAsync = ref.watch(mediaConfigProvider);
                  return mediaAsync.when(
                    data: (state) => SwitchListTile(
                      secondary: const Icon(
                        Icons.cloud_off_outlined,
                        color: HyfaeColors.accent,
                      ),
                      title: const Text('Disable Blossom Fallback'),
                      subtitle: const Text(
                        'Rely only on P2P for media uploads & downloads',
                      ),
                      value: !state.blossomEnabled,
                      onChanged: (disabled) {
                        ref
                            .read(mediaConfigProvider.notifier)
                            .setBlossomEnabled(!disabled);
                      },
                    ),
                    loading: () => const ListTile(
                      leading: Icon(
                        Icons.cloud_off_outlined,
                        color: HyfaeColors.textMuted,
                      ),
                      title: Text('Disable Blossom Fallback'),
                      trailing: SizedBox(
                        width: 20,
                        height: 20,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      ),
                    ),
                    error: (err, st) => ListTile(
                      leading: const Icon(
                        Icons.error_outline,
                        color: HyfaeColors.red,
                      ),
                      title: const Text('Disable Blossom Fallback'),
                      subtitle: Text('Error: $err'),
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
                  ScaffoldMessenger.of(context).showSnackBar(
                    const SnackBar(content: Text('Profile editor coming soon')),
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
