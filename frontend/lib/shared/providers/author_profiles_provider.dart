import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_contracts.dart' show EngineEvent;
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../models/profile.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// One author's identity as this session knows it (identity-presentation
/// tickets 01–02): name and avatar, held in ONE place so every surface —
/// feed rows, the people-in-tag row, DMs, profiles — reads the same
/// source and the engine's profile events patch it live.
///
/// The cache's contract is the no-name-no-slot rule's backend half:
/// [AuthorProfile.hasName] is the entry ticket to a feed slot. A
/// profile the node has never fetched resolves to
/// [AuthorProfile.unknown] — known-absent, never a lying empty name.
class AuthorProfile {
  const AuthorProfile({
    required this.pubkey,
    this.name,
    this.avatarUrl,
    this.fetched = false,
  });

  /// The honest unknown: the node has no kind-0 for this author yet.
  /// Distinct from a fetched profile with no name — the rule treats
  /// them differently (unfetched defers the slot, fetched-nameless
  /// falls to the description fallback at read time).
  static const AuthorProfile unknown = AuthorProfile(pubkey: '');

  final String pubkey;
  final String? name;
  final String? avatarUrl;

  /// Whether a kind-0 was actually seen for this author. A
  /// nameless-but-fetched profile still defers the slot (the fallback
  /// order runs at render, not here — this cache answers "what is
  /// known", the feed decides what that allows).
  final bool fetched;

  bool get hasName => (name ?? '').isNotEmpty;
}

/// The shared author-profile cache (identity-presentation ticket 02's
/// settled design): one Riverpod source keyed by pubkey, seeded by
/// `profile.fetch` (bounded, deduped in flight), patched live by the
/// engine's profile events. Consumers watch the family provider; the
/// fetch-all-holding [AuthorProfiles.ensureFetched] is the feed's
/// bounded wait's workhorse.
class AuthorProfiles {
  AuthorProfiles(this._ref);

  final Ref _ref;
  final Map<String, AuthorProfile> _cache = <String, AuthorProfile>{};
  final Map<String, Future<AuthorProfile?>> _inFlight =
      <String, Future<AuthorProfile?>>{};
  final StreamController<String> _changes =
      StreamController<String>.broadcast();

  /// The live patch channel: emits a pubkey whenever its cached
  /// profile changes. Providers rebuild rows on it without reopening.
  Stream<String> get changes => _changes.stream;

  AuthorProfile of(String pubkey) => _cache[pubkey] ?? AuthorProfile.unknown;

  /// True when the cache holds a fetched kind-0 for the author.
  bool has(String pubkey) => _cache[pubkey]?.fetched ?? false;

  /// True while the author's fetch is between start and settle. This
  /// is the loading gate's question — NOT "does the author have a
  /// profile" (a failed fetch has none forever, and must read as
  /// nameless-settled, not eternally loading).
  bool isFetching(String pubkey) => _inFlight.containsKey(pubkey);

  /// Fetches one author's kind-0 (deduped in flight; a held entry is
  /// returned without a new request). A failed fetch resolves null —
  /// the caller renders the nameless form, never errors the feed.
  Future<AuthorProfile?> fetch(String pubkey) async {
    if (pubkey.isEmpty || _cache.containsKey(pubkey)) {
      return _cache[pubkey];
    }
    return _inFlight.putIfAbsent(pubkey, () async {
      try {
        final Map<String, Object?> payload = await EngineHelper.sendQuery(
          engine: _ref.read(engineProvider),
          module: BackendEndpoints.profileModule,
          operation: BackendEndpoints.profileFetch,
          payload: <String, Object?>{'pubkey': pubkey},
          timeout: const Duration(seconds: 10),
        );
        final profile = _fromFetch(payload, pubkey);
        _store(profile);
        return profile;
      } on Exception {
        return null;
      } finally {
        _inFlight.remove(pubkey);
      }
    });
  }

  /// The feed's bounded wait: fetch every not-yet-held author on the
  /// page, in parallel, resolving when all settle (landed or failed).
  /// The caller caps the wait (700 ms settled design) — this method
  /// never blocks past its own per-fetch timeout, and the caller's
  /// deadline wins by simply not awaiting the remainder: settled
  /// fetches patch live through [changes] anyway.
  Future<void> ensureFetched(Iterable<String> pubkeys) async {
    final missing = pubkeys
        .where((String pk) => pk.isNotEmpty && !_cache.containsKey(pk))
        .toSet();
    if (missing.isEmpty) {
      return;
    }
    await Future.wait(missing.map(fetch), eagerError: false);
  }

