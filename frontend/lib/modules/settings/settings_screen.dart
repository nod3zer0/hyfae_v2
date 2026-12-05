import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:package_info_plus/package_info_plus.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/app_stamp.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/l10n/language_choice_row.dart';
import '../../shared/l10n/locale_provider.dart';
import '../../shared/l10n/locale_resolver.dart';
import '../../shared/telemetry/telemetry_service.dart';
import 'media_transport_screen.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/providers/cw_categories_provider.dart';
import '../../src/app/first_run_tour.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../profile/profile_editor_screen.dart';
import '../feed/understood_languages_provider.dart';
import '../feed/widgets/content_warning_picker.dart' show normalizeCwCategory;
import '../feed/widgets/language_picker_section.dart';
import 'cached_media_screen.dart';
import 'diagnostics_screen.dart';
import 'flagger_roster_screen.dart';
import 'hidden_content_log_screen.dart';
import 'keys_security_screen.dart';
import 'node_status_screen.dart';
import 'standing_requests_screen.dart';
import 'storage_settings_screen.dart';
import 'data_saver_screen.dart';
import 'trust_screens.dart';

/// The build's version, read once. PackageInfo.fromPlatform resolves
/// /proc/self/exe — a path that does not exist under the flutter_tester
/// sandbox (the harness's full run threw a PathNotFoundException that
/// landed after teardown, charging a random later test) — so the read
/// failure resolves the shared future to null and the version tile
/// renders its ellipsis; the build stamp line beside it still answers
/// "which build is this" from the compile-time constant.
final Future<PackageInfo?> _packageInfo = PackageInfo.fromPlatform().then(
  (PackageInfo info) => info,
  onError: (Object _) => null,
);

