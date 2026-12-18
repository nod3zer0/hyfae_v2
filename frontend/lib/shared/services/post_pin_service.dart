import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import '../../shared/engine/engine_helper.dart';

/// Pin-then-act (implicit-endorsement ticket 08): a post this node only
/// SAMPLED (the discovery ring) can be trimmed between the reader
/// seeing it and acting on it — the ring bounds itself to ~150 after
/// every ingest, and the moderation/rating ops verify the target with a
/// notes.Get that has no transient fallback. So every acting surface
/// pins the target first: one fetchById call, which stores a
/// not-currently-held note past the gate (the explicit fetch outranks
/// the standing verdict) and answers instantly when it IS held. The op
/// that follows then reads a row that exists.
///
/// Best-effort by design: a failed pin does not block the act — the op
/// it precedes still tries, and its own error (if the target is truly
/// gone network-wide) is the honest failure the user sees. The pin only
/// closes the window the ring's trim opened.
Future<void> ensurePostHeld(
  HyfaeEngine engine,
  String postId, {
  List<String> relayHints = const [],
}) async {
  if (postId.isEmpty) return;
  try {
    await engine.query(
      module: BackendEndpoints.postModule,
      operation: BackendEndpoints.postFetchById,
      payload: <String, Object?>{
        'id': postId,
        if (relayHints.isNotEmpty) 'relays': relayHints,
        '_priority': 'interactive',
      },
    );
  } on Exception {
    // The pin is a preflight, not a gate: whatever the fetch answered,
    // the caller's op carries its own error path.
  }
}
