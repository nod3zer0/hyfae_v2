import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../shared/engine/engine_helper.dart';
import '../../../shared/engine_provider.dart';
import '../../../shared/models/profile.dart';
import '../../../src/core/ffi/hyfae_engine.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// One author's stored profile, cached for as long as someone watches
/// it. The profile screen used to hand `ProfileService.get` to
/// FutureBuilders directly: every rebuild re-issued the profile.get FFI
/// round trip, and a screen that rebuilds per keystroke turned one
/// profile view into N+1 engine calls. autoDispose keeps the cache
/// honest — leave the screen and the entry dies with its watchers.
final profileProvider = FutureProvider.autoDispose.family<Profile, String>((
  ref,
  pubkey,
) {
  return ProfileService.get(engine: ref.read(engineProvider), pubkey: pubkey);
});

/// kind-0-profiles ticket 03: the frontend's profile surface — self's
/// stored profile (the editor's initial values), the set path that
/// publishes the kind-0 event, and the batched fetch that asks the
/// relays for authors this node lacks metadata for.
class ProfileService {
  /// One author's stored name/avatar, null-shaped when nothing was
  /// ever ingested (the caller falls back to the npub display).
  static Future<Profile> get({
    required HyfaeEngine engine,
    required String pubkey,
  }) async {
    final payload = await engine.query(
      module: BackendEndpoints.profileModule,
      operation: BackendEndpoints.profileGet,
      payload: <String, Object?>{'pubkey': pubkey, '_priority': 'interactive'},
      // Boot-burst contention (wasm-reload ticket): the profile header's
      // own-name read fires inside the restore-replay window; the read
      // is idempotent, so re-issue instead of leaving the header on the
      // npub fallback for the whole session (Riverpod caches the error).
      retries: 2,
    );
    final dynamic caps = payload['capabilities'];
    return Profile(
      pubkey: pubkey,
      nickname: payload['name']?.toString(),
      avatarUrl: payload['avatarUrl']?.toString(),
      about: payload['about']?.toString(),
      website: payload['website']?.toString(),
      avatarCid: payload['avatarCid']?.toString(),
      avatarSha256: payload['avatarSha256']?.toString(),
      capabilities: caps is List
          ? caps.map((e) => e.toString()).toList()
          : null,
    );
  }

  /// Sets self's profile. The backend commits locally before
  /// returning; the kind-0 publish is asynchronous by contract
  /// (enqueue-not-send), so this returning is the local truth.
  static Future<void> set({
    required HyfaeEngine engine,
    required String name,
    required String avatarUrl,
    String? about,
    String? website,
    String? avatarCid,
    String? avatarSha256,
  }) async {
    // retries: 2 on a bare timeout — the op is effect-idempotent (an
    // upsert of self's row; the kind-0 it publishes carries created_at,
    // so a re-push can never outrank a newer set), and the account
    // creation window is exactly where the boot's backfill replay holds
    // the single OPFS connection past the 4s default (live 2026-12-09:
    // "sometimes when setting name when creating new account it times
    // out", the firehose delivered 1042 events inside the window).
    await engine.command(
      module: BackendEndpoints.profileModule,
      operation: BackendEndpoints.profileSet,
      payload: <String, Object?>{
        'name': name,
        'avatarUrl': avatarUrl,
        if (about != null && about.isNotEmpty) 'about': about,
        if (website != null && website.isNotEmpty) 'website': website,
        if (avatarCid != null && avatarCid.isNotEmpty) 'avatarCid': avatarCid,
        if (avatarSha256 != null && avatarSha256.isNotEmpty)
          'avatarSha256': avatarSha256,
      },
      retries: 2,
    );
  }

  /// Asks the network for the kind-0s of authors this node lacks.
  /// Best-effort by design: an unreachable network degrades to
  /// "nothing fetched" (the error is swallowed) — names and avatars
  /// are an enrichment, never a gate on the feed.
  static Future<void> fetchMissing({
    required HyfaeEngine engine,
    required List<String> pubkeys,
  }) async {
    if (pubkeys.isEmpty) {
      return;
    }
    try {
      await engine.command(
        module: BackendEndpoints.profileModule,
        operation: BackendEndpoints.profileFetch,
        payload: <String, Object?>{'pubkeys': pubkeys},
        // The boot-window congestion family (wasm-reload ticket): the
        // fetch fires from the feed's first results, right when the
        // restore replay holds the single connection, so the default
        // 4s/0-retry timed out on every boot with a firehose — the
        // log's "profile: enrichment fetch failed: TimeoutException"
        // line per feed read. The op is idempotent (the engine drops
        // a kind-0 it holds newer; the REQ re-publish costs one
        // relay ask), so it re-issues like the other boot-window
        // reads.
        retries: 2,
      );
    } catch (e) {
      // Swallowed by contract: enrichment only, named rather than silent.
      debugPrint('profile: enrichment fetch failed: $e');
    }
  }
}