class SettingsScreen extends StatelessWidget {
  const SettingsScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.settingsTitle)),
      body: ListView(
        children: <Widget>[
          _SettingsSection(
            title: l10n.settingsSectionModeration,
            children: <Widget>[
              const _TelemetryTile(),
              const _FlaggerRosterTile(),
              const _HiddenContentLogTile(),
              _ModerationEffectsTile(),
              const _AutoSignalsTile(),
              _EffectPrefsTile(),
              _CwBlurTile(),
            ],
          ),
          // The standing group (moderation-standing ticket 06): the
          // roles this viewer holds over the people who label for them
          // — vouch (published), exclude (private) — and the roster
          // that edits both. Beside the moderation controls because the
          // two answer adjacent questions: what counts here, and who is
          // allowed to make it count.
          _SettingsSection(
            title: l10n.standingSettingsTitle,
            children: const <Widget>[_StandingRosterTile()],
          ),
          _SettingsSection(
            title: l10n.settingsRelayTitle,
            children: const <Widget>[_RelayBudgetTile()],
          ),
          // Ticket 01 localized only this section, to prove the machinery
          // end to end (ARB → delegate → widget → rebuild on change); ticket
          // 02's sweep converted the rest. The leftover-literal guard test
          // is what stops new hardcoded titles from creeping back in.
          _SettingsSection(
            title: l10n.settingsSectionAppearance,
            children: const <Widget>[
              _LanguagePickerTile(),
              _UnderstoodLanguagesTile(),
            ],
          ),
          _SettingsSection(
            title: l10n.settingsSectionNetwork,
            children: <Widget>[
              ListTile(
                leading: const Icon(
                  Icons.hub_outlined,
                  color: HyfaeColors.accent,
                ),
                title: Text(l10n.settingsRelaysPeersTitle),
                subtitle: Text(l10n.settingsRelaysPeersSubtitle),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      settings: const RouteSettings(name: 'node-status'),
                      builder: (_) => const NodeStatusScreen(),
                    ),
                  );
                },
              ),
            ],
          ),
          _SettingsSection(
            title: l10n.settingsSectionMedia,
            children: <Widget>[
              // (The old "Disable Blossom Fallback" toggle is gone: the v3
              // media plane's source walk — local store, P2P, HTTP
              // fallback, all sha256-verified — is fixed policy, not a
              // user preference. The real media settings live with the
              // swarm/cache screens below.)
              ListTile(
                leading: const Icon(
                  Icons.perm_media_outlined,
                  color: HyfaeColors.accent,
                ),
                title: Text(l10n.cachedMediaTitle),
                subtitle: Text(l10n.settingsCachedMediaSubtitle),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      settings: const RouteSettings(name: 'cached-media'),
                      builder: (_) => const CachedMediaScreen(),
                    ),
                  );
                },
              ),
              // The transport settings (turn/blossom defaults ticket):
              // which mirror attachments upload to and which TURN relays
              // cross-network pairs fall back to.
              ListTile(
                leading: const Icon(
                  Icons.import_export_outlined,
                  color: HyfaeColors.accent,
                ),
                title: Text(l10n.settingsMediaTransportTitle),
                subtitle: Text(l10n.settingsMediaTransportSubtitle),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      settings: const RouteSettings(name: 'media-transport'),
                      builder: (_) => const MediaTransportScreen(),
                    ),
                  );
                },
              ),
              // Cache budgets (implicit-endorsement ticket 04): how many
              // notes to keep per followed author and per subscribed tag.
              ListTile(
                leading: const Icon(
                  Icons.storage_outlined,
                  color: HyfaeColors.accent,
                ),
                title: Text(l10n.storageTitle),
                subtitle: Text(l10n.settingsStorageSubtitle),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      settings: const RouteSettings(name: 'storage-settings'),
                      builder: (_) => const StorageSettingsScreen(),
                    ),
                  );
                },
              ),
              // The data & battery policy (data-saver spec): how much of
              // this device the node may spend, per condition.
              ListTile(
                leading: const Icon(
                  Icons.battery_saver_outlined,
                  color: HyfaeColors.accent,
                ),
                title: Text(l10n.dataSaverTitle),
                subtitle: Text(
                  l10n.dataSaverIntro,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                ),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      settings: const RouteSettings(name: 'data-saver'),
                      builder: (_) => const DataSaverScreen(),
                    ),
                  );
                },
              ),
            ],
          ),
          _SettingsSection(
            title: l10n.settingsSectionIdentity,
            children: <Widget>[
              // The NIP-07 extension toggle that used to open this section is
              // gone (ADR 0027, auth-login ticket 03): which key signs is a
              // fact about the account being opened, so it is chosen on the
              // account gate with the account, and the account sheet already
              // states which custody the open one has. A device-wide switch
              // here offered the same choice with different words a second
              // time, and applied it to whichever launch came next - including
              // one where somebody had typed a passphrase instead.
              ListTile(
                leading: const Icon(
                  Icons.vpn_key_outlined,
                  color: HyfaeColors.accent,
                ),
                title: Text(l10n.settingsKeysSecurityTitle),
                subtitle: Text(l10n.settingsKeysSecuritySubtitle),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      settings: const RouteSettings(name: 'keys-security'),
                      builder: (_) => const KeysSecurityScreen(),
                    ),
                  );
                },
              ),
              ListTile(
                leading: const Icon(
                  Icons.account_circle_outlined,
                  color: HyfaeColors.accent,
                ),
                title: Text(l10n.settingsProfileDetailsTitle),
                subtitle: Text(l10n.settingsProfileDetailsSubtitle),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      settings: const RouteSettings(name: 'profile-editor'),
                      builder: (_) => const ProfileEditorScreen(),
                    ),
                  );
                },
              ),
            ],
          ),
          _SettingsSection(
            title: l10n.settingsSectionWot,
            children: <Widget>[
              ListTile(
                leading: const Icon(Icons.balance, color: HyfaeColors.accent),
                title: Text(l10n.settingsTrustThresholdsTitle),
                subtitle: Text(l10n.settingsTrustThresholdsSubtitle),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      settings: const RouteSettings(name: 'trust-thresholds'),
                      builder: (_) => const TrustThresholdsScreen(),
                    ),
                  );
                },
              ),
              ListTile(
                leading: const Icon(
                  Icons.people_outline,
                  color: HyfaeColors.accent,
                ),
                title: Text(l10n.settingsTrustedContactsTitle),
                subtitle: Text(l10n.settingsTrustedContactsSubtitle),
                trailing: const Icon(Icons.chevron_right),
                onTap: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      settings: const RouteSettings(name: 'trusted-contacts'),
                      builder: (_) => const TrustedContactsScreen(),
                    ),
                  );
                },
              ),
            ],
          ),
          _SettingsSection(
            title: l10n.settingsSectionAbout,
            children: <Widget>[
              // Ticket 06: the tour is skippable, so the explanation has to be
              // reachable again by whoever skipped it - and by whoever is handed
              // the phone mid-tour and cannot ask where the pages went.
              const _FirstRunTourTile(),
              // Ticket 07: the visible end of "nothing fails invisibly" -
              // the failures this install recorded, ready to copy into a report.
              const _DiagnosticsTile(),
              // Relays-as-trackers ticket 14: the resilience story made
              // visible - what this device asked the network for, and what
              // it is quietly chasing on its own after a relay lost
              // something. Placed beside Diagnostics for the same reason:
              // both are "something failed or is in flight, here is what
              // that looks like right now".
              const _StandingRequestsTile(),
              ListTile(
                leading: const Icon(
                  Icons.info_outline,
                  color: HyfaeColors.textDim,
                ),
                title: Text(l10n.settingsVersionTitle),
                // The version string itself is data, not copy: it must
                // render byte-identically in every locale (release notes,
                // bug reports and the store listing all quote it verbatim).
                // PackageInfo reads the build's real version (pubspec's
                // version + build number) — the hardcoded string went
                // stale the moment the first build shipped.
                subtitle: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: <Widget>[
                    FutureBuilder<PackageInfo?>(
                      future: _packageInfo,
                      builder:
                          (
                            BuildContext context,
                            AsyncSnapshot<PackageInfo?> snapshot,
                          ) {
                            final PackageInfo? info = snapshot.data;
                            return Text(
                              info == null
                                  ? '...'
                                  : 'v${info.version}+${info.buildNumber}',
                            );
                          },
                    ),
                    // Ticket 09: the stamp this binary was BUILT FROM, so a
                    // tester answers "which build are you on?" by reading a
                    // line off the screen instead of us guessing from a
                    // file's mtime. Data like the version above - only the
                    // leading word is translated; `dev` means this build
                    // did not come from `make testbuild`.
                    Text(l10n.settingsBuildStamp(AppStamp.display)),
                  ],
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

/// The replay row for the first-run tour (user-testing ticket 06).
///
/// A push rather than a write to the tour's stored flag: this screen is a route
/// ABOVE the app's `home`, so a flag write would render the tour underneath this
/// one and let the reader discover it only on the way back. Pushed, the row
/// behaves like every other row here, and the tour's own finish pops it - the
/// same call that ends a first-run visit by swapping `home` for the shell.
///
/// The replayed run keeps its key page (unlike the run that follows a create,
/// where the recovery-phrase screen was that page a minute earlier): a reader
/// coming back for this is usually the one asking where their key lives.
class _FirstRunTourTile extends StatelessWidget {
  const _FirstRunTourTile();

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return ListTile(
      leading: const Icon(Icons.replay_outlined, color: HyfaeColors.accent),
      title: Text(l10n.settingsFirstRunTitle),
      subtitle: Text(l10n.settingsFirstRunSubtitle),
      trailing: const Icon(Icons.chevron_right),
      onTap: () {
        Navigator.of(context).push(
          MaterialPageRoute<void>(
            settings: const RouteSettings(name: 'first-run-tour'),
            builder: (_) => const FirstRunTour(),
          ),
        );
      },
    );
  }
}

/// The diagnostics row (user-testing ticket 07). Ordered right under the
/// tour in About: both rows exist for the moment something about this app
/// needs to be TOLD to somebody - replaying the explanation, or handing
/// over what this install saw fail.
class _DiagnosticsTile extends StatelessWidget {
  const _DiagnosticsTile();

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return ListTile(
      leading: const Icon(
        Icons.monitor_heart_outlined,
        color: HyfaeColors.accent,
      ),
      title: Text(l10n.settingsDiagnosticsTitle),
      subtitle: Text(l10n.settingsDiagnosticsSubtitle),
      trailing: const Icon(Icons.chevron_right),
      onTap: () {
        Navigator.of(context).push(
          MaterialPageRoute<void>(
            settings: const RouteSettings(name: 'diagnostics'),
            builder: (_) => const DiagnosticsScreen(),
          ),
        );
      },
    );
  }
}

/// The standing-requests row (relays-as-trackers ticket 14): a user-facing
/// window onto the same resilience machinery Diagnostics shows the
/// developer-facing half of - what this device is asking the network for,
/// right now, and why.
class _StandingRequestsTile extends StatelessWidget {
  const _StandingRequestsTile();

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return ListTile(
      leading: const Icon(Icons.cloud_sync_outlined, color: HyfaeColors.accent),
      title: Text(l10n.settingsStandingRequestsTitle),
      subtitle: Text(l10n.settingsStandingRequestsSubtitle),
      trailing: const Icon(Icons.chevron_right),
      onTap: () {
        Navigator.of(context).push(
          MaterialPageRoute<void>(
            settings: const RouteSettings(name: 'standing-requests'),
            builder: (_) => const StandingRequestsScreen(),
          ),
        );
      },
    );
  }
}

