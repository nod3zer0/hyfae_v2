import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/author_profiles_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../shared/widgets/avatar_widget.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../profile/profile_screen.dart';

/// One row of the self-vector screens: the viewer's stated trust
/// toward one person under one tag (empty tag = the overall axis).
@immutable
class _TrustCell {
  const _TrustCell({
    required this.tag,
    required this.person,
    required this.score,
    required this.mass,
  });

  final String tag;
  final String person;
  final double score;
  final double mass;
}

/// Shared engine read: `rating.selfVector` — the persisted self
/// vector (stored, not decayed), so the screens edit exactly what was
/// set, never what forgetting has already thinned.
Future<List<_TrustCell>> _loadSelfVector(WidgetRef ref) async {
  final evt = await EngineHelper.sendRequest(
    engine: ref.read(engineProvider),
    module: BackendEndpoints.ratingModule,
    operation: BackendEndpoints.ratingSelfVector,
    type: EngineOperationType.query,
    payload: {},
  );
  final List<Object?> entries =
      (evt.payload['entries'] as List<Object?>?) ?? const <Object?>[];
  return <_TrustCell>[
    for (final Object? row in entries)
      if (row is Map<Object?, Object?>)
        _TrustCell(
          tag: (row['tag'] ?? '').toString(),
          person: (row['person'] ?? '').toString(),
          score: ((row['score'] as num?) ?? 0.5).toDouble(),
          mass: ((row['mass'] as num?) ?? 0).toDouble(),
        ),
  ];
}

/// The write: `rating.setTrust {tag, person, score}` — the same op the
/// trust-setting flows already use. Score 0 is stated absence (the
/// engine clears the cell), so the delete affordance is a 0 write.
Future<void> _setTrust(
  WidgetRef ref,
  String tag,
  String person,
  double score,
) async {
  await EngineHelper.sendRequest(
    engine: ref.read(engineProvider),
    module: BackendEndpoints.ratingModule,
    operation: BackendEndpoints.ratingSetTrust,
    type: EngineOperationType.query,
    payload: <String, Object?>{
      'tag': tag,
      'person': person,
      'score': score,
    },
  );
}

/// A person row shared by both self-vector screens: name from the
/// shared profile cache (npub fallback), avatar, and a tap that opens
/// the person's profile — a trust setting is about someone, so the row
/// goes to them.
class _PersonRow extends ConsumerWidget {
  const _PersonRow({
    required this.pubkey,
    required this.onScore,
    required this.score,
    required this.deletable,
  });

  final String pubkey;
  final double score;
  final Future<void> Function(double) onScore;
  final bool deletable;

  void _openProfile(BuildContext context) {
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        settings: RouteSettings(name: 'profile-$pubkey'),
        builder: (_) => ProfileScreen(authorPubkey: pubkey),
      ),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AuthorProfile profile = ref.watch(avatarAwareAuthorProvider(pubkey));
    final String name = profile.name?.trim().isNotEmpty == true
        ? profile.name!.trim()
        : npub.shortPubkey(pubkey);
    return ListTile(
      contentPadding: EdgeInsets.zero,
      leading: AvatarWidget(
        url: profile.avatarUrl,
        name: name,
        avatarSha256: profile.avatarSha256,
        avatarCid: profile.avatarCid,
        authorPubkey: pubkey,
      ),
      title: Text(name, overflow: TextOverflow.ellipsis),
      onTap: () => _openProfile(context),
      subtitle: _TrustSlider(score: score, onScore: onScore, deletable: deletable),
    );
  }
}

/// The 0–1 slider that commits on change-end (a write per drag tick
/// would flood the engine) and, on the thresholds screen, the delete
/// affordance (a 0 write — stated absence, the engine clears the cell).
class _TrustSlider extends ConsumerStatefulWidget {
  const _TrustSlider({
    required this.score,
    required this.onScore,
    required this.deletable,
  });

  final double score;
  final Future<void> Function(double) onScore;
  final bool deletable;

  @override
  ConsumerState<_TrustSlider> createState() => _TrustSliderState();
}

