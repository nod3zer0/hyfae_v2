import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';

import '../../shared/engine/engine_helper.dart';

class BazaarItem {
  BazaarItem({
    required this.id,
    required this.title,
    required this.description,
    required this.owner,
    required this.type,
    required this.trust,
  });

  final String id;
  final String title;
  final String description;
  final String owner;
  final String type; // 'available' or 'needed'
  final double trust; // 0.0 - 1.0 WoT trust score

  factory BazaarItem.fromJson(Map<String, dynamic> json) {
    return BazaarItem(
      id: json['id'] as String,
      title: json['title'] as String,
      description: json['description'] as String,
      owner: json['owner'] as String,
      type: json['type'] as String,
      trust: (json['trust'] as num).toDouble(),
    );
  }
}

/// Bazaar items, served by the v3 bazaar module (backend/pkg/v3/modules/bazaar):
/// bazaar.items.list answers {item: [{id,title,description,owner,type,trust}]}.
final bazaarItemsProvider = FutureProvider<List<BazaarItem>>((ref) async {
  final engine = ref.read(engineProvider);

  final payload = await EngineHelper.sendQuery(
    engine: engine,
    module: BackendEndpoints.bazaarModule,
    operation: BackendEndpoints.bazaarItemsList,
  );

  final Object? items = payload['items'];
  if (items is! List) return const <BazaarItem>[];
  return items
      .whereType<Map>()
      .map((Map item) => BazaarItem.fromJson(item.cast<String, dynamic>()))
      .toList(growable: false);
});