/// The language picker (i18n ticket 01, spec decision 8): three states —
/// follow the system, or force one of the shipped languages — written through
/// [localePreferenceProvider], which persists the choice itself.
///
/// The option names come from [appLanguageLabels] — the names in their own
/// language, plus the one translated label — which the account gate's chip row
/// reads too; why they are worded that way is said there, once.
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

    // The wording comes from the same function the account gate's chip row
    // reads (auth-login ticket 04): three options, one set of names.
    final Map<AppLocalePreference, String> labels = appLanguageLabels(l10n);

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
              title: Text(
                entry.value,
                style: const TextStyle(color: HyfaeColors.text, fontSize: 14),
              ),
            ),
        ],
      ),
    );
  }
}

/// The understood-languages entry point (i18n ticket 09): ticket 07
/// shipped the feed's language filter with its only editor buried in
/// the feed filter sheet, and the user reported they couldn't find it
/// ("I don't see preferred languages anywhere"). This tile is the
/// discoverable home — same provider, same editor widget
/// ([LanguagePickerSection]), different door. The subtitle states the
/// filter's semantics, including the empty-means-all rule, because a
/// hard filter that silently hides content must say what it does.
class _UnderstoodLanguagesTile extends ConsumerWidget {
  const _UnderstoodLanguagesTile();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<String> understood = ref.watch(understoodLanguagesProvider);