class _TrustSliderState extends ConsumerState<_TrustSlider> {
  late double _value = widget.score;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Row(
      children: <Widget>[
        Expanded(
          child: Slider(
            value: _value.clamp(0.0, 1.0),
            min: 0,
            max: 1,
            divisions: 20,
            label: _value.toStringAsFixed(2),
            onChanged: (double v) => setState(() => _value = v),
            onChangeEnd: (double v) => widget.onScore(v),
          ),
        ),
        if (widget.deletable)
          IconButton(
            icon: const Icon(Icons.delete_outline),
            tooltip: l10n.trustRemoveSetting,
            onPressed: () async {
              setState(() => _value = 0);
              await widget.onScore(0);
            },
          ),
      ],
    );
  }
}

/// The search field both screens share: matches against the resolved
/// display name, the raw pubkey and the npub — typing either half of
/// what a person is finds them.
class _TrustSearchField extends StatelessWidget {
  const _TrustSearchField({required this.onChanged});

  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        HyfaeTokens.space4,
        HyfaeTokens.space2,
        HyfaeTokens.space4,
        0,
      ),
      child: TextField(
        onChanged: onChanged,
        decoration: InputDecoration(
          hintText: l10n.trustSearchHint,
          prefixIcon: const Icon(Icons.search, size: 18),
          isDense: true,
        ),
      ),
    );
  }
}

/// Empty and error states, shared.
Widget _trustStateWidget(BuildContext context, {Object? error, required bool empty}) {
  final AppLocalizations l10n = AppLocalizations.of(context);
  return Center(
    child: Padding(
      padding: const EdgeInsets.all(HyfaeTokens.space4),
      child: Text(
        error != null
            ? '$error'
            : empty
                ? l10n.trustThresholdsEmpty
                : l10n.trustedContactsEmpty,
        style: HyfaeText.caption,
        textAlign: TextAlign.center,
      ),
    ),
  );
}

/// Trust thresholds: the viewer's own per-tag trust settings, grouped
/// by tag (overall first), each person editable in place and tappable
/// through to their profile. This is the Write surface of the web of
/// trust — what the reader asserts, not what they receive.
class TrustThresholdsScreen extends ConsumerWidget {
  const TrustThresholdsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.settingsTrustThresholdsTitle)),
      body: FutureBuilder<List<_TrustCell>>(
        future: _loadSelfVector(ref),
        builder: (context, snapshot) {
          if (snapshot.connectionState != ConnectionState.done) {
            return const Center(child: CircularProgressIndicator());
          }
          if (snapshot.hasError) {
            return _trustStateWidget(context, error: snapshot.error, empty: false);
          }
          final List<_TrustCell> cells = snapshot.data ?? const <_TrustCell>[];
          if (cells.isEmpty) {
            return _trustStateWidget(context, empty: true);
          }
          return _ThresholdsBody(cells: cells);
        },
      ),
    );
  }
}

class _ThresholdsBody extends ConsumerStatefulWidget {
  const _ThresholdsBody({required this.cells});

  final List<_TrustCell> cells;

  @override
  ConsumerState<_ThresholdsBody> createState() => _ThresholdsBodyState();
}

class _ThresholdsBodyState extends ConsumerState<_ThresholdsBody> {
  String _query = '';

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String needle = _query.trim().toLowerCase();
    final AuthorProfiles cache = ref.watch(authorProfilesProvider);

    bool matches(_TrustCell cell) {
      if (needle.isEmpty) return true;
      if (cell.tag.contains(needle)) return true;
      if (cell.person.toLowerCase().contains(needle)) return true;
      if (npub.encodeNpub(cell.person)?.contains(needle) == true) return true;
      final String? name = cache.of(cell.person).name;
      return name?.toLowerCase().contains(needle) == true;
    }

    final List<_TrustCell> visible = widget.cells.where(matches).toList(growable: false);
    // Group by tag: the overall axis first, then tags alphabetically;
    // inside a group, the strongest trust leads.
    final Map<String, List<_TrustCell>> groups = <String, List<_TrustCell>>{};
    for (final _TrustCell cell in visible) {
      (groups[cell.tag] ??= <_TrustCell>[]).add(cell);
    }
    final List<String> orderedTags = groups.keys.toList()
      ..sort((String a, String b) {
        if (a.isEmpty) return -1;
        if (b.isEmpty) return 1;
        return a.compareTo(b);
      });

