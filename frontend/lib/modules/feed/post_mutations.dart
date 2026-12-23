import 'dart:async';

import '../../shared/engine/engine_helper.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';

/// The post mutations the old All-feed controller used to host
/// (materialized-pools spec, owner decision 2026-12-02: the All surface
/// is removed, so its provider dies and the generic post ops it carried
/// re-home here — they are post writes, not feed reads).
///
/// The delete helper takes the engine directly rather than a [WidgetRef]:
/// call sites pass `ref.read(engineProvider)` and supply their own feedback.

/// Deletes one of the user's own posts (post-lifecycle ticket 02):
/// post.delete signs and publishes a NIP-09 kind:5 naming the post and
/// removes it (plus its held comment tree) locally. Returns whether the
/// engine applied the delete — false propagates a non-own-post or
/// unheld-id error to the caller, which shows the failure snackbar.
Future<bool> deletePostById({
  required HyfaeEngine engine,
  required String postId,
}) async {
  try {
    // EngineHelper owns the subscription lifecycle: a hand-rolled
    // firstWhere().timeout() leaves its predicate listener attached to
    // the broadcast stream forever when a response never arrives.
    final EngineEvent event = await engine.request(
      module: BackendEndpoints.postModule,
      operation: BackendEndpoints.postDelete,
      type: EngineOperationType.command,
      payload: <String, Object?>{'id': postId},
      timeout: const Duration(seconds: 10),
    );
    return event.type != 'error';
  } on TimeoutException {
    return false;
  }
}