    return ListTile(
      leading: const Icon(Icons.translate, color: HyfaeColors.accent),
      title: Text(l10n.settingsUnderstoodLanguagesTitle),
      subtitle: Text(
        understood.isEmpty
            ? l10n.settingsUnderstoodLanguagesSubtitle
            : understood.join(', '),
      ),
      trailing: const Icon(Icons.chevron_right),
      onTap: () => showModalBottomSheet<void>(
        context: context,
        builder: (BuildContext sheetContext) => SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: SingleChildScrollView(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    l10n.settingsUnderstoodLanguagesTitle,
                    style: HyfaeText.title,
                  ),
                  const SizedBox(height: 16),
                  const LanguagePickerSection(),
                ],
              ),
            ),
          ),
        ),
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
/// moderation-ux tickets 05/06: local, reversible control over whose
/// labels can act on this viewer.
class _FlaggerRosterTile extends StatelessWidget {
  const _FlaggerRosterTile();

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return ListTile(
      leading: const Icon(
        Icons.manage_accounts_outlined,
        color: HyfaeTokens.accent,
      ),
      title: Text(l10n.flaggerRosterTitle),
      subtitle: Text(l10n.flaggerRosterSubtitle),
      trailing: const Icon(Icons.chevron_right),
      onTap: () => Navigator.of(context).push(
        MaterialPageRoute<void>(
          settings: const RouteSettings(name: 'flagger-roster'),
          builder: (_) => const FlaggerRosterScreen(),
        ),
      ),
    );
  }
}

/// The standing group's roster entry (moderation-standing ticket 06):
/// the flagger roster reached from its own section, where the tri-state
/// role picker (vouch / standard / exclude) lives. The standalone
/// [_FlaggerRosterTile] above stays — the moderation controls cluster
/// is where the screen's existing readers look; this section is the
/// standing-shaped door for the same surface.
class _StandingRosterTile extends StatelessWidget {
  const _StandingRosterTile();

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return ListTile(
      leading: const Icon(
        Icons.how_to_reg_outlined,
        color: HyfaeColors.accent,
      ),
      title: Text(l10n.standingSettingsRoster),
      subtitle: Text(l10n.standingSettingsRosterSubtitle),
      trailing: const Icon(Icons.chevron_right),
      onTap: () => Navigator.of(context).push(
        MaterialPageRoute<void>(
          settings: const RouteSettings(name: 'flagger-roster'),
          builder: (_) => const FlaggerRosterScreen(),
        ),
      ),
    );
  }
}

class _HiddenContentLogTile extends StatelessWidget {
  const _HiddenContentLogTile();

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return ListTile(
      leading: const Icon(
        Icons.visibility_off_outlined,
        color: HyfaeColors.accent,
      ),
      title: Text(l10n.hiddenContentLogTitle),
      subtitle: Text(l10n.settingsHiddenContentSubtitle),
      trailing: const Icon(Icons.chevron_right),
      onTap: () => Navigator.of(context).push(
        MaterialPageRoute<void>(
          settings: const RouteSettings(name: 'hidden-content-log'),
          builder: (_) => const HiddenContentLogScreen(),
        ),
      ),
    );
  }
}

/// The viewer's CW blur selection (the CW rework's second half,
/// direction flipped with the owner's "blurred even when not set in
/// settings" report): which content-warning categories blur for THIS
/// reader. Reads moderation.cwSettings.get on open, writes the full
/// selection on every toggle. The default is now SHOW: a category the
/// viewer never spoke about renders unblurred; only the tile's
/// un-checked categories (the explicit demotions) blur. The backend's
/// authored-CW auto-activation adds categories to the showing set on
/// the author's own cw-* labels — a warning the viewer declared is
/// information, not an attack.
class _CwBlurTile extends ConsumerStatefulWidget {
  const _CwBlurTile();

  @override
  ConsumerState<_CwBlurTile> createState() => _CwBlurTileState();
}

class _CwBlurTileState extends ConsumerState<_CwBlurTile> {
  static const List<String> _starterCategories = <String>[
    'violence',
    'gore',
    'sexual',
  ];

  // The per-category verdict: true = show unblurred, false = blur.
  // Absent = no preference and the flipped default shows it. Only the
  // EXPLICIT entries ride the wire — the settings map is the viewer's
  // recorded decisions, not a shadow of the default.
  Map<String, bool> _verdicts = <String, bool>{};
  bool _loaded = false;
  bool _writing = false;

