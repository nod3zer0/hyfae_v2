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
  @override
  List<NegotiationStatus> build() => [];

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

  // Logic to update negotiations would go here, listening to engine events
  void updateNegotiations(List<NegotiationStatus> newNegotiations) {
    state = newNegotiations;
  }
}
