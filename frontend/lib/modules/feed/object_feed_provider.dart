import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'feed_controller_base.dart';
import 'feed_provider.dart';
import 'trending_objects_provider.dart';

/// The family key: one object per slice, structural equality so a
/// re-open reuses the held page (the MultiTagFeedKey lesson — a fresh
/// key per build mints a new provider and a request storm).
final objectFeedProvider = NotifierProvider.autoDispose
    .family<ObjectFeedController, FeedState, ObjectRef>(
  (ObjectRef target) => ObjectFeedController(target),
);

/// The object feed slice (the objects feature): posts carrying the
/// object — an r-tagged URL or an imeta sha256 — exactly the tag
/// controller's contract minus what an object slice does not have: no
/// composition dials (the backend's object branch is a recency read),
/// no network widen (relays are queried by tag and author, and no
/// object-scoped query exists — the slice is honestly local, like the
/// census behind it). A blocked object answers empty from the backend;
/// this controller renders the empty state, the block's own shape.
class ObjectFeedController extends FeedControllerBase {
  ObjectFeedController(this.target);

  final ObjectRef target;

  @override
  String get cacheKey => 'object:$target';

  @override
  bool get keepAlive => true;

  @override
  Map<String, Object?> buildPayload({
    Map<String, Object?>? before,
    required int limit,
    bool isInitial = false,
  }) => <String, Object?>{
        'objects': <Object?>[
          <String, Object?>{'kind': target.kind, 'value': target.value},
        ],
      };
}
