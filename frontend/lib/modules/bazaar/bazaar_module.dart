import 'dart:convert';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import '../../../shared/engine_provider.dart';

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

final bazaarItemsProvider = FutureProvider<List<BazaarItem>>((ref) async {
  final engine = ref.read(engineProvider);
  
  // Create FFI request
  final req = const EngineRequest(
    module: 'bazaar',
    operation: 'items.list',
    requestId: 101,
    type: EngineOperationType.query,
    payload: {},
  );

  final futureEvent = engine.events.firstWhere(
    (event) => event.module == 'bazaar' && event.operation == 'items.list' && event.type == 'result',
  );

  final int status = await engine.send(req);
  if (status != 0) {
    throw Exception('Failed to send bazaar items query');
  }

  // Await the JSON result from the CGo event bridge
  final event = await futureEvent.timeout(const Duration(seconds: 5));
  final payload = Map<String, dynamic>.from(event.payload);
  
  if (!payload.containsKey('items')) return [];
  
  final itemsList = payload['items'] as List<dynamic>;
  return itemsList.map((item) => BazaarItem.fromJson(Map<String, dynamic>.from(item))).toList();
});
