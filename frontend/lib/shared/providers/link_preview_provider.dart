import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// One cached OpenGraph read for a link object (the objects feature,
/// grilling Q11/Q12): the backend's preview module fetches — the app
/// itself never speaks to the open internet — and this provider reads
/// its cache. Failed rows surface as null: the card falls back to the
/// bare host, and the backend's negative cache absorbs the retry cost.
class LinkPreview {
  const LinkPreview({required this.title, required this.imageUrl});

  factory LinkPreview.fromWire(Map<String, Object?> row) => LinkPreview(
        title: (row['title'] ?? row['Title'])?.toString() ?? '',
        imageUrl: (row['imageUrl'] ?? row['ImageUrl'])?.toString() ?? '',
      );

  final String title;
  final String imageUrl;

  bool get isEmpty => title.isEmpty && imageUrl.isEmpty;
}

final linkPreviewProvider = FutureProvider.autoDispose
    .family<LinkPreview?, String>((ref, url) async {
  final Map<String, Object?> payload = await EngineHelper.sendQuery(
    engine: ref.watch(engineProvider),
    module: BackendEndpoints.previewModule,
    operation: BackendEndpoints.previewGet,
    payload: <String, Object?>{
      'urls': <String>[url],
    },
  );
  final Object? raw = payload['rows'];
  if (raw is! List || raw.isEmpty) return null;
  final Object? first = raw.first;
  if (first is! Map) return null;
  final LinkPreview preview =
      LinkPreview.fromWire(first.cast<String, Object?>());
  // A failed fetch (the negative cache) is an honest null: the card
  // renders the host, never a fake title.
  return (first['failed'] == true || first['Failed'] == true)
      ? null
      : (preview.isEmpty ? null : preview);
});
