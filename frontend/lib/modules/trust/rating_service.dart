import '../../shared/engine/engine_helper.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';

/// Service for the v3 rating module's post-centric operations.
///
/// The old TrustService spoke the never-existent network.trust.evaluate
/// (subject-pubkey + per-tag weight) — v3's model is different and
/// simpler: a rating targets one *post* with an agreement (-1..+1) and a
/// quality (0..1) pair, and the backend credits the author's trust
/// under every tag the post carries (ADR 0008). The compass's (x, y)
/// maps onto that pair directly.
class RatingService {
  /// Rates one post: the Trust Compass's agreement (x) and quality
  /// (y rescaled to 0..1).
  static Future<void> rate({
    required HyfaeEngine engine,
    required String postId,
    required double agreement,
    required double quality,
  }) async {
    await EngineHelper.sendCommand(
      engine: engine,
      module: BackendEndpoints.ratingModule,
      operation: BackendEndpoints.ratingRate,
      payload: <String, Object?>{
        'postId': postId,
        'agreement': agreement.clamp(-1.0, 1.0),
        'quality': quality.clamp(0.0, 1.0),
      },
    );
  }
}
