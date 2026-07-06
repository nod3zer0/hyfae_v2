import 'dart:async';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../engine_provider.dart';

class RelayModel {
  final String url;
  final bool isCustom;
  final String relayType;
  RelayModel({required this.url, required this.isCustom, this.relayType = 'general'});
}

final relayListProvider = AsyncNotifierProvider<RelayListNotifier, List<RelayModel>>(RelayListNotifier.new);

class RelayListNotifier extends AsyncNotifier<List<RelayModel>> {
  @override
  Future<List<RelayModel>> build() async {
    final engine = ref.watch(engineProvider);
    engine.send(const EngineRequest(
      module: 'relay', 
      operation: 'list', 
      requestId: 1, 
      type: EngineOperationType.query
    ));

    try {
      final event = await engine.events.firstWhere(
        (e) => e.module == 'relay' && e.operation == 'list' && e.type == 'result'
      ).timeout(const Duration(seconds: 4));

      final items = event.payload['items'] as List<dynamic>? ?? [];
      return items.map((e) => RelayModel(
        url: e['url'] as String,
        isCustom: e['isCustom'] == true,
        relayType: e['relayType'] as String? ?? 'general',
      )).toList();
    } on TimeoutException {
      return [];
    }
  }

  Future<void> addRelay(String url) async {
    if (url.trim().isEmpty) return;
    
    final engine = ref.read(engineProvider);
    engine.send(EngineRequest(
      module: 'relay', 
      operation: 'add', 
      requestId: 2, 
      type: EngineOperationType.command, 
      payload: {'url': url.trim(), 'isCustom': true}
    ));

    await Future.delayed(const Duration(milliseconds: 300));
    ref.invalidateSelf();
  }

  Future<void> removeRelay(String url) async {
    final engine = ref.read(engineProvider);
    engine.send(EngineRequest(
      module: 'relay',
      operation: 'remove',
      requestId: 3,
      type: EngineOperationType.command,
      payload: {'url': url}
    ));

    await Future.delayed(const Duration(milliseconds: 300));
    ref.invalidateSelf();
  }

  Future<void> setRelayType(String url, String relayType) async {
    final engine = ref.read(engineProvider);
    engine.send(EngineRequest(
      module: 'relay',
      operation: 'set_type',
      requestId: 4,
      type: EngineOperationType.command,
      payload: {'url': url, 'relayType': relayType},
    ));

    await Future.delayed(const Duration(milliseconds: 300));
    ref.invalidateSelf();
  }
}
