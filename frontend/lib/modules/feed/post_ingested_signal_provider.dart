import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// Bumps after newly ingested post or calendar bytes land in the local store.
/// The signal carries no presentation snapshot; each active query re-reads its
/// authoritative filters, ranking, moderation, and pagination from the engine.
final postIngestedSignalProvider = NotifierProvider<PostIngestedSignal, int>(
  PostIngestedSignal.new,
);

class PostIngestedSignal extends Notifier<int> {
  @override
  int build() {
    final StreamSubscription<EngineEvent> sub = ref
        .read(engineProvider)
        .events
        .listen(_onEvent);
    ref.onDispose(sub.cancel);
    return 0;
  }

  void _onEvent(EngineEvent event) {
    if (event.type != 'notification') return;
    final isPost =
        event.module == BackendEndpoints.postModule &&
        event.operation == 'post.ingested';
    final isCalendar =
        event.module == BackendEndpoints.calendarModule &&
        event.operation == 'event.ingested';
    if (!isPost && !isCalendar) return;
    state = state + 1;
  }
}

/// Serializes ingest-driven reads and retains one trailing refresh for bytes
/// that arrived during an active read. The idle gap prevents a write burst
/// from starving interactive engine work.
class FeedIngestRefresh {
  bool _running = false;
  bool _pending = false;

  Future<void> run(
    bool Function() mounted,
    Future<void> Function() read,
  ) async {
    if (!mounted()) return;
    if (_running) {
      _pending = true;
      return;
    }
    _running = true;
    try {
      while (mounted()) {
        _pending = false;
        await read();
        if (!_pending || !mounted()) break;
        await Future<void>.delayed(const Duration(seconds: 2));
      }
    } finally {
      _running = false;
    }
  }
}
