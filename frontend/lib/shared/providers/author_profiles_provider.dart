import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_contracts.dart';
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
    this.avatarCid,
    this.avatarSha256,
    this.fetched = false,
    this.failed = false,
  });

  /// The honest unknown: the node has no kind-0 for this author yet.
  /// Distinct from a fetched profile with no name — the rule treats
  /// them differently (unfetched defers the slot, fetched-nameless
  /// falls to the description fallback at read time).
  static const AuthorProfile unknown = AuthorProfile(pubkey: '');

  final String pubkey;
  final String? name;
  final String? avatarUrl;

  /// Content-addressed avatar identity, used when URL is absent.
  final String? avatarCid;
  final String? avatarSha256;

  /// Whether a kind-0 was actually seen for this author. A
  /// nameless-but-fetched profile still defers the slot (the fallback
  /// order runs at render, not here — this cache answers "what is
  /// known", the feed decides what that allows).
  final bool fetched;

  /// The identity gate's failure stamp (identity-presentation ticket
  /// 02, the owner's amended rule): a profile fetch that ERRORED - the
  /// row renders with the npub plus a network-issue label, never a
  /// disappearing slot. Distinct from fetched-and-nameless (a real
  /// profile that simply carries no name), which renders without the
  /// label.
  final bool failed;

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
  // A feed seed can hold a name but no avatar identity. Resolve each
  // such pubkey once, rather than treating the partial seed as a
  // fetched complete profile and leaving URL-less avatars invisible.
  final Set<String> _avatarResolutionTried = <String>{};
  // The identity gate's failure stamps (identity-presentation ticket
  // 02): pubkeys whose last fetch ERRORED. A failed author renders the
  // npub-plus-label form until a retry succeeds - the stamp clears the
  // moment a fetch lands anything.
  final Set<String> _failed = <String>{};
  final StreamController<String> _changes =
      StreamController<String>.broadcast();
  // The network ask's batch queue (the 12:5x live run: a feed page
  // fired up to 12 concurrent profile.fetch ops, each with a
  // one-pubkey list, each running its own relay QueryRecent on the
  // single engine connection — 10s waits plus the read contention).
  // One fetch serves the whole batch: the pubkeys coalesce into ONE
  // fetch command, and every waiting fetch resolves its post-fetch
  // profile.get off the same landing.
  final Map<String, List<Completer<void>>> _batchQueue =
      <String, List<Completer<void>>>{};
  Timer? _batchTimer;

  /// The coalesce window for profile.fetch asks: a scroll burst's card
  /// mounts land in one batch. Short enough that the first ask waits
  /// no longer than a frame plus this; long enough to catch the burst.
  static const Duration profileFetchBatchWindow = Duration(milliseconds: 120);

  /// The live patch channel: emits a pubkey whenever its cached
  /// profile changes. Providers rebuild rows on it without reopening.
  Stream<String> get changes => _changes.stream;

  AuthorProfile of(String pubkey) {
    final AuthorProfile? held = _cache[pubkey];
    if (held != null) {
      if (!_failed.contains(pubkey)) return held;
      return AuthorProfile(
        pubkey: held.pubkey,
        name: held.name,
        avatarUrl: held.avatarUrl,
        avatarCid: held.avatarCid,
        avatarSha256: held.avatarSha256,
        fetched: held.fetched,
        failed: true,
      );
    }
    if (_failed.contains(pubkey)) {
      // The honest failure form: no kind-0, the fetch errored - the
      // npub-plus-label shape, not a slot that pretends all is well.
      return AuthorProfile(pubkey: pubkey, failed: true);
    }
    return AuthorProfile.unknown;
  }

  /// True when the author's LAST fetch errored (the network-issue
  /// label's condition). A later successful fetch clears it.
  bool failed(String pubkey) => _failed.contains(pubkey);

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
  Future<AuthorProfile?> fetch(String pubkey, {bool force = false}) async {
    // A forced refresh must still await an ordinary fetch already in
    // flight; otherwise rebuilds start duplicate profile reads.
    final Future<AuthorProfile?>? pending = _inFlight[pubkey];
    if (pending != null) return pending;
    final AuthorProfile known = of(pubkey);
    if (pubkey.isEmpty || (!force && _cache.containsKey(pubkey))) {
      return known;
    }
    return _inFlight.putIfAbsent(pubkey, () async {
      try {
        // profile.get is the local truth first. An empty GetResponse is the
        // documented null shape for "nothing ingested", not a failed query;
        // sendQuery's no-data guard would turn that absence into a thrown
        // exception before profile.fetch ever ran.
        final heldEvent = await _ref
            .read(engineProvider)
            .request(
              module: BackendEndpoints.profileModule,
              operation: BackendEndpoints.profileGet,
              type: EngineOperationType.query,
              payload: <String, Object?>{'pubkey': pubkey},
              timeout: const Duration(seconds: 10),
              // Boot-burst contention: idempotent read, re-issued. The 16:29
              // storm log shows this 10s wait burning without a ladder while
              // every sendQuery site retried around it.
              retries: 2,
            );
        if (heldEvent.type == 'error') {
          throw Exception(heldEvent.payload['message'] ?? 'profile.get failed');
        }
        final Map<String, Object?> held = heldEvent.payload;
        // A wire seed can already hold a richer name/avatar than this
        // node's nodes table (the name rode a note's author block, not a
        // kind-0). The cache never regresses: emptier reads patch nothing.
        final AuthorProfile base = of(pubkey);
        final AuthorProfile local = AuthorProfile(
          pubkey: pubkey,
          name: held['name']?.toString(),
          avatarUrl: held['avatarUrl']?.toString(),
          avatarCid: held['avatarCid']?.toString(),
          avatarSha256: held['avatarSha256']?.toString(),
          fetched: true,
        );
        final AuthorProfile merged = _mergeProfile(base, local);
        if (merged.hasName ||
            (merged.avatarUrl ?? '').isNotEmpty ||
            (merged.avatarCid ?? '').isNotEmpty ||
            (merged.avatarSha256 ?? '').isNotEmpty) {
          _store(merged);
          return merged;
        }

        // profile.fetch is the network ask for a genuinely missing kind-0.
        // Its response is a count, not the kind-0 itself; profile.updated
        // events patch the cache when ingestion completes. The ask rides
        // the batch queue: the page's concurrent fetches coalesce into
        // ONE fetch command (the handler takes a pubkey list), so a
        // twelve-card scroll runs one relay round-trip, not twelve.
        await _enqueueProfileFetch(pubkey);

        // The backend's fetch ingests synchronously before it answers.
        // Read the row again instead of assuming the notification event
        // has already landed: a profile that was fetched on this very
        // command must not be parked as fetched-and-nameless until some
        // later event happens to arrive.
        final afterFetch = await _ref
            .read(engineProvider)
            .request(
              module: BackendEndpoints.profileModule,
              operation: BackendEndpoints.profileGet,
              type: EngineOperationType.query,
              payload: <String, Object?>{'pubkey': pubkey},
              timeout: const Duration(seconds: 10),
              // Same boot-burst contention as the fetch's first read.
              retries: 2,
            );
        final Map<String, Object?> fetchedHeld = afterFetch.type == 'error'
            ? const <String, Object?>{}
            : afterFetch.payload;
        final AuthorProfile fetchedLocal = AuthorProfile(
          pubkey: pubkey,
          name: fetchedHeld['name']?.toString(),
          avatarUrl: fetchedHeld['avatarUrl']?.toString(),
          avatarCid: fetchedHeld['avatarCid']?.toString(),
          avatarSha256: fetchedHeld['avatarSha256']?.toString(),
          fetched: true,
        );

        // The local read above already settled "nothing held" as of now.
        // Marking fetched here makes the feed gate settle instead of
        // retrying forever on a genuinely absent profile; a late
        // profile.updated event still patches the row live. The merge
        // keeps a wire-seeded name over the empty network result.
        final AuthorProfile fetched = _mergeProfile(
          _mergeProfile(base, fetchedLocal),
          AuthorProfile(pubkey: pubkey, fetched: true),
        );
        _store(fetched);
        return fetched;
      } on Exception {
        // The failure stamp (identity-presentation ticket 02): the row
        // renders npub-plus-network-issue-label; a retry that lands
        // anything clears it.
        _failed.add(pubkey);
        // The version tick rides _notify: the watching providers
        // rebuild only when the counter ticks, so the stamp must go
        // through the same channel every other patch uses.
        _notify(<String>[pubkey]);
        return null;
      } finally {
        _inFlight.remove(pubkey);
      }
    });
  }

  /// A partial feed seed must not hide an avatar-only metadata fetch.
  /// One forced backfill per author per engine instance; any HTTP URL or
  /// avatar sha256 is already resolvable and does not poll.
  Future<void> resolveAvatar(String pubkey) async {
    final AuthorProfile known = of(pubkey);
    if (pubkey.isEmpty ||
        (known.avatarUrl ?? '').isNotEmpty ||
        (known.avatarSha256 ?? '').isNotEmpty ||
        !_avatarResolutionTried.add(pubkey)) {
      return;
    }
    await fetch(pubkey, force: true);
  }

  /// The feed's bounded wait: fetch every not-yet-held author on the
  /// page, in parallel, resolving when all settle (landed or failed).
  /// The caller caps the wait (700 ms settled design) — this method
  /// never blocks past its own per-fetch timeout, and the caller's
  /// deadline wins by simply not awaiting the remainder: settled
  /// fetches patch live through [changes] anyway.
  /// The fetch-command's batch queue: the window [profileFetchBatchWindow]
  /// collects the page's concurrent fetches; the flush sends ONE
  /// profile.fetch with every collected pubkey and completes each
  /// waiter. A failed command completes the batch and the individual
  /// fetches throw (their own catch stamps the failure) — the shape
  /// the unbatched command had, shared by the whole page.
  Future<void> _enqueueProfileFetch(String pubkey) {
    final completer = Completer<void>();
    _batchQueue.putIfAbsent(pubkey, () => <Completer<void>>[]).add(completer);
    _batchTimer ??= Timer(profileFetchBatchWindow, _flushProfileFetchBatch);
    return completer.future;
  }

  void _flushProfileFetchBatch() {
    _batchTimer = null;
    // Swap the live queue out under the flush: everything captured
    // here is complete, and enqueues that land while the command is
    // in flight re-arm their own timer.
    final batch = Map<String, List<Completer<void>>>.of(_batchQueue);
    _batchQueue.clear();
    if (batch.isEmpty) return;
    final waiters = <Completer<void>>[for (final list in batch.values) ...list];
    unawaited(() async {
      try {
        await _ref
            .read(engineProvider)
            .command(
              module: BackendEndpoints.profileModule,
              operation: BackendEndpoints.profileFetch,
              payload: <String, Object?>{
                'pubkeys': batch.keys.toList(growable: false),
              },
              timeout: const Duration(seconds: 10),
            );
        for (final completer in waiters) {
          completer.complete();
        }
      } on Exception catch (e) {
        for (final completer in waiters) {
          completer.completeError(e);
        }
      }
    }());
  }

  /// Keeps the richer of two reads for each field. An emptier local
  /// row must never erase a name or avatar the cache already holds —
  /// the wire seed and profile events patch forward, not backward.
  AuthorProfile _mergeProfile(AuthorProfile held, AuthorProfile incoming) {
    String? pick(String? heldValue, String? incomingValue) =>
        (incomingValue ?? '').isNotEmpty ? incomingValue : heldValue;
    return AuthorProfile(
      pubkey: incoming.pubkey.isNotEmpty ? incoming.pubkey : held.pubkey,
      name: pick(held.name, incoming.name),
      avatarUrl: pick(held.avatarUrl, incoming.avatarUrl),
      avatarCid: pick(held.avatarCid, incoming.avatarCid),
      avatarSha256: pick(held.avatarSha256, incoming.avatarSha256),
      fetched: incoming.fetched || held.fetched,
    );
  }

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
      final AuthorProfile? existing = _cache[pubkey];
      // A seed is not a downgrade. An already-held row that came back
      // empty (a fetch that settled before the kind-0 ingested) must
      // still accept the richer name/avatar a later wire row carries —
      // otherwise the feed hides a named author because an earlier
      // empty read is pinned in the cache.
      final AuthorProfile incoming = AuthorProfile(
        pubkey: pubkey,
        name: profile.nickname,
        avatarUrl: profile.avatarUrl,
        avatarCid: profile.avatarCid,
        avatarSha256: profile.avatarSha256,
        fetched: true,
      );
      final AuthorProfile merged = _mergeProfile(
        existing ?? AuthorProfile.unknown,
        incoming,
      );
      if (existing == null ||
          existing.name != merged.name ||
          existing.avatarUrl != merged.avatarUrl ||
          existing.avatarCid != merged.avatarCid ||
          existing.avatarSha256 != merged.avatarSha256 ||
          existing.fetched != merged.fetched) {
        _cache[pubkey] = merged;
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
  void applyEvent(
    String pubkey, {
    String? name,
    String? avatarUrl,
    String? avatarCid,
    String? avatarSha256,
  }) {
    if (pubkey.isEmpty) {
      return;
    }
    final existing = _cache[pubkey] ?? AuthorProfile.unknown;
    _cache[pubkey] = AuthorProfile(
      pubkey: pubkey,
      name: (name ?? '').isEmpty ? existing.name : name,
      avatarUrl: (avatarUrl ?? '').isEmpty ? existing.avatarUrl : avatarUrl,
      avatarCid: (avatarCid ?? '').isEmpty ? existing.avatarCid : avatarCid,
      avatarSha256: (avatarSha256 ?? '').isEmpty
          ? existing.avatarSha256
          : avatarSha256,
      fetched: true,
    );
    _notify(<String>[pubkey]);
  }

  void _store(AuthorProfile profile) {
    _failed.remove(profile.pubkey);
    _cache[profile.pubkey] = profile;
    _notify(<String>[profile.pubkey]);
  }

  void _notify(Iterable<String> pubkeys) {
    // Deferred: the warm-start seed runs inside a widget's build (the
    // feed gate), and invalidating a provider mid-build throws. The
    // microtask lands between frames — same rebuild, legal timing.
    scheduleMicrotask(() {
      // A disposed cache may have queued patches (the batch flush's
      // completers resolving during teardown) — the container is gone;
      // nothing subscribes anymore.
      if (_changes.isClosed) return;
      for (final String pk in pubkeys) {
        _changes.add(pk);
      }
      _ref.read(authorProfilesVersionProvider.notifier).tick();
    });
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
    if (event.type != 'notification' ||
        event.module != 'profile' ||
        event.operation != 'profile.updated') {
      return;
    }
    final Object raw = event.payload;
    if (raw is! Map) {
      return;
    }
    final Map<String, Object?> payload = raw.cast<String, Object?>();
    final Map<String, Object?> inner =
        (payload['payload'] as Map<Object?, Object?>?)
            ?.cast<String, Object?>() ??
        <String, Object?>{};
    cache.applyEvent(
      inner['pubkey']?.toString() ?? '',
      name: inner['name']?.toString(),
      avatarUrl: inner['avatarUrl']?.toString(),
      avatarCid: inner['avatarCid']?.toString(),
      avatarSha256: inner['avatarSha256']?.toString(),
    );
  });
  ref.onDispose(sub.cancel);
  ref.onDispose(cache.dispose);
  return cache;
});

extension _AuthorProfilesDispose on AuthorProfiles {
  void dispose() {
    _batchTimer?.cancel();
    _batchTimer = null;
    for (final list in _batchQueue.values) {
      for (final completer in list) {
        if (!completer.isCompleted) completer.complete();
      }
    }
    _batchQueue.clear();
    _changes.close();
  }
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

/// The field-set an avatar renderer needs. A name-only/URL seed is
/// allowed, but must not permanently hide a CID-only avatar after a
/// restart. resolveAvatar is bounded and deduplicated per author.
final avatarAwareAuthorProvider = Provider.autoDispose
    .family<AuthorProfile, String>((ref, pubkey) {
      final AuthorProfile profile = ref.watch(authorProfileProvider(pubkey));
      unawaited(ref.read(authorProfilesProvider).resolveAvatar(pubkey));
      return profile;
    });
