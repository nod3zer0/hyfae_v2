import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';

final marketOrderProvider =
    NotifierProvider.autoDispose<MarketOrderController, bool>(
      MarketOrderController.new,
    );

class MarketOrderController extends Notifier<bool> {
  int _requestId = 0;

  @override
  bool build() => false;

  Future<void> completeOrder({
    required String listingId,
    required String notes,
    int? rating,
  }) async {
    state = true;
    try {
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: ++_requestId,
              module: 'market',
              operation: BackendEndpoints.marketOrderComplete,
              type: EngineOperationType.command,
              payload: <String, Object?>{
                'listingId': listingId,
                'deliveryNotes': notes,
                if (rating != null) 'wotRating': rating,
              },
            ),
          );
    } finally {
      state = false;
    }
  }
}