  /// Every CW category the tile offers: the starters plus every cw-*
  /// label this node has actually held (seenCwCategoriesProvider — the
  /// same source the report sheet's picker reads) plus every category
  /// the viewer has recorded a verdict for, whichever direction. A
  /// custom category the user created ("chemical-burns") used to be
  /// invisible here: the tile offered only the three starters, so a
  /// created category had a blur effect the reader could never see or
  /// un-blur (the owner's "I added a test CW, still don't see it
  /// here").
  List<String> _categories(Set<String> seen) {
    return <String>[
      ..._starterCategories,
      ...seen.where((String c) => !_starterCategories.contains(c)),
      ..._verdicts.keys.where(
        (String c) =>
            !_starterCategories.contains(c) && !seen.contains(c),
      ),
    ];
  }

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final Map<String, Object?> payload = await ref.read(engineProvider).query(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationCwSettingsGet,
      );
      // The wire list is the SHOWING set (true verdicts) — a category
      // absent from it the viewer never spoke about (the flipped
      // default shows it) or once demoted. Demotions come back through
      // the labels read's cwBlur set, which the sheet reports beside
      // the showing set; here they merge into the same verdict map.
      final Set<String> showing = (payload['unblurred'] as List<Object?>? ??
              <Object?>[])
          .map((Object? e) => e?.toString() ?? '')
          .where((String e) => e.isNotEmpty)
          .toSet();
      final Set<String> blurring = (payload['blur'] as List<Object?>? ??
              <Object?>[])
          .map((Object? e) => e?.toString() ?? '')
          .where((String e) => e.isNotEmpty)
          .toSet();
      setState(() {
        _verdicts = <String, bool>{
          for (final String c in blurring) c: false,
          for (final String c in showing) c: true,
        };
        _loaded = true;
      });
    } on Exception {
      // Unreadable selection reads as no preferences: the flipped
      // default shows every category — blur is a decision, never a
      // default that ambushes.
      setState(() {
        _verdicts = <String, bool>{};
        _loaded = true;
      });
    }
  }

  Future<void> _toggle(String category) async {
    if (_writing) return;
    setState(() {
      // The toggle records the opposite of the CURRENT verdict; the
      // current verdict when nothing is recorded is "showing" (the
      // flipped default), so a first tap on a starter records the
      // demotion.
      final bool currentlyShowing = _verdicts[category] ?? true;
      _verdicts = Map<String, bool>.of(_verdicts)..[category] =
          !currentlyShowing;
      _writing = true;
    });
    try {
      // The wire list is the showing set: every category whose verdict
      // is true. (An explicit false entry is dropped here — the
      // backend's blur list derives from the labels read; the map is
      // the recorded decisions and the showing list is what it reports
      // back.)
      await ref.read(engineProvider).command(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationCwSettingsSet,
        payload: <String, Object?>{
          'unblurred': <String>[
            for (final MapEntry<String, bool> e in _verdicts.entries)
              if (e.value) e.key,
          ],
          'blur': <String>[
            for (final MapEntry<String, bool> e in _verdicts.entries)
              if (!e.value) e.key,
          ],
        },
      );
    } finally {
      setState(() => _writing = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // The held cw-* values, normalized the way the picker normalizes
    // them (the wire carries cw-<category>; the prefs key on the bare
    // category, matching _unblurred's contents).
    final Set<String> seen = <String>{
      for (final SeenCwCategory item
          in ref.watch(seenCwCategoriesProvider).value ?? const <SeenCwCategory>[])
        normalizeCwCategory(item.value),
    }..removeWhere((String c) => c.isEmpty);
    final List<String> categories = _categories(seen);
    return ListTile(
      leading: const Icon(Icons.blur_on, color: HyfaeColors.accent),
      title: Text(l10n.settingsCwBlurTitle),
      subtitle: _loaded
          ? Text(l10n.settingsCwBlurSubtitle(
              _verdicts.values.where((bool show) => show).length,
            ))
          : Text(l10n.settingsCwBlurLoading),
      trailing: Wrap(
        spacing: 4,
        children: <Widget>[
          for (final String category in categories)
            FilterChip(
              label: Text(category),
              // Checked = the category SHOWS unblurred (the recorded
              // verdict or the flipped default when nothing is
              // recorded).
              selected: _verdicts[category] ?? true,
              onSelected: _writing ? null : (_) => _toggle(category),
            ),
        ],
      ),
    );
  }
}

class _ModerationEffectsTile extends ConsumerStatefulWidget {
  @override
  ConsumerState<_ModerationEffectsTile> createState() =>
      _ModerationEffectsTileState();
}

class _ModerationEffectsTileState
    extends ConsumerState<_ModerationEffectsTile> {
  bool? _enabled;
  bool _writing = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final Map<String, Object?> payload = await ref.read(engineProvider).query(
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
      await ref.read(engineProvider).command(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationSetEffects,
        payload: <String, Object?>{'enabled': value},
      );
      if (mounted) setState(() => _enabled = value);
    } catch (e) {
      // A failed write leaves the previous state showing, named rather
      // than silent.
      debugPrint('settings: moderation effects write failed: $e');
    } finally {
      if (mounted) setState(() => _writing = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return SwitchListTile(
      secondary: const Icon(
        Icons.visibility_off_outlined,
        color: HyfaeColors.accent,
      ),
      title: Text(l10n.settingsLabelEffectsTitle),
      subtitle: Text(l10n.settingsLabelEffectsSubtitle),
      value: _enabled ?? true,
      onChanged: _writing ? null : _write,
    );
  }
}

/// The auto topic-signal opt-in (network-pooling ticket 03): a
/// SharedPreferences-backed switch that arms the topic module's
/// auto-signal worker and re-arms it on every boot. The engine's worker
/// publishes per-tag top-relay editions for tags this node has itself
/// posted under — the interest gate is structural, not a preference.
class _AutoSignalsTile extends ConsumerStatefulWidget {
  const _AutoSignalsTile();

  @override
  ConsumerState<_AutoSignalsTile> createState() => _AutoSignalsTileState();
}

class _AutoSignalsTileState extends ConsumerState<_AutoSignalsTile> {
  static const String _prefKey = 'autoSignalsEnabled';
  bool? _enabled;
  bool _writing = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    final SharedPreferences prefs = await SharedPreferences.getInstance();
    final bool stored = prefs.getBool(_prefKey) ?? false;
    if (mounted) setState(() => _enabled = stored);
    if (stored) {
      // Re-arm on every boot: the topic module's worker state is
      // per-cycle, so a restart resets it to off unless the op says
      // otherwise.
      await _send(true);
    }
  }

  Future<void> _write(bool value) async {
    if (_writing) return;
    setState(() => _writing = true);
    final SharedPreferences prefs = await SharedPreferences.getInstance();
    await prefs.setBool(_prefKey, value);
    final bool sent = await _send(value);
    if (mounted) {
      setState(() {
        _enabled = value;
        _writing = false;
      });
    }
    if (!sent && mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context).commonRetry)),
      );
    }
  }

  /// Sends the topic.autoSignals op; returns whether the engine accepted
  /// it. A send failure does not roll the preference back — the next boot
  /// re-arms — but the snackbar names the miss.
  Future<bool> _send(bool value) async {
    try {
      await ref.read(engineProvider).command(
        module: BackendEndpoints.topicModule,
        operation: BackendEndpoints.topicAutoSignals,
        payload: <String, Object?>{'enabled': value},
      );
      return true;
    } catch (e) {
      debugPrint('settings: autoSignals write failed: $e');
      return false;
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return SwitchListTile(
      secondary: const Icon(
        Icons.cell_tower_outlined,
        color: HyfaeColors.accent,
      ),
      title: Text(l10n.settingsAutoSignalsTitle),
      subtitle: Text(l10n.settingsAutoSignalsSubtitle),
      value: _enabled ?? false,
      onChanged: _writing ? null : _write,
    );
  }
}

