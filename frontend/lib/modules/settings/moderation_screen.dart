import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/cw_categories_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../feed/widgets/content_warning_picker.dart' show normalizeCwCategory;
import '../moderation/curated_lists_screen.dart';
import '../moderation/label_responses_panel.dart';
import 'flagger_roster_screen.dart';
import 'hidden_content_log_screen.dart';

/// The dedicated moderation screen (the owner's GRILLING + design ask:
/// "this will get confusing quickly" about the settings rows): ONE
/// surface gathering what the settings section sprawled — the master
/// effects switch, the per-value verdict actions, the CW blur
/// selection, and the doors to the standing roster and the hidden log.
/// The settings section keeps a single entry tile.
///
/// Section order follows the reader's question: does anything act at
/// all (the switch), what does each label do (the verdict matrix),
/// which warnings blur (the CW selection), then the two doors (who
/// labels for me; what has been hidden).
class ModerationScreen extends StatelessWidget {
  const ModerationScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.moderationPageTitle)),
      body: ListView(
        children: <Widget>[
          _Section(
            title: l10n.settingsSectionModeration,
            children: const <Widget>[
              ModerationEffectsTile(),
              EffectPrefsPanel(),
              CwBlurPanel(),
            ],
          ),
          _Section(
            title: l10n.connectedModerationSettings,
            children: <Widget>[
              const LabelResponsesPanel(),
              _NavRow(
                icon: Icons.playlist_add_check,
                title: l10n.curatedListsTitle,
                subtitle: l10n.curatedListsSettingsSubtitle,
                routeName: 'curated-moderation-lists',
                builder: (_) => const CuratedListsScreen(),
              ),
            ],
          ),
          _Section(
            title: l10n.standingSettingsTitle,
            children: <Widget>[
              _NavRow(
                icon: Icons.how_to_reg_outlined,
                title: l10n.standingSettingsRoster,
                subtitle: l10n.standingSettingsRosterSubtitle,
                routeName: 'flagger-roster',
                builder: (_) => const FlaggerRosterScreen(),
              ),
            ],
          ),
          _Section(
            title: l10n.hiddenContentLogTitle,
            children: <Widget>[
              _NavRow(
                icon: Icons.visibility_off_outlined,
                title: l10n.hiddenContentLogTitle,
                subtitle: l10n.settingsHiddenContentSubtitle,
                routeName: 'hidden-content-log',
                builder: (_) => const HiddenContentLogScreen(),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

/// One titled group of rows — the settings screen's own section
/// shape, carried here so the two surfaces read as one family.
class _Section extends StatelessWidget {
  const _Section({required this.title, required this.children});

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

/// One navigation row (the roster and the hidden log's doors).
class _NavRow extends StatelessWidget {
  const _NavRow({
    required this.icon,
    required this.title,
    required this.subtitle,
    required this.routeName,
    required this.builder,
  });

  final IconData icon;
  final String title;
  final String subtitle;
  final String routeName;
  final WidgetBuilder builder;

  @override
  Widget build(BuildContext context) {
    return ListTile(
      leading: Icon(icon, color: HyfaeColors.accent),
      title: Text(title),
      subtitle: Text(subtitle),
      trailing: const Icon(Icons.chevron_right),
      onTap: () => Navigator.of(context).push(
        MaterialPageRoute<void>(
          settings: RouteSettings(name: routeName),
          builder: builder,
        ),
      ),
    );
  }
}

/// The moderation effects kill-switch (wayfinder ticket 02): whether
/// label effects act (nsfw blur, spam hide, off-topic detach) or render
/// as badges only. Reads the current state on open, writes through
/// moderation.setEffects, defaults to on — the honest empty state is
/// "on", never a silent off.
class ModerationEffectsTile extends ConsumerStatefulWidget {
  const ModerationEffectsTile({super.key});

  @override
  ConsumerState<ModerationEffectsTile> createState() =>
      _ModerationEffectsTileState();
}

class _ModerationEffectsTileState extends ConsumerState<ModerationEffectsTile> {
  bool? _enabled;
  bool _writing = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final Map<String, Object?> payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.moderationModule,
            operation: BackendEndpoints.moderationGetEffects,
            payload: const <String, Object?>{},
            // Boot-window congestion: the read re-issues idempotently.
            retries: 2,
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
      await ref
          .read(engineProvider)
          .command(
            module: BackendEndpoints.moderationModule,
            operation: BackendEndpoints.moderationSetEffects,
            payload: <String, Object?>{'enabled': value},
          );
      if (mounted) setState(() => _enabled = value);
    } catch (e) {
      // A failed write leaves the previous state showing, named rather
      // than silent.
      debugPrint('moderation: effects write failed: $e');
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

/// The per-value verdict matrix (the owner's dedicated-page ask): one
/// row per label value — spam, nsfw (the post set) and harassment, bot,
/// impersonation (the person set) — each a segmented hide/blur/none
/// choice over the 'default' reset. The CW selection still steers
/// warning blurs; the two panels sit adjacent so that relationship
/// reads as design, not accident.
class EffectPrefsPanel extends ConsumerStatefulWidget {
  const EffectPrefsPanel({super.key});

  @override
  ConsumerState<EffectPrefsPanel> createState() => _EffectPrefsPanelState();
}

class _EffectPrefsPanelState extends ConsumerState<EffectPrefsPanel> {
  // The acting values across BOTH tallies: the post set (spam, nsfw)
  // and the person set (harassment, bot, impersonation — the person
  // values' hide default demotes to badge with 'none').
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
  Map<String, List<String>> _scopes = <String, List<String>>{};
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
      final Map<String, Object?> payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.moderationModule,
            operation: BackendEndpoints.moderationEffectPrefsGet,
            // Boot-window congestion: the read re-issues idempotently.
            retries: 2,
          );
      final Map<String, Object?> raw =
          (payload['prefs'] as Map? ?? <String, Object?>{})
              .cast<String, Object?>();
      final rawScopes = (payload['scopes'] as Map? ?? <String, Object?>{})
          .cast<String, Object?>();
      setState(() {
        _prefs = raw.map(
          (String key, Object? value) => MapEntry(key, value?.toString() ?? ''),
        );
        _scopes = rawScopes.map(
          (key, value) => MapEntry(
            key,
            (value as List? ?? const []).map((tag) => tag.toString()).toList(),
          ),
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
      await ref
          .read(engineProvider)
          .command(
            module: BackendEndpoints.moderationModule,
            operation: BackendEndpoints.moderationEffectPrefsSet,
            payload: <String, Object?>{'prefs': _prefs, 'scopes': _scopes},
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
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: HyfaeTokens.space3),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          const SizedBox(height: HyfaeTokens.space2),
          Text(l10n.settingsEffectPrefsTitle, style: HyfaeText.body),
          const SizedBox(height: 2),
          Text(
            l10n.settingsEffectPrefsSubtitle,
            style: HyfaeText.caption.copyWith(color: HyfaeTokens.textSecondary),
          ),
          if (_error != null)
            Text(
              _error!,
              style: HyfaeText.caption.copyWith(color: HyfaeColors.red),
            ),
          const SizedBox(height: HyfaeTokens.space2),
          if (!_loaded)
            const Padding(
              padding: EdgeInsets.symmetric(vertical: HyfaeTokens.space2),
              child: SizedBox(
                height: 20,
                width: 20,
                child: CircularProgressIndicator(strokeWidth: 2),
              ),
            )
          else
            for (final String value in _values)
              LayoutBuilder(
                builder: (context, constraints) {
                  if (constraints.maxWidth < 420) {
                    return Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        Text(_label(l10n, value), style: HyfaeText.bodySmall),
                        Wrap(
                          spacing: HyfaeTokens.space1,
                          runSpacing: HyfaeTokens.space1,
                          children: <Widget>[
                            for (final String choice in _choices)
                              ChoiceChip(
                                label: Text(_choiceLabel(l10n, choice)),
                                selected:
                                    (_prefs[value] ?? 'default') == choice,
                                onSelected: _writing
                                    ? null
                                    : (_) => _set(value, choice),
                              ),
                          ],
                        ),
                      ],
                    );
                  }
                  return Row(
                    children: <Widget>[
                      SizedBox(
                        width: 108,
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
                  );
                },
              ),
          const SizedBox(height: HyfaeTokens.space2),
        ],
      ),
    );
  }
}

/// The viewer's CW blur selection (the CW rework's second half,
/// direction flipped with the owner's "blurred even when not set in
/// settings" report): which content-warning categories blur for THIS
/// reader. Reads moderation.cwSettings.get on open, writes the full
/// selection on every toggle. The default is now SHOW: a category the
/// viewer never spoke about renders unblurred; only the panel's
/// un-checked categories (the explicit demotions) blur. The backend's
/// authored-CW auto-activation adds categories to the showing set on
/// the author's own cw-* labels — a warning the viewer declared is
/// information, not an attack.
class CwBlurPanel extends ConsumerStatefulWidget {
  const CwBlurPanel({super.key});

  @override
  ConsumerState<CwBlurPanel> createState() => _CwBlurPanelState();
}

class _CwBlurPanelState extends ConsumerState<CwBlurPanel> {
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

  /// Every CW category the panel offers: the starters plus every cw-*
  /// label this node has actually held (seenCwCategoriesProvider — the
  /// same source the report sheet's picker reads) plus every category
  /// the viewer has recorded a verdict for, whichever direction.
  List<String> _categories(Set<String> seen) {
    return <String>[
      ..._starterCategories,
      ...seen.where((String c) => !_starterCategories.contains(c)),
      ..._verdicts.keys.where(
        (String c) => !_starterCategories.contains(c) && !seen.contains(c),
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
      final Map<String, Object?> payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.moderationModule,
            operation: BackendEndpoints.moderationCwSettingsGet,
            // Boot-window congestion: the read re-issues idempotently.
            retries: 2,
          );
      final List<Object?> blurring =
          payload['blur'] as List<Object?>? ?? const <Object?>[];
      final List<Object?> showing =
          payload['unblurred'] as List<Object?>? ?? const <Object?>[];
      setState(() {
        _verdicts = <String, bool>{
          for (final Object? c in blurring)
            if (c is String) normalizeCwCategory(c): false,
          for (final Object? c in showing)
            if (c is String) normalizeCwCategory(c): true,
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
      _verdicts = Map<String, bool>.of(_verdicts)
        ..[category] = !currentlyShowing;
      _writing = true;
    });
    try {
      // The wire list is the showing set: every category whose verdict
      // is true. (An explicit false entry is dropped here — the
      // backend's blur list derives from the labels read; the map is
      // the recorded decisions and the showing list is what it reports
      // back.)
      await ref
          .read(engineProvider)
          .command(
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
          in ref.watch(seenCwCategoriesProvider).value ??
              const <SeenCwCategory>[])
        normalizeCwCategory(item.value),
    }..removeWhere((String c) => c.isEmpty);
    final List<String> categories = _categories(seen);
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: HyfaeTokens.space3),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          const SizedBox(height: HyfaeTokens.space2),
          Text(l10n.settingsCwBlurTitle, style: HyfaeText.body),
          const SizedBox(height: 2),
          Text(
            _loaded
                ? l10n.settingsCwBlurSubtitle(
                    _verdicts.values.where((bool show) => show).length,
                  )
                : l10n.settingsCwBlurLoading,
            style: HyfaeText.caption.copyWith(color: HyfaeTokens.textSecondary),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          Wrap(
            spacing: 4,
            runSpacing: 4,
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
          const SizedBox(height: HyfaeTokens.space2),
        ],
      ),
    );
  }
}
