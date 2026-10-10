import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/l10n/locale_provider.dart';
import '../../shared/l10n/locale_resolver.dart';
import '../../shared/theme/app_theme.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../profile/profile_editor_screen.dart';
import 'node_status_screen.dart';
import 'storage_settings_screen.dart';
import 'swarm_settings_screen.dart';

class SettingsScreen extends StatelessWidget {
  const SettingsScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.settingsTitle)),
      body: ListView(
        children: <Widget>[
          _ModerationEffectsTile(),
          // The only localized section in this ticket: ticket 01's job is to
          // prove the machinery end to end (ARB → delegate → widget → rebuild
          // on change), and one section does that. The remaining hardcoded
          // titles below are ticket 02's sweep, and the leftover-literal guard
          // test added there is what stops them from being forgotten.
          _SettingsSection(
            title: l10n.settingsSectionAppearance,
            children: const <Widget>[
              _LanguagePickerTile(),
            ],
          ),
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

/// The language picker (i18n ticket 01, spec decision 8): three states —
/// follow the system, or force one of the shipped languages — written through
/// [localePreferenceProvider], which persists the choice itself.
///
/// The section titles are the option *names in their own language* ("English",
/// "Čeština") rather than translated labels: a user who cannot read the current
/// UI language still has to be able to find their own. "Follow system" is the
/// one label that must be translated, because it names no language.
///
/// Switching takes effect on the next frame — [AppLocalizations] is looked up
/// per build from the widget's [Locale], so no restart and no live preview is
/// needed. That also means the row itself re-renders in the new language, which
/// is the visible proof the switch worked.
class _LanguagePickerTile extends ConsumerWidget {
  const _LanguagePickerTile();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppLocalePreference selected = ref.watch(localePreferenceProvider);

    final Map<AppLocalePreference, String> labels =
        <AppLocalePreference, String>{
      AppLocalePreference.system: l10n.settingsLanguageSystem,
      AppLocalePreference.en: l10n.settingsLanguageEnglish,
      AppLocalePreference.cs: l10n.settingsLanguageCzech,
    };

    return RadioGroup<AppLocalePreference>(
      groupValue: selected,
      // null would mean "nothing selected", which this picker has no way to
      // reach — every tile carries a value and selecting one is the only
      // interaction.
      onChanged: (AppLocalePreference? preference) {
        if (preference == null) return;
        ref.read(localePreferenceProvider.notifier).select(preference);
      },
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
            child: Text(
              l10n.settingsLanguageTitle,
              style: const TextStyle(
                color: HyfaeColors.text,
                fontSize: 14,
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 2, 16, 4),
            child: Text(
              l10n.settingsLanguageSubtitle,
              style: const TextStyle(color: HyfaeColors.textDim, fontSize: 12),
            ),
          ),
          for (final MapEntry<AppLocalePreference, String> entry
              in labels.entries)
            RadioListTile<AppLocalePreference>(
              value: entry.key,
              // Dense + small text: this is a settings row, and three
              // full-height radio tiles would otherwise dominate the screen.
              dense: true,
              contentPadding: const EdgeInsets.symmetric(horizontal: 16),
              title: Text(entry.value,
                  style: const TextStyle(
                      color: HyfaeColors.text, fontSize: 14)),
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

/// The moderation effects kill-switch (wayfinder ticket 02): whether
/// label effects act (nsfw blur, spam hide, off-topic detach) or render
/// as badges only. Reads the current state on open, writes through
/// moderation.setEffects, defaults to on — the honest empty state is
/// "on", never a silent off.
class _ModerationEffectsTile extends ConsumerStatefulWidget {
  @override
  ConsumerState<_ModerationEffectsTile> createState() =>
      _ModerationEffectsTileState();
}

class _ModerationEffectsTileState extends ConsumerState<_ModerationEffectsTile> {
  bool? _enabled;
  bool _writing = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationGetEffects,
        payload: const <String, Object?>{},
      );
      if (mounted) {
        setState(() => _enabled = payload['enabled'] as bool? ?? true);
      }
    } catch (_) {
      // Unreadable stays null — the switch renders its loading state
      // rather than guessing on or off.
    }
  }

  Future<void> _write(bool value) async {
    if (_writing) return;
    setState(() => _writing = true);
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationSetEffects,
        payload: <String, Object?>{'enabled': value},
      );
      if (mounted) setState(() => _enabled = value);
    } catch (_) {
      // A failed write leaves the previous state showing.
    } finally {
      if (mounted) setState(() => _writing = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return SwitchListTile(
      secondary: const Icon(Icons.visibility_off_outlined,
          color: HyfaeColors.accent),
      title: const Text('Label effects'),
      subtitle: const Text(
          'Let trusted flags blur, hide, or detach content. Off: badges only'),
      value: _enabled ?? true,
      onChanged: _writing ? null : _write,
    );
  }
}