/// The relay budget settings (relays-as-trackers ticket 03; redesigned
/// 2026-12-05): the app's demand on relays and on its own serving
/// queue, asked in plain language and rebased on the design default —
/// the tile starts with NO override sent, reads what the node actually
/// runs back through relay.state, and the Default choice means "the
/// app manages this", not a third hard-coded posture. Both write ops
/// write live state on the failover and serve services — session-local
/// by design (the composition root's defaults re-arm on the next boot).
class _RelayBudgetTile extends ConsumerStatefulWidget {
  const _RelayBudgetTile();

  @override
  ConsumerState<_RelayBudgetTile> createState() => _RelayBudgetTileState();
}

class _RelayBudgetTileState extends ConsumerState<_RelayBudgetTile> {
  // null = the Default choice: nothing has been overridden, so save
  // sends no profile op. 'foreground'/'background' are the two manual
  // overrides.
  String? _profile;
  // null = untouched: the field starts EMPTY, not prefilled with a
  // hard-coded "64" that lies the moment the design default moves;
  // the state read fills it once, with what the node actually runs.
  TextEditingController? _capacity;
  String _readProfile = '';
  int _readBudget = 0;
  int _readCapacity = 0;
  bool _loaded = false;
  bool _saving = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _capacity?.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    try {
      final Map<String, Object?> payload = await ref.read(engineProvider).query(
        module: BackendEndpoints.relayModule,
        operation: BackendEndpoints.relayState,
      );
      final String profile = payload['profile']?.toString() ?? '';
      final int budget = (payload['budget'] as num?)?.toInt() ?? 0;
      final int capacity = (payload['capacity'] as num?)?.toInt() ?? 0;
      if (!mounted) return;
      setState(() {
        _readProfile = profile;
        _readBudget = budget;
        _readCapacity = capacity;
        _capacity ??= TextEditingController(
          text: capacity > 0 ? '$capacity' : '',
        );
        _loaded = true;
      });
    } on Exception {
      // Unreadable state: the tile still works — the override choices
      // render, the field stays empty, and the design-default note
      // degrades to the generic "the app manages this" line. Never a
      // fake number.
      if (!mounted) return;
      setState(() {
        _capacity ??= TextEditingController();
        _loaded = true;
      });
    }
  }

  Future<void> _save() async {
    if (_saving) return;
    setState(() => _saving = true);
    final AppLocalizations l10n = AppLocalizations.of(context);
    try {
      // Only what the user changed goes on the wire: the Default
      // posture sends nothing (the design default governs), an unset
      // capacity sends nothing. A save that changes nothing still
      // confirms — "Apply" applied exactly your selection, which is
      // none.
      if (_profile != null) {
        await ref.read(engineProvider).command(
          module: BackendEndpoints.relayModule,
          operation: BackendEndpoints.relaySetProfile,
          payload: <String, Object?>{'profile': _profile},
        );
      }
      final int? capacity = int.tryParse(_capacity?.text.trim() ?? '');
      // Only an actual change goes on the wire: the field is prefilled
      // from the state read, so "I didn't touch it" parses equal and
      // sends nothing — a re-write of the running number is not a
      // setting change. When the state read failed (_readCapacity 0),
      // any typed value differs and sends.
      if (capacity != null &&
          capacity >= 1 &&
          capacity <= 4096 &&
          capacity != _readCapacity) {
        await ref.read(engineProvider).command(
          module: BackendEndpoints.relayModule,
          operation: BackendEndpoints.relaySetServeCapacity,
          payload: <String, Object?>{'capacity': capacity},
        );
      }
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(l10n.settingsRelayCapacitySaved)),
        );
      }
      // Read back what took effect, so the note and the field show the
      // services' truth, not the form's hope.
      await _load();
    } catch (e) {
      debugPrint('relay settings write failed: $e');
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool defaultIsBackground = _readProfile == 'background';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
          child: Text(
            l10n.settingsRelayProfileLabel,
            style: const TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 12,
              fontWeight: FontWeight.w600,
            ),
          ),
        ),
        // RadioGroup (the 3.32 API) owns the group value and the
        // change callback; the tiles carry only their own value. The
        // Default choice is _profile == null: no override sent.
        RadioGroup<String?>(
          groupValue: _profile,
          onChanged: (v) => setState(() => _profile = v),
          child: Column(
            children: [
              RadioListTile<String?>(
                title: Text(l10n.settingsRelayProfileDefault),
                value: null,
              ),
              RadioListTile<String?>(
                title: Text(l10n.settingsRelayProfileForeground),
                value: 'foreground',
              ),
              RadioListTile<String?>(
                title: Text(l10n.settingsRelayProfileBackground),
                value: 'background',
              ),
            ],
          ),
        ),
        if (_loaded && _readBudget > 0)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Text(
              defaultIsBackground
                  ? l10n.settingsRelayProfileDefaultNoteBackground(
                      _readBudget,
                    )
                  : l10n.settingsRelayProfileDefaultNote(_readBudget),
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
          ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
          child: TextField(
            controller: _capacity,
            keyboardType: TextInputType.number,
            decoration: InputDecoration(
              labelText: l10n.settingsRelayCapacityLabel,
              helperText: _readCapacity > 0
                  ? l10n.settingsRelayCapacityHint(_readCapacity)
                  : null,
              border: const OutlineInputBorder(),
            ),
          ),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
          child: FilledButton(
            onPressed: _saving ? null : _save,
            child: Text(l10n.settingsRelayApply),
          ),
        ),
      ],
    );
  }
}

