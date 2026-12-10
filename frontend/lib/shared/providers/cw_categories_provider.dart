import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

class SeenCwCategory {
  const SeenCwCategory({required this.value, required this.count});
  factory SeenCwCategory.fromJson(Map<String, Object?> json) => SeenCwCategory(
    value: json['value']?.toString() ?? '',
    count: (json['count'] as num?)?.toInt() ?? 0,
  );

  final String value;
  final int count;

  String get category => value.startsWith('cw-') ? value.substring(3) : value;
}

/// Only cw labels THIS node has actually held. `cwCategories` is not a
/// network registry: a cold node gets an empty list, and the report
/// picker still supplies its honest starter categories.
final seenCwCategoriesProvider =
    FutureProvider.autoDispose<List<SeenCwCategory>>((ref) async {
      try {
        final Map<String, Object?> payload = await ref.read(engineProvider).query(
          module: BackendEndpoints.moderationModule,
          operation: BackendEndpoints.moderationCwCategories,
          // Boot-window congestion: the read re-issues idempotently.
          retries: 2,
        );
        return (payload['categories'] as List<Object?>? ?? const <Object?>[])
            .whereType<Map>()
            .map((row) => SeenCwCategory.fromJson(row.cast<String, Object?>()))
            .where((item) => item.category.isNotEmpty)
            .toList(growable: false);
      } on Exception {
        return const <SeenCwCategory>[];
      }
    });