    return ListView(
      children: <Widget>[
        _TrustSearchField(
          onChanged: (String value) => setState(() => _query = value),
        ),
        if (orderedTags.isEmpty)
          Padding(
            padding: const EdgeInsets.all(HyfaeTokens.space4),
            child: Text(
              l10n.trustSearchNoMatch,
              style: HyfaeText.caption,
              textAlign: TextAlign.center,
            ),
          ),
        for (final MapEntry<String, List<_TrustCell>> group
            in _orderedGroups(groups).entries)
          ...<Widget>[
            Padding(
              padding: const EdgeInsets.fromLTRB(
                HyfaeTokens.space4,
                HyfaeTokens.space4,
                HyfaeTokens.space4,
                HyfaeTokens.space1,
              ),
              child: Text(
                group.key.isEmpty ? l10n.trustAxisOverall : group.key,
                style: HyfaeText.label,
              ),
            ),
            for (final _TrustCell cell in group.value)
              _PersonRow(
                pubkey: cell.person,
                score: cell.score,
                deletable: true,
                onScore: (double score) =>
                    _setTrust(ref, cell.tag, cell.person, score),
              ),
          ],
      ],
    );
  }

  /// Overall axis first, then tags alphabetically; inside a group the
  /// strongest trust leads.
  Map<String, List<_TrustCell>> _orderedGroups(
    Map<String, List<_TrustCell>> groups,
  ) {
    final List<String> tags = groups.keys.toList()
      ..sort((String a, String b) {
        if (a.isEmpty) return -1;
        if (b.isEmpty) return 1;
        return a.compareTo(b);
      });
    return <String, List<_TrustCell>>{
      for (final String tag in tags)
        tag: (groups[tag] ?? <_TrustCell>[])
          ..sort((_TrustCell a, _TrustCell b) => b.score.compareTo(a.score)),
    };
  }
}

/// Trusted contacts: the same self vector, read side — people the
/// reader has vouched for, overall axis first, sorted by stated
/// trust, each row opening the person's profile and naming the tags
/// they are trusted under.
class TrustedContactsScreen extends ConsumerWidget {
  const TrustedContactsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.settingsTrustedContactsTitle)),
      body: FutureBuilder<List<_TrustCell>>(
        future: _loadSelfVector(ref),
        builder: (context, snapshot) {
          if (snapshot.connectionState != ConnectionState.done) {
            return const Center(child: CircularProgressIndicator());
          }
          if (snapshot.hasError) {
            return _trustStateWidget(context, error: snapshot.error, empty: false);
          }
          final List<_TrustCell> cells = snapshot.data ?? const <_TrustCell>[];
          if (cells.isEmpty) {
            return _trustStateWidget(context, empty: true);
          }
          return _ContactsBody(cells: cells);
        },
      ),
    );
  }
}

class _ContactsBody extends ConsumerStatefulWidget {
  const _ContactsBody({required this.cells});

  final List<_TrustCell> cells;

  @override
  ConsumerState<_ContactsBody> createState() => _ContactsBodyState();
}

class _ContactsBodyState extends ConsumerState<_ContactsBody> {
  String _query = '';

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String needle = _query.trim().toLowerCase();
    final AuthorProfiles cache = ref.watch(authorProfilesProvider);

    bool matches(String person) {
      if (needle.isEmpty) return true;
      if (person.toLowerCase().contains(needle)) return true;
      if (npub.encodeNpub(person)?.contains(needle) == true) return true;
      final String? name = cache.of(person).name;
      return name?.toLowerCase().contains(needle) == true;
    }