/// The usage-data consent toggle (product-insights ticket 01, the
/// sweep's grilling Q2): the visible switch that names what is
/// collected - feed load times, data volumes, feature usage counts,
/// never post content - and whose off means off (the service drops
/// its pending batch and stops buffering). The build-config posture
/// still governs whether a URL exists at all: a build without one
/// sends nothing regardless of this switch.
class _TelemetryTile extends ConsumerStatefulWidget {
  const _TelemetryTile();

  @override
  ConsumerState<_TelemetryTile> createState() => _TelemetryTileState();
}

class _TelemetryTileState extends ConsumerState<_TelemetryTile> {
  bool? _enabled;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    _enabled ??= TelemetryService.instance.shareEnabled;
    return SwitchListTile(
      secondary: const Icon(Icons.insights_outlined, color: HyfaeColors.accent),
      title: Text(l10n.settingsTelemetryTitle),
      subtitle: Text(l10n.settingsTelemetrySubtitle),
      value: _enabled ?? true,
      onChanged: (on) async {
        await TelemetryService.instance.setShareEnabled(on);
        if (mounted) setState(() => _enabled = on);
      },
    );
  }
}

/// The viewer's per-value effect preferences (moderation ticket 14):
/// for each acting base value, what an applied verdict does — hide,
/// blur, nothing, or the default. Reads
/// moderation.effectPrefs.get on open, writes the full map on every
/// change; an unreadable setting reads as the defaults, the same
/// fail-open direction every moderation setting chose.
class _EffectPrefsTile extends ConsumerStatefulWidget {
  const _EffectPrefsTile();

