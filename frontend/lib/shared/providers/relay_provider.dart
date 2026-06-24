import 'dart:async';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../models/negotiation_status.dart';

final relayNegotiationsProvider =
    NotifierProvider<RelayController, List<NegotiationStatus>>(
      RelayController.new,
    );

class RelayController extends Notifier<List<NegotiationStatus>> {
  StreamSubscription<EngineEvent>? _subscription;

  @override
  List<NegotiationStatus> build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    return [];
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'relay') return;
    if (event.operation == 'negotiation.update' && event.type == 'result') {
      final List<dynamic> updates = event.payload['negotiations'] ?? [];
      state = updates.map((n) => NegotiationStatus.fromJson(n)).toList();
    }
  }

  Future<void> triggerBootstrap() async {
    await ref.read(engineProvider).send(
      EngineRequest(
        requestId: DateTime.now().millisecondsSinceEpoch,
        module: 'relay',
        operation: BackendEndpoints.relayBootstrap,
        type: EngineOperationType.command,
      ),
    );
  }
}