    // Aggregate per person: the overall axis decides the headline
    // score when it exists, otherwise the strongest tagged score.
    final Map<String, double> headline = <String, double>{};
    final Map<String, List<_TrustCell>> byPerson = <String, List<_TrustCell>>{};
    for (final _TrustCell cell in widget.cells) {
      (byPerson[cell.person] ??= <_TrustCell>[]).add(cell);
      if (cell.tag.isEmpty) {
        headline[cell.person] = cell.score;
      } else {
        final double existing = headline[cell.person] ?? -1;
        if (cell.score > existing) headline[cell.person] = cell.score;
      }
    }
    final List<String> people = byPerson.keys.where(matches).toList()
      ..sort((String a, String b) =>
          (headline[b] ?? 0).compareTo(headline[a] ?? 0));

    return ListView(
      children: <Widget>[
        _TrustSearchField(
          onChanged: (String value) => setState(() => _query = value),
        ),
        if (people.isEmpty)
          Padding(
            padding: const EdgeInsets.all(HyfaeTokens.space4),
            child: Text(
              l10n.trustSearchNoMatch,
              style: HyfaeText.caption,
              textAlign: TextAlign.center,
            ),
          ),
        for (final String person in people)
          _ContactRow(
            person: person,
            cells: byPerson[person]!,
            headline: headline[person] ?? 0,
            onScore: (String tag, double score) =>
                _setTrust(ref, tag, person, score),
          ),
      ],
    );
  }
}

class _ContactRow extends ConsumerStatefulWidget {
  const _ContactRow({
    required this.person,
    required this.cells,
    required this.headline,
    required this.onScore,
  });

  final String person;
  final List<_TrustCell> cells;
  final double headline;
  final Future<void> Function(String tag, double score) onScore;

  @override
  ConsumerState<_ContactRow> createState() => _ContactRowState();
}

class _ContactRowState extends ConsumerState<_ContactRow> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AuthorProfile profile = ref.watch(
      avatarAwareAuthorProvider(widget.person),
    );
    final String name = profile.name?.trim().isNotEmpty == true
        ? profile.name!.trim()
        : npub.shortPubkey(widget.person);
    return Column(
      children: <Widget>[
        ListTile(
          contentPadding: const EdgeInsets.symmetric(
            horizontal: HyfaeTokens.space4,
          ),
          leading: AvatarWidget(
            url: profile.avatarUrl,
            name: name,
            avatarSha256: profile.avatarSha256,
            avatarCid: profile.avatarCid,
            authorPubkey: widget.person,
          ),
          title: Text(name, overflow: TextOverflow.ellipsis),
          subtitle: Text(
            // The tags the trust rides, overall excluded (it is the
            // headline number already).
            [
              for (final _TrustCell cell in widget.cells)
                if (cell.tag.isNotEmpty) cell.tag,
            ].join(', '),
            overflow: TextOverflow.ellipsis,
          ),
          trailing: Row(
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              Text(
                l10n.trustedContactsScore(widget.headline),
                style: HyfaeText.caption,
              ),
              if (widget.cells.any((_TrustCell cell) => cell.tag.isNotEmpty))
                IconButton(
                  icon: Icon(
                    _expanded ? Icons.expand_less : Icons.expand_more,
                  ),
                  tooltip: l10n.trustedContactsPerTagToggle,
                  onPressed: () => setState(() => _expanded = !_expanded),
                ),
            ],
          ),
          onTap: () => Navigator.of(context).push(
            MaterialPageRoute<void>(
              settings: RouteSettings(name: 'profile-${widget.person}'),
              builder: (_) => ProfileScreen(authorPubkey: widget.person),
            ),
          ),
        ),
        if (_expanded)
          Padding(
            padding: const EdgeInsets.only(left: HyfaeTokens.space6),
            child: Column(
              children: <Widget>[
                for (final _TrustCell cell
                    in widget.cells.where((_TrustCell c) => c.tag.isNotEmpty))
                  ListTile(
                    dense: true,
                    contentPadding: const EdgeInsets.symmetric(
                      horizontal: HyfaeTokens.space4,
                    ),
                    title: Text(cell.tag, style: HyfaeText.body),
                    subtitle: _TrustSlider(
                      score: cell.score,
                      deletable: false,
                      onScore: (double score) =>
                          widget.onScore(cell.tag, score),
                    ),
                  ),
              ],
            ),
          ),
      ],
    );
  }
}