  @override
  ConsumerState<_EffectPrefsTile> createState() => _EffectPrefsTileState();
}

class _EffectPrefsTileState extends ConsumerState<_EffectPrefsTile> {
  // The acting values across BOTH tallies: the post set (spam, nsfw)
  // and the person set (harassment, bot, impersonation — the person
  // values' hide default demotes to badge with 'none'). The owner's
  // "there are always only these 2" report was this list, not the
  // wire: the person values existed and acted, the panel just never
  // showed them.
  static const List<String> _values = <String>[
    'spam',
    'nsfw',
    'harassment',
    'bot',
    'impersonation',
  ];
  static const List<String> _choices = <String>[
    'default',
    'hide',
    'blur',
    'none',
  ];

  Map<String, String> _prefs = <String, String>{};
  bool _loaded = false;
  bool _writing = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final Map<String, Object?> payload = await ref.read(engineProvider).query(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationEffectPrefsGet,
      );
      final Map<String, Object?> raw =
          (payload['prefs'] as Map? ?? <String, Object?>{})
              .cast<String, Object?>();
      setState(() {
        _prefs = raw.map(
          (String key, Object? value) => MapEntry(key, value?.toString() ?? ''),
        );
        _loaded = true;
      });
    } on Exception {
      // Unreadable preferences read as the defaults — the same
      // fail-open direction the backend chose.
      setState(() => _loaded = true);
    }
  }

  Future<void> _set(String value, String choice) async {
    if (_writing) return;
    setState(() {
      _writing = true;
      _error = null;
      final Map<String, String> next = Map<String, String>.from(_prefs);
      if (choice == 'default') {
        next.remove(value);
      } else {
        next[value] = choice;
      }
      _prefs = next;
    });
    try {
      await ref.read(engineProvider).command(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationEffectPrefsSet,
        payload: <String, Object?>{'prefs': _prefs},
      );
    } on Exception catch (error) {
      setState(() => _error = '$error');
      await _load();
    } finally {
      if (mounted) setState(() => _writing = false);
    }
  }

  String _label(AppLocalizations l10n, String value) {
    switch (value) {
      case 'spam':
        return l10n.moderationReasonSpam;
      case 'nsfw':
        return l10n.moderationReasonNsfw;
      case 'harassment':
        return l10n.moderationReasonHarassment;
      case 'bot':
        return l10n.moderationReasonBot;
      case 'impersonation':
        return l10n.moderationReasonImpersonation;
    }
    return value;
  }

  String _choiceLabel(AppLocalizations l10n, String choice) {
    switch (choice) {
      case 'hide':
        return l10n.settingsEffectPrefsHide;
      case 'blur':
        return l10n.settingsEffectPrefsBlur;
      case 'none':
        return l10n.settingsEffectPrefsNone;
    }
    return l10n.settingsEffectPrefsDefault;
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return ListTile(
      contentPadding: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space3,
      ),
      title: Text(l10n.settingsEffectPrefsTitle),
      subtitle: _loaded
          ? Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(
                  l10n.settingsEffectPrefsSubtitle,
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
                if (_error != null)
                  Text(
                    _error!,
                    style: HyfaeText.caption.copyWith(color: HyfaeColors.red),
                  ),
                for (final String value in _values)
                  Row(
                    children: <Widget>[
                      SizedBox(
                        width: 96,
                        child: Text(
                          _label(l10n, value),
                          style: HyfaeText.bodySmall,
                        ),
                      ),
                      Expanded(
                        child: SegmentedButton<String>(
                          segments: <ButtonSegment<String>>[
                            for (final String choice in _choices)
                              ButtonSegment<String>(
                                value: choice,
                                label: Text(
                                  _choiceLabel(l10n, choice),
                                  style: HyfaeText.caption,
                                ),
                              ),
                          ],
                          selected: <String>{_prefs[value] ?? 'default'},
                          onSelectionChanged: _writing
                              ? null
                              : (Set<String> selection) =>
                                    _set(value, selection.single),
                        ),
                      ),
                    ],
                  ),
              ],
            )
          : const Padding(
              padding: EdgeInsets.symmetric(vertical: HyfaeTokens.space2),
              child: SizedBox(
                height: 20,
                width: 20,
                child: CircularProgressIndicator(strokeWidth: 2),
              ),
            ),
    );
  }
}