  /// Seeds from a feed/profile read's already-known name/avatar (the
  /// payloads carry them), so the cache starts warm without a fetch
  /// round-trip. A known name never gets overwritten by an emptier
  /// one — presence wins.
  void seed(Map<String, Profile> known) {
    var changed = false;
    known.forEach((String pubkey, Profile profile) {
      final existing = _cache[pubkey];
      if (existing == null || !existing.fetched) {
        _cache[pubkey] = AuthorProfile(
          pubkey: pubkey,
          name: (profile.nickname ?? '').isEmpty
              ? existing?.name
              : profile.nickname,
          avatarUrl: (profile.avatarUrl ?? '').isEmpty
              ? existing?.avatarUrl
              : profile.avatarUrl,
          fetched: true,
        );
        changed = true;
      }
    });
    if (changed) {
      _notify(known.keys);
    }
  }

  /// The live patch: the engine's profile event stream calls this when
  /// a kind-0 lands. Name and avatar update in place; a fetched-but-
  /// nameless update keeps whatever the cache had (an explicitly empty
  /// name on the wire is a fetch failure shape, not a name removal).
  void applyEvent(String pubkey, {String? name, String? avatarUrl}) {
    if (pubkey.isEmpty) {
      return;
    }
    final existing = _cache[pubkey] ?? AuthorProfile.unknown;
    _cache[pubkey] = AuthorProfile(
      pubkey: pubkey,
      name: (name ?? '').isEmpty ? existing.name : name,
      avatarUrl: (avatarUrl ?? '').isEmpty ? existing.avatarUrl : avatarUrl,
      fetched: true,
    );
    _notify(<String>[pubkey]);
  }

  void _store(AuthorProfile profile) {
    _cache[profile.pubkey] = profile;
    _notify(<String>[profile.pubkey]);
  }

  void _notify(Iterable<String> pubkeys) {
    // Deferred: the warm-start seed runs inside a widget's build (the
    // feed gate), and invalidating a provider mid-build throws. The
    // microtask lands between frames — same rebuild, legal timing.
    scheduleMicrotask(() {
      for (final String pk in pubkeys) {
        _changes.add(pk);
      }
      _ref.read(authorProfilesVersionProvider.notifier).tick();
    });
  }

  AuthorProfile _fromFetch(Map<String, Object?> payload, String pubkey) {
    final Map<String, Object?>? profile =
        payload['profile'] as Map<String, Object?>?;
    final Map<String, Object?> source = profile ?? payload;
    return AuthorProfile(
      pubkey: pubkey,
      name: source['name']?.toString(),
      avatarUrl: source['avatarUrl']?.toString(),
      fetched: true,
    );
  }
}

/// The version counter providers watch to rebuild on any patch (the
/// family can't watch a StreamController without one rebuild per
/// key; the counter makes each read of `authorProfileProvider(pk)`
/// re-evaluate against the current cache state).
class _VersionController extends Notifier<int> {
  @override
  int build() => 0;
  void tick() => state++;
}

final authorProfilesVersionProvider = NotifierProvider<_VersionController, int>(
  _VersionController.new,
);

final authorProfilesProvider = Provider<AuthorProfiles>((ref) {
  final cache = AuthorProfiles(ref);
  // The live patch channel (ticket 02): the engine pushes a
  // profile.updated notification per ingested kind-0 (the module's
  // notify seam), which arrives here as an EngineEvent of type
  // 'notification' from the profile module. Applying it patches every
  // surface reading the cache — no reopen, no rebuild, no refetch.
  final sub = ref.read(engineProvider).events.listen((EngineEvent event) {
    if (event.type != 'notification') {
      return;
    }
    final Object raw = event.payload;
    if (raw is! Map) {
      return;
    }
    final Map<String, Object?> payload = raw.cast<String, Object?>();
    if (payload['type']?.toString() != 'profile.updated') {
      return;
    }
    final Map<String, Object?> inner =
        (payload['payload'] as Map<Object?, Object?>?)
            ?.cast<String, Object?>() ??
        <String, Object?>{};
    cache.applyEvent(
      inner['pubkey']?.toString() ?? '',
      name: inner['name']?.toString(),
      avatarUrl: inner['avatarUrl']?.toString(),
    );
  });
  ref.onDispose(sub.cancel);
  ref.onDispose(cache.dispose);
  return cache;
});

extension _AuthorProfilesDispose on AuthorProfiles {
  void dispose() => _changes.close();
}

/// One author's profile as a watchable family over the shared cache.
/// Watching this + the version counter is the "read the one source"
/// rule: a row rebuilds when its author's entry changes and only then.
final authorProfileProvider = Provider.autoDispose
    .family<AuthorProfile, String>((ref, pubkey) {
      final cache = ref.watch(authorProfilesProvider);
      // The version tick is what makes this re-read after a patch.
      ref.watch(authorProfilesVersionProvider);
      return cache.of(pubkey);
    });
