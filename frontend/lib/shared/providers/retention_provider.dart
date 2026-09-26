import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// Cache-budget configuration (implicit-endorsement ticket 04): how
/// many notes to keep per followed author and per subscribed tag, the
/// RetroShare-style local storage knobs. The backend owns the policy
/// (the eviction pass itself); this provider is just the settings
/// screen's read/write handle on it.
class RetentionConfig {
  const RetentionConfig({
    required this.perFriend,
    required this.perTag,
    required this.storedPosts,
  });

  /// Newest kind:1 notes kept per followed author.
  final int perFriend;

  /// Newest tagged posts kept per subscribed tag.
  final int perTag;

  /// Cached-post count as of the last get — the settings screen's
  /// "what's actually stored" readout.
  final int storedPosts;
}

final retentionProvider =
    AsyncNotifierProvider<RetentionNotifier, RetentionConfig>(
        RetentionNotifier.new);

class RetentionNotifier extends AsyncNotifier<RetentionConfig> {
  @override
  Future<RetentionConfig> build() => _fetch();

  Future<RetentionConfig> _fetch() async {
    final payload = await EngineHelper.sendQuery(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.retentionModule,
      operation: BackendEndpoints.retentionGet,
    );
    final config = payload['config'] as Map<String, dynamic>? ?? const {};
    return RetentionConfig(
      perFriend: (config['perFriend'] as num?)?.toInt() ?? 0,
      perTag: (config['perTag'] as num?)?.toInt() ?? 0,
      storedPosts: (payload['storedPosts'] as num?)?.toInt() ?? 0,
    );
  }

  /// Persists new budgets (defaults only — per-scope overrides are
  /// schema-ready on the backend but have no UI yet, per spec Q19).
  Future<void> setDefaults({required int perFriend, required int perTag}) async {
    await EngineHelper.sendQuery(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.retentionModule,
      operation: BackendEndpoints.retentionSet,
      payload: <String, Object?>{
        'config': <String, Object?>{
          'perFriend': perFriend,
          'perTag': perTag,
        },
      },
    );
    ref.invalidateSelf();
  }
}
