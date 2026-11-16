import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/profile/network_provider.dart';
import '../../modules/search/search_screen.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/author_profiles_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../src/core/contracts/backend_endpoints.dart';
import 'avatar_widget.dart';
import 'copyable_error_text.dart';

/// Reusable local-only person picker. Search never publishes a network want;
/// a row is the person's public identity, never a generated display name.
class PersonMentionPicker extends ConsumerStatefulWidget {
  const PersonMentionPicker({super.key});

  static Future<PersonHit?> show(BuildContext context) {
    return showModalBottomSheet<PersonHit>(
      context: context,
      isScrollControlled: true,
      builder: (_) => const PersonMentionPicker(),
    );
  }

  @override
  ConsumerState<PersonMentionPicker> createState() =>
      _PersonMentionPickerState();
}

class _PersonMentionPickerState extends ConsumerState<PersonMentionPicker> {
  final TextEditingController _query = TextEditingController();
  Timer? _debounce;
  int _searchGeneration = 0;
  List<PersonHit> _searchRows = const <PersonHit>[];
  bool _searching = false;
  Object? _error;

  @override
  void dispose() {
    _debounce?.cancel();
    _query.dispose();
    super.dispose();
  }

  void _searchChanged(String value) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 300), () => _search(value));
  }

  Future<void> _search(String query) async {
    final q = query.trim();
    final generation = ++_searchGeneration;
    if (q.isEmpty) {
      if (!mounted) return;
      setState(() {
        _searchRows = const <PersonHit>[];
        _searching = false;
        _error = null;
      });
      return;
    }
    setState(() {
      _searching = true;
      _error = null;
    });
    try {
      final payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.searchModule,
        operation: BackendEndpoints.searchQuery,
        payload: <String, Object?>{
          'query': q,
          'scopes': <String>['people'],
          'limit': 30,
          'askNetwork': false,
        },
      );
      if (!mounted || generation != _searchGeneration) return;
      final raw = payload['people'] as List<dynamic>? ?? const <dynamic>[];
      setState(() {
        _searchRows = raw
            .whereType<Map>()
            .map((person) => PersonHit.fromWire(person.cast<String, Object?>()))
            .where((person) => person.pubkey.isNotEmpty)
            .toList(growable: false);
        _searching = false;
      });
    } catch (error) {
      if (!mounted || generation != _searchGeneration) return;
      setState(() {
        _searching = false;
        _error = error;
      });
    }
  }

  void _ensureProfiles(List<String> pubkeys) {
    if (pubkeys.isNotEmpty) {
      unawaited(ref.read(authorProfilesProvider).ensureFetched(pubkeys));
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final queryText = _query.text.trim();
    final follows = ref.watch(followsProvider);
    final keyboard = MediaQuery.viewInsetsOf(context).bottom;
    return SafeArea(
      top: false,
      child: Padding(
        padding: EdgeInsets.only(bottom: keyboard),
        child: SizedBox(
          height: 480,
          child: Column(
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 16, 16, 8),
                child: Text(l10n.peoplePickerTitle, style: HyfaeText.heading),
              ),
              Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: 16,
                  vertical: 8,
                ),
                child: TextField(
                  key: const ValueKey<String>('person-mention-search'),
                  controller: _query,
                  autofocus: true,
                  decoration: InputDecoration(
                    labelText: l10n.peoplePickerSearchHint,
                    prefixIcon: const Icon(Icons.person_search_outlined),
                    suffixIcon: _searching
                        ? const SizedBox(
                            width: 18,
                            height: 18,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : null,
                  ),
                  textInputAction: TextInputAction.search,
                  onChanged: _searchChanged,
                  onSubmitted: _search,
                ),
              ),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 16),
                child: Align(
                  alignment: Alignment.centerLeft,
                  child: Text(
                    queryText.isEmpty
                        ? l10n.peoplePickerFollowed
                        : l10n.peoplePickerResults,
                    style: HyfaeText.caption,
                  ),
                ),
              ),
              if (_error != null)
                Padding(
                  padding: const EdgeInsets.all(12),
                  child: CopyableErrorText(
                    l10n.peoplePickerSearchFailed(_error.toString()),
                  ),
                ),
              Expanded(
                child: queryText.isNotEmpty
                    ? _peopleList(_searchRows)
                    : follows.when(
                        data: (pubkeys) {
                          _ensureProfiles(pubkeys);
                          return _peopleList(
                            pubkeys
                                .where((key) => key.isNotEmpty)
                                .map(
                                  (key) => PersonHit(
                                    pubkey: key,
                                    name: '',
                                    avatarUrl: '',
                                  ),
                                )
                                .toList(growable: false),
                          );
                        },
                        loading: () =>
                            const Center(child: CircularProgressIndicator()),
                        error: (_, __) => _peopleList(const <PersonHit>[]),
                      ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _peopleList(List<PersonHit> people) {
    final unique = <String, PersonHit>{};
    for (final person in people) {
      unique.putIfAbsent(person.pubkey, () => person);
    }
    if (unique.isEmpty) {
      return Center(
        child: Text(
          AppLocalizations.of(context).peoplePickerNoResults,
          style: HyfaeText.bodySmall,
        ),
      );
    }
    return ListView.builder(
      padding: EdgeInsets.zero,
      itemCount: unique.length,
      itemBuilder: (context, index) =>
          _PersonMentionRow(person: unique.values.elementAt(index)),
    );
  }
}

class _PersonMentionRow extends ConsumerWidget {
  const _PersonMentionRow({required this.person});

  final PersonHit person;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final profile = ref.watch(avatarAwareAuthorProvider(person.pubkey));
    final displayName = (profile.name ?? '').isNotEmpty
        ? profile.name!
        : (person.name.isNotEmpty
              ? person.name
              : npub.shortPubkey(person.pubkey));
    final avatarName = displayName == npub.shortPubkey(person.pubkey)
        ? null
        : displayName;
    final cachedUrl = profile.avatarUrl;
    final selectedUrl = (cachedUrl?.isNotEmpty ?? false)
        ? cachedUrl!
        : person.avatarUrl;
    return ListTile(
      leading: AvatarWidget(
        radius: 16,
        name: avatarName,
        url: selectedUrl,
        avatarCid: profile.avatarCid,
        avatarSha256: profile.avatarSha256,
      ),
      title: Text(displayName),
      subtitle: Text(npub.shortPubkey(person.pubkey), style: HyfaeText.caption),
      onTap: () => Navigator.of(context).pop(
        PersonHit(
          pubkey: person.pubkey,
          name: displayName,
          avatarUrl: selectedUrl,
        ),
      ),
    );
  }
}
